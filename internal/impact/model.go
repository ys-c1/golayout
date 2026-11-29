// Package impact 分析安全区边界变化对 HUD 布局的影响范围。
//
// HUD 共 14 个元素，每个元素占 x,y,w,h 四个变量；另外用两个变量
// 表示安全区左边界 L、右边界 R。安全区留白比例 p 改变时，L、R 随之
// 移动，受影响元素即“位置或宽度依赖安全区边界”的元素（含传递依赖）。
package impact

import (
	"fmt"

	"golayout/api"
)

const (
	// Width 是屏幕宽（逻辑像素），安全区按屏幕宽的百分比留白。
	Width = 1000.0
	// N 是 HUD 元素数。
	N = 14
	// 每个元素 4 个变量 x,y,w,h。
	varsPerBox = 4
	// VarL、VarR 是安全区左右边界变量编号。
	VarL = N * varsPerBox
	VarR = VarL + 1
	// NumVars 是变量总数。
	NumVars = VarR + 1
)

// 约束优先级：等式系统保持一致，统一放在 pEq 层内做 Kaczmarz 迭代；
// 若拆成两层，低层约束对高层变量的修正会在每轮末尾被高层覆盖，
// 在同优先级层的循环依赖上无法收敛。不等式松弛约束单独放 pSlack。
const (
	pEq    = 1
	pSlack = 0
)

// Element 是一个 HUD 元素的静态描述。
type Element struct {
	ID   int
	Name string
	Kind string // strict 严格依赖链 / independent 与安全区无关 / slack 仅经不等式松弛依赖
}

// Elements 返回 14 个示例元素的定义。
func Elements() []Element {
	return []Element{
		{0, "TopBar", "strict"},
		{1, "MiniMap", "strict"},
		{2, "HealthBar", "strict"},
		{3, "ScoreLabel", "strict"},
		{4, "DamageText", "strict"},
		{5, "TargetFrame", "strict"},
		{6, "BuffIcons", "strict"},
		{7, "ResourceBar", "strict"},
		{8, "SettingsButton", "independent"},
		{9, "FPSCounter", "independent"},
		{10, "Crosshair", "independent"},
		{11, "SidePanel", "slack"},
		{12, "BannerAd", "slack"},
		{13, "QuestTracker", "slack"},
	}
}

func xVar(i int) int { return i*varsPerBox + 0 }
func yVar(i int) int { return i*varsPerBox + 1 }
func wVar(i int) int { return i*varsPerBox + 2 }
func hVar(i int) int { return i*varsPerBox + 3 }

func eq(name string, p int, c float64, terms ...api.Term) api.Constraint {
	return api.Constraint{Name: name, Terms: terms, Constant: c, Kind: api.Eq, Priority: p}
}

func ge(name string, c float64, terms ...api.Term) api.Constraint {
	return api.Constraint{Name: name, Terms: terms, Constant: c, Kind: api.Ge, Priority: pSlack}
}

// SafeBounds 把留白比例 p（如 0.05）换算成安全区左右边界。
func SafeBounds(p float64) (l, r float64) {
	return Width * p, Width * (1 - p)
}

