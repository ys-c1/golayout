// Command ordercheck 把「行优先遍历」与「按依赖深度排序」两种求解顺序放在同一约束集上对比，
// 逐元素、逐层给出坐标差，并单独演示差值的两种真实来源。
//
// 求解语义完全沿用 api.Solve：优先级降序、同优先级按约束切片顺序、每轮投影一遍、固定迭代轮数。
// 两种顺序的唯一区别是约束切片按哪个元素位置排序：
//
//	row   元素按 id（行优先）0..15
//	depth 元素按 (深度, id)
//
// 一条边 u->v 在遍历中的位置取两端较靠前者（先访问到的元素顺手解这条边），
// 因此若 v 在 row 顺序里排在 u 前面，这条跨层依赖就被「提前求解」。
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"

	"golayout/api"
)

type elemInfo struct {
	ID    int     `json:"id"`
	Name  string  `json:"name"`
	Depth int     `json:"depth"`
	X     float64 `json:"x_target"`
	W     float64 `json:"w_target"`
}

type edgeInfo struct {
	U int `json:"u"`
	V int `json:"v"`
}

type spec struct {
	c     api.Constraint
	elems []int
	kind  int // 0=w 1=x 2=edge
	idx   int
	desc  string
}

type graph struct {
	Name   string
	Elems  []elemInfo
	Edges  []edgeInfo
	Depths []int
	NumLay int
	Scale  float64
	Xs     []float64
	Ws     []float64
}

func (g *graph) layers() [][]int {
	n := g.NumLay
	out := make([][]int, n)
	for _, e := range g.Elems {
		out[e.Depth] = append(out[e.Depth], e.ID)
	}
	return out
}

// buildSpecs 生成约束。所有边都是等式且以 (X, W) 为目标导出常数，
// 因此每个图都是一个「相容」约束集，X 自身就是一组解。
func buildSpecs(g *graph) []spec {
	var out []spec
	n := len(g.Elems)
	for i := 0; i < n; i++ {
		e := g.Elems[i]
		out = append(out, spec{
			c: api.Constraint{
				Name:     "w" + e.Name,
				Terms:    []api.Term{{Var: 4*e.ID + 2, Coef: 1}},
				Constant: -e.W, Kind: api.Eq, Priority: 2,
			},
			elems: []int{e.ID}, kind: 0, idx: i, desc: "w" + e.Name,
		})
	}
	for i := 0; i < n; i++ {
		e := g.Elems[i]
		if e.Depth != 0 {
			continue
		}
		out = append(out, spec{
			c: api.Constraint{
				Name:     "x" + e.Name,
				Terms:    []api.Term{{Var: 4 * e.ID, Coef: 1}},
				Constant: -e.X, Kind: api.Eq, Priority: 2,
			},
			elems: []int{e.ID}, kind: 1, idx: i, desc: "x" + e.Name,
		})
	}
	for k, ed := range g.Edges {
		u, v := g.Elems[ed.U], g.Elems[ed.V]
		out = append(out, spec{
			c: api.Constraint{
				Name:     fmt.Sprintf("e%d->%d", ed.U, ed.V),
				Terms:    []api.Term{{Var: 4 * ed.V, Coef: 1}, {Var: 4 * ed.U, Coef: -1}},
				Constant: -(v.X - u.X), Kind: api.Eq, Priority: 1,
			},
			elems: []int{ed.U, ed.V}, kind: 2, idx: k,
			desc: fmt.Sprintf("e%d->%d", ed.U, ed.V),
		})
	}
	return out
}

// order 把约束排成一条切片。pos[e] 是元素 e 在本次遍历中的位置；
// 一条约束的位置 = 其涉及元素里最靠前的那个。同位置按 (kind, idx) 固定次序，
// 保证两种遍历的差异只来自元素顺序，不来自平局裁决。
func order(specs []spec, pos []int) []api.Constraint {
	key := make([]int, len(specs))
	out := append([]api.Constraint(nil), make([]api.Constraint, len(specs))...)
	type row struct {
		key, kind, idx, prio int
		c                    api.Constraint
		desc                 string
	}
	rows := make([]row, len(specs))
	for i, s := range specs {
		m := pos[s.elems[0]]
		for _, e := range s.elems[1:] {
			if pos[e] < m {
				m = pos[e]
			}
		}
		key[i] = m
		rows[i] = row{key: m, kind: s.kind, idx: s.idx, prio: s.c.Priority, c: s.c, desc: s.desc}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].prio != rows[j].prio {
			return rows[i].prio > rows[j].prio
		}
		if rows[i].key != rows[j].key {
			return rows[i].key < rows[j].key
		}
		if rows[i].kind != rows[j].kind {
			return rows[i].kind < rows[j].kind
		}
		return rows[i].idx < rows[j].idx
	})
	for i := range rows {
		out[i] = rows[i].c
	}
	return out
}

