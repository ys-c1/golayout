// Package main 是形态变化重排断点的实验程序：
// 用仓库自带的投影迭代求解器，核对“跨断点才重排”的重排次数与实测帧耗。
package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"time"

	"golayout/api"
	"golayout/internal/conflict"
	"golayout/internal/model"
	"golayout/internal/solve"
)

// ---- 实验模型常量（归一化坐标，高 H 固定为 100，宽 W=100r）----
const (
	H       = 100.0
	margin  = 6.0  // 左右边距
	gap     = 6.0  // 元素间距
	topPad  = 8.0  // 顶部留白
	boxH    = 26.0 // 每个 HUD 元素高
	eps     = 1e-6 // 收敛容差
	iterCap = 4096 // 自洽迭代上限
	b1      = 0.88 // 断点 1：竖排 N / 双列 M
	b2      = 1.28 // 断点 2：双列 M / 横排 W
	nBox    = 3
	samples = 300 // 帧耗采样次数
)

// 三个 HUD 元素的最小宽。
var minW = [nBox]float64{40, 34, 30}

// 变量编号：第 i 个框的 x,y,w,h。
func xv(i int) int { return 4 * i }
func yv(i int) int { return 4*i + 1 }
func wv(i int) int { return 4*i + 2 }
func hv(i int) int { return 4*i + 3 }

func eq(name string, constV float64, p int, terms ...model.Term) model.Constraint {
	return model.Constraint{Name: name, Terms: terms, Constant: constV, Kind: model.Eq, Priority: p}
}

func ge(name string, constV float64, p int, terms ...model.Term) model.Constraint {
	return model.Constraint{Name: name, Terms: terms, Constant: constV, Kind: model.Ge, Priority: p}
}

// regime 按断点划分形态区间。
func regime(r float64) string {
	switch {
	case r < b1:
		return "N" // 窄：竖排
	case r < b2:
		return "M" // 中：双列
	default:
		return "W" // 宽：横排
	}
}

// build 按形态区间生成布局约束模板。W=100r 是当前可用宽。
// 优先级 2：硬约束（边距、右边界、高度、最小宽）；优先级 1：拓扑约束。
func build(reg string, W float64) []model.Constraint {
	cs := []model.Constraint{
		eq("左边距", -margin, 2, model.Term{Var: xv(0), Coef: 1}),
		eq("右边界", -(W - margin), 2, model.Term{Var: xv(2), Coef: 1}, model.Term{Var: wv(2), Coef: 1}),
	}
	for i := 0; i < nBox; i++ {
		cs = append(cs,
			eq(fmt.Sprintf("高%d", i), -boxH, 2, model.Term{Var: hv(i), Coef: 1}),
			ge(fmt.Sprintf("最小宽%d", i), -minW[i], 2, model.Term{Var: wv(i), Coef: 1}),
		)
	}
	cy := (H - boxH) / 2 // 垂直居中的 y
	switch reg {
	case "N": // 竖排：左对齐纵向堆叠
		cs = append(cs,
			eq("N.x1=x0", 0, 1, model.Term{Var: xv(1), Coef: 1}, model.Term{Var: xv(0), Coef: -1}),
			eq("N.x2=x0", 0, 1, model.Term{Var: xv(2), Coef: 1}, model.Term{Var: xv(0), Coef: -1}),
			eq("N.y0", -topPad, 1, model.Term{Var: yv(0), Coef: 1}),
			eq("N.y1", -gap, 1, model.Term{Var: yv(1), Coef: 1}, model.Term{Var: yv(0), Coef: -1}, model.Term{Var: hv(0), Coef: -1}),
			eq("N.y2", -gap, 1, model.Term{Var: yv(2), Coef: 1}, model.Term{Var: yv(1), Coef: -1}, model.Term{Var: hv(1), Coef: -1}),
		)
	case "M": // 双列：框 0/1 左列竖排，框 2 右侧居中
		cs = append(cs,
			eq("M.x1=x0", 0, 1, model.Term{Var: xv(1), Coef: 1}, model.Term{Var: xv(0), Coef: -1}),
			eq("M.x2", -gap, 1, model.Term{Var: xv(2), Coef: 1}, model.Term{Var: xv(0), Coef: -1}, model.Term{Var: wv(0), Coef: -1}),
			eq("M.y0", -topPad, 1, model.Term{Var: yv(0), Coef: 1}),
			eq("M.y1", -gap, 1, model.Term{Var: yv(1), Coef: 1}, model.Term{Var: yv(0), Coef: -1}, model.Term{Var: hv(0), Coef: -1}),
			eq("M.y2居中", -cy, 1, model.Term{Var: yv(2), Coef: 1}),
		)
	default: // "W"：横排一行，整体垂直居中
		cs = append(cs,
			eq("W.x1", -gap, 1, model.Term{Var: xv(1), Coef: 1}, model.Term{Var: xv(0), Coef: -1}, model.Term{Var: wv(0), Coef: -1}),
			eq("W.x2", -gap, 1, model.Term{Var: xv(2), Coef: 1}, model.Term{Var: xv(1), Coef: -1}, model.Term{Var: wv(1), Coef: -1}),
		)
		for i := 0; i < nBox; i++ {
			cs = append(cs, eq(fmt.Sprintf("W.y%d居中", i), -cy, 1, model.Term{Var: yv(i), Coef: 1}))
		}
	}
	return cs
}

