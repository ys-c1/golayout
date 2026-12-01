// syncsim 量化彩排中 HUD 与投屏画面的同步偏差、补偿窗口及刷新率稳定性。
//
// 用法：
//
//	go run ./cmd/syncsim            # 打印四组投屏延迟与刷新率扫描
//	go run ./cmd/syncsim -n 400000  # 指定录屏样本数
//
// 输出同时给出解析值与录屏模拟值，两者应当吻合（差异仅来自抽样）。
package main

import (
	"flag"
	"fmt"
	"math"
	"os"

	"golayout/internal/latency"
)

// groups 是四组指定投屏延迟（ms）。
var groups = []struct {
	name string
	lp   float64 // 投屏延迟（ms）
}{
	{"G1", 8.333}, // 0.50 帧
	{"G2", 25.0},  // 1.50 帧
	{"G3", 45.0},  // 2.70 帧
	{"G4", 70.0},  // 4.20 帧
}

func main() {
	n := flag.Int("n", 400000, "每组录屏样本数")
	flag.Parse()
	if *n <= 0 {
		fmt.Fprintln(os.Stderr, "n 必须为正")
		os.Exit(2)
	}

	m := latency.DefaultModel()
	f := m.FrameMS
	fr := func(ms float64) float64 { return latency.Frames(ms, f) }

	fmt.Println("== 参数 ==")
	fmt.Printf("帧周期 T=%.4f ms（60 Hz）  同步容差=%.4f ms（一帧）  渲染延迟差 Lr=%.4f ms（半帧）  手感预算=%.2f ms\n",
		f, m.SyncTol, m.RenderMS, m.FeelMS)
	fmt.Printf("补偿窗口 [max(0,D-Tol), min(D+Tol,Feel)]；上界转由手感决定的分界 D*=Feel-Tol=%.4f ms（%.2f 帧）；"+
		"可对齐投屏延迟上限 Lp_max=Feel+Tol-Lr=%.4f ms（%.2f 帧）\n\n",
		m.FeelMS-m.SyncTol, fr(m.FeelMS-m.SyncTol), m.MaxProjectionLatency(), fr(m.MaxProjectionLatency()))

	fmt.Println("== 四组投屏延迟：同步偏差、补偿窗口与残余偏差（60 Hz）==")
	fmt.Printf("%-3s %9s %8s %10s %8s %17s %9s %9s %8s %10s %10s\n",
		"组", "Lp(ms)", "Lp(帧)", "D(ms)", "D(帧)", "窗口(ms)", "上界来源", "C(ms)", "R(帧)", "未补偿超标", "补偿后超标")
	bad := 0
	for _, g := range groups {
		lp := g.lp
		d := m.Deviation(lp)
		w := m.CompensationWindow(lp)
		c := m.BestComp(lp)
		r := m.Residual(lp, c)
		ok := w.Feasible && m.SyncOK(r)
		verdict := "同步可达"
		if !ok {
			verdict = "超一帧"
			bad++
		}
		win := fmt.Sprintf("[%.2f,%.2f]", w.Lo, w.Hi)
		src := "手感"
		switch {
		case !w.Feasible:
			win, src = "空", "手感"
		case math.Abs(d+m.SyncTol-m.FeelMS) <= 1e-6:
			src = "同步=手感"
		case d+m.SyncTol < m.FeelMS:
			src = "同步"
		}
		raw := m.Record(d, f, f, *n, 20261202)
		comp := m.Record(r, f, f, *n, 20261202)
		fmt.Printf("%-3s %9.3f %8.3f %10.3f %8.3f %17s %9s %9.3f %8.3f %9.2f%% %9.2f%%  %s\n",
			g.name, lp, fr(lp), d, fr(d), win, src, c, fr(r), raw.Over*100, comp.Over*100, verdict)
		if !ok {
			exceed := math.Abs(r) - m.SyncTol
			fmt.Printf("    [超一帧] 组 %s：投屏延迟 Lp=%.3f ms（%.2f 帧），偏差 D=%.3f ms（%.2f 帧）；"+
				"补偿受手感预算限制只能到 C=%.3f ms，残余偏差 R=%.3f ms（%.2f 帧），超容差 %.3f ms（%.2f 帧）\n",
				g.name, lp, fr(lp), d, fr(d), c, r, fr(r), exceed, fr(exceed))
		}
	}
	fmt.Printf("四组中 %d 组补偿后仍超一帧。\n\n", bad)

	fmt.Println("== 四组录屏统计（逐帧偏差，单位 ms；超标 = |偏差| > 一帧）==")
	fmt.Printf("%-3s %9s %9s %9s %9s %9s | %9s %9s %9s %9s %9s\n",
		"组", "未补均值", "标准差", "p95", "最大", "超标率", "补后均值", "标准差", "p95", "最大", "超标率")
	for _, g := range groups {
		lp := g.lp
		c := m.BestComp(lp)
		r := m.Residual(lp, c)
		raw := m.Record(m.Deviation(lp), f, f, *n, 20261202)
		comp := m.Record(r, f, f, *n, 20261202)
		fmt.Printf("%-3s %9.3f %9.3f %9.3f %9.3f %8.2f%% | %9.3f %9.3f %9.3f %9.3f %8.2f%%\n",
			g.name, raw.Mean, raw.Std, raw.P95Abs, raw.MaxAbs, raw.Over*100,
			comp.Mean, comp.Std, comp.P95Abs, comp.MaxAbs, comp.Over*100)
	}
	fmt.Println()

	fmt.Println("== 刷新率扫描：G2（Lp0=25 ms）的补偿固定为 60 Hz 下最优值 ==")
	g2 := 1.5 * f
	cFixed := m.BestComp(g2)
	fmt.Printf("固定补偿 C=%.3f ms；帧锁链路使投屏延迟随周期漂移 ΔLp=(Tp-T)/2\n", cFixed)
	fmt.Printf("%-5s %8s %9s %9s %8s %8s %9s %10s %10s %9s %11s\n",
		"Hz", "Tp(ms)", "Lp(ms)", "D(帧)", "σ(ms)", "R(帧)", "窗口(ms)", "未补偿超标", "补偿后超标", "重标定C", "重标定超标")
	for _, hz := range []float64{60, 50, 30, 24} {
		tp := 1000 / hz
		lp := g2 + latency.MeanDrift(tp, f)
		d := m.Deviation(lp)
		r := m.Residual(lp, cFixed)
		sigma := latency.PhaseStd(tp, f)
		rawOver := m.OverRatio(d, tp, f)
		over := m.OverRatio(r, tp, f)
		cRe := m.BestComp(lp)
		overRe := m.OverRatio(m.Residual(lp, cRe), tp, f)
		w := m.CompensationWindow(lp)
		win := fmt.Sprintf("[%.1f,%.1f]", w.Lo, w.Hi)
		if !w.Feasible {
			win = "空"
		}
		fmt.Printf("%-5.0f %8.3f %9.3f %9.3f %8.3f %8.3f %9s %9.2f%% %9.2f%% %9.3f %10.2f%%\n",
			hz, tp, lp, fr(d), sigma, fr(r), win, rawOver*100, over*100, cRe, overRe*100)
	}
	fmt.Println()
	fmt.Printf("σ(60Hz)=%.3f ms，σ(24Hz)=%.3f ms，比值 %.2f；单帧偏差的支撑区间由 ±%.2f ms 扩到 ±%.2f ms。\n",
		latency.PhaseStd(f, f), latency.PhaseStd(1000.0/24, f),
		latency.PhaseStd(1000.0/24, f)/latency.PhaseStd(f, f), f, (1000.0/24+f)/2)
}
