// Command hudrun 用四套 HUD 配表测量分层求解的推翻次数与残差抬高量。
//
// 投影迭代的数值过程与 internal/solve 完全一致（同顺序、同 1e-12 阈值），
// 只在每条约束投影后加观测钩子，不改写求解逻辑。
package main

import (
	"encoding/json"
	"math"
	"os"
	"sort"

	"golayout/api"
	"golayout/internal/model"
	"golayout/internal/solve"
)

const (
	iters    = 64 // 与 api.DefaultOptions().Iterations 一致
	eps      = 1e-9
	budgetPx = 1.0 // 打包可用的残差预算：亚像素，1px
)

// Event 是一次投影改变其他约束残差的观测。
type Event struct {
	Sweep       int     `json:"sweep"`
	Layer       int     `json:"layer"` // 投影方所在层（数值越大优先级越高）
	Victim      string  `json:"victim"`
	By          string  `json:"by"`
	VictimL     int     `json:"victimLayer"`
	HighOverLow bool    `json:"highOverLow"` // 投影方层级高于受害者：即“高层推翻低层”
	Kind        string  `json:"kind"`        // fresh=从满足打成违约；worsen=已违约且残差被抬高
	Pixel       float64 `json:"pixel"`       // 受害者残差的抬高量（px），after-before
}

// VictimStat 汇总单个被推翻元素。
type VictimStat struct {
	Name           string  `json:"name"`
	By             string  `json:"by"`
	EventsPerSweep int     `json:"eventsPerSweep"`
	PeakPixel      float64 `json:"peakPixel"`
	TotalEvents    int     `json:"totalEvents"`
}

// RunResult 是一套配表在某个层数下的测量结果。
type RunResult struct {
	Layers             int       `json:"layers"`
	PerLayerResidualPx []float64 `json:"perLayerResidualPx"`
	FinalMaxResidualPx float64   `json:"finalMaxResidualPx"`
	// 推翻事件（只统计高层投影打坏低层约束，HighOverLow=true）。
	OverruleEventsTotal int          `json:"overruleEventsTotal"`
	EventsPerSweepSS    int          `json:"eventsPerSweepSteady"`
	Victims             []VictimStat `json:"victims"`
	// 全部方向的事件数（含低层反推高层的回边），用于核对极限环。
	AllEventsTotal      int `json:"allBidirectionalEventsTotal"`
	AllEventsPerSweepSS int `json:"allEventsPerSweepSteady"`
	// 定向推翻事件按性质分解（稳态每轮）。
	FreshPerSweep     int     `json:"freshPerSweepSteady"`
	WorsenPerSweep    int     `json:"worsenPerSweepSteady"`
	UpliftCountLxn    float64 `json:"upliftCount_L_times_n"` // 抬高量（计数口径）= L*n
	UpliftPx          float64 `json:"upliftPx_L_times_gap"`  // 抬高量（像素口径）= L*Σ峰值px
	WithinBudget      bool    `json:"withinBudget"`
	FlatFinalMaxPx    float64 `json:"flatFinalMaxPx"`
	PointDiffVsFlat   float64 `json:"pointDiffVsFlat"`
	CrossCheckVsAPIPx float64 `json:"crossCheckVsAPIPx"`
}

// Table 是一套 HUD 配表，约束带 0..3 四个基础优先级。
type Table struct {
	Name  string             `json:"name"`
	Title string             `json:"title"`
	Vars  int                `json:"vars"`
	Cons  []model.Constraint `json:"-"`
}

func eq(name string, p int, k model.Kind, const_ float64, terms ...model.Term) model.Constraint {
	return model.Constraint{Name: name, Terms: terms, Constant: const_, Kind: k, Priority: p}
}

func t(varIdx int, coef float64) model.Term { return model.Term{Var: varIdx, Coef: coef} }

