package main

import (
	"fmt"
	"math"
	"os"
	"unicode/utf8"

	"golayout/api"
	"golayout/internal/textwidth"
)

// HUD 行布局常量（像素）。
const (
	hudFontSize  = 16.0 // 字号
	hudBudget    = 128.0 // 昵称像素预算，超出即截断
	hudRowWidth  = 240.0 // 行总宽
	hudMargin    = 8.0   // 昵称左边距
	hudGap       = 8.0   // 昵称与血条间隙
	hudHealthMin = 96.0  // 血条最小宽
	naiveKeep    = 8     // 旧规则：按字符数保留 8 个
	avgCharWidth = 12.0  // 字符数模型用的平均字宽
)

type hudGroup struct {
	name string
	nick string
}

func hudGroups() []hudGroup {
	return []hudGroup{
		{"A 纯英文", "DragonSlayer2026"},
		{"B 纯中文", "夜之守护者降临于此"},
		{"C 中英文混排", "夜幕之守护者Knight"},
		{"D 混排偏中文", "星野Cafe店长Sakura酱"},
	}
}

// healthWidth 用约束求解排布昵称框与血条，返回血条实测宽。
// 约束：昵称 x=margin、宽 nickW，间隙 gap，血条右缘贴行宽，全部一致可解。
func healthWidth(nickW float64) float64 {
	l := api.NewLayout(2)
	cs := []api.Constraint{
		{Name: "nick.x", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: -hudMargin, Kind: api.Eq, Priority: 2},
		{Name: "nick.w", Terms: []api.Term{{Var: 2, Coef: 1}}, Constant: -nickW, Kind: api.Eq, Priority: 2},
		{Name: "gap", Terms: []api.Term{{Var: 4, Coef: 1}, {Var: 0, Coef: -1}, {Var: 2, Coef: -1}}, Constant: -hudGap, Kind: api.Eq, Priority: 2},
		{Name: "row", Terms: []api.Term{{Var: 4, Coef: 1}, {Var: 6, Coef: 1}}, Constant: -hudRowWidth, Kind: api.Eq, Priority: 2},
	}
	if _, err := api.Solve(cs, l, api.Options{Iterations: 512, Epsilon: 1e-6}); err != nil {
		fmt.Fprintln(os.Stderr, "hud layout:", err)
	}
	_, _, w, _ := l.Box(1)
	return w
}

func runHUD() {
	fmt.Printf("字号=%.0fpx 昵称预算=%.0fpx 行宽=%.0fpx 血条最小宽=%.0fpx 省略号宽=%.0fpx\n\n",
		hudFontSize, hudBudget, hudRowWidth, hudHealthMin, textwidth.EllipsisWidth(hudFontSize))
	fmt.Println("组 | 字符数 | 像素宽 | 模型宽(12px/字) | 偏差 | 挤占px | 修复前血条 | 截断位置k | 截断后宽 | 修复后血条 | 规则集|T|")
	for _, g := range hudGroups() {
		n := utf8.RuneCountInString(g.nick)
		natural := textwidth.Width(g.nick, hudFontSize)
		modelW := float64(n) * avgCharWidth
		dev := modelW - natural
		encroach := math.Max(0, natural-hudBudget)
		hpBefore := healthWidth(natural)
		k, trunc := textwidth.Truncate(g.nick, hudBudget, hudFontSize)
		truncW := textwidth.Width(trunc, hudFontSize)
		hpAfter := healthWidth(truncW)
		fmt.Printf("%s | %d | %.0f | %.0f | %+.0f | %.0f | %.0f | %d | %.0f | %.0f | %d\n",
			g.name, n, natural, modelW, dev, encroach, hpBefore, k, truncW, hpAfter, n+1)
	}
	fmt.Println("\n旧规则（按字符数保留 8 个 + 省略号）对照：")
	for _, g := range hudGroups() {
		naive := textwidth.TruncateByCount(g.nick, naiveKeep)
		w := textwidth.Width(naive, hudFontSize)
		status := "通过"
		if w > hudBudget {
			status = fmt.Sprintf("溢出 %.0fpx", w-hudBudget)
		}
		fmt.Printf("%s | 截断后 %q | 宽 %.0f | %s\n", g.name, naive, w, status)
	}
}