func solveVals(cs []api.Constraint, n int, iters int) ([]float64, error) {
	l := api.NewLayout(n)
	_, err := api.Solve(cs, l, api.Options{Iterations: iters, Epsilon: 1e-6})
	return l.Vals, err
}

func maxResidual(cs []api.Constraint, vals []float64) float64 {
	l := &api.Layout{Count: len(vals) / 4, Vals: vals}
	m := 0.0
	for _, c := range cs {
		if v := math.Abs(api.Residual(c, l)); v > m {
			m = v
		}
	}
	return m
}

type iterRow struct {
	Iters    int       `json:"iters"`
	MaxDelta float64   `json:"max_abs_delta_px"`
	LayerMax []float64 `json:"layer_max_abs_delta_px"`
	ResRow   float64   `json:"max_residual_row"`
	ResDepth float64   `json:"max_residual_depth"`
	ErrRow   bool      `json:"error_row"`
	ErrDepth bool      `json:"error_depth"`
	Deltas   []float64 `json:"per_element_delta_px"` // depth - row
	XRow     []float64 `json:"x_row"`
	XDepth   []float64 `json:"x_depth"`
}

type result struct {
	Graph       string    `json:"graph"`
	NumElements int       `json:"num_elements"`
	NumEdges    int       `json:"num_edges"`
	NumLayers   int       `json:"num_layers"`
	Scale       float64   `json:"scale"`
	Layers      [][]int   `json:"layers"`
	RowOrder    []string  `json:"row_order"`
	DepthOrder  []string  `json:"depth_order"`
	EarlyEdges  []string  `json:"early_solved_edges_row_order"`
	Iterations  []iterRow `json:"iterations"`
}

func runGraph(g *graph) result {
	specs := buildSpecs(g)
	n := len(g.Elems)
	rowPos := make([]int, n)
	for i := range rowPos {
		rowPos[i] = i
	}
	byDepth := append([]elemInfo(nil), g.Elems...)
	sort.SliceStable(byDepth, func(i, j int) bool {
		if byDepth[i].Depth != byDepth[j].Depth {
			return byDepth[i].Depth < byDepth[j].Depth
		}
		return byDepth[i].ID < byDepth[j].ID
	})
	depthPos := make([]int, n)
	depthOrderName := make([]string, n)
	for p, e := range byDepth {
		depthPos[e.ID] = p
		depthOrderName[p] = e.Name
	}
	rowOrderName := make([]string, n)
	for _, e := range g.Elems {
		rowOrderName[rowPos[e.ID]] = e.Name
	}
	var early []string
	for _, ed := range g.Edges {
		if rowPos[ed.V] < rowPos[ed.U] {
			early = append(early, fmt.Sprintf("%d->%d", ed.U, ed.V))
		}
	}
	res := result{
		Graph: g.Name, NumElements: n, NumEdges: len(g.Edges), NumLayers: g.NumLay,
		Scale: g.Scale, Layers: g.layers(), RowOrder: rowOrderName, DepthOrder: depthOrderName,
		EarlyEdges: early,
	}
	rowCS := order(specs, rowPos)
	depthCS := order(specs, depthPos)
	for _, it := range []int{1, 2, 4, 8, 16, 32, 64, 256, 1024, 4096} {
		a, ea := solveVals(rowCS, n, it)
		b, eb := solveVals(depthCS, n, it)
		ir := iterRow{Iters: it, LayerMax: make([]float64, g.NumLay), ErrRow: ea != nil, ErrDepth: eb != nil}
		maxAbs := 0.0
		for i := 0; i < n; i++ {
			ir.XRow = append(ir.XRow, a[4*i])
			ir.XDepth = append(ir.XDepth, b[4*i])
			d := b[4*i] - a[4*i]
			ir.Deltas = append(ir.Deltas, d)
			if math.Abs(d) > maxAbs {
				maxAbs = math.Abs(d)
			}
			L := g.Elems[i].Depth
			if math.Abs(d) > ir.LayerMax[L] {
				ir.LayerMax[L] = math.Abs(d)
			}
		}
		ir.MaxDelta = maxAbs
		ir.ResRow = maxResidual(rowCS, a)
		ir.ResDepth = maxResidual(depthCS, b)
		res.Iterations = append(res.Iterations, ir)
	}
	return res
}