// tables 返回四套 HUD 配表，优先级数值越大越先满足。
func tables() []Table {
	return []Table{
		{
			Name: "T1_hud_anchor", Title: "锚点层（层间无冲突）", Vars: 4,
			Cons: []model.Constraint{
				eq("TitleBar.x", 3, model.Eq, -12, t(0, 1)),
				eq("TitleBar.y", 2, model.Eq, -8, t(1, 1)),
				eq("ResourceBar.x", 1, model.Ge, -100, t(2, 1)),   // x >= 100
				eq("ResourceBar.minW", 0, model.Ge, -80, t(3, 1)), // w >= 80
			},
		},
		{
			Name: "T2_hud_combat", Title: "战斗层（挂载约束与绝对定位差 30px）", Vars: 3,
			Cons: []model.Constraint{
				eq("Crosshair.x", 3, model.Eq, -100, t(0, 1)),
				eq("Crosshair.y", 2, model.Eq, -50, t(1, 1)),
				eq("DmgText.x", 2, model.Eq, -130, t(2, 1)),
				// 伤害数字与准星同 x：v0 - v2 = 0；与 v0=100、v2=130 冲突 30px，受害方在第 0 层
				eq("DmgText.attach", 0, model.Eq, 0, t(0, 1), t(2, -1)),
			},
		},
		{
			Name: "T3_hud_skillbar", Title: "技能栏（三条挂载约束逐级放低，前两条各差 20px）", Vars: 4,
			Cons: []model.Constraint{
				eq("SkillA.x", 3, model.Eq, -200, t(0, 1)),
				eq("SkillB.x", 3, model.Eq, -240, t(1, 1)),
				eq("SkillC.x", 3, model.Eq, -300, t(2, 1)),
				eq("SkillD.x", 3, model.Eq, -360, t(3, 1)),
				// v1-v0=40，与 v1=240、v0=200 相容，永不违约
				eq("SkillB.attach", 2, model.Eq, -40, t(1, 1), t(0, -1)),
				// v2-v1=40 与 v2=300、v1=240 冲突 20px，受害方在第 1 层
				eq("SkillC.attach", 1, model.Eq, -40, t(2, 1), t(1, -1)),
				// v3-v2=40 与 v3=360、v2=300 冲突 20px，受害方在第 0 层
				eq("SkillD.attach", 0, model.Eq, -40, t(3, 1), t(2, -1)),
			},
		},
		{
			Name: "T4_hud_minimap", Title: "小地图（等式夹在 Ge/Le 之间，差 20px，等式在最低层）", Vars: 5,
			Cons: []model.Constraint{
				eq("MiniMap.x", 3, model.Eq, -16, t(0, 1)),
				eq("MiniMap.y", 2, model.Eq, -16, t(1, 1)),
				eq("MiniMap.minW", 1, model.Ge, -150, t(2, 1)),    // v2 >= 150
				eq("QuestTrack.maxW", 1, model.Le, -130, t(3, 1)), // v3 <= 130
				// 等宽：v2 = v3，与 v2>=150、v3<=130 冲突 20px，受害方在第 0 层
				eq("Width.match", 0, model.Eq, 0, t(2, 1), t(3, -1)),
				eq("Compass.minW", 0, model.Ge, -60, t(4, 1)), // 独立变量，不应被推翻
			},
		},
	}
}

// rebin 把 0..3 的基础优先级压到 L 个层（L∈{2,3,4}），返回约束副本。
// 用向上取整 (p+1)*L/4：在合并层数时尽量保持原有层间边，
// 避免冲突双方被 floor 映射压进同一层、把“层间推翻”掩盖成同层内互搏。
func rebin(cs []model.Constraint, L int) []model.Constraint {
	out := make([]model.Constraint, len(cs))
	for i, c := range cs {
		c2 := c
		c2.Priority = (c.Priority + 1) * L / 4
		if c2.Priority >= L {
			c2.Priority = L - 1
		}
		out[i] = c2
	}
	return out
}

// projectOne 复刻 internal/solve.Step 中单条约束的投影，返回是否真的投影。
func projectOne(c model.Constraint, vals []float64) bool {
	r := solve.Residual(c, vals)
	if math.Abs(r) < 1e-12 {
		return false
	}
	norm := 0.0
	for _, tm := range c.Terms {
		norm += tm.Coef * tm.Coef
	}
	if norm < 1e-12 {
		return false
	}
	lambda := -r / norm
	for _, tm := range c.Terms {
		vals[tm.Var] += lambda * tm.Coef
	}
	return true
}

func residualAbsAll(cs []model.Constraint, vals []float64) []float64 {
	out := make([]float64, len(cs))
	for i, c := range cs {
		out[i] = math.Abs(solve.Residual(c, vals))
	}
	return out
}

// layeredRun 跑分层求解并记录推翻事件；过程与 api.Solve 数值一致。
func layeredRun(cs []model.Constraint, nvars, L int) (finalVals []float64, perLayer []float64, events []Event) {
	vals := make([]float64, nvars)
	ps := solve.Priorities(cs) // 从大到小
	events = make([]Event, 0, 256)
	for k := 0; k < iters; k++ {
		for _, p := range ps {
			for i, c := range cs {
				if c.Priority != p {
					continue
				}
				before := residualAbsAll(cs, vals)
				projectOne(c, vals)
				after := residualAbsAll(cs, vals)
				// 其他约束残差被正向抬高，记一次事件。
				// fresh：从满足打成违约；worsen：本已违约又被抬高。
				for j := range cs {
					if j == i {
						continue
					}
					growth := after[j] - before[j]
					if growth <= eps {
						continue
					}
					kind := "worsen"
					if before[j] <= eps {
						kind = "fresh"
					}
					events = append(events, Event{
						Sweep: k, Layer: p, Victim: cs[j].Name,
						By: c.Name, VictimL: cs[j].Priority,
						HighOverLow: p > cs[j].Priority,
						Kind:        kind, Pixel: growth,
					})
				}
			}
		}
	}
	// 逐层残差（按层从高到低）
	perLayer = make([]float64, L)
	for l := 0; l < L; l++ {
		m := 0.0
		for _, c := range cs {
			if c.Priority == l {
				if v := math.Abs(solve.Residual(c, vals)); v > m {
					m = v
				}
			}
		}
		perLayer[l] = m
	}
	// 输出顺序改成高层在前
	for i, j := 0, L-1; i < j; i, j = i+1, j-1 {
		perLayer[i], perLayer[j] = perLayer[j], perLayer[i]
	}
	return vals, perLayer, events
}

