// Command hudscan 打印 HUD 文字在整体缩放动画中的重排跳变比与重排次数，
// 并把解析计数与逐帧实测计数并排输出。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"golayout/api"
)

type group struct {
	Name          string    `json:"name"`
	Lo            float64   `json:"lo"`
	Hi            float64   `json:"hi"`
	Count         int       `json:"count"`
	Jumps         []float64 `json:"jumps"`
	Levels        []float64 `json:"levels"`
	MeasuredCount int       `json:"measured_count"`
	MeasuredAt    []float64 `json:"measured_at"`
	Match         bool      `json:"match"`
}

type report struct {
	BaseFontSize float64   `json:"base_font_size"`
	PixelStep    float64   `json:"pixel_step"`
	FontSizes    []float64 `json:"font_sizes"`
	Text         string    `json:"text"`
	Frames       int       `json:"frames"`
	JumpPoints   []float64 `json:"jump_points"`
	Groups       []group   `json:"groups"`
	Deferred     struct {
		From      float64 `json:"from"`
		To        float64 `json:"to"`
		WidthHold float64 `json:"width_hold"`
		WidthEnd  float64 `json:"width_end"`
		Jump      float64 `json:"jump"`
	} `json:"deferred"`
}

func main() {
	jsonOut := flag.String("json", "", "把结果写到该 JSON 文件")
	frames := flag.Int("frames", 401, "每组逐帧实测的采样帧数")
	flag.Parse()

	m := api.TextScaleModel{
		FontSizes:    []float64{20, 28, 40},
		BaseFontSize: 32,
		PixelStep:    1,
		CharAdvance:  0.6,
		TrackSpacing: 0.05,
		Text:         "SCORE 12345",
	}

	groupsIn := []struct {
		name   string
		lo, hi float64
	}{
		{"G1 全程 0.6→1.4", 0.6, 1.4},
		{"G2 0.6→1.0625（止于上跳变比）", 0.6, 1.0625},
		{"G3 0.6→0.75（止于下跳变比）", 0.6, 0.75},
		{"G4 1.0625→1.4（起于上跳变比）", 1.0625, 1.4},
	}

	rep := report{
		BaseFontSize: m.BaseFontSize,
		PixelStep:    m.PixelStep,
		FontSizes:    m.FontSizes,
		Text:         m.Text,
		Frames:       *frames,
		JumpPoints:   m.SnapPoints(),
	}

	fmt.Printf("基准字号 %.0f，档位 %v，取整粒度 %.2f，文本 %q（%d 字符）\n",
		m.BaseFontSize, m.FontSizes, m.PixelStep, m.Text, len([]rune(m.Text)))
	fmt.Printf("跳变比：%v（个数 %d = 档位数 %d - 1）\n\n",
		rep.JumpPoints, len(rep.JumpPoints), m.TierCount())

	fmt.Printf("%-32s %-8s %-10s %-10s %-8s %s\n", "组", "解析次数", "实测次数", "字号水平", "一致", "实测跳变位置 / 跳变比")
	for _, g := range groupsIn {
		jumps := m.JumpPointsInRange(g.lo, g.hi)
		levels := levelsIn(m, g.lo, g.hi)
		measured, _, at := m.MeasureReflows(g.lo, g.hi, *frames)
		gr := group{
			Name: g.name, Lo: g.lo, Hi: g.hi,
			Count: len(jumps), Jumps: jumps, Levels: levels,
			MeasuredCount: measured, MeasuredAt: at,
			Match: measured == len(jumps),
		}
		rep.Groups = append(rep.Groups, gr)
		status := "✓"
		if !gr.Match {
			status = "✗"
		}
		fmt.Printf("%-32s %-8d %-10d %-10d %-8s ", g.name, gr.Count, gr.MeasuredCount, len(levels), status)
		for i := range at {
			fmt.Printf("s≈%.4f/%v ", at[i], jumps[i])
		}
		if len(at) == 0 {
			fmt.Print("—")
		}
		fmt.Println()
	}

	wHold := m.ScaledWidth(0.6)
	wEnd := m.ScaledWidth(1.4)
	rep.Deferred.From, rep.Deferred.To = 0.6, 1.4
	rep.Deferred.WidthHold, rep.Deferred.WidthEnd = wHold, wEnd
	rep.Deferred.Jump = wEnd - wHold
	fmt.Printf("\n推迟重排：0.6→1.4 期间沿用 %.4f，末帧跳到 %.4f，跳变 %.4f（中途重排 0 次）\n",
		wHold, wEnd, wEnd-wHold)

	if *jsonOut != "" {
		b, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			fmt.Fprintln(os.Stderr, "marshal:", err)
			os.Exit(1)
		}
		if err := os.WriteFile(*jsonOut, append(b, '\n'), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "write:", err)
			os.Exit(1)
		}
		fmt.Println("已写入", *jsonOut)
	}
}

// levelsIn 返回 [lo,hi) 内实际出现的不同字号水平（升序、去重）。
func levelsIn(m api.TextScaleModel, lo, hi float64) []float64 {
	seen := map[float64]bool{}
	add := func(s float64) {
		if fs := m.FontSizeAt(s); fs > 0 {
			seen[fs] = true
		}
	}
	add(lo)
	add(hi)
	for _, p := range m.JumpPointsInRange(lo, hi) {
		add(p - 1e-7)
		add(p + 1e-7)
	}
	out := make([]float64, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}
