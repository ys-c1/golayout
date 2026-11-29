package api

import (
	"fmt"
	"math"
	"testing"
)

// 位移实验场景：16 个元素，两块 A（元素 0..7）B（元素 8..15），每块 2 行 x 4 列。
// 元素 i 的变量：x=4i, y=4i+1, w=4i+2, h=4i+3。
// 布局 A：第 0 行 (20,20)，第 1 行 (20,72)；布局 B：第 0 行 (420,220)，第 1 行 (420,272)；
// w=80，h=40，水平间距 10，垂直间距 12。
//
// 约束图：元素是节点，同一条约束同时涉及两个元素的变量时连边。
//   A 块：每元素被 w、h 钉住；两行各有一条 ax 把行首 x 定死；第 0 行每列 ay 定 y；
//   lx 在本行内横向串联；ly 把第 0 行同列的 y、h 送到第 1 行。
//   B 块同构。两块之间没有任何约束，故约束图恰有两个连通块 {A0..A7}、{B0..B7}。
//
// 求解协议：api.Solve 每层 64 次投影、共 64 轮（DefaultOptions）。这个迭代顺序下
// 默认 64 轮残差只降到 0.59（远大于 1e-6），场景本身并不冲突，只是没收敛。
// 因此“改动前”与“改动后的精确解”都用 4096 轮求出（残差 1e-12，机器精度），
// “实测位移”则用默认 64 轮复算；两者之差就是逐组记录的位移像素误差。

const testIter = 4096

// 默认协议轮数，等于 DefaultOptions().Iterations。
const defaultIter = 64

type chg struct {
	name string
	val  float64
}

type group struct {
	id      int
	title   string
	changes []chg
}

func groups() []group {
	return []group{
		{1, "A 块锚点与行间距", []chg{
			{"ax.A.0", -30}, {"ay.A.0", -24}, {"lx.A.0.3", -16},
		}},
		{2, "A 跨行间距、B 宽度、B 行锚点", []chg{
			{"lx.A.1.3", -18}, {"w.B.1.2", -110}, {"ay.B.0", -246},
		}},
		{3, "B 块链式间距", []chg{
			{"lx.B.0.2", -22}, {"lx.B.0.3", -24}, {"ly.B.2", -30},
		}},
		{4, "组 1 改动量放大 2 倍", []chg{
			{"ax.A.0", -40}, {"ay.A.0", -28}, {"lx.A.0.3", -22},
		}},
	}
}

func sceneBuild(changes []chg) []Constraint {
	cs := make([]Constraint, 0, 40)
	add := func(name string, constant float64, terms ...Term) {
		for _, c := range changes {
			if c.name == name {
				constant = c.val
				break
			}
		}
		cs = append(cs, Constraint{Name: name, Terms: terms, Constant: constant, Kind: Eq, Priority: 2})
	}
	for g := 0; g < 2; g++ {
		base := g * 8
		ox, oy := 20.0, 20.0
		blk := "A"
		if g == 1 {
			ox, oy, blk = 420.0, 220.0, "B"
		}
		v := func(e, k int) int { return (base+e)*4 + k }
		for r := 0; r < 2; r++ {
			for c := 0; c < 4; c++ {
				e := r*4 + c
				add(fmt.Sprintf("w.%s.%d.%d", blk, r, c), -80, Term{Var: v(e, 2), Coef: 1})
				add(fmt.Sprintf("h.%s.%d.%d", blk, r, c), -40, Term{Var: v(e, 3), Coef: 1})
			}
		}
		add(fmt.Sprintf("ax.%s.0", blk), -ox, Term{Var: v(0, 0), Coef: 1})
		add(fmt.Sprintf("ax.%s.1", blk), -ox, Term{Var: v(4, 0), Coef: 1})
		for c := 0; c < 4; c++ {
			add(fmt.Sprintf("ay.%s.%d", blk, c), -oy, Term{Var: v(c, 1), Coef: 1})
		}
		for r := 0; r < 2; r++ {
			for c := 1; c < 4; c++ {
				e := r*4 + c
				p := e - 1
				add(fmt.Sprintf("lx.%s.%d.%d", blk, r, c), -10,
					Term{Var: v(e, 0), Coef: 1},
					Term{Var: v(p, 0), Coef: -1},
					Term{Var: v(p, 2), Coef: -1})
			}
		}
		for c := 0; c < 4; c++ {
			add(fmt.Sprintf("ly.%s.%d", blk, c), -12,
				Term{Var: v(4+c, 1), Coef: 1},
				Term{Var: v(c, 1), Coef: -1},
				Term{Var: v(c, 3), Coef: -1})
		}
	}
	return cs
}

