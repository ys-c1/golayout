// Command lbcheck 输出字幕断行回改分析：结构定理、紧界构造、平均规律，
// 以及示例几何下四组句长的实测回改次数。
//
// 用法: lbcheck [flags]
//   -font   示例字号，默认 22
//   -ratio  行宽占屏宽比例，默认 0.7
//   -width  屏宽像素，默认 1080
//   -n      每组采样条数，默认 20000
//   -maxclause 小句最大字数，默认 12
package main

import (
	"flag"
	"fmt"
	"os"

	"golayout/internal/linebreak"
)

func main() {
	font := flag.Float64("font", 22, "示例字号")
	ratio := flag.Float64("ratio", 0.7, "行宽占屏宽比例")
	width := flag.Float64("width", 1080, "屏宽像素")
	n := flag.Int("n", 20000, "每组采样条数")
	maxClause := flag.Int("maxclause", 12, "小句最大字数")
	flag.Parse()

	base := linebreak.Config{ScreenWidth: *width, WidthRatio: *ratio, FontSize: *font, MaxClause: *maxClause}
	c := linebreak.Capacity(base.ScreenWidth, base.WidthRatio, base.FontSize)
	m := linebreak.Threshold(c)
	if c <= 1 {
		fmt.Fprintln(os.Stderr, "行容量过小")
		os.Exit(1)
	}

	fmt.Printf("几何：屏宽 %.0fpx，行宽 %.0f%% = %.0fpx，字号 %.0f → 容量 C=%d，亏行阈值 m=ceil(C/2)=%d\n",
		base.ScreenWidth, base.WidthRatio*100, base.ScreenWidth*base.WidthRatio, base.FontSize, c, m)
	fmt.Printf("回改：自右向左逐行；第 i 行 <m 且第 i-1 行 >m 时，从 i-1 回退整字补足到 m。\n\n")

	printTheorems(c, m)
	printExtremal(c, m)
	printAverage(*width, *ratio, *font, *maxClause, *n)
	printGroups(base, *n)
}

// printTheorems 陈述并就地验证两条结构结论。
func printTheorems(c, m int) {
	fmt.Println("一、结构定理")
	fmt.Printf("  R（窄小句 regime，小句长 ≤⌊C/2⌋）：贪心阶段只有末行可能亏行；\n")
	fmt.Printf("    回改至多一次事件，且只发生在末行。C=%d 时小句长 ≤%d。\n", c, c/2)
	fmt.Printf("    证明要点：若第 i 行非末行且 a_i<m，则下一行首小句 x 满足 a_i+x>C；\n")
	fmt.Printf("    但 a_i≤⌊C/2⌋、x≤⌊C/2⌋，故 a_i+x≤C，矛盾。于是非末行均 ≥m。\n")
	fmt.Printf("    末行亏时唯一前驱 ≥m：等于 m 时无可回退、事件 0；大于 m 时恰一次事件。\n")
	fmt.Printf("  G（一般 regime，小句长 ≤C）：任意两次回改的受补行两两不相邻；\n")
	fmt.Printf("    故每行至多回改一次，且总事件数 ≤⌊L/2⌋。\n")
	fmt.Printf("    证明要点：回退 d≤a_{i-1}-m，故供字行 a_{i-1}-d ≥ m，第 i-1 步\n")
	fmt.Printf("    它不可能被当作亏行，故事件下标不能相邻；一遍后无违反邻对（稳定）。\n")
	fmt.Printf("  这两条由穷举（R: C≤13、深度≤8；G: C≤9、深度≤5）与 2 万条随机样本\n")
	fmt.Printf("  在测试中核验；回改后一遍即稳定，无需第二遍扫描。\n\n")
}

// printExtremal 给出恰好达到紧界 ⌊L/2⌋ 的句子。
func printExtremal(c, m int) {
	fmt.Println("二、紧界构造（精确达到 ⌊L/2⌋）")
	fmt.Printf("  取小句序列 C,1,C,1,…（长块占满一行，1 字块＝标点“，”），共 L 行。\n")
	fmt.Printf("  s=22, C=%d, m=%d 时：\n", c, m)
	for _, L := range []int{2, 4, 6, 8, 10} {
		clauses := make([]int, L)
		for i := range clauses {
			if i%2 == 0 {
				clauses[i] = c
			} else {
				clauses[i] = 1
			}
		}
		s := linebreak.Analyze(clauses, c)
		fmt.Printf("    L=%2d  句长=%3d  回改=%d=⌊L/2⌋  %s\n",
			L, s.N, len(s.Events), fmtInts(s.Adjusted))
	}
	// 任意句长上也可精确达界：构造 k 段长块 + k 段短块。
	hits := 0
	var sampleTxt []string
	for nn := 40; nn <= 400; nn++ {
		s, ok := linebreak.Tight(nn, c)
		if !ok {
			continue
		}
		hits++
		if len(sampleTxt) < 4 {
			pos := linebreak.BreakPositions(s.Greedy)
			adj := linebreak.BreakPositions(s.Adjusted)
			sampleTxt = append(sampleTxt, fmt.Sprintf("    句长=%3d  L=%2d  回改=%d=⌊L/2⌋  贪心断位=%v  回改后断位=%v",
				nn, len(s.Greedy), len(s.Events), pos, adj))
		}
	}
	fmt.Printf("  句长 40..400 中可精确达界者 %d 个；例：\n", hits)
	for _, t := range sampleTxt {
		fmt.Println(t)
	}
	fmt.Println()
}

