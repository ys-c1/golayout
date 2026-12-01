// Command marginsim 渲染四组宽高比下两种留白分配的 mock 截图，
// 并从像素反量密度偏差，输出可与实测截图核对的报告。
//
// 用法：
//
//	go run ./cmd/marginsim <输出目录>
//
// 输出：8 张 PNG（fixed/adaptive × 4 个宽高比）+ report.txt。
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"golayout/internal/margin"
	"golayout/internal/render"
)

type ratio struct {
	name string
	r    float64
}

var ratios = []ratio{
	{"16x10", 16.0 / 10.0},
	{"16x9", 16.0 / 9.0},
	{"21x9", 21.0 / 9.0},
	{"32x9", 32.0 / 9.0},
}

const pxH = 360

func main() {
	dir := "artifacts/sim"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	rep, err := os.Create(filepath.Join(dir, "report.txt"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer rep.Close()

	fmt.Fprintln(rep, "留白分配模拟：内容占比 κ=0.6（固定比例法），沟槽锚定 g=16/45·H，容差 τ=10%")
	fmt.Fprintln(rep, "像素扫描中线：两端背景列为侧留白，内容带内背景列为沟槽")
	fmt.Fprintln(rep, "================================================================================")

	for _, rt := range ratios {
		W, H := 1000.0*rt.r, 1000.0
		for _, mode := range []struct {
			tag   string
			alloc margin.Alloc
		}{
			{"fixed", margin.FixedRatio(W, H, margin.KappaFixed, 0.5)},
			{"adapt", margin.Adaptive(W, H, margin.GutterG, margin.KappaMin)},
		} {
			fr := render.NewFrame(mode.alloc, margin.GutterG, pxH)
			path := filepath.Join(dir, fmt.Sprintf("%s-%s.png", rt.name, mode.tag))
			f, err := os.Create(path)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			if err := fr.WritePNG(f); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			f.Close()

			m := fr.Measure()
			theory := mode.alloc.Deviation(margin.GutterG)
			fmt.Fprintf(rep,
				"%-6s %-5s 图=%dx%d 左留白=%4dpx 右留白=%4dpx 内容带=%4dpx 沟槽=%3dpx | 实测 m/H=%.4f 沟槽/H=%.4f 偏差=%6.2f%% 理论偏差=%6.2f%%\n",
				rt.name, mode.tag, m.PxW, m.PxH, m.LeftPx, m.RightPx, m.BandPx, m.GutterPx,
				m.SideIndex, m.CenterIndex, m.Deviation*100, theory*100)
		}
	}
	fmt.Fprintln(rep, "================================================================================")
	fmt.Fprintln(rep, "判定：偏差 > 10% 即两侧与中间视觉密度不接近。")
	fmt.Println("报告已写入", filepath.Join(dir, "report.txt"))
}