func sceneSolve(t *testing.T, changes []chg, iters int) *Layout {
	t.Helper()
	l := NewLayout(16)
	// 未收敛时 Solve 返回 ErrConflict，但布局里是本次迭代的结果，位移测量照常使用。
	_, _ = Solve(sceneBuild(changes), l, Options{Iterations: iters, Epsilon: 1e-9})
	return l
}

// settle 把改动后的场景解到机器精度，作为“改动后的精确解”。
func settle(t *testing.T, changes []chg) *Layout {
	t.Helper()
	l := sceneSolve(t, changes, testIter)
	if r := maxResidual(sceneBuild(changes), l); r > 1e-9 {
		t.Fatalf("精确解残差 %v 过大", r)
	}
	return l
}

func maxResidual(cs []Constraint, l *Layout) float64 {
	m := 0.0
	for _, c := range cs {
		if v := math.Abs(Residual(c, l)); v > m {
			m = v
		}
	}
	return m
}

func elemName(i int) string {
	if i < 8 {
		return fmt.Sprintf("A%d", i)
	}
	return fmt.Sprintf("B%d", i-8)
}

// disp 返回元素 i 的坐标位移（x 方向、y 方向分开记）。
func disp(a, b *Layout, i int) (dx, dy float64) {
	return b.Vals[i*4] - a.Vals[i*4], b.Vals[i*4+1] - a.Vals[i*4+1]
}

func constraintIndex(t *testing.T, cs []Constraint, name string) int {
	t.Helper()
	for i := range cs {
		if cs[i].Name == name {
			return i
		}
	}
	t.Fatalf("约束 %s 不存在", name)
	return -1
}

// 约束图连通块（元素为节点，同一条约束涉及的元素两两连边）。
func constraintComponents(cs []Constraint, nElems int) [][]int {
	parent := make([]int, nElems)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(a int) int {
		for parent[a] != a {
			parent[a] = parent[parent[a]]
			a = parent[a]
		}
		return a
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[rb] = ra
		}
	}
	for _, c := range cs {
		first := -1
		for _, tm := range c.Terms {
			e := tm.Var / 4
			if first < 0 {
				first = e
			} else {
				union(first, e)
			}
		}
	}
	groups := map[int][]int{}
	for i := 0; i < nElems; i++ {
		r := find(i)
		groups[r] = append(groups[r], i)
	}
	out := make([][]int, 0, len(groups))
	for _, g := range groups {
		out = append(out, g)
	}
	return out
}

// 与改动约束相连通的元素集合。
func connectedTo(cs []Constraint, changedIdx []int, n int) map[int]bool {
	elemAdj := map[int]map[int]bool{}
	link := func(a, b int) {
		if elemAdj[a] == nil {
			elemAdj[a] = map[int]bool{}
		}
		if elemAdj[b] == nil {
			elemAdj[b] = map[int]bool{}
		}
		elemAdj[a][b] = true
		elemAdj[b][a] = true
	}
	for _, c := range cs {
		seen := map[int]bool{}
		for _, tm := range c.Terms {
			seen[tm.Var/4] = true
		}
		es := make([]int, 0, len(seen))
		for e := range seen {
			es = append(es, e)
		}
		for i := 0; i < len(es); i++ {
			for j := i + 1; j < len(es); j++ {
				link(es[i], es[j])
			}
		}
	}
	seen := map[int]bool{}
	stack := []int{}
	for _, ci := range changedIdx {
		for _, tm := range cs[ci].Terms {
			e := tm.Var / 4
			if !seen[e] {
				seen[e] = true
				stack = append(stack, e)
			}
		}
	}
	for len(stack) > 0 {
		e := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for w := range elemAdj[e] {
			if !seen[w] {
				seen[w] = true
				stack = append(stack, w)
			}
		}
	}
	out := map[int]bool{}
	for i := 0; i < n; i++ {
		if seen[i] {
			out[i] = true
		}
	}
	return out
}

// 四组改动的精确位移集合（只列有位移的元素；其余元素位移为零）。
// 数值由约束链直接解出，例如组 1：A0.x=30；A1.x=A0.x+w0+10=120；A3.x=A2.x+w2+16=306；
// A4.y=A0.y+h0+12=76。
var exactSets = map[int]map[string][2]float64{
	1: {
		"A0": {10, 4}, "A1": {10, 0}, "A2": {10, 0}, "A3": {16, 0},
		"A4": {0, 4},
	},
	2: {
		"A7": {8, 0},
		"B0": {0, 26}, "B4": {0, 26}, "B7": {30, 0},
	},
	3: {
		"B2": {12, 0}, "B3": {26, 0}, "B6": {0, 18},
	},
	4: {
		"A0": {20, 8}, "A1": {20, 0}, "A2": {20, 0}, "A3": {32, 0},
		"A4": {0, 8},
	},
}

