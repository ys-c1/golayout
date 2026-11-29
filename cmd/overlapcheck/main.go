// overlapcheck 用实测数据证伪“重叠 == 约束冲突”，并给出两类重叠的判定。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"golayout/api"
	"golayout/internal/overlap"
)

func main() {
	opt := api.DefaultOptions()
	caseDir := "testdata/cases"
	if len(os.Args) > 1 {
		caseDir = os.Args[1]
	}

	fmt.Println("================================================================")
	fmt.Println("第一部分：两元素反例（宽度和超过屏幕宽，无论怎么排都重叠）")
	fmt.Println("================================================================")
	ce := runCounterexample(opt)
	fmt.Println(ce)

	fmt.Println("================================================================")
	fmt.Println("第二部分：四套配表的两段判定（每套 5 个元素，宽度以像素计）")
	fmt.Println("================================================================")
	files := []string{
		"T1_fit_clean.json",
		"T2_conflict.json",
		"T3_overwidth.json",
		"T4_conflict_gap.json",
	}
	results := make([]overlap.Result, 0, len(files))
	for _, f := range files {
		c, err := overlap.LoadCase(filepath.Join(caseDir, f))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		r := overlap.Classify(c, opt)
		results = append(results, r)
		printResult(r)
	}

	fmt.Println("================================================================")
	fmt.Println("第三部分：两类占比 + 朴素规则（残差非零即冲突）误判对照")
	fmt.Println("================================================================")
	printStats(results)

	if err := writeReport(ce, results); err != nil {
		fmt.Fprintln(os.Stderr, "写报告失败:", err)
		os.Exit(1)
	}
	fmt.Println("\n报告已写入 artifacts/report.json")
}

// counterexample 是反例的实测结果。
type counterexample struct {
	ContainerW        float64    `json:"container_w"`
	Widths            [2]float64 `json:"nominal_widths"`
	WidthSum          float64    `json:"nominal_width_sum"`
	ExcessPx          float64    `json:"excess_px"`
	WidthResidual     float64    `json:"width_only_residual"`
	FullResidual      float64    `json:"full_residual"`
	MeasuredOverlapPx float64    `json:"measured_overlap_px"`
	CanonicalX        [2]float64 `json:"canonical_packed_x"`
	Note              string     `json:"note"`
}

func runCounterexample(opt api.Options) counterexample {
	const W = 375.0
	const wA, wB = 200.0, 200.0
	// 两个元素，名义宽度各 200px，屏幕宽 375px。
	// 约束只有各自宽度 + 不出屏（左/右容器边界），位置约束之间没有任何矛盾。
	c := &overlap.Case{
		ID:         "CE",
		ContainerW: W,
		Boxes: []overlap.Box{
			{X: 0, W: wA},
			{X: W - wB, W: wB},
		},
		RightBound: true,
	}
	cs := overlap.BuildConstraints(c)
	wres, _ := overlap.WidthOnlySolve(cs, 2, W, opt)
	nominal := overlap.NominalWidthSum(c)

	l := api.NewLayout(2)
	fres, _ := api.Solve(cs, l, opt)
	_, px := overlap.MeasureOverlap(l)

	// 理论最小重叠：最省空间入容器排布 x_A=0, x_B=W-w_B，
	// 交集恰为名义宽度和-容器宽。
	return counterexample{
		ContainerW:        W,
		Widths:            [2]float64{wA, wB}, // 名义宽度；投影缩水值在 cases 口径里单列
		WidthSum:          nominal,
		ExcessPx:          nominal - W,
		WidthResidual:     wres,
		FullResidual:      fres,
		MeasuredOverlapPx: px,
		CanonicalX:        [2]float64{0, W - wB},
		Note:              "两条宽度约束单独解（加容器耦合）已无解；理论最小重叠=名义宽度和-容器宽=25px",
	}
}

func (ce counterexample) String() string {
	return fmt.Sprintf(
		"屏幕宽 W=%.0fpx，元素 A/B 名义宽度各 %.0fpx，名义宽度和=%.0fpx，超宽量=%.0fpx\n"+
			"宽度约束单独求解残差=%.6fpx（非零 => 宽度子系统无解）\n"+
			"全约束求解残差=%.6fpx，求解器实测几何重叠=%.3fpx\n"+
			"最省空间入容器排法：x_A=%.0f, x_B=%.0f，区间 [0,%.0f] 与 [%.0f,%.0f] 仍重叠 %.0fpx\n"+
			"结论：位置约束毫无矛盾，但 w_A+w_B>W 时任何排法都重叠，重叠 != 约束冲突。",
		ce.ContainerW, ce.Widths[0], ce.WidthSum, ce.ExcessPx,
		ce.WidthResidual, ce.FullResidual, ce.MeasuredOverlapPx,
		ce.CanonicalX[0], ce.CanonicalX[1], ce.Widths[0],
		ce.CanonicalX[1], ce.ContainerW, ce.ExcessPx)
}

