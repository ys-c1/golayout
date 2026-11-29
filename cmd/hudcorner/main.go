// Command hudcorner 打印 HUD 四角元素被圆角屏幕裁切的逐机型测量：
// 相交面积、裁切判据、被裁元素集合、归零内缩量，以及半径扫描。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"golayout/internal/corner"
)

type elementJSON struct {
	Name     string  `json:"name"`
	Corner   string  `json:"corner"`
	A        float64 `json:"a"`
	B        float64 `json:"b"`
	Touch    float64 `json:"touch_radius"`
	Distance float64 `json:"corner_distance"`
	Analytic float64 `json:"clip_area_analytic"`
	Raster   float64 `json:"clip_area_raster"`
	Pixels   int     `json:"clip_pixels"`
	Depth    float64 `json:"clip_depth"`
	Inset    float64 `json:"min_inset"`
	Clipped  bool    `json:"clipped"`
}

type deviceJSON struct {
	Name        string               `json:"name"`
	W           float64              `json:"w"`
	H           float64              `json:"h"`
	Margin      float64              `json:"margin"`
	Radius      float64              `json:"radius"`
	Clipped     int                  `json:"clipped"`
	SumClip     float64              `json:"sum_clip"`
	SumRaster   float64              `json:"sum_clip_raster"`
	Pixels      int                  `json:"clip_pixels"`
	MaxInset    float64              `json:"max_inset"`
	InsetElem   string               `json:"inset_element"`
	InsetLC     [4]float64           `json:"inset_per_corner"`
	InsetName   [4]string            `json:"inset_corner_element"`
	Left        float64              `json:"inset_left"`
	Right       float64              `json:"inset_right"`
	Top         float64              `json:"inset_top"`
	Bottom      float64              `json:"inset_bottom"`
	Width0      float64              `json:"width_before"`
	WidthAfter  float64              `json:"width_after"`
	Height0     float64              `json:"height_before"`
	HeightAfter float64              `json:"height_after"`
	Over8       []elementJSON        `json:"over_8px"`
	Elements    []elementJSON        `json:"elements"`
	Sweep       []corner.RadiusCount `json:"sweep"`
	SweepFine   []corner.RadiusCount `json:"sweep_fine"`
}

func conv(m corner.Measure) elementJSON {
	return elementJSON{
		Name: m.Element.Name, Corner: m.Element.Corner.String(),
		A: m.A, B: m.B, Touch: m.Touch, Distance: m.Distance,
		Analytic: m.Analytic, Raster: m.Raster, Pixels: m.Pixels, Depth: m.Depth,
		Inset: m.Inset, Clipped: m.Clipped,
	}
}

func main() {
	jsonOut := flag.String("json", "", "把结果写到该 JSON 文件")
	flag.Parse()

	over := []deviceJSON{}
	for _, d := range corner.SampleDevice {
		res := corner.AnalyzeDevice(d, corner.SampleElement)
		pixels := 0
		for _, m := range res.Clipped {
			pixels += m.Pixels
		}
		dj := deviceJSON{
			Name: d.Name, W: d.W, H: d.H, Margin: d.Margin, Radius: d.Radius,
			Clipped: len(res.Clipped), SumClip: res.SumClip, SumRaster: res.SumRaster, Pixels: pixels,
			MaxInset: res.MaxInset, InsetElem: res.InsetElem,
			InsetLC: res.PerCorner, InsetName: res.CornerElem,
			Left: res.Left, Right: res.Right, Top: res.Top, Bottom: res.Bottom,
			Width0: res.Width0, WidthAfter: res.WidthAfter,
			Height0: res.Height0, HeightAfter: res.HeightAfter,
		}
		for _, m := range res.Measures {
			dj.Elements = append(dj.Elements, conv(m))
		}
		for _, m := range corner.OverThreshold(res.Measures, 8) {
			dj.Over8 = append(dj.Over8, conv(m))
		}
		dj.Sweep = corner.RadiusSweep(d, corner.SampleElement, 8, 40, 1)
		dj.SweepFine = corner.RadiusSweep(d, corner.SampleElement, 8, 40, 0.25)
		over = append(over, dj)
	}

	fmt.Printf("%-16s %-6s %-4s %-4s %-10s %-8s %-9s %-9s %-9s %-9s %-9s %s\n",
		"机型", "边距", "r", "被裁", "裁切合计", "像素", "最大内缩", "左", "右", "上", "下", "宽度 W0→Wu")
	for _, d := range over {
		fmt.Printf("%-16s %-6.0f %-4.0f %-4d %-10.3f %-8d %-9.3f %-9.3f %-9.3f %-9.3f %-9.3f %.0f→%.3f\n",
			d.Name, d.Margin, d.Radius, d.Clipped, d.SumClip, d.Pixels,
			d.MaxInset, d.Left, d.Right, d.Top, d.Bottom, d.Width0, d.WidthAfter)
	}

	for _, d := range over {
		fmt.Printf("\n== %s（边距 %.0f，r=%.0f）\n", d.Name, d.Margin, d.Radius)
		for _, e := range d.Elements {
			state := "—"
			if e.Clipped {
				state = "裁切"
			}
			fmt.Printf("  %-18s %s a=%5.1f b=%5.1f h=%7.3f dc=%6.3f A=%9.4f 栅格=%9.4f 深=%5.2f 内缩=%5.3f %s\n",
				e.Name, e.Corner, e.A, e.B, e.Touch, e.Distance, e.Analytic, e.Raster, e.Depth, e.Inset, state)
		}
		if len(d.Over8) == 0 {
			fmt.Println("  超 8px²：无")
			continue
		}
		fmt.Print("  超 8px²：")
		for i, e := range d.Over8 {
			if i > 0 {
				fmt.Print("、")
			}
			fmt.Printf("%s %.2f", e.Name, e.Analytic)
		}
		fmt.Println()
	}

	fmt.Println("\n半径扫描（边距相同的机型合并；格式 r:被裁数/面积超8/深度超8）：")
	seen := map[float64]bool{}
	for _, d := range over {
		if seen[d.Margin] {
			continue
		}
		seen[d.Margin] = true
		fmt.Printf("  边距 %.0f：r ", d.Margin)
		for _, s := range d.Sweep {
			fmt.Printf("%.0f:%d/%d/%d ", s.Radius, s.Clipped, s.OverArea, s.OverDeep)
		}
		fmt.Printf(" 单调=%v\n", corner.CountMonotone(d.Sweep))
		fmt.Printf("   集合变化点（0.25px 步长）：")
		prev := -1
		for _, s := range d.SweepFine {
			if s.Clipped != prev {
				fmt.Printf("r=%.2f→%d ", s.Radius, s.Clipped)
				prev = s.Clipped
			}
		}
		fmt.Println()
	}

	if *jsonOut != "" {
		b, err := json.MarshalIndent(map[string]any{"devices": over}, "", "  ")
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