// solveIters 从给定初值做投影迭代，统计收敛到 eps 所需轮数与最终残差。
func solveIters(cs []model.Constraint, l *model.Layout) (int, float64) {
	ps := solve.Priorities(cs)
	for k := 0; k < iterCap; k++ {
		if r := solve.MaxResidual(cs, l); r < eps {
			return k, r
		}
		for _, p := range ps {
			solve.Step(cs, l, p)
		}
	}
	return iterCap, solve.MaxResidual(cs, l)
}

func cloneLayout(l *model.Layout) *model.Layout {
	cp := model.NewLayout(l.Count)
	copy(cp.Vals, l.Vals)
	return cp
}

// overlap 统计两两框的重叠面积之和。
func overlap(l *model.Layout) float64 {
	sum := 0.0
	for i := 0; i < l.Count; i++ {
		xi, yi, wi, hi := l.Box(i)
		for j := i + 1; j < l.Count; j++ {
			xj, yj, wj, hj := l.Box(j)
			dx := math.Min(xi+wi, xj+wj) - math.Max(xi, xj)
			dy := math.Min(yi+hi, yj+hj) - math.Max(yi, yj)
			if dx > 0 && dy > 0 {
				sum += dx * dy
			}
		}
	}
	return sum
}

// benchSolve 实测一次完整重排（api.Solve 固定 64 轮）的中位帧耗。
func benchSolve(cs []model.Constraint) time.Duration {
	for i := 0; i < 30; i++ {
		l := model.NewLayout(nBox)
		_, _ = api.Solve(cs, l, api.DefaultOptions())
	}
	durs := make([]time.Duration, samples)
	for i := range durs {
		l := model.NewLayout(nBox)
		t := time.Now()
		_, _ = api.Solve(cs, l, api.DefaultOptions())
		durs[i] = time.Since(t)
	}
	sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
	return durs[len(durs)/2]
}

// ---- 结果结构 ----
type LegResult struct {
	Group       string  `json:"group"`
	Break       float64 `json:"breakpoint"`
	R0          float64 `json:"r0"`
	R1          float64 `json:"r1"`
	DeltaPct    float64 `json:"deltaPct"`
	Regime0     string  `json:"regime0"`
	Regime1     string  `json:"regime1"`
	Crossed     bool    `json:"crossed"`
	ColdIters   int     `json:"coldIters"`
	WarmIters   int     `json:"warmIters"`
	WarmColdGap float64 `json:"warmColdMaxBoxDiff"`
	NaiveCnt    int     `json:"naiveReflows"`
	GatedCnt    int     `json:"gatedReflows"`
	PerSolveNs  int64   `json:"perSolveMedianNs"`
	ExtraNs     int64   `json:"extraFrameNs"`
}

type Group struct {
	name   string
	breakV float64
	r0     float64
}