// 各组默认 64 轮实测位移与精确位移的最大逐坐标偏差（像素）。
// 偏差来自默认协议的收敛程度（基线残差 0.593497），不是模型误差。
var measuredErrors = map[int]float64{1: 0.051998, 2: 0.056925, 3: 0.066373, 4: 0.103996}

// 本文的位移集合是精确解意义下的。默认 64 轮未收敛，实测会在“精确位移为零”的元素上
// 留下非零残差；这些元素正是题目要求写出的漏算项，按下表逐组列出（单位：像素）。
var measuredLeaks = map[int]map[string][2]float64{
	2: {
		"A4": {-0.003546096, 0}, "A5": {-0.009745638, 0}, "A6": {-0.013789483, 0},
		"B5": {-0.036546142, 0}, "B6": {-0.051710561, 0},
	},
	3: {
		"B0": {-0.015504981, 0}, "B1": {-0.042611910, 0},
	},
}

// 各组中位移最大的元素及其像素数（横纵分别记，另给欧氏长度作参考）。
// 四组的最大位移都只有横向分量，纵向为 0。
var maxMovers = map[int]struct {
	elem   string
	dx, dy float64
	l2     float64
}{
	1: {"A3", 16, 0, 16},
	2: {"B7", 30, 0, 30},
	3: {"B3", 26, 0, 26},
	4: {"A3", 32, 0, 32},
}

func TestConstraintGraphComponents(t *testing.T) {
	cs := sceneBuild(nil)
	comps := constraintComponents(cs, 16)
	if len(comps) != 2 {
		t.Fatalf("约束图应有 2 个连通块，实得 %d: %v", len(comps), comps)
	}
	for _, c := range comps {
		if len(c) != 8 {
			t.Fatalf("每块应恰有 8 个元素，实得 %v", c)
		}
		for _, e := range c {
			if (e < 8) != (c[0] < 8) {
				t.Fatalf("连通块混入两块元素: %v", c)
			}
		}
	}
	if !(comps[0][0] < 8 || comps[1][0] < 8) {
		t.Fatalf("缺少 A 块连通块: %v", comps)
	}
}

// 只改与元素无关联通的约束时，位移为零。
func TestOutsideComponentDisplacementZero(t *testing.T) {
	ref := settle(t, nil)
	cs := sceneBuild(nil)
	for _, g := range groups() {
		idx := make([]int, 0, len(g.changes))
		for _, c := range g.changes {
			idx = append(idx, constraintIndex(t, cs, c.name))
		}
		conn := connectedTo(cs, idx, 16)
		got := settle(t, g.changes)
		for i := 0; i < 16; i++ {
			if conn[i] {
				continue
			}
			dx, dy := disp(ref, got, i)
			if dx != 0 || dy != 0 {
				t.Fatalf("组%d %s 与改动约束不连通，位移应为 0，实得 (%v,%v)", g.id, elemName(i), dx, dy)
			}
		}
	}
}

