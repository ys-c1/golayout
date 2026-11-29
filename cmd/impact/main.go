// Command impact 输出安全区变化的增量布局分析报告。
//
//	go run ./cmd/impact report   打印文字报告与四组对比
//	go run ./cmd/impact curve    输出 N(Δp) 曲线采样（CSV）
package main

import (
	"fmt"
	"os"
	"strings"

	"golayout/internal/impact"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: impact report|curve")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "report":
		report()
	case "curve":
		curve()
	default:
		fmt.Fprintln(os.Stderr, "usage: impact report|curve")
		os.Exit(2)
	}
}

func report() {
	cs := impact.Build(impact.SafeBounds(0.05))
	els := impact.Elements()

	fmt.Println("================ 1. 受影响元素集合（静态依赖分析）================")
	pred := impact.PredictedAffected(cs)
	var strict, slack, independent []string
	for _, e := range els {
		switch e.Kind {
		case "strict":
			strict = append(strict, e.Name)
		case "slack":
			slack = append(slack, e.Name)
		default:
			independent = append(independent, e.Name)
		}
	}
	fmt.Printf("严格等式依赖（位置/宽度是 L、R 的仿射函数）: %d 个\n  %s\n",
		len(strict), strings.Join(strict, ", "))
	fmt.Printf("不等式松弛依赖（静态图可达，实际是否移动看松弛量）: %d 个\n  %s\n",
		len(slack), strings.Join(slack, ", "))
	fmt.Printf("与安全区无任何变量依赖（只引用屏幕物理常量/自身）: %d 个\n  %s\n",
		len(independent), strings.Join(independent, ", "))
	fmt.Printf("静态受影响集合大小 = %d，其余 %d 个元素恒不需重算。\n\n",
		len(pred), impact.N-len(pred))

	fmt.Println("证明（其余元素无需重算）：")
	for _, id := range []int{8, 9, 10} {
		p := impact.Path(cs, id*4) // x 变量的可达路径
		fmt.Printf("  %-14s x/w 约束均为单变量常量等式，依赖图上到 L/R 的路径 = %v\n",
			els[id].Name, p)
	}
	fmt.Println("  所有元素的 y、h 变量从不出现在含 L/R 的约束中，天然不在集合内。")
	fmt.Println()

	fmt.Println("静态判定的松弛元素为什么会被多算（依赖路径）：")
	for _, id := range []int{11, 12, 13} {
		fmt.Printf("  %-12s -> %s\n", els[id].Name, strings.Join(impact.Path(cs, id*4), " -> "))
	}
	fmt.Println()

	fmt.Println("================ 2. 受影响集合大小与 Δp 的关系 ================")
	fmt.Println("边界移动距离 d = W·Δp（W=1000）。松弛元素 i 的间隙 gap_i(d)=gap0_i-d，")
	fmt.Println("当 d < gap0_i-gmin_i 时元素不动；达到激活阈值后才加入实测受影响集合。")
	fmt.Println()
	fmt.Printf("%-12s %-8s %-10s %-12s\n", "元素", "gap0", "gmin", "激活阈值 Δp*")
	for _, s := range impact.SlackSpecs() {
		fmt.Printf("%-12s %-8.0f %-10.0f %.1f 个百分点\n",
			els[s.ElemID()].Name, s.Gap0(), s.Gmin(), s.ActivationDeltaP()*100)
	}
	fmt.Println()
	fmt.Println("故实测受影响元素数是关于 Δp 的阶梯函数：")
	fmt.Println("  N(Δp) = 8 + 1[Δp≥1.5%] + 1[Δp≥2.5%] + 1[Δp≥3.0%]，上界 11。")
	fmt.Println("增量更新规则：变化量低于下一个激活阈值时，只需更新 8 个严格链元素，")
	fmt.Println("松弛元素跳过；阈值选最小激活间隙 1.5%（15 个逻辑像素）即可保证增量结果与全量一致。")
	fmt.Println()

	fmt.Println("================ 3. 四组变化量：预测 vs 实测（5% 基线）================")
	groups := []float64{0.01, 0.02, 0.03, 0.05}
	fmt.Printf("%-8s %-10s %-10s %-8s %s\n", "Δp", "静态预测", "实测", "多算", "被误判的元素")
	for _, dp := range groups {
		nMeas, moved := impact.MeasuredCount(dp, 1e-9)
		nPred := impact.PredictedCount()
		var over []string
		for id := range pred {
			if !moved[id] {
				over = append(over, els[id].Name)
			}
		}
		mark := "-"
		if len(over) > 0 {
			mark = strings.Join(over, ", ")
		}
		fmt.Printf("%-8.0f %-10d %-10d %-8d %s\n", dp*100, nPred, nMeas, nPred-nMeas, mark)
	}
	fmt.Println()
	fmt.Println("题目场景 5%→8%（Δp=3 个百分点）：实测 10 个元素移动，")
	fmt.Println("静态分析多算 1 个——QuestTracker 恰在激活临界点（gap0-gmin=30=d），位置未变。")
	fmt.Println()

	fmt.Println("================ 4. 数值求解器交叉验证 ================")
	for _, p := range []float64{0.05, 0.06, 0.08, 0.10} {
		_, res, err := impact.SolveNumerically(p, 512)
		status := "OK"
		if err != nil {
			status = err.Error()
		}
		fmt.Printf("  p=%4.0f%%  最大残差=%.2e  %s\n", p*100, res, status)
	}
}

func curve() {
	xs, measured, predicted := impact.CountCurve(0.05, 0.0025)
	fmt.Println("delta_p_pct,measured_affected,predicted_affected")
	for i := range xs {
		fmt.Printf("%.4f,%g,%g\n", xs[i], measured[i], predicted[i])
	}
}