func main() {
	groups := []Group{
		{"G1", b1, 0.75},
		{"G2", b1, 0.80},
		{"G3", b2, 1.10},
		{"G4", b2, 1.20},
	}
	deltas := []float64{0.05, 0.30}

	// 三个形态区间各测一次帧耗（约束结构与 r 无关，常数不同不影响浮点运算量）。
	perSolve := map[string]time.Duration{}
	for _, reg := range []string{"N", "M", "W"} {
		r := map[string]float64{"N": 0.70, "M": 1.00, "W": 1.40}[reg]
		perSolve[reg] = benchSolve(build(reg, 100*r))
	}

	var legs []LegResult
	fail := false

	fmt.Println("=== 正向：展开（r 增大），5% 与 30% 两组变化量 ===")
	fmt.Printf("%-3s %-5s %-7s %-7s %-6s %-7s %-7s %-6s %-6s %-6s %-12s %-10s %-10s\n",
		"组", "断点", "r0", "r1", "变化量", "区间0", "区间1", "跨断点", "冷启轮", "热启轮", "冷暖框差", "朴素/门控", "多排帧耗ns")

	for _, g := range groups {
		for _, d := range deltas {
			r1 := g.r0 * (1 + d)
			reg0, reg1 := regime(g.r0), regime(r1)
			crossed := reg0 != reg1

			// 冷启：零初值全量求解；热启：从 r0 的解出发。
			l0 := model.NewLayout(nBox)
			if it, res := solveIters(build(reg0, 100*g.r0), l0); res >= eps || it >= iterCap {
				fmt.Printf("!! %s r0 求解失败 iters=%d res=%v\n", g.name, it, res)
				fail = true
			}
			cold := model.NewLayout(nBox)
			coldIters, coldRes := solveIters(build(reg1, 100*r1), cold)
			warm := cloneLayout(l0)
			warmIters, warmRes := solveIters(build(reg1, 100*r1), warm)

			maxDiff := 0.0
			for i := range cold.Vals {
				if v := math.Abs(cold.Vals[i] - warm.Vals[i]); v > maxDiff {
					maxDiff = v
				}
			}

			naive, gated := 1, 0
			if crossed {
				gated = 1
			}
			extra := time.Duration(naive-gated) * perSolve[reg0]

			leg := LegResult{
				Group: g.name, Break: g.breakV, R0: g.r0, R1: r1, DeltaPct: d * 100,
				Regime0: reg0, Regime1: reg1, Crossed: crossed,
				ColdIters: coldIters, WarmIters: warmIters, WarmColdGap: maxDiff,
				NaiveCnt: naive, GatedCnt: gated,
				PerSolveNs: perSolve[reg0].Nanoseconds(), ExtraNs: extra.Nanoseconds(),
			}
			legs = append(legs, leg)

			tag := "否"
			if crossed {
				tag = "是"
			}
			fmt.Printf("%-3s %-5.2f %-7.4f %-7.4f %-5.0f%% %-7s %-7s %-6s %-6d %-6d %-12.2e %-4d/%-6d %-10d\n",
				g.name, g.breakV, g.r0, r1, d*100, reg0, reg1, tag,
				coldIters, warmIters, maxDiff, naive, gated, extra.Nanoseconds())

			// 不变区间：冷热必须同解（差与求解器容差同量级），且热启不应更慢。
			if !crossed {
				if maxDiff > 1e-4 {
					fmt.Printf("!! %s %.0f%% 冷暖解不一致 diff=%v res=%v/%v\n", g.name, d*100, maxDiff, coldRes, warmRes)
					fail = true
				}
				if warmIters > coldIters {
					fmt.Printf("!! %s %.0f%% 热启轮数(%d)多于冷启(%d)\n", g.name, d*100, warmIters, coldIters)
					fail = true
				}
			}
		}
	}

	fmt.Println()
	fmt.Println("=== 反向：折叠（r 减小）跨断点，不重排保持旧拓扑 ===")
	fmt.Printf("%-3s %-7s %-7s %-7s %-10s %-10s %-12s %-8s %s\n",
		"组", "r0", "r1", "旧拓扑", "残差", "冲突定位", "重叠面积", "越界量", "结论")
	for _, g := range groups {
		rHi := g.r0 * 1.30
		rLo := rHi * 0.70 // 与正向 30% 对称地折回
		reg := regime(rHi)
		cs := build(reg, 100*rLo) // 故意沿用宽形态的旧模板
		l := model.NewLayout(nBox)
		iters, res := solveIters(cs, l)
		bad := conflict.Minimal(cs, l, api.DefaultOptions().Iterations)
		ov := overlap(l)
		// 右越界：最右框超出可用宽的量。
		_, _, w2, _ := l.Box(2)
		x2 := l.Vals[xv(2)]
		overflow := math.Max(0, x2+w2-100*rLo)
		concl := "残差超容差，必须重排"
		if res < eps {
			concl = "意外可行"
			fail = true
		}
		fmt.Printf("%-3s %-7.4f %-7.4f %-7s %-10.4f %-10v %-12.3f %-8.3f %s(轮数=%d)\n",
			g.name, rHi, rLo, reg, res, fmt.Sprint(bad), ov, overflow, concl, iters)
	}

	fmt.Println()
	fmt.Println("=== 重叠实证：W=70 容不下 [边距6 + 两框各30 + 间距6]=78 的横排（全硬约束钉死）===")
	const demoW = 70.0
	demo := []model.Constraint{
		eq("d.左锚", -margin, 2, model.Term{Var: xv(0), Coef: 1}),
		eq("d.w0", -30, 2, model.Term{Var: wv(0), Coef: 1}),
		eq("d.w1", -30, 2, model.Term{Var: wv(1), Coef: 1}),
		eq("d.间距6", -(margin + 30 + gap), 2,
			model.Term{Var: xv(1), Coef: 1}), // 框1 必须在 x=42
		eq("d.右锚", -(demoW - margin - 30), 2, model.Term{Var: xv(1), Coef: 1}), // 框1 必须在 x=34
		eq("d.等高", -boxH, 2, model.Term{Var: hv(0), Coef: 1}),
		eq("d.等高", -boxH, 2, model.Term{Var: hv(1), Coef: 1}),
	}
	dl := model.NewLayout(2)
	dIters, dRes := solveIters(demo, dl)
	dBad := conflict.Minimal(demo, dl, api.DefaultOptions().Iterations)
	// 几何强制量：框0 右沿 36；满足右边距时框1 左沿只能是 34 → 重叠；
	// 满足间距时框1 左沿 42、右沿 72 → 越界。任何摆法二者必居其一。
	right0 := margin + 30
	x1Margin := demoW - margin - 30
	x1Gap := margin + 30 + gap
	overlapW := right0 - x1Margin // 36-34=2
	overlapArea := overlapW * boxH
	overflow := (x1Gap + 30) - demoW // 72-70=2
	fmt.Printf("求解器：残差=%.4f（>容差%.0e）轮数=%d 冲突约束编号=%v\n", dRes, eps, dIters, fmt.Sprint(dBad))
	fmt.Printf("几何强制：框0右沿=%.1f；右边距解要求框1左沿=%.1f → 重叠宽=%.1f 重叠面积=%.1f\n",
		right0, x1Margin, overlapW, overlapArea)
	fmt.Printf("          间距解要求框1左沿=%.1f → 框1右沿=%.1f 越界=%.1f；无可行摆法\n",
		x1Gap, x1Gap+30, overflow)
	if dRes < eps || len(dBad) == 0 || overlapArea <= 0 {
		fmt.Println("!! 重叠实证失败")
		fail = true
	}

	fmt.Println()
	fmt.Println("=== 单次重排实测中位帧耗（300 次采样）===")
	for _, reg := range []string{"N", "M", "W"} {
		fmt.Printf("拓扑 %s: %v/次 (%.3f µs)\n", reg, perSolve[reg], float64(perSolve[reg].Nanoseconds())/1e3)
	}

	// 汇总核对
	naiveTotal, gatedTotal := 0, 0
	var extraTotal int64
	for _, l := range legs {
		naiveTotal += l.NaiveCnt
		gatedTotal += l.GatedCnt
		extraTotal += l.ExtraNs
	}
	fmt.Println()
	fmt.Printf("=== 汇总：8 次形态变化，朴素策略重排 %d 次，断点门控 %d 次，多排 %d 次，白费帧耗 %d ns ===\n",
		naiveTotal, gatedTotal, naiveTotal-gatedTotal, extraTotal)

	if err := dump(legs, perSolve); err != nil {
		fmt.Println("写结果失败:", err)
		fail = true
	}
	if fail {
		os.Exit(1)
	}
}

