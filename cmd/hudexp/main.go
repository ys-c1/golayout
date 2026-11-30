// Command hudexp 运行暂停/恢复重算实验：
// 冻结快照、传递闭包标脏、朴素与最优两种重算策略的预测值与实测核对。
//
// 输出（默认写到仓库 artifacts/ 目录）：
//
//	hud_experiment.json   四组场景的完整实验数据
//	hud_snapshot16.json   n=16 场景的冻结快照与重算顺序
//	hud_report.html       并排柱状图（含表格视图与悬停）
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"golayout/internal/hud"
)

// StrategyResult 是一种重算策略的预测与实测对照。
type StrategyResult struct {
	Kind          string   `json:"kind"`
	PredictedWork int      `json:"predictedWork"` // 解析预测的重算量
	MeasuredWork  int      `json:"measuredWork"`  // 引擎实测的重算量
	PredictedSpill int     `json:"predictedSpill"`
	MeasuredSpill int      `json:"measuredSpill"`
	Delta         int      `json:"delta"`         // 实测 - 预测
	CheckOK       bool     `json:"checkOk"`
	SpillElems    []string `json:"spillElements,omitempty"`
	Order         []string `json:"order"`
}

// GroupResult 是一组元素数的实验结果。
type GroupResult struct {
	Name        string           `json:"name"`
	N           int              `json:"n"`
	SeedCount   int              `json:"seedCount"`
	ClosureSize int              `json:"closureSize"`
	Closure     []string         `json:"closure"`
	Seeds       []string         `json:"seeds"`
	Naive       StrategyResult   `json:"naive"`
	Optimal     StrategyResult   `json:"optimal"`
	ChangedAtResume int          `json:"changedAtResume"` // 恢复后实际发生变化的元素数（=闭包大小）
	Detail      string           `json:"detail,omitempty"`
}

// Snapshot16 记录 n=16 场景的冻结与恢复细节。
type Snapshot16 struct {
	PauseTime     float64             `json:"pauseTime"`
	ResumeTime    float64             `json:"resumeTime"`
	FrozenFrames  map[string]hud.Frame `json:"frozenFrames"`
	ResumeFrames  map[string]hud.Frame `json:"resumeFrames"`
	Closure       []string            `json:"closure"`
	OptimalOrder  []string            `json:"optimalOrder"`
	NaiveOrder    []string            `json:"naiveOrder"`
	SpillElements []string            `json:"spillElements"`
	FrozenCheck   string              `json:"frozenCheck"`
}

// Report 是完整实验输出。
type Report struct {
	PauseTime  float64       `json:"pauseTime"`
	ResumeTime float64       `json:"resumeTime"`
	Groups     []GroupResult `json:"groups"`
}

const eps = 1e-9