// 位移非零蕴含元素与改动约束连通；反之不成立：连通的元素若被未改动的锚点/尺寸屏蔽，
// 位移仍为零。遮罩清单逐组登记这些元素的屏蔽原因，防止把零位移误当成不连通。
func TestMovedImpliesConnected(t *testing.T) {
	ref := settle(t, nil)
	cs := sceneBuild(nil)
	shielded := map[int]map[string]string{
		1: {
			"A5": "x 由 A4.x+w4+10 定，A4.x 锚死、w4 未变；y 由 ay.A.1 定",
			"A6": "x 由 A5.x 链出；y 由 ay.A.2 定",
			"A7": "x 由 A6.x 链出；y 由 ay.A.3 定",
		},
		2: {
			"A0": "x 由 ax.A.0 锚死；y 由 ay.A.0 定",
			"A1": "x 由 A0.x+w0+10 定，A0.x、w0 未变；y 由 ay.A.1 定",
			"A2": "x 由 A1.x+w1+10 定；y 由 ay.A.2 定",
			"A3": "x 由 A2.x+w2+10 定；y 由 ay.A.3 定",
			"A4": "x 由 ax.A.1 锚死；y 由 ly.A.0 定，A0.y、h0 未变",
			"A5": "x 由 A4.x+w4+10 定；y 由 ay.A.1 定",
			"A6": "x 由 A5.x+w5+10 定；y 由 ay.A.2 定",
			"B1": "x 由 B0.x+w0+10 定，B0.x 未变；y 由 ay.B.1 定",
			"B2": "x 由 B1.x 链出；y 由 ay.B.2 定",
			"B3": "x 由 B2.x 链出；y 由 ay.B.3 定",
			"B5": "x 由 B4.x+w4+10 定；y 由 ly.B.1 定，B1.y 未变",
			"B6": "x 由 B5.x 链出；y 由 ay.B.2 定",
		},
		3: {
			"B0": "x、y 分别由 ax.B.0、ay.B.0 锚死",
			"B1": "x 由 B0.x+w0+10 定，B0.x 未变；y 由 ay.B.1 定",
			"B4": "x 同 B0；y 由 ly.B.0 定，B0.y 未变",
			"B5": "x 同 B1；y 由 ly.B.1 定",
			"B7": "x 由 B6.x+w6+10 定，w6 未变；y 由 ay.B.3 定",
		},
		4: {
			"A5": "x 由 A4.x+w4+10 定；y 由 ay.A.1 定",
			"A6": "x 由 A5.x 链出；y 由 ay.A.2 定",
			"A7": "x 由 A6.x 链出；y 由 ay.A.3 定",
		},
	}
	for _, g := range groups() {
		idx := make([]int, 0, len(g.changes))
		for _, c := range g.changes {
			idx = append(idx, constraintIndex(t, cs, c.name))
		}
		conn := connectedTo(cs, idx, 16)
		got := settle(t, g.changes)
		// 显式校验“反方向不成立”：每块连通块里登记过的屏蔽元素确实零位移、未登记的元素有位移。
		shieldList := shielded[g.id]
		checked := 0
		for i := 0; i < 16; i++ {
			name := elemName(i)
			dx, dy := disp(ref, got, i)
			isMoved := math.Abs(dx) > 1e-9 || math.Abs(dy) > 1e-9
			if isMoved && !conn[i] {
				t.Fatalf("组%d %s 有位移 (%v,%v) 却不连通", g.id, name, dx, dy)
			}
			if !isMoved && conn[i] {
				if _, ok := shieldList[name]; !ok {
					t.Fatalf("组%d %s 连通且无位移，预期位移非零（未登记屏蔽原因）", g.id, name)
				}
				checked++
			}
		}
		if checked != len(shieldList) {
			t.Fatalf("组%d 登记了 %d 个屏蔽元素，实测只有 %d 个零位移", g.id, len(shieldList), checked)
		}
	}
}

// 四组位移集合与逐元素数值，横纵分列。
func TestDisplacementSets(t *testing.T) {
	ref := settle(t, nil)
	for _, g := range groups() {
		got := settle(t, g.changes)
		want := exactSets[g.id]
		for i := 0; i < 16; i++ {
			name := elemName(i)
			dx, dy := disp(ref, got, i)
			if w, ok := want[name]; ok {
				if math.Abs(dx-w[0]) > 1e-6 || math.Abs(dy-w[1]) > 1e-6 {
					t.Fatalf("组%d %s: 得 (%v,%v) 期望 (%v,%v)", g.id, name, dx, dy, w[0], w[1])
				}
			} else if math.Abs(dx) > 1e-9 || math.Abs(dy) > 1e-9 {
				t.Fatalf("组%d %s: 位移应为 0，实得 (%v,%v)", g.id, name, dx, dy)
			}
		}
	}
}

// 实测（默认 64 轮）与精确位移的偏差，逐组一个像素数。
func TestMeasuredDisplacementError(t *testing.T) {
	refExact := settle(t, nil)
	refDefault := sceneSolve(t, nil, defaultIter)
	if r := maxResidual(sceneBuild(nil), refDefault); math.Abs(r-0.5934971803344666) > 1e-9 {
		t.Fatalf("默认协议基线残差应约 0.5935，实为 %v", r)
	}
	for _, g := range groups() {
		exact := settle(t, g.changes)
		meas := sceneSolve(t, g.changes, defaultIter)
		maxErr := 0.0
		for i := 0; i < 16; i++ {
			px, py := disp(refExact, exact, i)
			mx, my := disp(refDefault, meas, i)
			maxErr = math.Max(maxErr, math.Max(math.Abs(px-mx), math.Abs(py-my)))
		}
		if math.Abs(maxErr-measuredErrors[g.id]) > 1e-6 {
			t.Fatalf("组%d 实测误差 %v，记录值 %v", g.id, maxErr, measuredErrors[g.id])
		}
	}
}

