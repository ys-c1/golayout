// hudlab 对四套 HUD 配表跑逐条删贪心与全枚举最少放弃集，并做矩形相交实测对照。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"golayout/internal/hudlab"
)

// Placement 记录一个元素落位后的矩形。
type Placement struct {
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
}

// TableResult 是一套配表的完整实测结果。
type TableResult struct {
	Table        string     `json:"table"`
	Desc         string     `json:"desc"`
	ElementCount int        `json:"elementCount"`
	Gap          float64    `json:"gap"`
	WallWidth    float64    `json:"wallWidth"`
	Baseline     Baseline   `json:"baseline"`
	Greedy       DropResult `json:"greedy"`
	Minimum      DropResult `json:"minimum"`
	AllMinimals  [][]string `json:"allInclusionMinimalSets"`
	CountError   int        `json:"countError"`
	Overdropped  []string   `json:"overdroppedElements"`
}

// Baseline 是一条都不删时的实测。
type Baseline struct {
	OverlapPairs []hudlab.Overlap `json:"overlapPairs"`
	MaxResidual  float64          `json:"maxResidual"`
	GapViolation string           `json:"gapViolationWithoutOverlap"`
	Placement    []Placement      `json:"placement"`
}

// DropResult 是一种放弃集方案的实测。
type DropResult struct {
	Dropped        []string         `json:"dropped"`
	Count          int              `json:"count"`
	Feasible       bool             `json:"feasibleByRectangle"`
	OverlapPairs   []hudlab.Overlap `json:"overlapPairsAfter"`
	MaxResidual    float64          `json:"maxResidual"`
	Placement      []Placement      `json:"placement"`
	MinimalWitness []string         `json:"properSubsetThatIsAlsoFeasible"`
}

func placements(rects []hudlab.Rect) []Placement {
	out := make([]Placement, len(rects))
	for i, r := range rects {
		out[i] = Placement{Name: r.Name, X: r.X, Y: r.Y, W: r.W, H: r.H}
	}
	return out
}

func run(c *hudlab.Config) TableResult {
	res := TableResult{
		Table:        c.Table,
		Desc:         c.Desc,
		ElementCount: len(c.Boxes),
		Gap:          c.Gap,
		WallWidth:    c.WallWidth,
		Overdropped:  []string{},
		AllMinimals:  [][]string{},
	}

	// 基线：一条都不删。
	baseRects, baseOv, baseRes := c.Measure(map[string]bool{})
	res.Baseline = Baseline{
		OverlapPairs: baseOv,
		MaxResidual:  baseRes,
		GapViolation: c.GapViolation(baseRects),
		Placement:    placements(baseRects),
	}

	// 逐条删贪心。
	g := c.Greedy()
	gRects, gOv, gRes := c.Measure(toSet(g))
	res.Greedy = DropResult{
		Dropped:        g,
		Count:          len(g),
		Feasible:       len(gOv) == 0,
		OverlapPairs:   gOv,
		MaxResidual:    gRes,
		Placement:      placements(gRects),
		MinimalWitness: c.VerifyMinimal(g),
	}

	// 全枚举最少集与全部极小集。
	mins, minimals := c.Exhaustive()
	res.AllMinimals = minimals
	m := mins[0]
	mRects, mOv, mRes := c.Measure(toSet(m))
	res.Minimum = DropResult{
		Dropped:        m,
		Count:          len(m),
		Feasible:       len(mOv) == 0,
		OverlapPairs:   mOv,
		MaxResidual:    mRes,
		Placement:      placements(mRects),
		MinimalWitness: c.VerifyMinimal(m),
	}

	// 条数误差：逐条删条数 - 最少条数（各套各记一个）。
	res.CountError = len(g) - len(m)
	if res.CountError < 0 {
		res.CountError = 0
	}
	res.Overdropped = c.GreedyRedundant(g)
	return res
}

func toSet(names []string) map[string]bool {
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return m
}

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	patterns := []string{
		"configs/t1_n5_residual_no_overlap.json",
		"configs/t2_n5_greedy_overdrop.json",
		"configs/t3_n8_disjoint_pairs.json",
		"configs/t4_n8_single_pair.json",
	}
	var results []TableResult
	for _, p := range patterns {
		c, err := hudlab.LoadConfig(filepath.Join(root, p))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		results = append(results, run(c))
	}

	for _, r := range results {
		fmt.Printf("==== %s（元素数=%d，gap=%g，墙宽=%g）====\n", r.Table, r.ElementCount, r.Gap, r.WallWidth)
		fmt.Printf("  基线相交对: %v，最大残差: %.4f\n", pairs(r.Baseline.OverlapPairs), r.Baseline.MaxResidual)
		if r.Baseline.GapViolation != "" {
			fmt.Printf("  残差违例但不相交: %s\n", r.Baseline.GapViolation)
		}
		fmt.Printf("  逐条删放弃集: %v（%d 条），删后相交对: %v，残差: %.4f\n",
			r.Greedy.Dropped, r.Greedy.Count, pairs(r.Greedy.OverlapPairs), r.Greedy.MaxResidual)
		if r.Greedy.MinimalWitness != nil {
			fmt.Printf("    贪心解非极小：真子集 %v 删后也不重叠\n", r.Greedy.MinimalWitness)
		}
		fmt.Printf("  最少放弃集:   %v（%d 条），删后相交对: %v，残差: %.4f，极小性反例: %v\n",
			r.Minimum.Dropped, r.Minimum.Count, pairs(r.Minimum.OverlapPairs), r.Minimum.MaxResidual, r.Minimum.MinimalWitness)
		fmt.Printf("  全部极小集:   %v\n", r.AllMinimals)
		fmt.Printf("  条数误差:     %d，多删元素: %v\n\n", r.CountError, orDash(r.Overdropped))
	}

	out := filepath.Join(root, "report", "results.json")
	buf, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(out, buf, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("written:", out)
}

func pairs(ps []hudlab.Overlap) []string {
	if len(ps) == 0 {
		return []string{}
	}
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.A + "×" + p.B
	}
	return out
}

func orDash(s []string) []string {
	if len(s) == 0 {
		return []string{}
	}
	return s
}