func main() {
	outDir := flag.String("out", "artifacts", "输出目录")
	flag.Parse()

	scenarios, err := hud.Scenarios()
	if err != nil {
		fail(err)
	}
	const t0, t1 = 10.0, 13.5

	report := Report{PauseTime: t0, ResumeTime: t1, Groups: make([]GroupResult, 0, len(scenarios))}
	var snap16 *Snapshot16

	for _, sc := range scenarios {
		g := sc.Graph
		eng, err := hud.NewEngine(g)
		if err != nil {
			fail(err)
		}
		f0 := eng.FullRelayout(t0)
		snap := hud.Freeze(t0, f0)

		seeds := g.TimeSeeds()
		closure := g.Closure(seeds)
		naiveSet, spill := g.NaiveSet(closure)
		optOrder, err := g.OptimalOrder(closure)
		if err != nil {
			fail(err)
		}
		naiveOrder, err := g.OptimalOrder(naiveSet)
		if err != nil {
			fail(err)
		}

		// 实测：在冻结布局上恢复到 t1，分别按两种顺序重算。
		gotOpt, workOpt := eng.Recompute(f0, optOrder, t1)
		gotNaive, workNaive := eng.Recompute(f0, naiveOrder, t1)
		full := eng.FullRelayout(t1)

		if err := snap.Equal(f0, eps); err != nil {
			fail(fmt.Errorf("%s 冻结快照被改写: %w", sc.Name, err))
		}
		if err := compareFrames(gotOpt, full); err != nil {
			fail(fmt.Errorf("%s 最优重算结果错误: %w", sc.Name, err))
		}
		if err := compareFrames(gotNaive, full); err != nil {
			fail(fmt.Errorf("%s 朴素重算结果错误: %w", sc.Name, err))
		}

		changed := 0
		for id, a := range f0 {
			if a != full[id] {
				changed++
			}
		}

		grp := GroupResult{
			Name:            sc.Name,
			N:               sc.N,
			SeedCount:       len(seeds),
			ClosureSize:     len(closure),
			Closure:         closure,
			Seeds:           seeds,
			ChangedAtResume: changed,
			Detail:          sc.Detail,
			Naive: StrategyResult{
				Kind:           "naive",
				PredictedWork:  len(naiveSet),
				MeasuredWork:   workNaive,
				PredictedSpill: len(spill),
				MeasuredSpill:  workNaive - len(closure),
				Delta:          workNaive - len(naiveSet),
				CheckOK:        workNaive == len(naiveSet) && workNaive-len(closure) == len(spill),
				SpillElems:     spill,
				Order:          naiveOrder,
			},
			Optimal: StrategyResult{
				Kind:           "optimal",
				PredictedWork:  len(closure),
				MeasuredWork:   workOpt,
				PredictedSpill: 0,
				MeasuredSpill:  0,
				Delta:          workOpt - len(closure),
				CheckOK:        workOpt == len(closure),
				Order:          optOrder,
			},
		}
		report.Groups = append(report.Groups, grp)

		if sc.N == 16 {
			snap16 = &Snapshot16{
				PauseTime:     t0,
				ResumeTime:    t1,
				FrozenFrames:  snap.Frames,
				ResumeFrames:  full,
				Closure:       closure,
				OptimalOrder:  optOrder,
				NaiveOrder:    naiveOrder,
				SpillElements: spill,
				FrozenCheck:   "暂停期间快照与 t0 布局逐元素一致，恢复前无任何写回",
			}
		}
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fail(err)
	}
	writeJSON(filepath.Join(*outDir, "hud_experiment.json"), report)
	writeJSON(filepath.Join(*outDir, "hud_snapshot16.json"), snap16)

	html := renderHTML(report, *snap16)
	if err := os.WriteFile(filepath.Join(*outDir, "hud_report.html"), []byte(html), 0o644); err != nil {
		fail(err)
	}

	printSummary(report)
}

func compareFrames(a, b map[string]hud.Frame) error {
	if len(a) != len(b) {
		return fmt.Errorf("元素数不同")
	}
	for id, fa := range a {
		fb, ok := b[id]
		if !ok {
			return fmt.Errorf("缺少元素 %s", id)
		}
		va := [4]float64{fa.X, fa.Y, fa.W, fa.H}
		vb := [4]float64{fb.X, fb.Y, fb.W, fb.H}
		for k := range va {
			if math.Abs(va[k]-vb[k]) > eps {
				return fmt.Errorf("元素 %s 第 %d 维 %.9f != %.9f", id, k, va[k], vb[k])
			}
		}
	}
	return nil
}

func writeJSON(path string, v any) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fail(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		fail(err)
	}
}

func printSummary(r Report) {
	fmt.Printf("暂停 t=%.1f  恢复 t=%.1f\n\n", r.PauseTime, r.ResumeTime)
	hdr := fmt.Sprintf("%-12s %6s %6s %6s | %8s %8s %6s | %8s %8s\n",
		"场景", "元素", "种子", "|T|", "朴素预测", "朴素实测", "偏差", "最优预测", "最优实测")
	fmt.Print(hdr, strings.Repeat("-", len(hdr)-1)+"\n")
	for _, g := range r.Groups {
		fmt.Printf("%-12s %6d %6d %6d | %8d %8d %6d | %8d %8d\n",
			g.Name, g.N, g.SeedCount, g.ClosureSize,
			g.Naive.PredictedWork, g.Naive.MeasuredWork, g.Naive.Delta,
			g.Optimal.PredictedWork, g.Optimal.MeasuredWork)
	}
	for _, g := range r.Groups {
		if !g.Naive.CheckOK || !g.Optimal.CheckOK {
			fail(fmt.Errorf("%s 预测与实测不符", g.Name))
		}
	}
	fmt.Println("\n全部四组：预测值与实测核对一致（delta=0）。")
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "hudexp:", err)
	os.Exit(1)
}