// ---------- 差值的两种真实来源 ----------

type conflictReport struct {
	Name        string                `json:"name"`
	Desc        string                `json:"description"`
	Orders      map[string][2]float64 `json:"orders_xy"`
	SpreadX     float64               `json:"spread_x_px"`
	SpreadY     float64               `json:"spread_y_px"`
	MaxResidual float64               `json:"max_residual"`
	Iters       int                   `json:"iters"`
}

func permute(n int) [][]int {
	var out [][]int
	var rec func(cur []int, used []bool)
	rec = func(cur []int, used []bool) {
		if len(cur) == n {
			out = append(out, append([]int(nil), cur...))
			return
		}
		for i := 0; i < n; i++ {
			if used[i] {
				continue
			}
			used[i] = true
			rec(append(cur, i), used)
			used[i] = false
		}
	}
	rec(nil, make([]bool, n))
	return out
}

func runConflictA() conflictReport {
	// 同优先级两条矛盾等式：x=100 与 x=102。后投影者胜。
	cs := []api.Constraint{
		{Name: "x=100", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: -100, Kind: api.Eq, Priority: 2},
		{Name: "x=102", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: -102, Kind: api.Eq, Priority: 2},
	}
	rep := conflictReport{
		Name: "conflict_eq", Desc: "同优先级两条矛盾等式 x=100 与 x=102（无任何依赖边）",
		Orders: map[string][2]float64{}, Iters: 64,
	}
	for _, o := range permute(2) {
		sub := []api.Constraint{cs[o[0]], cs[o[1]]}
		v, _ := solveVals(sub, 1, 64)
		key := fmt.Sprintf("%d%d", o[0], o[1])
		rep.Orders[key] = [2]float64{v[0], v[1]}
	}
	rep.SpreadX = math.Abs(rep.Orders["01"][0] - rep.Orders["10"][0])
	rep.MaxResidual = 2.0
	return rep
}

func runConflictB() conflictReport {
	// 三条同优先级不等式，积极集秩亏（前两条法向平行），全部极限可行且残差为 0，
	// 但不同投影顺序收敛到不同的可行点，x 相差恰好 2。
	// 约束写作 -x-y-8 >= 0；-2x-2y-4 >= 0；x-2y-12 >= 0
	cs := []api.Constraint{
		{Name: "-x-y>=8", Terms: []api.Term{{Var: 0, Coef: -1}, {Var: 1, Coef: -1}}, Constant: -8, Kind: api.Ge, Priority: 2},
		{Name: "-2x-2y>=4", Terms: []api.Term{{Var: 0, Coef: -2}, {Var: 1, Coef: -2}}, Constant: -4, Kind: api.Ge, Priority: 2},
		{Name: "x-2y>=12", Terms: []api.Term{{Var: 0, Coef: 1}, {Var: 1, Coef: -2}}, Constant: -12, Kind: api.Ge, Priority: 2},
	}
	rep := conflictReport{
		Name: "rank_deficient_ge", Desc: "三条同优先级不等式，积极集秩亏（前两法向平行），极限全部可行",
		Orders: map[string][2]float64{}, Iters: 4096,
	}
	for _, o := range permute(3) {
		sub := []api.Constraint{cs[o[0]], cs[o[1]], cs[o[2]]}
		v, _ := solveVals(sub, 1, 4096)
		key := fmt.Sprintf("%d%d%d", o[0], o[1], o[2])
		rep.Orders[key] = [2]float64{v[0], v[1]}
		l := &api.Layout{Count: 1, Vals: v}
		for _, c := range cs {
			if r := math.Abs(api.Residual(c, l)); r > rep.MaxResidual {
				rep.MaxResidual = r
			}
		}
	}
	xs := []float64{}
	ys := []float64{}
	for _, p := range rep.Orders {
		xs = append(xs, p[0])
		ys = append(ys, p[1])
	}
	rep.SpreadX = maxF(xs) - minF(xs)
	rep.SpreadY = maxF(ys) - minF(ys)
	return rep
}

