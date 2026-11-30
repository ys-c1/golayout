package anim

import (
	"math"
	"testing"

	"golayout/api"
	"golayout/internal/model"
	"golayout/internal/solve"
)

// 四组共 12 个元素，障碍距离取 10 与 24 像素两档。
// 每组 3 个元素，宽度 8，各配一条不重叠约束（半空间）。
var groups = []struct {
	name string
	d    float64 // 到最近障碍的距离
	a    float64 // 动画幅度
}{
	{"A", 10, 8},
	{"B", 10, 12},
	{"C", 24, 24},
	{"D", 24, 30},
}

// build 构造 12 元素的布局与约束并求解，返回布局、每组元素的
// x 变量编号与障碍约束。
func build(t *testing.T) (*api.Layout, [][]int, [][]model.Constraint) {
	t.Helper()
	l := api.NewLayout(12)
	var cs []api.Constraint
	gvars := make([][]int, 4)
	gcs := make([][]model.Constraint, 4)
	for i := 0; i < 12; i++ {
		g := i / 3
		x0 := float64(20 * i)
		xv, wv := 4*i, 4*i+2
		cs = append(cs,
			api.Constraint{Name: "pin.x", Terms: []api.Term{{Var: xv, Coef: 1}}, Constant: -x0, Kind: api.Eq, Priority: 2},
			api.Constraint{Name: "pin.w", Terms: []api.Term{{Var: wv, Coef: 1}}, Constant: -8, Kind: api.Eq, Priority: 2},
		)
		// 障碍在元素右侧 d 处：x + w <= x0 + 8 + d，即 x <= x0 + d。
		ob := api.Constraint{
			Name:     "obstacle",
			Terms:    []api.Term{{Var: xv, Coef: 1}},
			Constant: -(x0 + groups[g].d),
			Kind:     api.Le,
			Priority: 1,
		}
		cs = append(cs, ob)
		gvars[g] = append(gvars[g], xv)
		gcs[g] = append(gcs[g], ob)
	}
	if r, err := api.Solve(cs, l, api.DefaultOptions()); err != nil {
		t.Fatalf("求解失败: 残差=%v err=%v", r, err)
	}
	return l, gvars, gcs
}

// TestComposeResidualAffine 合成位置的原始约束值关于位移仿射：g(k) = s(k) - D，
// 求解器残差是其正部 r(k) = max(0, g(k))。
func TestComposeResidualAffine(t *testing.T) {
	l, gvars, gcs := build(t)
	g := 1 // B 组，D=10，A=12
	vals := make([]float64, len(l.Vals))
	for k := 0; k < Frames; k++ {
		copy(vals, l.Vals)
		s := Displacement(groups[g].a, k, Frames)
		for _, v := range gvars[g] {
			vals[v] += s
		}
		raw := s - groups[g].d // 仿射部分
		if got := solve.Residual(gcs[g][0], vals); math.Abs(got-math.Max(0, raw)) > 1e-9 {
			t.Fatalf("帧 %d: 残差=%v 应为 max(0, %v)", k, got, raw)
		}
	}
}

// TestUpperBoundTouches 幅度取上界 D 时零穿模但余量为 0（末帧贴边）；
// 超出任意小量即穿模。
func TestUpperBoundTouches(t *testing.T) {
	l, gvars, gcs := build(t)
	for gi, g := range groups {
		at := Run(g.name, gcs[gi], l, gvars[gi], g.d, g.d, Frames)
		if at.ClipFrames != 0 || at.Margin != 0 {
			t.Fatalf("组 %s: 上界应零穿模零余量, 得 %+v", g.name, at)
		}
		over := Run(g.name, gcs[gi], l, gvars[gi], g.d, g.d+0.5, Frames)
		if over.ClipFrames == 0 {
			t.Fatalf("组 %s: 超出上界应穿模", g.name)
		}
	}
}

// TestFourGroups 四组实测：穿模帧数与偏差。
func TestFourGroups(t *testing.T) {
	l, gvars, gcs := build(t)
	want := []Measure{
		{Group: "A", Distance: 10, Amplitude: 8, ClipFrames: 0, MaxPen: 0, Margin: 2},
		{Group: "B", Distance: 10, Amplitude: 12, ClipFrames: 4, MaxPen: 2, Margin: -2},
		{Group: "C", Distance: 24, Amplitude: 24, ClipFrames: 0, MaxPen: 0, Margin: 0},
		{Group: "D", Distance: 24, Amplitude: 30, ClipFrames: 5, MaxPen: 6, Margin: -6},
	}
	for gi, g := range groups {
		m := Run(g.name, gcs[gi], l, gvars[gi], g.d, g.a, Frames)
		t.Logf("组 %s: D=%.0f A=%.0f 穿模帧数=%d 最大穿模=%.1f 余量=%.1f",
			m.Group, m.Distance, m.Amplitude, m.ClipFrames, m.MaxPen, m.Margin)
		w := want[gi]
		if m.ClipFrames != w.ClipFrames || math.Abs(m.MaxPen-w.MaxPen) > 1e-9 || math.Abs(m.Margin-w.Margin) > 1e-9 {
			t.Fatalf("组 %s: 得 %+v 应为 %+v", g.name, m, w)
		}
		// 余量不足 2px 的组二次修正后必须零穿模且余量恰好 2。
		if m.Margin < MinMargin {
			fix := Run(g.name, gcs[gi], l, gvars[gi], g.d, Safe(g.d), Frames)
			if fix.ClipFrames != 0 || math.Abs(fix.Margin-MinMargin) > 1e-9 {
				t.Fatalf("组 %s: 修正后 %+v 应零穿模余量 2", g.name, fix)
			}
			t.Logf("组 %s: 修正幅度 %.0f -> %.0f", g.name, g.a, Safe(g.d))
		}
	}
}