func dump(legs []LegResult, perSolve map[string]time.Duration) error {
	jf, err := os.Create("artifacts/exp-results.json")
	if err != nil {
		return err
	}
	defer jf.Close()
	enc := json.NewEncoder(jf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(map[string]any{"legs": legs, "perSolveMedianNs": map[string]int64{
		"N": perSolve["N"].Nanoseconds(),
		"M": perSolve["M"].Nanoseconds(),
		"W": perSolve["W"].Nanoseconds(),
	}}); err != nil {
		return err
	}

	cf, err := os.Create("artifacts/frame-times.csv")
	if err != nil {
		return err
	}
	defer cf.Close()
	w := csv.NewWriter(cf)
	defer w.Flush()
	if err := w.Write([]string{"group", "breakpoint", "r0", "r1", "deltaPct", "regime0", "regime1",
		"crossed", "coldIters", "warmIters", "warmColdMaxBoxDiff", "naiveReflows", "gatedReflows",
		"perSolveMedianNs", "extraFrameNs"}); err != nil {
		return err
	}
	for _, l := range legs {
		if err := w.Write([]string{
			l.Group, fmt.Sprintf("%.2f", l.Break), fmt.Sprintf("%.4f", l.R0), fmt.Sprintf("%.4f", l.R1),
			fmt.Sprintf("%.0f", l.DeltaPct), l.Regime0, l.Regime1, fmt.Sprintf("%v", l.Crossed),
			fmt.Sprint(l.ColdIters), fmt.Sprint(l.WarmIters), fmt.Sprintf("%.2e", l.WarmColdGap),
			fmt.Sprint(l.NaiveCnt), fmt.Sprint(l.GatedCnt), fmt.Sprint(l.PerSolveNs), fmt.Sprint(l.ExtraNs),
		}); err != nil {
			return err
		}
	}
	return nil
}