func printResult(r overlap.Result) {
	fmt.Printf("\n[%s] %s\n", r.ID, r.Class)
	fmt.Printf("  容器宽=%.0fpx  名义宽度和=%.1fpx  超宽量=%.1fpx  求解后宽度和=%.1fpx\n",
		r.ContainerW, r.NominalWidth, r.Excess, r.SolvedWidth)
	fmt.Printf("  宽度子系统残差=%.6f  全约束残差=%.6f\n", r.WidthResid, r.FullResid)
	fmt.Printf("  实测重叠对数=%d  实测重叠总量=%.3fpx  名义贴边重叠下限=%.3fpx\n",
		r.OverlapPairs, r.OverlapPx, r.PackedPx)
	for _, p := range r.Pairs {
		fmt.Printf("    元素 %d 与 %d 重叠 %.3fpx\n", p.I, p.J, p.Px)
	}
}

func printStats(rs []overlap.Result) {
	var aTables, bTables, clean int
	var aPairs, bPairs int
	var aPx, bPx float64
	for _, r := range rs {
		// 朴素规则：全约束残差非零就叫“冲突”。
		naive := "冲突"
		if r.FullResid <= 1e-6 {
			naive = "无冲突"
		}
		mark := ""
		if r.Class == overlap.Overwidth && naive == "冲突" {
			mark = "  <-- 朴素规则误判：名义宽度和=" +
				fmt.Sprintf("%.0fpx > 容器宽=%.0fpx（超宽 %.0fpx）", r.NominalWidth, r.ContainerW, r.Excess)
		}
		fmt.Printf("[%s] 朴素规则判: %-4s | 两段法判: %s%s\n", r.ID, naive, r.Class, mark)
		switch r.Class {
		case overlap.Conflict:
			aTables++
			aPairs += r.OverlapPairs
			aPx += r.OverlapPx
		case overlap.Overwidth:
			bTables++
			bPairs += r.OverlapPairs
			bPx += r.OverlapPx
		default:
			clean++
		}
	}
	total := len(rs)
	fmt.Printf("\n表级占比（共 %d 套配表，元素数均为 5）：\n", total)
	fmt.Printf("  A-冲突类 %d 套，占 %d%%；B-超宽类 %d 套，占 %d%%；无重叠 %d 套，占 %d%%\n",
		aTables, pct(aTables, total), bTables, pct(bTables, total), clean, pct(clean, total))
	tp := aPairs + bPairs
	if tp > 0 {
		fmt.Printf("实测重叠对占比（共 %d 对）：A 类 %d 对占 %d%%，B 类 %d 对占 %d%%\n",
			tp, aPairs, pct(aPairs, tp), bPairs, pct(bPairs, tp))
		fmt.Printf("实测重叠像素占比（共 %.1fpx）：A 类 %.1fpx 占 %d%%，B 类 %.1fpx 占 %d%%\n",
			aPx+bPx, aPx, pctF(aPx, aPx+bPx), bPx, pctF(bPx, aPx+bPx))
	}
}

func pct(a, b int) int      { return int(100*float64(a)/float64(b) + 0.5) }
func pctF(a, b float64) int { return int(100*a/b + 0.5) }

type report struct {
	Counterexample counterexample    `json:"counterexample"`
	Cases          []overlap.Result  `json:"cases"`
	DecisionRule   map[string]string `json:"decision_rule"`
}

func writeReport(ce counterexample, rs []overlap.Result) error {
	rep := report{
		Counterexample: ce,
		Cases:          rs,
		DecisionRule: map[string]string{
			"step1": "抽出宽度约束，加容器耦合 sum(w_i)<=W 单独解；残差>epsilon => B-超宽类（必然重叠，改位置约束无效）",
			"step2": "宽度子系统可解时解全约束；全约束残差>epsilon 或几何实测重叠 => A-冲突类（改位置约束可消）",
			"step3": "两者都通过 => 无重叠",
		},
	}
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join("artifacts", "report.json"), b, 0o644)
}
