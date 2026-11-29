// 逐帧时序模拟器：在真实的 api/solve/conflict 之上套一层帧循环。
//
// 时序约定（60fps，单位 ms）：
//
//	帧 f 区间 [16.67(f-1), 16.67f)
//	  求解窗口  : [frameStart+2.0, frameStart+14.0)，8 次投影迭代，每次 τ=1.5ms
//	  约束到达  : 正常场景 14.0ms（求解窗口关闭后），早到场景 2.0ms
//	  渲染提交  : frameStart+15.0ms，提交当前 l.Vals 快照
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"golayout/api"
	"golayout/internal/conflict"
	"golayout/internal/model"
)

const (
	frameLen    = 16.67
	solveBegin  = 2.0
	solveEnd    = 14.0
	commitAt    = 15.0
	tau         = 1.5 // 一次投影迭代耗时
	frameIters  = 8
	arriveLate  = 14.0
	arriveEarly = 2.0
	firstFrame  = 1
	lastFrame   = 20
	addFrame    = 12
	nbox        = 6
	eps         = 1e-6
)

type event struct {
	Frame  int     `json:"frame"`
	T      float64 `json:"t"`
	Kind   string  `json:"kind"` // arrive / enqueue / iter / conflict / locate / drop / resolve / commit
	Detail string  `json:"detail,omitempty"`
}

type disp struct {
	Box  int     `json:"box"`
	Name string  `json:"name"`
	D    float64 `json:"displacement"`
}

type frameSnap struct {
	Frame       int         `json:"frame"`
	Boxes       [][4]float64 `json:"boxes"`
	MaxResid    float64     `json:"maxResid"`
	MaxDisp     float64     `json:"maxDisp"`
	Over3       []disp      `json:"over3"`
	ActiveCount int         `json:"activeConstraints"`
}

type simResult struct {
	Name   string      `json:"name"`
	Events []event     `json:"events"`
	Snaps  []frameSnap `json:"snaps"`
	Iters13 [][2]float64 `json:"iters13"` // 第13帧逐迭代 (残差, 相对全零起点的位移范数)
}

var boxNames = []string{"A", "B", "C", "D", "E", "F"}

// baseConstraints 是第 12 帧之前一直生效的约束。
// P2 钉住每个框的 x 和 w；P1 的水平间距约束天然满足。y 方向完全自由（初始为 0）。
func baseConstraints() []api.Constraint {
	cs := make([]api.Constraint, 0, 11)
	xs := []float64{0, 80, 160, 240, 320, 400}
	for i := 0; i < nbox; i++ {
		cs = append(cs, api.Constraint{
			Name:     boxNames[i] + ".x",
			Terms:    []api.Term{{Var: 4 * i, Coef: 1}},
			Constant: -xs[i], Kind: api.Eq, Priority: 2,
		})
		cs = append(cs, api.Constraint{
			Name:     boxNames[i] + ".w",
			Terms:    []api.Term{{Var: 4*i + 2, Coef: 1}},
			Constant: -60, Kind: api.Eq, Priority: 2,
		})
	}
	// 水平方向间距：x_{i+1} - x_i >= 80，初始布局恰好满足。
	for i := 0; i+1 < nbox; i++ {
		cs = append(cs, api.Constraint{
			Name:     "hgap_" + boxNames[i] + boxNames[i+1],
			Terms:    []api.Term{{Var: 4 * (i + 1), Coef: 1}, {Var: 4 * i, Coef: -1}},
			Constant: -80, Kind: api.Ge, Priority: 1,
		})
	}
	return cs
}

// newConstraints 是第 12 帧到达的 6 条新约束（y 方向链，一致）。
// y_A=100, y_{i+1}-y_i=10 → y = 100,110,...,150；初始全 0，总位移 100..150。
func newConstraints() []api.Constraint {
	cs := make([]api.Constraint, 0, 6)
	cs = append(cs, api.Constraint{
		Name: "N1_A.y", Terms: []api.Term{{Var: 1, Coef: 1}},
		Constant: -100, Kind: api.Eq, Priority: 1,
	})
	for i := 0; i+1 < nbox; i++ {
		cs = append(cs, api.Constraint{
			Name: fmt.Sprintf("N%d_dy_%s%s", i+2, boxNames[i], boxNames[i+1]),
			Terms: []api.Term{
				{Var: 4*(i+1) + 1, Coef: 1},
				{Var: 4*i + 1, Coef: -1},
			},
			Constant: -10, Kind: api.Eq, Priority: 1,
		})
	}
	return cs
}

