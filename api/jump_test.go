// 跳变机制回归测试：固化“晚到约束第 13 帧跳变、对齐失败提前一帧、线性收敛因子”等结论。
// 建模与 analysis/framesim 完全一致；只用 api 对外入口，保证结论基于公开契约。
package api_test

import (
	"math"
	"testing"

	"golayout/api"
	"golayout/internal/conflict"
	"golayout/internal/model"
)

const nbox = 6

func baseCS() []api.Constraint {
	box := []string{"A", "B", "C", "D", "E", "F"}
	xs := []float64{0, 80, 160, 240, 320, 400}
	var cs []api.Constraint
	for i := 0; i < nbox; i++ {
		cs = append(cs,
			api.Constraint{Name: box[i] + ".x", Terms: []api.Term{{Var: 4 * i, Coef: 1}},
				Constant: -xs[i], Kind: api.Eq, Priority: 2},
			api.Constraint{Name: box[i] + ".w", Terms: []api.Term{{Var: 4*i + 2, Coef: 1}},
				Constant: -60, Kind: api.Eq, Priority: 2},
		)
	}
	for i := 0; i+1 < nbox; i++ {
		cs = append(cs, api.Constraint{
			Terms:    []api.Term{{Var: 4 * (i + 1), Coef: 1}, {Var: 4 * i, Coef: -1}},
			Constant: -80, Kind: api.Ge, Priority: 1,
		})
	}
	return cs
}

// chainCS 是第 12 帧到达的 6 条一致约束：y_A=100，相邻 y 差 10。
func chainCS() []api.Constraint {
	cs := []api.Constraint{{Name: "N1", Terms: []api.Term{{Var: 1, Coef: 1}},
		Constant: -100, Kind: api.Eq, Priority: 1}}
	for i := 0; i+1 < nbox; i++ {
		cs = append(cs, api.Constraint{
			Terms:    []api.Term{{Var: 4*(i+1) + 1, Coef: 1}, {Var: 4*i + 1, Coef: -1}},
			Constant: -10, Kind: api.Eq, Priority: 1,
		})
	}
	return cs
}

// frame 模拟一帧：8 次投影扫描。Epsilon 放到极小，避免中途 ErrConflict 中断。
func frame(cs []api.Constraint, l *api.Layout) {
	_, _ = api.Solve(cs, l, api.Options{Iterations: 8, Epsilon: 1e-12})
}

func maxYDisp(a, b *api.Layout) (float64, int) {
	m, over := 0.0, 0
	for i := 0; i < nbox; i++ {
		_, ya, _, _ := a.Box(i)
		_, yb, _, _ := b.Box(i)
		if d := math.Abs(yb - ya); d > m {
			m = d
		}
		if math.Abs(yb-ya) > 3 {
			over++
		}
	}
	return m, over
}

// 正常场景：约束第 12 帧到达但求解窗口已关闭，第 13 帧首次求解即产生 >3px 跳变，6 框全超标。
func TestJumpLandsOneFrameAfterArrival(t *testing.T) {
	l := api.NewLayout(nbox)
	base := baseCS()
	for f := 0; f < 12; f++ {
		frame(base, l)
	}
	snap12 := api.NewLayout(nbox)
	copy(snap12.Vals, l.Vals)

	cs := append(base, chainCS()...)
	frame(cs, l) // 第 13 帧
	d, over := maxYDisp(snap12, l)
	if d <= 3 {
		t.Fatalf("第13帧应出现 >3px 跳变，实际 %.2fpx", d)
	}
	if over != 6 {
		t.Fatalf("应有 6 个框位移 >3px，实际 %d 个", over)
	}
	t.Logf("第13帧最大 y 位移 %.2fpx，超标框 %d/6", d, over)
}

// 首次投影单步即 >3px：这是“W<τ（提交前 0 次有效迭代）时跳变不可避免”的核心证据。
func TestFirstProjectionStepExceedsThreshold(t *testing.T) {
	l := api.NewLayout(nbox)
	cs := append(baseCS(), chainCS()...)
	_, ya, _, _ := l.Box(0)
	_, _ = api.Solve(cs, l, api.Options{Iterations: 1, Epsilon: 1e-12})
	_, yb, _, _ := l.Box(0)
	if d := math.Abs(yb - ya); d <= 3 {
		t.Fatalf("首次投影 A.y 单步应 >3px，实际 %.2fpx", d)
	}
	t.Logf("首次投影 A.y 单步 %.2fpx", math.Abs(yb-ya))
}

// 对齐失败：不可行批次被 api.Solve 判 ErrConflict；conflict.Minimal 点名整个 6 条冲突环，
// 因此帧循环必须在提交前同步处理，跳变相对正常路径提前一帧。
func TestAlignmentFailureConflictCycle(t *testing.T) {
	l := api.NewLayout(nbox)
	cs := append(baseCS(), chainCS()...)
	cs[len(cs)-1] = api.Constraint{ // F.y == A.y，与链要求的 F.y-A.y=50 矛盾
		Name:     "N6_align",
		Terms:    []api.Term{{Var: 4*5 + 1, Coef: 1}, {Var: 1, Coef: -1}},
		Kind:     api.Eq, Priority: 1,
	}
	if _, err := api.Solve(cs, l, api.Options{Iterations: 8, Epsilon: 1e-6}); err == nil {
		t.Fatal("不可行系统应返回 ErrConflict")
	}
	mc := make([]model.Constraint, len(cs))
	for i, c := range cs {
		mc[i] = model.Constraint{Name: c.Name, Terms: c.Terms, Constant: c.Constant,
			Kind: c.Kind, Priority: c.Priority}
	}
	idx := conflict.Minimal(mc, (*model.Layout)(l), 8)
	if len(idx) != 6 {
		t.Fatalf("冲突环应点名 6 条新约束，实际 %d 条: %v", len(idx), idx)
	}
	t.Logf("Minimal 点名 %d 条（整个新批次构成冲突环，无单元凶）", len(idx))
}

// 线性收敛：每帧（8 次迭代）残差衰减稳定在 0.57 附近，对应单次 ρ≈0.933。
func TestLinearConvergenceFactor(t *testing.T) {
	l := api.NewLayout(nbox)
	cs := append(baseCS(), chainCS()...)
	prev := math.MaxFloat64
	var ratios []float64
	for f := 0; f < 20; f++ {
		frame(cs, l)
		r := maxResid(cs, l)
		if f >= 5 {
			ratios = append(ratios, r/prev)
		}
		prev = r
	}
	mean := 0.0
	for _, x := range ratios {
		mean += x
	}
	mean /= float64(len(ratios))
	if mean < 0.5 || mean > 0.65 {
		t.Fatalf("每帧衰减因子应在 0.57 附近，实际 %.3f", mean)
	}
	t.Logf("每帧(8次)残差衰减 %.4f，单次迭代 ρ≈%.4f", mean, math.Pow(mean, 1.0/8.0))
}

func maxResid(cs []api.Constraint, l *api.Layout) float64 {
	m := 0.0
	for _, c := range cs {
		if v := math.Abs(api.Residual(c, l)); v > m {
			m = v
		}
	}
	return m
}
