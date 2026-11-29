// Package hud 用求解器实测一排 HUD 按钮在不同屏宽下的可点击尺寸与相邻间距。
//
// 测量脚手架，不属于布局求解库本身。HUD 行物理模型（space-between，首尾贴边）：
//
//   - n 个按钮等宽 w，n-1 个内部间距等宽 g；W=n·w+(n-1)·g，x0=0，尾按钮贴右边。
//   - 按钮目标边长即最小可点击尺寸 MIN(44)（可被压过的等式），并禁止重叠 (g>=0)：
//     放得下时 w=MIN 精确成立，多余宽度全进间距；放不下时硬几何把 w 压到 MIN 以下 → 窄端失效。
//   - 间距 g 超过一次扫视距离 saccade·W 时按钮散得过开 → 宽端失效。
//
// 优先级（投影迭代按层求解）：
//
//	P3 硬几何：x0=0、铺满、等宽、位置递推（间距 g 为独立变量）。
//	P2 软目标：w0=MIN（等式）、g>=0（不重叠），几何不可能时让位于 P3。
package hud

import (
	"fmt"

	"golayout/api"
	"golayout/internal/model"
	"golayout/internal/solve"
)

const (
	MinTouch = 44.0 // 最小可点击边长（像素）
	Saccade  = 0.4  // 扫视距离上限占屏宽比例
)

// Geometry 是求解后逐元素的实测几何。
type Geometry struct {
	Width   float64
	Resid   float64
	Buttons []struct {
		Name string
		X, W float64
		GapL float64
	}
}

// SolveRaw 跑投影迭代，返回最终几何与最大残差。
func SolveRaw(names []string, W float64, opt api.Options) *Geometry {
	n := len(names)
	l := api.NewLayout(n + 1) // 末 box 的 y 变量承载间距 g
	cs := constraints(names, W)

	mcs := make([]model.Constraint, len(cs))
	for i, c := range cs {
		mcs[i] = model.Constraint{Name: c.Name, Terms: c.Terms, Constant: c.Constant, Kind: c.Kind, Priority: c.Priority}
	}
	ps := solve.Priorities(mcs)
	for k := 0; k < opt.Iterations; k++ {
		for _, p := range ps {
			solve.Step(mcs, l, p)
		}
	}
	return build(names, W, l, solve.MaxResidual(mcs, l))
}

func constraints(names []string, W float64) []api.Constraint {
	n := len(names)
	gVar := n*4 + 1
	cs := make([]api.Constraint, 0, 2*n+6)

	// P3 硬几何。
	cs = append(cs,
		api.Constraint{Name: "x0=0", Terms: []api.Term{{Var: 0, Coef: 1}}, Kind: api.Eq, Priority: 3},
		api.Constraint{Name: "fill", Terms: []api.Term{
			{Var: (n - 1) * 4, Coef: 1},
			{Var: (n-1)*4 + 2, Coef: 1},
		}, Constant: -W, Kind: api.Eq, Priority: 3},
	)
	for i := 1; i < n; i++ {
		cs = append(cs, api.Constraint{
			Name:  fmt.Sprintf("w%d=w0", i),
			Terms: []api.Term{{Var: i*4 + 2, Coef: 1}, {Var: 2, Coef: -1}},
			Kind:  api.Eq, Priority: 3,
		})
	}
	for i := 0; i+1 < n; i++ {
		cs = append(cs, api.Constraint{
			Name: fmt.Sprintf("rec%d", i),
			Terms: []api.Term{
				{Var: (i + 1) * 4, Coef: 1},
				{Var: i * 4, Coef: -1},
				{Var: i*4 + 2, Coef: -1},
				{Var: gVar, Coef: -1},
			},
			Kind: api.Eq, Priority: 3,
		})
	}

	// P2 软目标（可压过）。
	cs = append(cs,
		api.Constraint{Name: "w0=MIN", Terms: []api.Term{{Var: 2, Coef: 1}}, Constant: -MinTouch, Kind: api.Eq, Priority: 2},
		api.Constraint{Name: "g>=0", Terms: []api.Term{{Var: gVar, Coef: -1}}, Constant: 0, Kind: api.Le, Priority: 2},
	)
	return cs
}

func build(names []string, W float64, l *api.Layout, resid float64) *Geometry {
	n := len(names)
	g := &Geometry{Resid: resid, Buttons: make([]struct {
		Name string
		X, W float64
		GapL float64
	}, n)}
	prevRight := 0.0
	for i := 0; i < n; i++ {
		x, _, w, _ := l.Box(i)
		g.Buttons[i].Name = names[i]
		g.Buttons[i].X, g.Buttons[i].W = x, w
		g.Buttons[i].GapL = x - prevRight
		prevRight = x + w
	}
	g.Width = W
	return g
}

// MinSide 返回最小按钮边长及元素名（窄端判据）。
func (g *Geometry) MinSide() (float64, string) {
	m, who := 1e18, ""
	for _, b := range g.Buttons {
		if b.W < m {
			m, who = b.W, b.Name
		}
	}
	return m, who
}

// MaxInternalGap 返回最大元素间距及该段右侧元素名（宽端判据，不含屏边）。
func (g *Geometry) MaxInternalGap() (float64, string) {
	m, who := -1.0, ""
	for i := 1; i < len(g.Buttons); i++ {
		b := g.Buttons[i]
		if b.GapL > m {
			m = b.GapL
			who = g.Buttons[i-1].Name + "→" + b.Name
		}
	}
	return m, who
}
