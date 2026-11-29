// 复现"投影迭代偶发跳变"：反例、跳变判据、四套配表对照。
// 变量约定：0=x、1=y，所有约束同一优先级。
package solve_test

import (
	"math"
	"testing"

	"golayout/internal/model"
	"golayout/internal/solve"
)

// 四套配表。
var (
	// A：可行，法向 (1,1)、(1,2) 线性无关，张成 R^2。唯一解 (20,10)。
	cfgA = []model.Constraint{
		{Name: "x+y=30", Terms: []model.Term{{Var: 0, Coef: 1}, {Var: 1, Coef: 1}}, Constant: -30, Kind: model.Eq, Priority: 1},
		{Name: "x+2y=40", Terms: []model.Term{{Var: 0, Coef: 1}, {Var: 1, Coef: 2}}, Constant: -40, Kind: model.Eq, Priority: 1},
	}
	// B：可行，法向 (1,1)、(2,2) 相关。解不唯一（整条直线）。
	cfgB = []model.Constraint{
		{Name: "x+y=30", Terms: []model.Term{{Var: 0, Coef: 1}, {Var: 1, Coef: 1}}, Constant: -30, Kind: model.Eq, Priority: 1},
		{Name: "2x+2y=60", Terms: []model.Term{{Var: 0, Coef: 2}, {Var: 1, Coef: 2}}, Constant: -60, Kind: model.Eq, Priority: 1},
	}
	// C：反例。两两相容，三者无解。
	cfgC = []model.Constraint{
		{Name: "x=0", Terms: []model.Term{{Var: 0, Coef: 1}}, Constant: 0, Kind: model.Eq, Priority: 1},
		{Name: "y=0", Terms: []model.Term{{Var: 1, Coef: 1}}, Constant: 0, Kind: model.Eq, Priority: 1},
		{Name: "x+y=1", Terms: []model.Term{{Var: 0, Coef: 1}, {Var: 1, Coef: 1}}, Constant: -1, Kind: model.Eq, Priority: 1},
	}
	// D：可行但病态，法向 (1,0)、(1,0.01) 几乎平行。唯一解 (1,100)，收敛极慢。
	cfgD = []model.Constraint{
		{Name: "x=1", Terms: []model.Term{{Var: 0, Coef: 1}}, Constant: -1, Kind: model.Eq, Priority: 1},
		{Name: "x+0.01y=2", Terms: []model.Term{{Var: 0, Coef: 1}, {Var: 1, Coef: 0.01}}, Constant: -2, Kind: model.Eq, Priority: 1},
	}
)

// residuals 返回 r0（初始）与随后 rounds 轮、每轮结束后的最大残差。
func residuals(cs []model.Constraint, l *model.Layout, rounds int) []float64 {
	ps := solve.Priorities(cs)
	out := []float64{solve.MaxResidual(cs, l)}
	for k := 0; k < rounds; k++ {
		for _, p := range ps {
			solve.Step(cs, l, p)
		}
		out = append(out, solve.MaxResidual(cs, l))
	}
	return out
}

// ratios 相邻两轮残差之比 ρ_k = r_k / r_{k-1}；分母为 0 时得 NaN，判定自动跳过。
func ratios(rs []float64) []float64 {
	out := make([]float64, 0, len(rs)-1)
	for k := 1; k < len(rs); k++ {
		out = append(out, rs[k]/rs[k-1])
	}
	return out
}

// jumpAt 跳变判据：相邻两轮残差之比接近一（落在 [0.95,1.05]），且连续三轮不降。
// ro 下标 k 对应第 k+1 轮的比值。
func jumpAt(ro []float64, k int) bool {
	if k < 2 {
		return false
	}
	for _, r := range ro[k-2 : k+1] {
		if !(r >= 0.95 && r <= 1.05) {
			return false
		}
	}
	return true
}

// TestCounterexample 反例：x=0、y=0、x+y=1 两两相容但三者无解，
// 迭代在三者之间来回跳、残差不降。
func TestCounterexample(t *testing.T) {
	// 两两相容：任取两条都能在 64 轮内解到残差为 0。
	for i := 0; i < 3; i++ {
		for j := i + 1; j < 3; j++ {
			l := model.NewLayout(1)
			pair := []model.Constraint{cfgC[i], cfgC[j]}
			rs := residuals(pair, l, 64)
			if got := rs[len(rs)-1]; got > 1e-9 {
				t.Fatalf("约束对(%s,%s)应相容，残差=%v", cfgC[i].Name, cfgC[j].Name, got)
			}
			t.Logf("约束对(%s, %s) 相容: 解=(%.1f, %.1f)",
				cfgC[i].Name, cfgC[j].Name, l.Vals[0], l.Vals[1])
		}
	}
	// 三者无解：残差停在 0.5，比值恒为 1。
	l := model.NewLayout(1)
	rs := residuals(cfgC, l, 64)
	if got := rs[len(rs)-1]; math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("三者应无解、残差停在 0.5，实为 %v", got)
	}
	ro := ratios(rs[:6])
	t.Logf("三者联立: r0..r5=%.4f, ρ1..ρ5=%.4f（残差不降）", rs[:6], ro)
	for k := 2; k < len(ro); k++ {
		if math.Abs(ro[k]-1) > 1e-9 {
			t.Fatalf("跳变时残差比应为 1，ρ_%d=%v", k+1, ro[k])
		}
	}
}

