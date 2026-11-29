// sim 对四组掉血动画时长（0.3/0.6/0.9/1.2s，60fps）跑两段式调度仿真，
// 输出每组的补算窗口可用区间、选定窗口、实测卡顿帧数与重叠帧数。
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"

	"golayout/analysis/anim"
)

// GroupResult 是一组动画时长的完整核对结果。
type GroupResult struct {
	DurationSec     float64 `json:"duration_sec"`
	AnimFrames      int     `json:"anim_frames"`
	WindowLower     float64 `json:"window_lower_frames"`
	WindowUpper     float64 `json:"window_upper_frames"`
	OverlapEdge     int     `json:"overlap_edge_frames"` // 背靠背下 W>N 即开始重叠
	Feasible        bool    `json:"feasible"`
	ChosenWindow    int     `json:"chosen_window_frames"`
	OverlapCount    int     `json:"overlap_count"`
	OverlapFrames   float64 `json:"overlap_frames"`
	JankFrontLoaded int     `json:"jank_front_loaded"`
	JankEvenSliced  int     `json:"jank_even_sliced"`
	MaxStaleness    int     `json:"max_staleness_frames"`
	StalenessRatio  float64 `json:"staleness_ratio_vs_anim"`
}

func main() {
	const (
		reps = 20 // 每组 20 段动画，背靠背（持续战斗掉血）
		gap  = 0
		// 单次补算总工作量 R=4.8 帧预算（80ms）。
		// 依据 analysis/cmd/bench：纯 api.Solve 在大规模 HUD 下为毫秒级，
		// 真实补算还含约束重建、文本测量与几何提交，取管线标定值 80ms。
		r = 4.8
		// 每帧固定基础工作量（渲染+游戏逻辑）占 60fps 帧预算的 70%，
		// 每帧可用于补算的预算 u = 1-base = 0.3。
		base = 0.7
		u    = 1.0 - base
		// 可接受脱节比例：补算窗口不超过动画时长的 50%，否则数值与显示长期脱节。
		t = 0.5
	)
	jsonOnly := len(os.Args) > 1 && os.Args[1] == "--json"

	durations := []float64{0.3, 0.6, 0.9, 1.2}
	out := make([]GroupResult, 0, len(durations))

	if !jsonOnly {
		fmt.Println("=== 两段式补算窗口核对（60fps，帧为单位）===")
		fmt.Printf("参数: R=%.1f帧(%.0fms) base=%.2f u=1-base=%.2f T=%.0f%% 动画段数=%d 背靠背gap=%d\n\n",
			r, r/60*1000, base, u, t*100, reps, gap)
	}

	for _, sec := range durations {
		n := anim.SecondsToFrames(sec)
		lo, hi, feasible := anim.UsableRange(n, r, u, t)
		w := int(math.Ceil(lo))

		ev := anim.BackToBack(n, gap, reps)
		fl := anim.Run(ev, r, w, base, anim.FrontLoaded)
		es := anim.Run(ev, r, w, base, anim.EvenSliced)

		g := GroupResult{
			DurationSec:     sec,
			AnimFrames:      n,
			WindowLower:     lo,
			WindowUpper:     hi,
			OverlapEdge:     n + 1,
			Feasible:        feasible,
			ChosenWindow:    w,
			OverlapCount:    es.OverlapCount,
			OverlapFrames:   es.OverlapFrames,
			JankFrontLoaded: fl.JankFrames,
			JankEvenSliced:  es.JankFrames,
			MaxStaleness:    es.MaxStaleness,
			StalenessRatio:  float64(es.MaxStaleness) / float64(n),
		}
		out = append(out, g)

		if jsonOnly {
			continue
		}
		status := "可行"
		if !feasible {
			status = fmt.Sprintf("无可行窗口(上界%.0f < 下界%.0f)", hi, lo)
		}
		fmt.Printf("动画 %.1fs (%2d帧): 区间[%.0f, %.0f] 重叠边界W>%d 选W=%2d  %s\n",
			sec, n, lo, hi, n, w, status)
		fmt.Printf("  实测卡顿帧: 朴素压栈=%3d  均匀切片=%3d（时间轴 %d 帧）\n",
			fl.JankFrames, es.JankFrames, reps*(n+w))
		fmt.Printf("  重叠=%d次 累计%.2f帧  最大脱节=%d帧(占动画%.0f%%)\n\n",
			es.OverlapCount, es.OverlapFrames, es.MaxStaleness, g.StalenessRatio*100)
	}

	if jsonOnly {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(struct {
			Params map[string]float64 `json:"params"`
			Groups []GroupResult      `json:"groups"`
		}{
			Params: map[string]float64{"R_frames": r, "base": base, "u": u, "T": t, "reps": reps, "gap": gap, "fps": 60},
			Groups: out,
		})
		return
	}

	// 窗口扫描：把 W 从小扫到大，标出"开始卡顿"和"开始重叠"两个边界。
	fmt.Println("=== 窗口扫描（均匀切片，base=0.70，卡顿阈值=单帧工作量>1.0）===")
	for _, sec := range durations {
		n := anim.SecondsToFrames(sec)
		ev := anim.BackToBack(n, gap, reps)
		fmt.Printf("动画%.1fs(%2d帧): ", sec, n)
		for _, w := range []int{4, 6, 8, 12, 16, 20, 24} {
			res := anim.Run(ev, r, w, base, anim.EvenSliced)
			tag := ""
			if res.JankFrames > 0 {
				tag += "卡"
			}
			if res.OverlapCount > 0 {
				tag += "叠"
			}
			if tag == "" {
				tag = "·"
			}
			fmt.Printf("W%02d[%s/%d卡/%.1f叠] ", w, tag, res.JankFrames, res.OverlapFrames)
		}
		fmt.Println()
	}

	// 最短组（N=18）重叠特写：W 越过 18 后两次补算间隔(18)<W。
	fmt.Println("\n=== 0.3s 组（N=18）重叠特写：W 越过 N=18 后两次补算间隔(18)<W ===")
	ev := anim.BackToBack(18, gap, reps)
	for _, w := range []int{16, 18, 19, 20, 24} {
		es := anim.Run(ev, r, w, base, anim.EvenSliced)
		note := "不重叠"
		if 18 < w {
			note = fmt.Sprintf("重叠(间隔18<%d)", w)
		}
		fmt.Printf("W=%2d帧: %s  %d次 累计重叠%.2f帧 卡顿%d帧 脱节占比%.0f%%\n",
			w, note, es.OverlapCount, es.OverlapFrames, es.JankFrames,
			float64(w)/18*100)
	}

	fmt.Println("\n=== 反比关系核对：W 取稳定下界时份额 K=W/N 与 N 成反比（N·K=W 常数）===")
	for _, g := range out {
		k := float64(g.ChosenWindow) / float64(g.AnimFrames)
		fmt.Printf("N=%3d帧 W=%2d帧 K=W/N=%.4f  N·K=%.2f\n",
			g.AnimFrames, g.ChosenWindow, k, float64(g.AnimFrames)*k)
	}
}
