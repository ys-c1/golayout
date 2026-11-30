// Command hptext 打印血量文本宽度、可读性与小数位可用集合的核算表。
//
// 用法：
//
//	go run ./cmd/hptext            # 四组核对 + 可读性 + 可用集合
//	go run ./cmd/hptext -json      # 同上，输出 JSON
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"golayout/internal/hptext"
)

func main() {
	asJSON := flag.Bool("json", false, "以 JSON 输出")
	flag.Parse()

	m := hptext.DefaultMetrics()
	rho := hptext.DefaultRho
	box := hptext.DefaultBoxW
	caps := []int{1000, 10000}
	places := []int{1, 2}

	groups := hptext.Groups(caps, places, rho, box, m)
	sets := make([]usableSet, 0, len(caps))
	for _, c := range caps {
		sets = append(sets, usableSet{
			Cap:     c,
			Percept: hptext.PerceptualMaxPlaces(c, rho),
			Width:   hptext.MaxPlaces(c, box, m),
			Usable:  hptext.UsablePlaces(c, rho, box, m),
		})
	}
	read := readabilityRows(caps, rho, box, m)

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{
			"cell_w":      m.CellW,
			"dot_w":       m.DotW,
			"rho":         rho,
			"box_w":       box,
			"groups":      groups,
			"usable_sets": sets,
			"readability": read,
		})
		return
	}

	fmt.Printf("字格宽=%.0fpx 小数点宽=%.0fpx 最小可辨占比 rho=%g 框宽=%.0fpx\n\n", m.CellW, m.DotW, rho, box)

	fmt.Println("== 四组：小数位与文本宽（满血文本） ==")
	fmt.Printf("%-4s %-8s %-6s %-6s %-8s %-8s %-8s %-8s %-6s %-10s\n",
		"组", "上限", "小数位", "字符数", "整数位宽", "小数位宽", "小数点宽", "文本宽", "框宽", "余量/超框")
	for i, g := range groups {
		verdict := fmt.Sprintf("余 %.0f", g.Slack)
		if !g.Fits {
			verdict = fmt.Sprintf("超 %.0f", g.OverBy)
		}
		fmt.Printf("%-4s %-8d %-6d %-6d %-8.0f %-8.0f %-8.0f %-8.0f %-6.0f %-10s\n",
			fmt.Sprintf("G%d", i+1), g.Cap, g.Places, g.Chars, g.IntW, g.FracW, g.DotW, g.Width, box, verdict)
	}
	fmt.Println()
	for i, g := range groups {
		fmt.Printf("  G%d 文本 %-9q 可读(末位占比 %.3g %s rho %.3g)=%v  可用=%v\n",
			i+1, g.Text, g.StepProp, cmp(g.StepProp, rho), rho, g.Readable, g.Usable)
	}

	fmt.Println("\n== 宽度线性：W(p) = 整数位宽 + 小数点 + p×字格 ==")
	fmt.Printf("%-6s", "p")
	for _, c := range caps {
		fmt.Printf(" %8d位", c)
	}
	fmt.Println()
	for p := 0; p <= 6; p++ {
		fmt.Printf("%-6d", p)
		for _, c := range caps {
			fmt.Printf(" %9.0f", hptext.Width(c, p, m))
		}
		fmt.Println()
	}

	fmt.Println("\n== 可读性 R(p) 与增量（递减） ==")
	for _, r := range read {
		fmt.Printf("cap=%-6d p=%d  宽=%3.0fpx  末位占比=%-10.3g R=%.6f  增量=%.6f  增量成本=%.1f px/单位R\n",
			r.Cap, r.Places, r.Width, r.StepProp, r.Readability, r.Gain, r.CostPerGain)
	}

	fmt.Println("\n== 小数位可用集合 U = {p : 末位仍可辨 且 不超框} ==")
	for _, s := range sets {
		percept := fmt.Sprintf("%d", s.Percept)
		if s.Percept < 0 {
			percept = "无(-1)"
		}
		fmt.Printf("cap=%-6d P_percept=%-6s P_width=%d  U=%v\n", s.Cap, percept, s.Width, s.Usable)
	}

	fmt.Println("\n== 超框组 ==")
	over := hptext.OverFrame(groups)
	if len(over) == 0 {
		fmt.Println("  无")
	}
	for _, g := range over {
		fmt.Printf("  上限 %d、%d 位小数：文本 %q 宽 %.0fpx，框 %.0fpx，超 %.0fpx\n",
			g.Cap, g.Places, g.Text, g.Width, box, g.OverBy)
	}
}

type usableSet struct {
	Cap     int   `json:"cap"`
	Percept int   `json:"percept_max_places"`
	Width   int   `json:"width_max_places"`
	Usable  []int `json:"usable"`
}

type readabilityRow struct {
	Cap         int     `json:"cap"`
	Places      int     `json:"places"`
	Width       float64 `json:"width_px"`
	StepProp    float64 `json:"step_proportion"`
	Readability float64 `json:"readability"`
	Gain        float64 `json:"gain"`
	CostPerGain float64 `json:"px_per_readability"`
}

func readabilityRows(caps []int, rho, box float64, m hptext.Metrics) []readabilityRow {
	var out []readabilityRow
	for _, c := range caps {
		hi := hptext.PerceptualMaxPlaces(c, rho) + 2
		if hi < 4 {
			hi = 4
		}
		for p := 0; p <= hi; p++ {
			gain := hptext.ReadabilityGain(c, p, rho)
			cost := 0.0
			if gain > 1e-12 {
				cost = (hptext.Width(c, p+1, m) - hptext.Width(c, p, m)) / gain
			}
			out = append(out, readabilityRow{
				Cap:         c,
				Places:      p,
				Width:       hptext.Width(c, p, m),
				StepProp:    hptext.StepProportion(c, p),
				Readability: hptext.Readability(c, p, rho),
				Gain:        gain,
				CostPerGain: cost,
			})
		}
	}
	return out
}

func cmp(a, b float64) string {
	switch {
	case a > b:
		return "≥"
	case a < b:
		return "<"
	default:
		return "="
	}
}