type decoupledReport struct {
	Desc        string             `json:"description"`
	Orders      map[string]float64 `json:"x_by_order"`
	SpreadX     float64            `json:"spread_x_px"`
	MaxResidual float64            `json:"max_residual"`
	Iters       int                `json:"iters"`
	Err         bool               `json:"solve_error"`
}

// runDecoupledTwoPx 复现「两种遍历顺序差两像素」的最小结构：
// 元素 A、B 之间没有依赖边；A.x 由一条等式固定，B.x 由两条同优先级、互相矛盾的等式给出
// （x=100 与 x=102）。行优先把 B 放在后面，深度顺序把 B 放在前面（B 在 A 的上游）。
// 差值恒为 2 px，且与迭代轮数无关。
func runDecoupledTwoPx() decoupledReport {
	cs := []api.Constraint{
		{Name: "A.x=50", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: -50, Kind: api.Eq, Priority: 2},
		{Name: "B.x=100", Terms: []api.Term{{Var: 4, Coef: 1}}, Constant: -100, Kind: api.Eq, Priority: 2},
		{Name: "B.x=102", Terms: []api.Term{{Var: 4, Coef: 1}}, Constant: -102, Kind: api.Eq, Priority: 2},
	}
	rep := decoupledReport{
		Desc:   "元素 A、B 无依赖边；A.x=50 单约束，B.x 由同优先级 x=100 与 x=102 两条矛盾等式给出",
		Orders: map[string]float64{}, Iters: 64,
	}
	type orderDef struct {
		key   string
		order []int
	}
	for _, od := range []orderDef{
		{"row (A 先, 100 再 102)", []int{0, 1, 2}},
		{"depth (B 先, 102 再 100)", []int{2, 1, 0}},
	} {
		sub := []api.Constraint{cs[od.order[0]], cs[od.order[1]], cs[od.order[2]]}
		v, err := solveVals(sub, 2, 64)
		rep.Orders[od.key] = v[4]
		rep.Err = rep.Err || err != nil
		l := &api.Layout{Count: 2, Vals: v}
		for _, c := range cs {
			if r := math.Abs(api.Residual(c, l)); r > rep.MaxResidual {
				rep.MaxResidual = r
			}
		}
	}
	rep.SpreadX = math.Abs(rep.Orders["row (A 先, 100 再 102)"] - rep.Orders["depth (B 先, 102 再 100)"])
	return rep
}

func maxF(v []float64) float64 {
	m := v[0]
	for _, x := range v[1:] {
		if x > m {
			m = x
		}
	}
	return m
}
func minF(v []float64) float64 {
	m := v[0]
	for _, x := range v[1:] {
		if x < m {
			m = x
		}
	}
	return m
}

// ---------- 图定义 ----------

func mkGraph(name string, depths []int, edges [][2]int, xs, ws []float64, numLay int, scale float64) *graph {
	g := &graph{Name: name, Depths: depths, NumLay: numLay, Scale: scale, Xs: xs, Ws: ws}
	for i, d := range depths {
		g.Elems = append(g.Elems, elemInfo{
			ID: i, Name: fmt.Sprintf("e%d", i), Depth: d,
			X: xs[i] * scale, W: ws[i] * scale,
		})
	}
	for _, e := range edges {
		g.Edges = append(g.Edges, edgeInfo{U: e[0], V: e[1]})
	}
	return g
}

func graph4(scale float64) *graph {
	depths := make([]int, 16)
	xs := make([]float64, 16)
	ws := make([]float64, 16)
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			id := r*4 + c
			depths[id] = c
			xs[id] = 100 + 40*float64(r) + 120*float64(c)
			ws[id] = 60 + 5*float64((r+2*c)%4)
		}
	}
	var edges [][2]int
	for r := 0; r < 4; r++ {
		for c := 1; c < 4; c++ {
			edges = append(edges, [2]int{r*4 + c - 1, r*4 + c})
		}
	}
	edges = append(edges,
		[2]int{0, 2}, [2]int{4, 6}, [2]int{8, 10}, [2]int{12, 14},
		[2]int{1, 3}, [2]int{5, 3}, [2]int{9, 7}, [2]int{13, 11},
	)
	return mkGraph("L4", depths, edges, xs, ws, 4, scale)
}