// flatRun 一次求解：忽略优先级，按表内顺序循环投影同样的轮数。
func flatRun(cs []model.Constraint, nvars int) ([]float64, float64) {
	vals := make([]float64, nvars)
	for k := 0; k < iters; k++ {
		for _, c := range cs {
			projectOne(c, vals)
		}
	}
	return vals, solve.MaxResidual(cs, &model.Layout{Count: nvars / 4, Vals: vals})
}

func maxPointDiff(a, b []float64) float64 {
	m := 0.0
	for i := range a {
		if d := math.Abs(a[i] - b[i]); d > m {
			m = d
		}
	}
	return m
}

// countEvents 统计事件数；directed=true 时只数高层推翻低层。
func countEvents(events []Event, directed bool) int {
	n := 0
	for _, e := range events {
		if !directed || e.HighOverLow {
			n++
		}
	}
	return n
}

// kindCountSteady 统计最后一轮里定向事件的 fresh/worsen 数。
func kindCountSteady(events []Event) (fresh, worsen int) {
	for _, e := range events {
		if e.Sweep != iters-1 || !e.HighOverLow {
			continue
		}
		if e.Kind == "fresh" {
			fresh++
		} else {
			worsen++
		}
	}
	return fresh, worsen
}

// steadyStats 取最后一轮的事件数（极限环上每轮事件数恒定，附带校验）。
func steadyStats(events []Event, directed bool) (int, bool) {
	match := func(e Event) bool { return !directed || e.HighOverLow }
	last := iters - 1
	n := 0
	prev := -1
	stable := true
	for k := iters - 8; k < iters; k++ {
		cnt := 0
		for _, e := range events {
			if e.Sweep == k && match(e) {
				cnt++
			}
		}
		if k < last {
			if prev >= 0 && cnt != prev {
				stable = false
			}
			prev = cnt
		} else {
			n = cnt
		}
	}
	return n, stable
}

func summarizeVictims(events []Event) []VictimStat {
	last := iters - 1
	type agg struct {
		by       string
		ssEvents int
		peak     float64
		total    int
	}
	m := map[string]*agg{}
	order := []string{}
	for _, e := range events {
		if !e.HighOverLow {
			continue // 只统计被高层推翻的低层元素
		}
		a, ok := m[e.Victim]
		if !ok {
			a = &agg{}
			m[e.Victim] = a
			order = append(order, e.Victim)
		}
		a.by = e.By
		a.total++
		if e.Sweep == last {
			a.ssEvents++
		}
	}
	// 峰值取最后 8 轮最大，避免只看末轮漏掉同轮多事件
	for _, e := range events {
		if !e.HighOverLow {
			continue
		}
		if e.Sweep >= iters-8 && e.Pixel > m[e.Victim].peak {
			m[e.Victim].peak = e.Pixel
		}
	}
	sort.Strings(order)
	out := make([]VictimStat, 0, len(order))
	for _, name := range order {
		a := m[name]
		out = append(out, VictimStat{
			Name: name, By: a.by, EventsPerSweep: a.ssEvents,
			PeakPixel: a.peak, TotalEvents: a.total,
		})
	}
	return out
}

// crossCheck 与 api.Solve 对拍，返回最大残差差。
func crossCheck(cs []model.Constraint, nvars int) float64 {
	l := model.NewLayout((nvars + 3) / 4)
	apiRes, _ := api.Solve(cs, l, api.DefaultOptions())
	mine := solve.MaxResidual(cs, &model.Layout{Vals: valsOf(l, nvars), Count: l.Count})
	return math.Abs(apiRes - mine)
}

func valsOf(l *model.Layout, nvars int) []float64 {
	out := make([]float64, nvars)
	copy(out, l.Vals)
	return out
}