// 漏算项：精确位移为零但默认 64 轮实测非零的元素，名字与像素差逐组核对。
func TestMeasuredLeaks(t *testing.T) {
	refExact := settle(t, nil)
	refDefault := sceneSolve(t, nil, defaultIter)
	for _, g := range groups() {
		exact := settle(t, g.changes)
		meas := sceneSolve(t, g.changes, defaultIter)
		want := measuredLeaks[g.id]
		for i := 0; i < 16; i++ {
			name := elemName(i)
			px, py := disp(refExact, exact, i)
			mx, my := disp(refDefault, meas, i)
			exactZero := math.Abs(px) < 1e-9 && math.Abs(py) < 1e-9
			w, listed := want[name]
			if exactZero && (math.Abs(mx) > 1e-9 || math.Abs(my) > 1e-9) {
				if !listed {
					t.Fatalf("组%d 漏算项 %s 未登记：实测 (%v,%v)", g.id, name, mx, my)
				}
				if math.Abs(mx-w[0]) > 1e-6 || math.Abs(my-w[1]) > 1e-6 {
					t.Fatalf("组%d 漏算项 %s：实测 (%v,%v) 记录 (%v,%v)", g.id, name, mx, my, w[0], w[1])
				}
			} else if listed {
				t.Fatalf("组%d %s 登记为漏算项，实测却为 (%v,%v)", g.id, name, mx, my)
			}
		}
	}
}

// 各组位移最大的元素与其像素数。
func TestMaxMover(t *testing.T) {
	ref := settle(t, nil)
	for _, g := range groups() {
		got := settle(t, g.changes)
		best, bestL2 := -1, -1.0
		for i := 0; i < 16; i++ {
			dx, dy := disp(ref, got, i)
			if l2 := math.Hypot(dx, dy); l2 > bestL2 {
				best, bestL2 = i, l2
			}
		}
		w := maxMovers[g.id]
		if elemName(best) != w.elem {
			t.Fatalf("组%d 最大位移元素应为 %s，实为 %s", g.id, w.elem, elemName(best))
		}
		dx, dy := disp(ref, got, best)
		if math.Abs(dx-w.dx) > 1e-6 || math.Abs(dy-w.dy) > 1e-6 || math.Abs(bestL2-w.l2) > 1e-6 {
			t.Fatalf("组%d %s 最大位移 (%v,%v;|d|=%v) 记录 (%v,%v;|d|=%v)",
				g.id, w.elem, dx, dy, bestL2, w.dx, w.dy, w.l2)
		}
	}
}

// 位移随改动约束的系数大小增长：把 A0 的宽度方程写成 c*w0-80=0，则 w0=80/c，
// 下游 A1..A3 的 x 位移为 80/c-80；c 从 1 增到 4，位移从 0 增到 -60 像素。
func TestDisplacementGrowsWithCoefficient(t *testing.T) {
	ref := settle(t, nil)
	base := sceneBuild(nil)
	shifts := []float64{}
	for _, c := range []float64{1.0, 1.25, 1.5, 2.0, 4.0} {
		cs := make([]Constraint, len(base))
		copy(cs, base)
		for i := range cs {
			if cs[i].Name == "w.A.0.0" {
				cs[i].Terms[0].Coef = c
			}
		}
		l := NewLayout(16)
		if _, err := Solve(cs, l, Options{Iterations: testIter, Epsilon: 1e-9}); err != nil {
			t.Fatal(err)
		}
		if w0 := l.Vals[2]; math.Abs(w0-80/c) > 1e-6 {
			t.Fatalf("c=%.2f: w0=%.6f 期望 %.6f", c, w0, 80/c)
		}
		for _, e := range []int{1, 2, 3} {
			dx, dy := disp(ref, l, e)
			if math.Abs(dx-(80/c-80)) > 1e-6 || dy != 0 {
				t.Fatalf("c=%.2f: %s 位移 (%.6f,%.6f) 期望 (%.6f,0)", c, elemName(e), dx, dy, 80/c-80)
			}
		}
		shifts = append(shifts, 80/c-80)
	}
	// 单调性：c 越大，位移绝对值越大。
	for i := 1; i < len(shifts); i++ {
		if math.Abs(shifts[i]) <= math.Abs(shifts[i-1]) {
			t.Fatalf("位移未随系数增长: %v", shifts)
		}
	}
}