// TestCycleTrace 记录反例轮内轨迹：迭代在三条约束之间来回跳。
func TestCycleTrace(t *testing.T) {
	l := model.NewLayout(1)
	residuals(cfgC, l, 3) // 先进入循环
	t.Log("第 4 轮轮内轨迹（每条投影一次）:")
	for _, c := range cfgC {
		solve.Step([]model.Constraint{c}, l, 1)
		t.Logf("  投影 %-6s 后: (x,y)=(%.4f, %.4f)", c.Name, l.Vals[0], l.Vals[1])
	}
}

// TestRankDeficientNotUnique 配表 B：可行但法向相关，收敛到哪个解取决于初值。
func TestRankDeficientNotUnique(t *testing.T) {
	starts := [][2]float64{{0, 0}, {0, 30}}
	got := make([][2]float64, 2)
	for i, s := range starts {
		l := model.NewLayout(1)
		l.Vals[0], l.Vals[1] = s[0], s[1]
		rs := residuals(cfgB, l, 8)
		if r := rs[len(rs)-1]; r > 1e-9 {
			t.Fatalf("初值 %v 应收敛，残差=%v", s, r)
		}
		got[i] = [2]float64{l.Vals[0], l.Vals[1]}
		t.Logf("初值 %v -> 解 (%.1f, %.1f)，残差 0", s, got[i][0], got[i][1])
	}
	if got[0] == got[1] {
		t.Fatal("不同初值应收敛到不同解")
	}
}

// TestSlowConvergenceNotJump 配表 D：病态但可行，到解 (1,100) 的距离逐轮严格下降，
// 是慢收敛而不是跳变。
func TestSlowConvergenceNotJump(t *testing.T) {
	l := model.NewLayout(1)
	prev := math.Inf(1)
	for k := 0; k < 5; k++ {
		residuals(cfgD, l, 1)
		d := math.Hypot(l.Vals[0]-1, l.Vals[1]-100)
		t.Logf("第 %d 轮: (x,y)=(%.4f, %.4f)，到解距离 %.4f", k+1, l.Vals[0], l.Vals[1], d)
		if d >= prev {
			t.Fatalf("到解距离应逐轮下降，第 %d 轮不降", k+1)
		}
		prev = d
	}
}

// TestSlowConvergenceFalseConflict 配表 D 用默认参数（64 轮、容差 1e-6）会被
// api.Solve 误报为 ErrConflict：残差约 0.9936，实为慢收敛而非冲突。
func TestSlowConvergenceFalseConflict(t *testing.T) {
	l := model.NewLayout(1)
	r := residuals(cfgD, l, 64)[64]
	t.Logf("64 轮后残差=%.6f（>1e-6 会被报成冲突，实为慢收敛）", r)
	if r < 1e-6 {
		t.Fatal("本例用于展示误报，残差不应已收敛")
	}
}

// TestJumpCriterion 四套配表：残差比连算五轮，判据与实测对照，误判的轮次记下来。
func TestJumpCriterion(t *testing.T) {
	cases := []struct {
		name string
		cs   []model.Constraint
		jump bool // 实测是否跳变
	}{
		{"A(可行+满秩)", cfgA, false},
		{"B(可行+亏秩)", cfgB, false},
		{"C(不可行,反例)", cfgC, true},
		{"D(可行+病态)", cfgD, false},
	}
	for _, tc := range cases {
		l := model.NewLayout(1)
		rs := residuals(tc.cs, l, 5)
		ro := ratios(rs)
		t.Logf("%s r0..r5=%.6f", tc.name, rs)
		t.Logf("%s ρ1..ρ5=%.6f", tc.name, ro)
		var judged, mis []int
		for k := 2; k < len(ro); k++ {
			if jumpAt(ro, k) {
				judged = append(judged, k+1) // 判为跳变的轮次
				if !tc.jump {
					mis = append(mis, k+1)
				}
			} else if tc.jump {
				mis = append(mis, k+1)
			}
		}
		t.Logf("%s 判据判跳变轮次=%v 实测跳变=%v 误判轮次=%v", tc.name, judged, tc.jump, mis)
		for _, rd := range mis {
			t.Logf("%s 误判轮次 %d: 残差比 ρ=%.6f", tc.name, rd, ro[rd-1])
		}
	}
}
