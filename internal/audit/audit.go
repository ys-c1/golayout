// Package audit 审计「面板向下展开顶出下方技能栏」的布局问题。
//
// 模型是一条纵向约束栈：面板(P) 下方贴技能栏(S)，技能栏下方贴导航栏(N)。
// 几何关系全部写成线性约束交给 api.Solve 的投影迭代求解，解析公式单独
// 计算一遍用于逐帧对拍，两者偏差即录屏核验的像素偏差。
package audit

import (
	"fmt"
	"math"

	"golayout/api"
)

// 元素编号，与约束栈中的框顺序一致。
const (
	IdxPanel = iota
	IdxSkill
	IdxNav
	elemCount
)

// 元素名，报告与录屏里直接可读。
var elemNames = [elemCount]string{"panel", "skillbar", "navbar"}

// Params 是审计场景的固定几何参数，单位像素。
type Params struct {
	ScreenH  float64 // 屏幕高
	PanelTop float64 // 面板顶边 y_p：靠边场景 356，居中场景 236
	PanelW   float64 // 面板/栏通宽
	GapPS    float64 // 面板底边到技能栏顶边的间距 g_ps
	SkillH   float64 // 技能栏高 h_s
	GapSN    float64 // 技能栏底边到导航栏顶边的间距 g_sn
	NavH     float64 // 导航栏高 h_n

	HeaderH       float64 // 面板内容固定头高
	LineH         float64 // 每行内容高
	NaturalLines  int     // 内容自然行数（不换行时需要的行数）
}

// DefaultParams 返回题目给定的参数：屏幕高 720，技能栏高 60。
func DefaultParams() Params {
	return Params{
		ScreenH:       720,
		PanelTop:      356,
		PanelW:        300,
		GapPS:         0,
		SkillH:        60,
		GapSN:         8,
		NavH:          48,
		HeaderH:       48,
		LineH:         20,
		NaturalLines:  14,
	}
}

// ElementGeom 是一个框在某一帧里的位置与顶出量。
type ElementGeom struct {
	Name   string  `json:"name"`
	Y      float64 `json:"y"`
	Height float64 `json:"height"`
	Bottom float64 `json:"bottom"`
	PushPx float64 `json:"pushPx"` // 顶出像素 max(0, bottom-ScreenH)
}

// Frame 是一帧「录屏」：面板高度 H 下的完整求解结果与对拍偏差。
type Frame struct {
	Frame         int           `json:"frame"`
	PanelH        float64       `json:"panelH"`
	Residual      float64       `json:"residual"`
	Elements      []ElementGeom `json:"elements"`
	PushedTotalPx float64       `json:"pushedTotalPx"`
	DeviationPx   float64       `json:"deviationPx"` // 求解器几何与解析式的最大偏差
}

// 解析公式：给定面板高度 H，各元素底边（不依赖求解器）。
func panelBottom(p Params, h float64) float64 { return p.PanelTop + h }

func skillBottom(p Params, h float64) float64 {
	return p.PanelTop + h + p.GapPS + p.SkillH
}

func navBottom(p Params, h float64) float64 {
	return skillBottom(p, h) + p.GapSN + p.NavH
}

// analyticBottoms 返回三条解析底边。
func analyticBottoms(p Params, h float64) [elemCount]float64 {
	return [elemCount]float64{panelBottom(p, h), skillBottom(p, h), navBottom(p, h)}
}

// push 把底边换算成顶出像素。
func push(p Params, bottom float64) float64 {
	return math.Max(0, bottom-p.ScreenH)
}

// constraints 按面板高度 H 构造纵向栈的线性约束。
// 优先级 2：固定量（屏幕锚定的位置、尺寸）；优先级 1：栈联动关系。
func constraints(p Params, h float64) []api.Constraint {
	return []api.Constraint{
		// 面板：x/宽/顶边锚定，高度由本帧 H 给定。
		{Name: "panel.x", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: 0, Kind: api.Eq, Priority: 2},
		{Name: "panel.y", Terms: []api.Term{{Var: 1, Coef: 1}}, Constant: -p.PanelTop, Kind: api.Eq, Priority: 2},
		{Name: "panel.w", Terms: []api.Term{{Var: 2, Coef: 1}}, Constant: -p.PanelW, Kind: api.Eq, Priority: 2},
		{Name: "panel.h", Terms: []api.Term{{Var: 3, Coef: 1}}, Constant: -h, Kind: api.Eq, Priority: 2},

		// 技能栏：x/宽/高固定，顶边由栈联动决定。
		{Name: "skill.x", Terms: []api.Term{{Var: 4, Coef: 1}}, Constant: 0, Kind: api.Eq, Priority: 2},
		{Name: "skill.w", Terms: []api.Term{{Var: 6, Coef: 1}}, Constant: -p.PanelW, Kind: api.Eq, Priority: 2},
		{Name: "skill.h", Terms: []api.Term{{Var: 7, Coef: 1}}, Constant: -p.SkillH, Kind: api.Eq, Priority: 2},

		// 导航栏：x/宽/高固定（框编号 2，变量 8..11）。
		{Name: "nav.x", Terms: []api.Term{{Var: 8, Coef: 1}}, Constant: 0, Kind: api.Eq, Priority: 2},
		{Name: "nav.w", Terms: []api.Term{{Var: 10, Coef: 1}}, Constant: -p.PanelW, Kind: api.Eq, Priority: 2},
		{Name: "nav.h", Terms: []api.Term{{Var: 11, Coef: 1}}, Constant: -p.NavH, Kind: api.Eq, Priority: 2},

		// y_s = y_p + H + g_ps  →  y_s - y_p - h_p - g_ps = 0
		{Name: "skill.attached", Terms: []api.Term{
			{Var: 5, Coef: 1}, {Var: 1, Coef: -1}, {Var: 3, Coef: -1},
		}, Constant: -p.GapPS, Kind: api.Eq, Priority: 1},

		// y_n = y_s + h_s + g_sn  →  y_n - y_s - h_s - g_sn = 0
		{Name: "nav.attached", Terms: []api.Term{
			{Var: 9, Coef: 1}, {Var: 5, Coef: -1}, {Var: 7, Coef: -1},
		}, Constant: -p.GapSN, Kind: api.Eq, Priority: 1},
	}
}