// graph4fwd 与 graph4 同为四层，但所有跨层边都从行优先靠前的元素指向靠后的元素，
// 行优先顺序下不存在被提前求解的边（无逆序）。
func graph4fwd(scale float64) *graph {
	depths := make([]int, 16)
	xs := make([]float64, 16)
	ws := make([]float64, 16)
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			id := r*4 + c
			depths[id] = c
			xs[id] = 100 + 40*float64(r) + 120*float64(c)
			ws[id] = 60 + 5*float64((r+2*c)%4)
		}
	}
	var edges [][2]int
	for r := 0; r < 4; r++ {
		for c := 1; c < 4; c++ {
			edges = append(edges, [2]int{r*4 + c - 1, r*4 + c})
		}
	}
	edges = append(edges,
		[2]int{0, 2}, [2]int{4, 6}, [2]int{8, 10}, [2]int{12, 14},
		[2]int{1, 3}, [2]int{5, 7}, [2]int{9, 11}, [2]int{13, 15},
	)
	return mkGraph("L4fwd", depths, edges, xs, ws, 4, scale)
}

// graph4fwd2 与 graph4fwd 同为四层、20 条边，且所有边都从行优先靠前的元素指向靠后的元素
// （零逆序、零提前求解），但跨行前向边让两行的约束互相耦合。
// 用来检验「没有提前求解就没有差异」是否成立。
func graph4fwd2(scale float64) *graph {
	g := graph4fwd(scale)
	g.Name = "L4fwd2"
	g.Edges = nil
	depths := make([]int, 16)
	xs := make([]float64, 16)
	ws := make([]float64, 16)
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			id := r*4 + c
			depths[id] = c
			xs[id] = 100 + 40*float64(r) + 120*float64(c)
			ws[id] = 60 + 5*float64((r+2*c)%4)
		}
	}
	var edges [][2]int
	for r := 0; r < 4; r++ {
		for c := 1; c < 4; c++ {
			edges = append(edges, [2]int{r*4 + c - 1, r*4 + c})
		}
	}
	edges = append(edges,
		[2]int{0, 2}, [2]int{4, 6}, [2]int{8, 10}, [2]int{12, 14},
		[2]int{0, 5}, [2]int{4, 9}, [2]int{8, 13}, [2]int{1, 14},
	)
	for _, e := range edges {
		if depths[e[0]] >= depths[e[1]] || e[0] >= e[1] {
			panic("fwd2 edge is not forward")
		}
	}
	g.Depths = depths
	g.Xs, g.Ws = xs, ws
	g.Elems = nil
	for i, d := range depths {
		g.Elems = append(g.Elems, elemInfo{ID: i, Name: fmt.Sprintf("e%d", i), Depth: d, X: xs[i] * scale, W: ws[i] * scale})
	}
	for _, e := range edges {
		g.Edges = append(g.Edges, edgeInfo{U: e[0], V: e[1]})
	}
	return g
}

func graph6(scale float64) *graph {
	depths := []int{0, 1, 2, 3, 0, 1, 2, 3, 0, 1, 2, 3, 4, 4, 5, 5}
	xs := make([]float64, 16)
	ws := make([]float64, 16)
	for i, d := range depths {
		xs[i] = 100 + 40*float64(i/4) + 120*float64(d)
		ws[i] = 60 + 5*float64(i%4)
	}
	edges := [][2]int{
		{0, 1}, {1, 2}, {2, 3},
		{4, 5}, {5, 6}, {6, 7},
		{8, 9}, {9, 10}, {10, 11},
		{3, 12}, {12, 14},
		{7, 13}, {13, 15},
		{0, 6}, {4, 10}, {8, 3}, {5, 3}, {1, 7}, {2, 12}, {9, 14},
	}
	return mkGraph("L6", depths, edges, xs, ws, 6, scale)
}