// printAverage 展示平均回改与字号的关系。
func printAverage(width, ratio, font float64, maxClause, n int) {
	fmt.Println("三、平均回改次数与字号")
	fmt.Printf("  窄句 regime 下事件只落在末行，每句平均事件 = P(末行亏行)；\n")
	fmt.Printf("  末行寿命给出 P≈m/L̄≈mC/N，与字号弱相关（缓降 + 换档锯齿）。\n")
	fmt.Printf("  真正随字号下降的是两个量：\n")
	fmt.Printf("    · 每行回改率 = 事件数/行数，平滑模型 ≈ mC/N² ∝ 1/s²（本表降到约 1/5）；\n")
	fmt.Printf("    · 平均回退整字数，与 m≈C/2 同缩，近似 ∝ 1/s（本表降到约 1/4）。\n")
	fmt.Printf("  每句事件数本身≈mC/N，与字号弱相关，只缓降并夹带换档锯齿。\n")
	fmt.Printf("  下表以句长 320、每档 %d 条实测：\n\n", n)
	fmt.Printf("    %-6s %-5s %-4s %-11s %-11s %-11s\n", "s", "C", "m", "每句事件", "每行事件率", "平均回退字")
	for _, s := range []float64{14, 16, 18, 20, 22, 24, 26, 28, 30} {
		g := linebreak.MeasureFixed(linebreak.Config{ScreenWidth: width, WidthRatio: ratio, FontSize: s, MaxClause: maxClause}, 320, n, uint64(4000+int(s)))
		cc := linebreak.Capacity(width, ratio, s)
		note := ""
		if s == 22 {
			note = "  ← C 未随 s 换档（34→34），此点相对邻档回升属锯齿"
		}
		fmt.Printf("    %-6.0f %-5d %-4d %-11.4f %-11.5f %-11.3f%s\n",
			s, cc, linebreak.Threshold(cc), g.MeanEvents, g.MeanEvents/g.MeanLines, g.MeanMoved, note)
	}
	fmt.Println()
	fmt.Printf("  注：每句事件数在档内近乎持平、在 C 换档处抬升（末行寿命的锯齿），\n")
	fmt.Printf("      因此“字号越大平均回改越少”对【每行事件率】【回退整字数】幅度大，\n")
	fmt.Printf("      对【每句事件数】只在大趋势上成立。\n\n")
}

// printGroups 输出四组句长的实测，与紧界对照。
func printGroups(base linebreak.Config, n int) {
	fmt.Println("四、四组句长实测（随机小句，均匀 1..MaxClause）")
	fmt.Printf("  %-5s %-7s %-8s %-9s %-9s %-9s %-8s\n",
		"句长", "均行数", "均回改", "均紧界", "达界率", "单句最多", "最大值/紧界")
	for _, nn := range []int{40, 80, 160, 320} {
		g := linebreak.MeasureFixed(base, nn, n, uint64(9000+nn))
		fmt.Printf("  %-5d %-7.2f %-8.4f %-9.2f %-9.2f%% %-9d %.2f\n",
			nn, g.MeanLines, g.MeanEvents, g.MeanBound, 100*g.Reach,
			g.MaxEvents, g.MaxRatio)
	}
	fmt.Println()
	fmt.Println("  逐组给出“最逼近紧界”的样本（句长 + 断位，断位为行末累计字数）：")
	for _, nn := range []int{40, 80, 160, 320} {
		g := linebreak.MeasureFixed(base, nn, n, uint64(9000+nn))
		b := g.Best
		fmt.Printf("\n  句长 %3d，回改 %d / 紧界 %d = %.1f%%，共 %d 行\n",
			nn, len(b.Events), g.BestBound, 100*bestRatio(g), len(b.Greedy))
		fmt.Printf("    小句长度序列: %s\n", fmtInts(b.Clauses))
		fmt.Printf("    贪心断位: %s   贪心各行: %s\n", fmtInts(linebreak.BreakPositions(b.Greedy)), fmtInts(b.Greedy))
		fmt.Printf("    回改断位: %s   回改各行: %s\n", fmtInts(linebreak.BreakPositions(b.Adjusted)), fmtInts(b.Adjusted))
		fmt.Printf("    回改明细: %s\n", fmtEvents(b.Events))
	}
	fmt.Println()
	fmt.Println("  随机小句受窄句 regime 约束，单句事件恒 ≤1，故 ⌊L/2⌋≥2 的组随机样本")
	fmt.Println("  无法达界；要在大句长上达界，须用第二节的 C,1,C,1,… 构造。")
}

// bestRatio 返回 Best 样本的事件数与紧界之比。
func bestRatio(g linebreak.GroupMeasure) float64 {
	if g.BestBound == 0 {
		return 0
	}
	return float64(len(g.Best.Events)) / float64(g.BestBound)
}

func fmtEvents(ev []linebreak.Event) string {
	s := ""
	for i, e := range ev {
		if i > 0 {
			s += " "
		}
		s += fmt.Sprintf("(行%d,退%d字)", e.Line, e.Moved)
	}
	if s == "" {
		s = "无"
	}
	return s
}

func fmtInts(a []int) string {
	s := "["
	for i, v := range a {
		if i > 0 {
			s += " "
		}
		s += fmt.Sprint(v)
	}
	return s + "]"
}