// SolveFrame 求解单帧，并把结果与解析底边对拍。
func SolveFrame(p Params, h float64, frameIdx, iters int) (Frame, error) {
	l := api.NewLayout(elemCount)
	opt := api.Options{Iterations: iters, Epsilon: 1e-9}
	r, err := api.Solve(constraints(p, h), l, opt)
	if err != nil {
		return Frame{}, fmt.Errorf("frame H=%v 求解失败: %w", h, err)
	}

	want := analyticBottoms(p, h)
	fr := Frame{Frame: frameIdx, PanelH: h, Residual: r, Elements: make([]ElementGeom, elemCount)}
	dev := 0.0
	total := 0.0
	for i := 0; i < elemCount; i++ {
		x, y, w, hb := l.Box(i)
		_ = x
		_ = w
		bottom := y + hb
		if d := math.Abs(bottom - want[i]); d > dev {
			dev = d
		}
		pp := push(p, bottom)
		total += pp
		fr.Elements[i] = ElementGeom{Name: elemNames[i], Y: y, Height: hb, Bottom: bottom, PushPx: pp}
	}
	fr.DeviationPx = dev
	fr.PushedTotalPx = total
	return fr, nil
}

// Recording 在高度区间 [from,to] 上按 step 逐帧求解，模拟展开录屏。
func Recording(p Params, from, to, step float64, iters int) ([]Frame, error) {
	if step <= 0 || to < from {
		return nil, fmt.Errorf("%w: 区间非法 from=%v to=%v step=%v", api.ErrBadOption, from, to, step)
	}
	n := int(math.Round((to-from)/step)) + 1
	out := make([]Frame, 0, n)
	for k := 0; k < n; k++ {
		h := from + float64(k)*step
		fr, err := SolveFrame(p, h, k, iters)
		if err != nil {
			return nil, err
		}
		out = append(out, fr)
	}
	return out, nil
}

// Caps 反解三档面板高度上限：面板自身不出屏、技能栏不出屏、整条栈不出屏。
type Caps struct {
	PanelVisible float64 // H ≤ 此值时面板底边仍在屏内
	SkillInView  float64 // H ≤ 此值时技能栏底边仍在屏内
	StackInView  float64 // H ≤ 此值时导航栏底边仍在屏内
}

// CapOf 反解上限：bottom(H) = y_p + H + 下方固定量 ≤ ScreenH。
func CapOf(p Params) Caps {
	return Caps{
		PanelVisible: p.ScreenH - p.PanelTop,
		SkillInView:  p.ScreenH - p.PanelTop - p.GapPS - p.SkillH,
		StackInView:  p.ScreenH - p.PanelTop - p.GapPS - p.SkillH - p.GapSN - p.NavH,
	}
}

// PushThreshold 返回每个元素开始被顶出的面板高度阈值 H*，push=max(0,H-H*)。
func PushThreshold(p Params) [elemCount]float64 {
	return [elemCount]float64{
		CapOf(p).PanelVisible,
		CapOf(p).SkillInView,
		CapOf(p).StackInView,
	}
}

// NaturalContentH 是内容不换行所需的最小面板内容高。
func NaturalContentH(p Params) float64 {
	return p.HeaderH + float64(p.NaturalLines)*p.LineH
}

// VisibleLines 返回面板高度 H 下能完整显示的行数。
func VisibleLines(p Params, h float64) int {
	if h <= p.HeaderH {
		return 0
	}
	return int(math.Floor((h - p.HeaderH) / p.LineH))
}

// WrappedLines 返回被挤到换行/溢出区的行数。
func WrappedLines(p Params, h float64) int {
	v := VisibleLines(p, h)
	if v >= p.NaturalLines {
		return 0
	}
	return p.NaturalLines - v
}