// Build 构造给定安全区边界下的全部约束。
func Build(l, r float64) []api.Constraint {
	cs := make([]api.Constraint, 0, 40)

	// 安全区边界本身由外部输入固定（运营配置），用最高优先级等式表示。
	cs = append(cs, eq("safe.L", pEq, -l, api.Term{Var: VarL, Coef: 1}))
	cs = append(cs, eq("safe.R", pEq, -r, api.Term{Var: VarR, Coef: 1}))

	// ---- 严格依赖链：8 个元素的 x/w 直接或传递依赖 L/R（均为等式）----
	// TopBar：左右各贴安全区边界。
	cs = append(cs,
		eq("TopBar.x", pEq, 0, api.Term{Var: xVar(0), Coef: 1}, api.Term{Var: VarL, Coef: -1}),
		eq("TopBar.w", pEq, 0, api.Term{Var: wVar(0), Coef: 1}, api.Term{Var: VarR, Coef: -1}, api.Term{Var: VarL, Coef: 1}),
		eq("TopBar.h", pEq, -40, api.Term{Var: hVar(0), Coef: 1}),
	)
	// MiniMap：左边对齐 TopBar 左边，宽度为 TopBar 的 0.3。
	cs = append(cs,
		eq("MiniMap.x", pEq, 0, api.Term{Var: xVar(1), Coef: 1}, api.Term{Var: xVar(0), Coef: -1}),
		eq("MiniMap.w", pEq, 0, api.Term{Var: wVar(1), Coef: 1}, api.Term{Var: wVar(0), Coef: -0.3}),
		eq("MiniMap.h", pEq, -90, api.Term{Var: hVar(1), Coef: 1}),
	)
	// HealthBar：左边相对 TopBar 左边右缩进 20，宽度为 TopBar 的一半。
	cs = append(cs,
		eq("HealthBar.x", pEq, -20, api.Term{Var: xVar(2), Coef: 1}, api.Term{Var: xVar(0), Coef: -1}),
		eq("HealthBar.w", pEq, 0, api.Term{Var: wVar(2), Coef: 1}, api.Term{Var: wVar(0), Coef: -0.5}),
		eq("HealthBar.h", pEq, -18, api.Term{Var: hVar(2), Coef: 1}),
	)
	// ScoreLabel：右边贴安全区 R，固定宽 120。
	cs = append(cs,
		eq("ScoreLabel.x", pEq, -120, api.Term{Var: xVar(3), Coef: 1}, api.Term{Var: VarR, Coef: -1}),
		eq("ScoreLabel.w", pEq, -120, api.Term{Var: wVar(3), Coef: 1}),
		eq("ScoreLabel.h", pEq, -24, api.Term{Var: hVar(3), Coef: 1}),
	)
	// DamageText：跟随 HealthBar 左边，宽度等于 HealthBar 宽度。
	cs = append(cs,
		eq("DamageText.x", pEq, 0, api.Term{Var: xVar(4), Coef: 1}, api.Term{Var: xVar(2), Coef: -1}),
		eq("DamageText.w", pEq, 0, api.Term{Var: wVar(4), Coef: 1}, api.Term{Var: wVar(2), Coef: -1}),
		eq("DamageText.h", pEq, -16, api.Term{Var: hVar(4), Coef: 1}),
	)
	// TargetFrame：右边贴安全区 R，宽度为 TopBar 的 0.25。
	cs = append(cs,
		eq("TargetFrame.x", pEq, 0, api.Term{Var: xVar(5), Coef: 1}, api.Term{Var: VarR, Coef: -1}, api.Term{Var: wVar(5), Coef: 1}),
		eq("TargetFrame.w", pEq, 0, api.Term{Var: wVar(5), Coef: 1}, api.Term{Var: wVar(0), Coef: -0.25}),
		eq("TargetFrame.h", pEq, -70, api.Term{Var: hVar(5), Coef: 1}),
	)
	// BuffIcons：排在 TargetFrame 左侧，间隔 8，固定宽。
	cs = append(cs,
		eq("BuffIcons.x", pEq, 8, api.Term{Var: xVar(6), Coef: 1}, api.Term{Var: xVar(5), Coef: -1}, api.Term{Var: wVar(6), Coef: 1}),
		eq("BuffIcons.w", pEq, -100, api.Term{Var: wVar(6), Coef: 1}),
		eq("BuffIcons.h", pEq, -28, api.Term{Var: hVar(6), Coef: 1}),
	)
	// ResourceBar：左边对齐 MiniMap 右边（x1+w7），宽度与 HealthBar 相同。
	cs = append(cs,
		eq("ResourceBar.x", pEq, 0, api.Term{Var: xVar(7), Coef: 1}, api.Term{Var: xVar(1), Coef: -1}, api.Term{Var: wVar(7), Coef: -1}),
		eq("ResourceBar.w", pEq, 0, api.Term{Var: wVar(7), Coef: 1}, api.Term{Var: wVar(2), Coef: -1}),
		eq("ResourceBar.h", pEq, -14, api.Term{Var: hVar(7), Coef: 1}),
	)

	// ---- 独立元素：x/w 只引用屏幕常量或自身，与 L/R 无关 ----
	pin := func(name string, i, x, w, h float64) {
		cs = append(cs,
			eq(fmt.Sprintf("%s.x", name), pEq, -x, api.Term{Var: xVar(int(i)), Coef: 1}),
			eq(fmt.Sprintf("%s.w", name), pEq, -w, api.Term{Var: wVar(int(i)), Coef: 1}),
			eq(fmt.Sprintf("%s.h", name), pEq, -h, api.Term{Var: hVar(int(i)), Coef: 1}),
		)
	}
	pin("SettingsButton", 8, 20, 36, 36)    // 固定在屏幕物理左边 20
	pin("FPSCounter", 9, Width-90, 80, 20)  // 固定在屏幕物理右边
	pin("Crosshair", 10, Width/2-8, 16, 16) // 屏幕正中

	// ---- 松弛元素：与安全区边界之间是带间隙的不等式，间隙未耗尽前不动 ----
	// SidePanel：x - L >= 15，基线间隙 30。
	cs = append(cs,
		ge("SidePanel.gap", -15, api.Term{Var: xVar(11), Coef: 1}, api.Term{Var: VarL, Coef: -1}),
		eq("SidePanel.w", pEq, -140, api.Term{Var: wVar(11), Coef: 1}),
		eq("SidePanel.h", pEq, -200, api.Term{Var: hVar(11), Coef: 1}),
	)
	// BannerAd：R - (x+w) >= 25，基线间隙 50。
	cs = append(cs,
		ge("BannerAd.gap", -25, api.Term{Var: VarR, Coef: 1}, api.Term{Var: xVar(12), Coef: -1}, api.Term{Var: wVar(12), Coef: -1}),
		eq("BannerAd.w", pEq, -220, api.Term{Var: wVar(12), Coef: 1}),
		eq("BannerAd.h", pEq, -60, api.Term{Var: hVar(12), Coef: 1}),
	)
	// QuestTracker：R - (x+w) >= 10，基线间隙 40。
	cs = append(cs,
		ge("QuestTracker.gap", -10, api.Term{Var: VarR, Coef: 1}, api.Term{Var: xVar(13), Coef: -1}, api.Term{Var: wVar(13), Coef: -1}),
		eq("QuestTracker.w", pEq, -180, api.Term{Var: wVar(13), Coef: 1}),
		eq("QuestTracker.h", pEq, -160, api.Term{Var: hVar(13), Coef: 1}),
	)
	return cs
}

// Initial 返回一个贴近 p=5% 基线解的初始布局，y 坐标仅为展示用，
// 不参与任何约束（因此 y 永不进入受影响集合）。
func Initial() *api.Layout {
	layout := api.NewLayout(N)
	// 末尾再开两个变量存放安全区边界 L、R。
	layout.Vals = make([]float64, NumVars)
	l0, r0 := SafeBounds(0.05)
	ys := []float64{8, 60, 170, 12, 195, 60, 140, 200, 12, 40, 480, 260, 900, 120}
	// 用基线解析解填 x/w，避免松弛元素初值落在可行域外。
	base := AnalyticSolution(l0, r0)
	copy(layout.Vals, base)
	for i := 0; i < N; i++ {
		layout.Vals[yVar(i)] = ys[i]
	}
	layout.Vals[VarL], layout.Vals[VarR] = l0, r0
	return layout
}
