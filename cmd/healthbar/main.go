// healthbar 用仓库自带的线性约束求解器复现血条布局问题：
// 位数增长如何把"保条宽"和"保图标位置"两条约束推成冲突，
// 以及换行、缩写两条退路如何恢复可行域。
//
// 运行：go run ./cmd/healthbar
package main

import (
	"fmt"
	"math"

	"golayout/api"
)

const (
	digitW = 8.0  // 单个数字文本宽（像素），7 位 => 56px
	padK   = 24.0 // 图标+间距等非文本固定占位，见分析文档 §1
	iconW  = 20.0
)

// 变量编号
const (
	vSlot = 0 // 槽位（容器）宽 W
	vIcon = 1 // 图标右缘横坐标（固定即保图标位置）
	vText = 2 // 数值文本宽 T
	vBar  = 3 // 填充条宽 B
)

// build 构造血条约束组。
// wMax：槽位允许的最大宽（图标位置反推出的上界）。
// t：当前文本宽。bMin：要求保住的最小条宽。
func build(wMax, t, bMin float64) []api.Constraint {
	return []api.Constraint{
		// 高优先级（P2）：当前产品形态——容器固定宽（由图标位置反推钉死）。
		{Name: "容器固定宽 W=wMax(保图标位置反推)", Terms: []api.Term{{Var: vSlot, Coef: 1}}, Constant: -wMax, Kind: api.Eq, Priority: 2},
		{Name: "图标位置钉死 icon=iconW", Terms: []api.Term{{Var: vIcon, Coef: 1}}, Constant: -iconW, Kind: api.Eq, Priority: 2},
		{Name: "文本宽 T=t(当前位数)", Terms: []api.Term{{Var: vText, Coef: 1}}, Constant: -t, Kind: api.Eq, Priority: 2},
		// 低优先级（P1）：布局等式与保条宽要求。
		{Name: "分配等式 W=K+T+B", Terms: []api.Term{
			{Var: vSlot, Coef: 1}, {Var: vText, Coef: -1}, {Var: vBar, Coef: -1},
		}, Constant: -padK, Kind: api.Eq, Priority: 1}, // W-T-B-K=0
		{Name: "保条宽 B>=bMin", Terms: []api.Term{{Var: vBar, Coef: 1}}, Constant: -bMin, Kind: api.Ge, Priority: 1},
	}
}

// barAt 是固定容器宽下的几何结果 B=W-K-T，等价于求解器收敛后的值。
func barAt(W, t float64) float64 { return W - padK - t }

// 以下薄封装供同包测试使用，避免测试直接依赖 api 包名。
func defaultTestOpts() api.Options {
	o := api.DefaultOptions()
	o.Iterations = 256
	return o
}

func newLayout1() *api.Layout { return api.NewLayout(1) }

func solveForTest(cs []api.Constraint, l *api.Layout, o api.Options) (float64, error) {
	return api.Solve(cs, l, o)
}

func conflictsForTest(cs []api.Constraint, l *api.Layout, o api.Options) ([]int, error) {
	return api.Conflicts(cs, l, o)
}

