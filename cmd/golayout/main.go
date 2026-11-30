package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"golayout/api"
	"golayout/internal/audit"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "solve":
		runSolve()
	case "audit":
		runAudit()
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: golayout [solve|audit]")
	os.Exit(2)
}

func runSolve() {
	l := api.NewLayout(2)
	// 变量 0..3 是 A 的 x,y,w,h，4..7 是 B 的。
	cs := []api.Constraint{
		{Name: "A.x", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: -10, Kind: api.Eq, Priority: 2},
		{Name: "A.w", Terms: []api.Term{{Var: 2, Coef: 1}}, Constant: -40, Kind: api.Eq, Priority: 2},
		{Name: "B.x", Terms: []api.Term{{Var: 4, Coef: 1}, {Var: 0, Coef: -1}}, Constant: -60, Kind: api.Eq, Priority: 1},
		{Name: "B.w", Terms: []api.Term{{Var: 6, Coef: 1}, {Var: 2, Coef: -1}}, Constant: 0, Kind: api.Eq, Priority: 1},
	}
	opt := api.DefaultOptions()
	r, err := api.Solve(cs, l, opt)
	if err != nil {
		fmt.Fprintln(os.Stderr, "solve failed:", err)
		os.Exit(1)
	}
	fmt.Printf("residual=%.9f\n", r)
	for i := 0; i < 2; i++ {
		x, y, w, h := l.Box(i)
		fmt.Printf("box=%d x=%.3f y=%.3f w=%.3f h=%.3f\n", i, x, y, w, h)
	}
}

// runAudit 复现审计场景：屏幕高 720、技能栏高 60，面板高度取 240/280/320/360。
func runAudit() {
	p := audit.DefaultParams()
	heights := []float64{240, 280, 320, 360}

	fmt.Println("== 参数 ==")
	fmt.Printf("screenH=%.0f panelTop=%.0f skillH=%.0f gapPS=%.0f gapSN=%.0f navH=%.0f\n",
		p.ScreenH, p.PanelTop, p.SkillH, p.GapPS, p.GapSN, p.NavH)

	caps := audit.CapOf(p)
	th := audit.PushThreshold(p)
	fmt.Println("\n== 反解上限（超过即顶出）==")
	fmt.Printf("panel  自出屏 H*=%.0f\n", caps.PanelVisible)
	fmt.Printf("skill  出屏   H*=%.0f  → 展开到底 H=%.0f 时顶出 %.0fpx\n",
		caps.SkillInView, heights[len(heights)-1], heights[len(heights)-1]-caps.SkillInView)
	fmt.Printf("navbar 出屏   H*=%.0f\n", caps.StackInView)
	_ = th

	fmt.Println("\n== 四组面板高度逐元素对拍（求解器 vs 解析公式）==")
	fmt.Printf("%-6s %-8s %-8s %-8s %-10s %-10s %-10s %-10s\n",
		"H", "pBot", "sBot", "nBot", "skillPx", "navPx", "totalPx", "deviation")
	rec := make([]audit.Frame, 0, len(heights))
	for _, h := range heights {
		fr, err := audit.SolveFrame(p, h, int(h), 256)
		if err != nil {
			fmt.Fprintln(os.Stderr, "audit failed:", err)
			os.Exit(1)
		}
		rec = append(rec, fr)
		fmt.Printf("%-6.0f %-8.1f %-8.1f %-8.1f %-10.1f %-10.1f %-10.1f %-10.2e\n",
			h, fr.Elements[0].Bottom, fr.Elements[1].Bottom, fr.Elements[2].Bottom,
			fr.Elements[1].PushPx, fr.Elements[2].PushPx, fr.PushedTotalPx, fr.DeviationPx)
	}

	fmt.Println("\n== 换行牵制（自然内容高", audit.NaturalContentH(p), "）==")
	for _, h := range heights {
		fmt.Printf("H=%.0f 可见行=%d 换行/溢出=%d 行\n", h, audit.VisibleLines(p, h), audit.WrappedLines(p, h))
	}

	// 完整录屏：H 从 240 到 400，每 8px 一帧，覆盖面板自身出屏。
	full, err := audit.Recording(p, 240, 400, 8, 256)
	if err != nil {
		fmt.Fprintln(os.Stderr, "recording failed:", err)
		os.Exit(1)
	}
	out := filepath.Join("artifacts", "audit")
	if err := os.MkdirAll(out, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "mkdir failed:", err)
		os.Exit(1)
	}
	path := filepath.Join(out, "recording_edge.jsonl")
	f, err := os.Create(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "create failed:", err)
		os.Exit(1)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, fr := range full {
		if err := enc.Encode(fr); err != nil {
			fmt.Fprintln(os.Stderr, "write failed:", err)
			os.Exit(1)
		}
	}
	fmt.Printf("\n录屏已写 %s（%d 帧，H=240..400 step=8）\n", path, len(full))

	// 居中对照录屏。
	center := p
	center.PanelTop = 236
	fc, err := audit.Recording(center, 240, 400, 8, 256)
	if err != nil {
		fmt.Fprintln(os.Stderr, "centered recording failed:", err)
		os.Exit(1)
	}
	cpath := filepath.Join(out, "recording_centered.jsonl")
	cf, err := os.Create(cpath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "create failed:", err)
		os.Exit(1)
	}
	defer cf.Close()
	cenc := json.NewEncoder(cf)
	for _, fr := range fc {
		if err := cenc.Encode(fr); err != nil {
			fmt.Fprintln(os.Stderr, "write failed:", err)
			os.Exit(1)
		}
	}
	fmt.Printf("对照录屏已写 %s（居中，panelTop=236）\n", cpath)
}