// PinTrace 是两约束抢一个变量的极简轨迹，用于报告里的解析对照。
type PinTrace struct {
	Sweep      int     `json:"sweep"`
	AfterHighV float64 `json:"afterHigh_v"`
	HighRes    float64 `json:"highResidual"`
	LowResHigh float64 `json:"lowResidualAfterHigh"`
	AfterLowV  float64 `json:"afterLow_v"`
	LowRes     float64 `json:"lowResidual"`
	HighResLow float64 `json:"highResidualAfterLow"`
}

func twoPinDemo() []PinTrace {
	// v=0（高层）与 v=10（低层），单位范数，理论上每轮在 0/10 间来回跳。
	high := model.Constraint{Name: "pin=0", Terms: []model.Term{{Var: 0, Coef: 1}}, Kind: model.Eq, Priority: 1}
	low := model.Constraint{Name: "pin=10", Terms: []model.Term{{Var: 0, Coef: 1}}, Constant: -10, Kind: model.Eq, Priority: 0}
	cs := []model.Constraint{high, low}
	vals := []float64{0}
	out := []PinTrace{}
	for k := 0; k < 6; k++ {
		projectOne(cs[0], vals)
		row := PinTrace{Sweep: k, AfterHighV: vals[0],
			HighRes:    math.Abs(solve.Residual(cs[0], vals)),
			LowResHigh: math.Abs(solve.Residual(cs[1], vals))}
		projectOne(cs[1], vals)
		row.AfterLowV = vals[0]
		row.LowRes = math.Abs(solve.Residual(cs[1], vals))
		row.HighResLow = math.Abs(solve.Residual(cs[0], vals))
		out = append(out, row)
	}
	return out
}

type TableOutput struct {
	Title      string                `json:"title"`
	Vars       int                   `json:"vars"`
	Runs       map[string]*RunResult `json:"runs"`
	Compare2v3 map[string]float64    `json:"compare2v3LayerDeltaPx"`
}

func main() {
	out := map[string]any{
		"params": map[string]any{
			"iterations": iters, "eventEpsilon": eps,
			"residualBudgetPx": budgetPx, "layerChoices": []int{2, 3, 4},
		},
		"twoPinDemo": twoPinDemo(),
		"tables":     map[string]*TableOutput{},
	}

	for _, tb := range tables() {
		to := &TableOutput{Title: tb.Title, Vars: tb.Vars,
			Runs: map[string]*RunResult{}, Compare2v3: map[string]float64{}}
		var r2, r3 *RunResult
		for _, L := range []int{2, 3, 4} {
			rc := rebin(tb.Cons, L)
			vals, perLayer, events := layeredRun(rc, tb.Vars, L)
			flatVals, flatMax := flatRun(rc, tb.Vars)
			nSS, stable := steadyStats(events, true)
			if !stable {
				panic("最后 8 轮定向事件数未稳定，极限环假设不成立: " + tb.Name)
			}
			nAll, stableAll := steadyStats(events, false)
			if !stableAll {
				panic("最后 8 轮全向事件数未稳定: " + tb.Name)
			}
			victims := summarizeVictims(events)
			freshSS, worsenSS := kindCountSteady(events)
			var gapSum float64
			for _, v := range victims {
				gapSum += v.PeakPixel
			}
			finalMax := 0.0
			for _, v := range perLayer {
				if v > finalMax {
					finalMax = v
				}
			}
			rr := &RunResult{
				Layers: L, PerLayerResidualPx: perLayer, FinalMaxResidualPx: finalMax,
				OverruleEventsTotal: countEvents(events, true), EventsPerSweepSS: nSS,
				Victims:        victims,
				AllEventsTotal: countEvents(events, false), AllEventsPerSweepSS: nAll,
				FreshPerSweep: freshSS, WorsenPerSweep: worsenSS,
				UpliftCountLxn: float64(L) * float64(nSS),
				UpliftPx:       float64(L) * gapSum,
				WithinBudget:   finalMax <= budgetPx,
				FlatFinalMaxPx: flatMax, PointDiffVsFlat: maxPointDiff(vals, flatVals),
				CrossCheckVsAPIPx: crossCheck(rc, tb.Vars),
			}
			to.Runs[string(rune('0'+L))] = rr
			if L == 2 {
				r2 = rr
			}
			if L == 3 {
				r3 = rr
			}
		}
		// 两层与三层逐层比对（高层对齐高层）
		to.Compare2v3["layer1_high_deltaPx"] = r3.PerLayerResidualPx[0] - r2.PerLayerResidualPx[0]
		to.Compare2v3["layer2_deltaPx"] = r3.PerLayerResidualPx[1] - r2.PerLayerResidualPx[1]
		to.Compare2v3["layer3_new_residualPx"] = r3.PerLayerResidualPx[2]
		out["tables"].(map[string]*TableOutput)[tb.Name] = to
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		panic(err)
	}
}