// failureConstraints 把第 6 条换成与链矛盾的顶对齐：F.y == A.y，
// 而链要求 F.y-A.y=50 → 系统不可行，api.Solve 会返回 ErrConflict。
func failureConstraints() []api.Constraint {
	cs := newConstraints()
	cs[5] = api.Constraint{
		Name: "N6_align_F_A", Terms: []api.Term{
			{Var: 4*5 + 1, Coef: 1},
			{Var: 1, Coef: -1},
		},
		Constant: 0, Kind: api.Eq, Priority: 1,
	}
	return cs
}

func boxVector(l *api.Layout) [][4]float64 {
	out := make([][4]float64, l.Count)
	for i := 0; i < l.Count; i++ {
		x, y, w, h := l.Box(i)
		out[i] = [4]float64{x, y, w, h}
	}
	return out
}

func maxBoxDisp(a, b [][4]float64) (float64, []disp) {
	m := 0.0
	var over []disp
	for i := range a {
		d := math.Hypot(b[i][0]-a[i][0], b[i][1]-a[i][1])
		if d > m {
			m = d
		}
		if d > 3.0+1e-9 {
			over = append(over, disp{Box: i, Name: boxNames[i], D: d})
		}
	}
	return m, over
}

// priorities 与 solve.Priorities 同构（api 未导出该函数）。
func priorities(cs []api.Constraint) []int {
	seen := map[int]bool{}
	var out []int
	for _, c := range cs {
		if !seen[c.Priority] {
			seen[c.Priority] = true
			out = append(out, c.Priority)
		}
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j] > out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// projectOne 与 solve.Step 中单条约束的投影完全同构。
func projectOne(c api.Constraint, vals []float64) {
	r := residual(c, vals)
	if math.Abs(r) < 1e-12 {
		return
	}
	norm := 0.0
	for _, t := range c.Terms {
		norm += t.Coef * t.Coef
	}
	if norm < 1e-12 {
		return
	}
	lambda := -r / norm
	for _, t := range c.Terms {
		vals[t.Var] += lambda * t.Coef
	}
}

// sweepOnce 一次完整优先级扫描，等价 api.Solve 的内层循环。
func sweepOnce(cs []api.Constraint, vals []float64) {
	for _, p := range priorities(cs) {
		for _, c := range cs {
			if c.Priority == p {
				projectOne(c, vals)
			}
		}
	}
}

func residual(c api.Constraint, vals []float64) float64 {
	s := c.Constant
	for _, t := range c.Terms {
		s += t.Coef * vals[t.Var]
	}
	switch c.Kind {
	case model.Eq:
		return s
	case model.Le:
		if s > 0 {
			return s
		}
		return 0
	default: // Ge
		if s < 0 {
			return s
		}
		return 0
	}
}

func maxResidual(cs []api.Constraint, vals []float64) float64 {
	m := 0.0
	for _, c := range cs {
		if v := math.Abs(residual(c, vals)); v > m {
			m = v
		}
	}
	return m
}

type simConfig struct {
	name    string
	failure bool
	arriveT float64 // 到达时刻（帧内 ms）
	gated   bool    // 门控提交：未收敛前不提交新布局
	sync    bool    // 提交前同步校验（对齐失败时走 ErrConflict 紧急重解）
	iters   int     // 每帧迭代预算，0 表示用默认 frameIters
}

func runSim(cfg simConfig) *simResult {
	budget := cfg.iters
	if budget == 0 {
		budget = frameIters
	}
	l := api.NewLayout(nbox)
	cs := baseConstraints()
	res := &simResult{Name: cfg.name}
	var pending []api.Constraint
	prev := boxVector(l)
	prev12 := boxVector(l) // 第 12 帧提交快照，作为第 13 帧逐迭代位移参照

	for f := firstFrame; f <= lastFrame; f++ {
		base := float64(f-1) * frameLen

		// 1) 约束到达
		if f == addFrame {
			if cfg.failure {
				pending = failureConstraints()
			} else {
				pending = newConstraints()
			}
			res.Events = append(res.Events, event{
				Frame: f, T: base + cfg.arriveT, Kind: "arrive",
				Detail: "6 条新约束入队",
			})
			if cfg.arriveT <= solveBegin+1e-9 {
				cs = append(cs, pending...)
				pending = nil
				res.Events = append(res.Events, event{
					Frame: f, T: base + cfg.arriveT, Kind: "enqueue",
					Detail: "早到：立即并入本帧求解窗口",
				})
			}
		}

		// 2) 求解窗口开始：晚到的约束在后续帧首次并入
		converged := false
		if f > addFrame && len(pending) > 0 {
			cs = append(cs, pending...)
			pending = nil
			res.Events = append(res.Events, event{
				Frame: f, T: base + solveBegin, Kind: "enqueue",
				Detail: "新约束首次进入求解窗口",
			})
		}
		for k := 0; k < budget; k++ {
			sweepOnce(cs, l.Vals)
			r := maxResidual(cs, l.Vals)
			tk := base + solveBegin + float64(k)*tau
			if f >= 12 && f <= 15 {
				res.Events = append(res.Events, event{
					Frame: f, T: tk, Kind: "iter",
					Detail: fmt.Sprintf("iter %d resid=%.3e", k+1, r),
				})
			}
			if f == 13 {
				d13, _ := maxBoxDisp(prev12, boxVector(l))
				res.Iters13 = append(res.Iters13, [2]float64{r, d13})
			}
			if r < eps {
				converged = true
			}
		}

		// 3) 提交前同步校验：对齐失败 → conflict.Minimal 定位 → 丢弃新批次元凶 → 同帧紧急重解
		// 只有打开 sync 的帧循环走这条路径（对应 api.Solve 提交前必查残差的契约）。
		// 时序：试解 14.0ms → 失败 14.1ms → 定位+丢弃 14.1–14.5ms →
		// 紧急重解 14.5–26.5ms（8×1.5ms，越过本帧提交点，阻塞渲染线程）→ 提交推迟到 26.5ms。
		if cfg.sync && cfg.failure && f == addFrame {
			tryCs := append(append([]api.Constraint{}, cs...), pending...)
			try := api.NewLayout(nbox)
			copy(try.Vals, l.Vals)
			for k := 0; k < frameIters; k++ {
				sweepOnce(tryCs, try.Vals)
			}
			r := maxResidual(tryCs, try.Vals)
			res.Events = append(res.Events, event{
				Frame: f, T: base + solveEnd, Kind: "validate",
				Detail: fmt.Sprintf("提交前同步校验：试解残差=%.3f", r),
			})
			if r > eps {
				res.Events = append(res.Events, event{
					Frame: f, T: base + solveEnd + 0.1, Kind: "conflict",
					Detail: fmt.Sprintf("对齐失败：%.3f > eps，走 ErrConflict 路径", r),
				})
				idx := conflict.Minimal(toModel(tryCs), (*model.Layout)(try), frameIters)
				names := ""
				for _, i := range idx {
					names += tryCs[i].Name + " "
				}
				res.Events = append(res.Events, event{
					Frame: f, T: base + solveEnd + 0.3, Kind: "locate",
					Detail: "conflict.Minimal 定位: " + names,
				})
				baseN := len(cs) // 仅新批次（下标 >= baseN）允许被丢弃
				// Minimal 点名的是整个冲突环（6 条），没有单元凶。
				// 最小修复策略：只丢弃环里“最后加入”的对齐约束 N6，保留链 N1..N5，
				// 并把试解布局复位到校验前快照，让幸存约束在干净起点上重解。
				dropIdx := baseN + len(pending) - 1
				kept := make([]api.Constraint, 0, len(tryCs)-1)
				for i, c := range tryCs {
					if i == dropIdx {
						res.Events = append(res.Events, event{
							Frame: f, T: base + solveEnd + 0.45, Kind: "drop",
							Detail: fmt.Sprintf("最小修复：丢弃 %s（Minimal 点名环 %d 条，取最新者）",
								c.Name, len(idx)),
						})
						continue
					}
					kept = append(kept, c)
				}
				copy(try.Vals, l.Vals) // 复位试解中间态
				resolveStart := base + solveEnd + 0.5
				for k := 0; k < frameIters; k++ {
					sweepOnce(kept, try.Vals)
				}
				l = try
				cs = kept
				pending = nil
				res.Events = append(res.Events, event{
					Frame: f, T: resolveStart, Kind: "resolve",
					Detail: "紧急重解 8 次（阻塞，提交推迟到重解结束）",
				})
				// 提交被推迟：标记本帧常规提交点为“错过”，实际提交点延后。
				res.Events = append(res.Events, event{
					Frame: f, T: base + commitAt, Kind: "commit_missed",
					Detail: "常规提交点被紧急重解占用",
				})
			}
		}

		// 4) 渲染提交（失败同步路径下，本帧提交被推迟到紧急重解结束）
		commitVals := boxVector(l)
		commitDelay := 0.0
		if cfg.sync && cfg.failure && f == addFrame {
			commitDelay = solveEnd + 0.5 + float64(frameIters)*tau - commitAt
		}
		if cfg.gated && !converged && f >= addFrame {
			commitVals = prev
			res.Events = append(res.Events, event{
				Frame: f, T: base + commitAt, Kind: "commit",
				Detail: "门控：未收敛，沿用上一帧布局",
			})
		} else {
			res.Events = append(res.Events, event{
				Frame: f, T: base + commitAt + commitDelay, Kind: "commit",
				Detail: map[bool]string{true: "推迟提交：紧急重解结果", false: "提交当前求解结果"}[commitDelay > 0],
			})
		}

		d, over := maxBoxDisp(prev, commitVals)
		res.Snaps = append(res.Snaps, frameSnap{
			Frame:       f,
			Boxes:       commitVals,
			MaxResid:    maxResidual(cs, l.Vals),
			MaxDisp:     d,
			Over3:       over,
			ActiveCount: len(cs),
		})
		if f == addFrame {
			prev12 = commitVals
		}
		prev = commitVals
	}
	return res
}

func toModel(cs []api.Constraint) []model.Constraint {
	out := make([]model.Constraint, len(cs))
	for i, c := range cs {
		out[i] = model.Constraint{
			Name: c.Name, Terms: c.Terms, Constant: c.Constant,
			Kind: c.Kind, Priority: c.Priority,
		}
	}
	return out
}

// sweepConvergence 从全零起点对“基础+6 条新约束”迭代，记录每次残差与距深收敛解的位移。
func sweepConvergence(n int) (resids []float64, dists []float64, final [][4]float64) {
	cs := append(baseConstraints(), newConstraints()...)

	ref := api.NewLayout(nbox)
	for k := 0; k < 4096; k++ {
		sweepOnce(cs, ref.Vals)
	}
	final = boxVector(ref)

	l := api.NewLayout(nbox)
	for k := 0; k < n; k++ {
		sweepOnce(cs, l.Vals)
		resids = append(resids, maxResidual(cs, l.Vals))
		d, _ := maxBoxDisp(final, boxVector(l))
		dists = append(dists, d)
	}
	return
}

func main() {
	out := os.Args[1]

	normal := runSim(simConfig{name: "normal_late", arriveT: arriveLate})
	failSync := runSim(simConfig{name: "alignment_failure_sync", failure: true, arriveT: arriveLate, sync: true})
	failDefer := runSim(simConfig{name: "alignment_failure_deferred", failure: true, arriveT: arriveLate})
	early := runSim(simConfig{name: "normal_early", arriveT: arriveEarly})

	resids, dists, final := sweepConvergence(60)
	writeJSON(filepath.Join(out, "sweep.json"), map[string]any{
		"residuals":   resids,
		"distToFinal": dists,
		"finalLayout": final,
		"tauMs":       tau,
		"eps":         eps,
	})

	// 门控提交 × 迭代预算扫描：验证“拉长窗口/门控”对跳变的真实影响。
	gated := map[string]any{}
	for _, n := range []int{1, 2, 4, 8, 12, 16, 20, 24, 28, 32, 40} {
		r := runSim(simConfig{
			name:    fmt.Sprintf("gated_n%d", n),
			arriveT: arriveLate, gated: true, iters: n,
		})
		gated[fmt.Sprintf("n%d", n)] = r.Snaps
	}

	writeJSON(filepath.Join(out, "normal.json"), normal)
	writeJSON(filepath.Join(out, "failure_sync.json"), failSync)
	writeJSON(filepath.Join(out, "failure_deferred.json"), failDefer)
	writeJSON(filepath.Join(out, "early.json"), early)
	writeJSON(filepath.Join(out, "gated.json"), gated)

	summary(normal, "正常晚到场景（暴露窗口=0 次迭代）")
	summary(failSync, "对齐失败场景（提交前同步校验）")
	summary(failDefer, "对齐失败场景（不校验、延迟入队对照）")
	summary(early, "正常早到场景（对照：窗口=8 次迭代）")
}

func summary(r *simResult, title string) {
	fmt.Printf("==== %s / %s ====\n", title, r.Name)
	for _, s := range r.Snaps {
		if s.Frame < 11 || s.Frame > 16 {
			continue
		}
		names := ""
		for _, d := range s.Over3 {
			names += fmt.Sprintf("%s(%.1fpx) ", d.Name, d.D)
		}
		fmt.Printf("frame %2d resid=%9.3e maxDisp=%7.2f over3=[%s]\n",
			s.Frame, s.MaxResid, s.MaxDisp, names)
	}
}

func writeJSON(path string, v any) {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		panic(err)
	}
}