func main() {
	opt := defaultTestOpts()

	// 四组容器宽，B_min 取各自 6 位时的条宽（玩家视觉基线）。
	cases := []struct {
		W float64
	}{{160}, {180}, {240}, {300}}

	fmt.Println("=== 一、条宽=容器宽-数值文本宽：占比表与缩短核对 ===")
	fmt.Printf("固定占位 K=%.0fpx，单数字宽 %.0fpx，T(n)=%.0fn，B(W,n)=W-K-T\n", padK, digitW, digitW)
	header := "容器W | "
	for n := 4; n <= 9; n++ {
		header += fmt.Sprintf("%d位 B(占比) | ", n)
	}
	fmt.Println(header)
	for _, c := range cases {
		W := c.W
		row := fmt.Sprintf(" %4.0f | ", W)
		for n := 4; n <= 9; n++ {
			b := barAt(W, digitW*float64(n))
			row += fmt.Sprintf("%3.0f(%4.1f%%) | ", b, 100*b/W)
		}
		fmt.Println(row)
	}

	fmt.Println("\n相对 6 位基线缩短超过 20% 的格子（写出容器宽与位数差）：")
	hits := 0
	for _, c := range cases {
		W := c.W
		b6 := barAt(W, digitW*6)
		for n := 4; n <= 9; n++ {
			b := barAt(W, digitW*float64(n))
			d := (b6 - b) / b6
			if d > 0.20 {
				fmt.Printf("  容器 W=%3.0f，位数差 Δn=%d（%d位→%d位）：B %.0f→%.0f，缩短 %.1f%%\n",
					W, n-6, 6, n, b6, b, 100*d)
				hits++
			}
		}
	}
	if hits == 0 {
		fmt.Println("  （6 位基线、n<=9 范围内无超过 20% 的格子；4 位基线下窄容器 7 位即超，见分析文档表）")
	}

	fmt.Println("\n=== 二、求解器视角：位数增长如何清空可行域 ===")
	for _, c := range cases {
		W := c.W
		bMin := barAt(W, digitW*6) // 保住 6 位时的条宽
		fmt.Printf("\n-- 容器 W=%.0f，B_min=%.0f（6 位基线）--\n", W, bMin)
		for n := 4; n <= 9; n++ {
			t := digitW * float64(n)
			l := api.NewLayout(1)
			cs := build(W, t, bMin)
			_, err := api.Solve(cs, l, opt)
			got := l.Vals
			if err != nil {
				conf, _ := api.Conflicts(cs, l, opt)
				names := make([]string, 0, len(conf))
				for _, i := range conf {
					names = append(names, cs[i].Name)
				}
				fmt.Printf("  n=%d T=%2.0f: 可行域为空，冲突约束=%v\n", n, t, names)
			} else {
				fmt.Printf("  n=%d T=%2.0f: 可行 W=%.1f B=%.1f（B>=%.0f 满足）\n",
					n, t, got[vSlot], got[vBar], bMin)
			}
		}
	}

	fmt.Println("\n=== 三、退路：换行 vs 缩写（以 W=180、7 位为例，B_min=108）===")
	W := 180.0
	bMin := barAt(W, digitW*6)
	t7 := digitW * 7 // 56px

	// 现状：7 位单行，冲突。
	l := api.NewLayout(1)
	cs := build(W, t7, bMin)
	if _, err := api.Solve(cs, l, opt); err != nil {
		fmt.Printf("现状（7 位单行，T=%.0f）：%v\n", t7, err)
	}

	// 退路 A：换行。文本移到第二行，条行不再为文本让位 => 行内 T 按 0 参与宽度分配，
	// 条宽恢复 B=W-K=156，约束可解；代价是纵向多占一行，需要垂直余量。
	lA := api.NewLayout(1)
	csA := build(W, 0, bMin)
	if r, errA := api.Solve(csA, lA, opt); errA != nil {
		fmt.Printf("换行退路：失败 %v（残差 %v）\n", errA, r)
	} else {
		fmt.Printf("换行退路：可行，条宽 B=%.1f>=%.0f；前提是垂直余量>=一行文本高，文本仍为全精度\n",
			lA.Vals[vBar], bMin)
	}

	// 退路 B：缩写 1234567 -> 1.23M，文本宽 36px（4 数字位+点+字母，见文档）。
	tAbbr := 36.0
	lB := api.NewLayout(1)
	csB := build(W, tAbbr, bMin)
	if r, errB := api.Solve(csB, lB, opt); errB != nil {
		fmt.Printf("缩写退路：失败 %v（残差 %v）\n", errB, r)
	} else {
		fmt.Printf("缩写退路：可行，T %.0f->%.0f，条宽 B=%.1f>=%.0f；代价是精度与本地化可读性\n",
			t7, tAbbr, lB.Vals[vBar], bMin)
	}

	// 切换点：垂直余量够则换行（保精度），否则缩写（保单行）。
	fmt.Println("切换点：垂直余量 >= 一行文本高 => 换行；否则缩写；两者都不满足 => 全局重排。")

	// 自检：6 位必可解、7 位必冲突、7 位缩写必可解。
	l6 := api.NewLayout(1)
	if _, err := api.Solve(build(180, 48, bMin), l6, opt); err != nil {
		panic("6 位应当可解")
	}
	l7 := api.NewLayout(1)
	if _, err := api.Solve(build(180, 56, bMin), l7, opt); err == nil {
		panic("7 位应当冲突")
	}
	lAb := api.NewLayout(1)
	if _, err := api.Solve(build(180, 36, bMin), lAb, opt); err != nil {
		panic("7 位缩写应当可解")
	}
	if math.Abs(lA.Vals[vBar]-156) > 1e-6 {
		panic(fmt.Sprintf("换行后条宽应为 156，实为 %v", lA.Vals[vBar]))
	}
	if math.Abs(lAb.Vals[vBar]-120) > 1e-6 {
		panic(fmt.Sprintf("缩写后条宽应为 120，实为 %v", lAb.Vals[vBar]))
	}
	fmt.Println("\n自检通过：6 位可解 / 7 位冲突 / 换行 B=156 / 缩写 B=120。")
}