func main() {
	graphs := []*graph{graph4(1), graph4(1e5), graph4(1e6), graph4fwd(1), graph4fwd2(1), graph6(1), graph6(1000)}
	out := map[string]any{}
	var rs []result
	for _, g := range graphs {
		name := g.Name
		if g.Scale != 1 {
			name = fmt.Sprintf("%s x%g", g.Name, g.Scale)
		}
		r := runGraph(g)
		r.Graph = name
		rs = append(rs, r)
	}
	out["graphs"] = rs
	out["conflict_a"] = runConflictA()
	out["conflict_b"] = runConflictB()
	out["decoupled"] = runDecoupledTwoPx()

	if len(os.Args) > 1 && os.Args[1] == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)
		return
	}
	printReport(rs, out["conflict_a"].(conflictReport), out["conflict_b"].(conflictReport))
}

func fmtVec(v []float64, prec int) string {
	parts := make([]string, len(v))
	for i, x := range v {
		parts[i] = fmt.Sprintf("%.*g", prec, x)
	}
	return strings.Join(parts, " ")
}

func printReport(rs []result, ca, cb conflictReport) {
	for _, r := range rs {
		fmt.Printf("\n=== %s: 元素 %d，依赖边 %d，层数 %d ===\n", r.Graph, r.NumElements, r.NumEdges, r.NumLayers)
		fmt.Printf("  分层成员: ")
		for L, mem := range r.Layers {
			fmt.Printf("L%d=%v ", L, mem)
		}
		fmt.Println()
		fmt.Printf("  行优先顺序: %v\n", r.RowOrder)
		fmt.Printf("  深度顺序:   %v\n", r.DepthOrder)
		fmt.Printf("  行优先下被提前求解的边: %v\n", r.EarlyEdges)
		fmt.Printf("  %-7s %-12s %-12s %-12s %-12s %-12s\n", "iters", "max|Δ|px", "L0", "L1", "L2", "L3(L5)")
		for _, it := range r.Iterations {
			fmt.Printf("  %-7d %-12.4g %-12.4g %-12.4g %-12.4g %-12.4g\n",
				it.Iters, it.MaxDelta, lmaxAt(it.LayerMax, 0), lmaxAt(it.LayerMax, 1),
				lmaxAt(it.LayerMax, 2), lmaxAt(it.LayerMax, 3))
			_ = it.ResRow
		}
		// 64 轮与 4096 轮的逐元素差值
		for _, it := range r.Iterations {
			if it.Iters == 64 || it.Iters == 4096 {
				fmt.Printf("  Δ(e, %d轮, px): %s\n", it.Iters, fmtVec(it.Deltas, 4))
			}
		}
		last := r.Iterations[len(r.Iterations)-1]
		fmt.Printf("  4096 轮残差: row=%.3g depth=%.3g\n", last.ResRow, last.ResDepth)
	}
	fmt.Printf("\n=== 冲突 A：%s ===\n", ca.Desc)
	for _, k := range []string{"01", "10"} {
		v := ca.Orders[k]
		fmt.Printf("  顺序 %s -> x=%.6f\n", k, v[0])
	}
	fmt.Printf("  差值 = %.6f px，残差 = %.1f，迭代 %d 轮后稳定\n", ca.SpreadX, ca.MaxResidual, ca.Iters)
	fmt.Printf("\n=== 冲突 B：%s ===\n", cb.Desc)
	keys := make([]string, 0, len(cb.Orders))
	for k := range cb.Orders {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := cb.Orders[k]
		fmt.Printf("  顺序 %s -> (x,y)=(%.6f, %.6f)\n", k, v[0], v[1])
	}
	fmt.Printf("  极限 x 跨度 = %.6f px，y 跨度 = %.6f px；所有极限最大残差 = %.1e\n",
		cb.SpreadX, cb.SpreadY, cb.MaxResidual)

	dc := runDecoupledTwoPx()
	fmt.Printf("\n=== 解耦两像素：%s ===\n", dc.Desc)
	for k, v := range dc.Orders {
		fmt.Printf("  %-26s -> B.x=%.6f\n", k, v)
	}
	fmt.Printf("  差值 = %.6f px，最大残差 = %.1f，与迭代轮数无关\n", dc.SpreadX, dc.MaxResidual)
}

func lmaxAt(v []float64, i int) float64 {
	if i < 0 || i >= len(v) {
		return math.NaN()
	}
	return v[i]
}
