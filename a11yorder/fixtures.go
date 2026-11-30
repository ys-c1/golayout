package a11yorder

import (
	"fmt"
	"sort"

	"golayout/api"
)

// TileSpec 是跨格元素的左上角与跨度。
type TileSpec struct {
	Name       string
	R0, C0     int
	Rows, Cols int
}

// SingleSpec 是 1×1 元素的左上角。
type SingleSpec struct {
	Name string
	R0   int
	C0   int
}

// NewGroup 按规格搭配表并写入创建次序。
func NewGroup(name string, rows, cols int, tiles []TileSpec, singles []SingleSpec, creation []string) *Group {
	g := &Group{Name: name, Rows: rows, Cols: cols, CellW: 100, CellH: 60}
	for _, t := range tiles {
		g.Items = append(g.Items, Item{Name: t.Name, R0: t.R0, C0: t.C0, Rows: t.Rows, Cols: t.Cols})
	}
	for _, s := range singles {
		g.Items = append(g.Items, Item{Name: s.Name, R0: s.R0, C0: s.C0, Rows: 1, Cols: 1})
	}
	rank := map[string]int{}
	for p, nm := range creation {
		if _, dup := rank[nm]; dup {
			panic(fmt.Sprintf("%s: 创建次序重复 %s", name, nm))
		}
		rank[nm] = p
	}
	seen := map[string]bool{}
	for i := range g.Items {
		r, ok := rank[g.Items[i].Name]
		if !ok {
			panic(fmt.Sprintf("%s: 创建次序缺少 %s", name, g.Items[i].Name))
		}
		seen[g.Items[i].Name] = true
		g.Items[i].Creation = r
	}
	if len(seen) != len(g.Items) {
		panic(fmt.Sprintf("%s: 创建次序多出元素", name))
	}
	return g
}

// FourGroups 返回报告使用的四组配表。四组都遵守同一条约束：每一行里
// 1×1 按钮的创建次序与它们的列序一致，因此平铺朗读的任何错读都只可能
// 来自跨行元素的位置。
//
//   - G1（6 元素）：唯一跨行元素 A（2×2）最先创建，创建次序恰为视觉顺序，
//     平铺朗读 0 对错读——两序一致的对照；
//   - G2（11 元素）：A（2×2）最后创建，A 被读到最后；
//   - G3（12 元素）：A（2×2）与 B（2×3，跨 3 条边界）都排在创建序末尾；
//   - G4（14 元素）：A（2×3）与 B（3×2）各跨 3 条边界，且都创建在最后。
func FourGroups() []*Group {
	g1 := NewGroup("G1", 3, 3,
		[]TileSpec{{Name: "A", R0: 0, C0: 0, Rows: 2, Cols: 2}},
		[]SingleSpec{{Name: "B", R0: 0, C0: 2}, {Name: "C", R0: 1, C0: 2},
			{Name: "D", R0: 2, C0: 0}, {Name: "E", R0: 2, C0: 1}, {Name: "F", R0: 2, C0: 2}},
		[]string{"A", "B", "C", "D", "E", "F"})

	g2 := NewGroup("G2", 4, 4,
		[]TileSpec{{Name: "A", R0: 1, C0: 0, Rows: 2, Cols: 2}},
		[]SingleSpec{{Name: "P", R0: 0, C0: 0}, {Name: "Q", R0: 0, C0: 1},
			{Name: "R", R0: 0, C0: 2}, {Name: "T", R0: 0, C0: 3},
			{Name: "E", R0: 1, C0: 2}, {Name: "F", R0: 1, C0: 3},
			{Name: "G", R0: 2, C0: 2}, {Name: "H", R0: 2, C0: 3},
			{Name: "I", R0: 3, C0: 0}, {Name: "J", R0: 3, C0: 1}},
		[]string{"P", "Q", "R", "T", "E", "F", "G", "H", "I", "J", "A"})

	g3 := NewGroup("G3", 5, 4,
		[]TileSpec{
			{Name: "A", R0: 0, C0: 0, Rows: 2, Cols: 2},
			{Name: "B", R0: 2, C0: 0, Rows: 2, Cols: 3},
		},
		[]SingleSpec{{Name: "P", R0: 0, C0: 2}, {Name: "Q", R0: 0, C0: 3},
			{Name: "R", R0: 1, C0: 2}, {Name: "T", R0: 1, C0: 3},
			{Name: "U", R0: 2, C0: 3}, {Name: "V", R0: 3, C0: 3},
			{Name: "W", R0: 4, C0: 0}, {Name: "X", R0: 4, C0: 1},
			{Name: "Y", R0: 4, C0: 2}, {Name: "Z", R0: 4, C0: 3}},
		[]string{"P", "Q", "R", "T", "W", "X", "Y", "Z", "A", "B", "U", "V"})

	g4 := NewGroup("G4", 6, 4,
		[]TileSpec{
			{Name: "A", R0: 0, C0: 0, Rows: 2, Cols: 3}, // 跨 1 条行边界 + 2 条列边界 = 3
			{Name: "B", R0: 3, C0: 0, Rows: 3, Cols: 2}, // 跨 2 条行边界 + 1 条列边界 = 3
		},
		[]SingleSpec{
			{Name: "S1", R0: 0, C0: 3}, {Name: "S2", R0: 1, C0: 3},
			{Name: "S3", R0: 2, C0: 0}, {Name: "S4", R0: 2, C0: 1},
			{Name: "S5", R0: 2, C0: 2}, {Name: "S6", R0: 2, C0: 3},
			{Name: "S7", R0: 3, C0: 2}, {Name: "S8", R0: 3, C0: 3},
			{Name: "S9", R0: 4, C0: 2}, {Name: "S10", R0: 4, C0: 3},
			{Name: "S11", R0: 5, C0: 2}, {Name: "S12", R0: 5, C0: 3},
		},
		[]string{"S1", "S2", "S3", "S4", "S5", "S6", "S7", "S8",
			"S9", "S10", "S11", "S12", "A", "B"})

	return []*Group{g1, g2, g3, g4}
}

// ProbeGroups 是判据探针，不属于四组实测：
//
//   - V21：2×1 竖条，跨 1 条边界，但跨了行——按「边界≥2」判据会被漏掉，
//     按「跨行」判据会被收录；
//   - H13：1×3 横条，跨 2 条边界，但只占一行——按「边界≥2」判据会被误收，
//     按「跨行」判据不会；
//   - T22：2×2 瓦片，边界数恰为 2——按严格的「>2」判据会被漏掉。
func ProbeGroups() []*Group {
	return []*Group{
		NewGroup("V21", 2, 2,
			[]TileSpec{{Name: "V", R0: 0, C0: 0, Rows: 2, Cols: 1}},
			[]SingleSpec{{Name: "S1", R0: 0, C0: 1}, {Name: "S2", R0: 1, C0: 1}},
			[]string{"S1", "S2", "V"}),
		NewGroup("H13", 3, 4,
			[]TileSpec{{Name: "H", R0: 0, C0: 0, Rows: 1, Cols: 3}},
			[]SingleSpec{{Name: "S1", R0: 0, C0: 3}, {Name: "S2", R0: 1, C0: 0},
				{Name: "S3", R0: 1, C0: 1}, {Name: "S4", R0: 2, C0: 0}},
			[]string{"S1", "S2", "S3", "S4", "H"}),
		NewGroup("T22", 3, 3,
			[]TileSpec{{Name: "T", R0: 0, C0: 0, Rows: 2, Cols: 2}},
			[]SingleSpec{{Name: "S1", R0: 0, C0: 2}, {Name: "S2", R0: 1, C0: 2},
				{Name: "S3", R0: 2, C0: 0}},
			[]string{"S1", "S2", "S3", "T"}),
	}
}

// Insertion 返回按创建次序排列的元素下标。
func (g *Group) Insertion() []int {
	out := make([]int, len(g.Items))
	for i := range out {
		out[i] = i
	}
	sort.Slice(out, func(a, b int) bool { return g.Items[out[a]].Creation < g.Items[out[b]].Creation })
	return out
}

// Rects 按格坐标换算像素矩形（纯几何，与求解器无关）。
func (g *Group) Rects() []Rect {
	out := make([]Rect, len(g.Items))
	for i, it := range g.Items {
		out[i] = Rect{
			X: float64(it.C0) * g.CellW,
			Y: float64(it.R0) * g.CellH,
			W: float64(it.Cols) * g.CellW,
			H: float64(it.Rows) * g.CellH,
		}
	}
	return out
}

// SolveRects 用仓库的布局求解器解出每个元素的像素矩形：对每个元素施加
// x=C0·CellW、y=R0·CellH、w=Cols·CellW、h=Rows·CellH 四条同优先级等式。
// 返回矩形与最大残差。视觉顺序里的坐标由此得到，不由本包硬编码。
func (g *Group) SolveRects() ([]Rect, float64) {
	l := api.NewLayout(len(g.Items))
	cs := make([]api.Constraint, 0, 4*len(g.Items))
	for i, it := range g.Items {
		o := i * 4
		eq := func(varIdx int, v float64) api.Constraint {
			return api.Constraint{
				Terms:    []api.Term{{Var: varIdx, Coef: 1}},
				Constant: -v, Kind: api.Eq, Priority: 2,
			}
		}
		cs = append(cs,
			eq(o+0, float64(it.C0)*g.CellW),
			eq(o+1, float64(it.R0)*g.CellH),
			eq(o+2, float64(it.Cols)*g.CellW),
			eq(o+3, float64(it.Rows)*g.CellH),
		)
	}
	opt := api.Options{Iterations: 64, Epsilon: 1e-6}
	resid, err := api.Solve(cs, l, opt)
	if err != nil {
		panic(fmt.Sprintf("求解失败: %v", err))
	}
	out := make([]Rect, len(g.Items))
	for i := range out {
		x, y, w, h := l.Box(i)
		out[i] = Rect{X: x, Y: y, W: w, H: h}
	}
	return out, resid
}

// Visual 返回按给定坐标的视觉顺序。
func (g *Group) Visual(rects []Rect) []int {
	names := make([]string, len(g.Items))
	for i := range names {
		names[i] = g.Items[i].Name
	}
	return VisualOrder(rects, names)
}

// ReadingCreate 是平铺树（纯创建次序）的朗读顺序：验收脚本实测到的顺序。
func (g *Group) ReadingCreate() []int { return Preorder(FlatTree(g.Insertion())) }

// BuildRowTree 按视觉行分组建树，模拟修复后的可访问性树。
//
//   - 每个网格行是一个容器，行容器自上而下。
//   - 单行元素（Rows=1）的行归属唯一：自动放入自己那一行，行内按左边界 C0
//     排序（同列再按创建次序）。行与行内位置都由坐标唯一确定，无需声明。
//   - 跨行元素（Rows≥2）同时占据多个行容器，没有唯一归属行。declared(it)
//     为真时视为作者显式指定了朗读位置：放入其 R0 行，并与该行的单行元素
//     一起按 C0 排序；未声明时按 DOM 行容器内追加的默认语义，放进行尾。
//
// declared 为 nil 表示没有任何显式声明。
func (g *Group) BuildRowTree(declared func(Item) bool) *Node {
	sorted := make([][]int, g.Rows)
	appended := make([][]int, g.Rows)
	for _, id := range g.Insertion() {
		it := g.Items[id]
		if !it.MultiRow() || (declared != nil && declared(it)) {
			sorted[it.R0] = append(sorted[it.R0], id)
		} else {
			appended[it.R0] = append(appended[it.R0], id)
		}
	}
	root := &Node{Item: -1}
	for r := 0; r < g.Rows; r++ {
		row := &Node{Item: -1}
		sort.SliceStable(sorted[r], func(a, b int) bool {
			ia, ib := g.Items[sorted[r][a]], g.Items[sorted[r][b]]
			if ia.C0 != ib.C0 {
				return ia.C0 < ib.C0
			}
			return ia.Creation < ib.Creation
		})
		for _, id := range sorted[r] {
			row.Children = append(row.Children, &Node{Item: id})
		}
		for _, id := range appended[r] {
			row.Children = append(row.Children, &Node{Item: id})
		}
		root.Children = append(root.Children, row)
	}
	return root
}

// ReadingNoDecl 无任何声明、仅按行分组的朗读顺序。
func (g *Group) ReadingNoDecl() []int { return Preorder(g.BuildRowTree(nil)) }

// ReadingDeclared 只对 declared 判真的跨行元素显式指定归属行后的朗读顺序。
func (g *Group) ReadingDeclared(declared func(Item) bool) []int {
	return Preorder(g.BuildRowTree(declared))
}

// ReadingDeclaredSet 只声明集合 set 中的元素。
func (g *Group) ReadingDeclaredSet(set map[int]bool) []int {
	return g.ReadingDeclared(func(it Item) bool { return set[g.Index(it.Name)] })
}

// Index 返回元素名对应的下标（不存在返回 -1）。
func (g *Group) Index(name string) int {
	for i := range g.Items {
		if g.Items[i].Name == name {
			return i
		}
	}
	return -1
}

// DeclaredCrossBoundary 声明所有跨越 ≥2 条边界的元素（题面口径，「两个以上」含二）。
func DeclaredCrossBoundary(it Item) bool { return it.CrossBoundary() }

// DeclaredBoundaryGt2 声明所有跨越 >2 条边界的元素（「两个以上」的严格读法）。
func DeclaredBoundaryGt2(it Item) bool { return it.Boundaries() > 2 }

// DeclaredCrossSemantic 声明所有行、列都跨 ≥1 格的元素（字面口径）。
func DeclaredCrossSemantic(it Item) bool { return it.CrossSemantic() }

// DeclaredMultiRow 声明所有跨行元素（Rows≥2）。
func DeclaredMultiRow(it Item) bool { return it.MultiRow() }

// PairCount 返回只声明 pred 判真的元素时，朗读顺序相对视觉顺序的错读对数。
func (g *Group) PairCount(rects []Rect, pred func(Item) bool) int {
	n, _ := Inversions(g.Visual(rects), g.ReadingDeclared(pred))
	return n
}

// Stats 是一组配表的实测统计。
type Stats struct {
	Group string
	Elems int

	Visual []int
	Create []int
	NoDecl []int

	PairCreate   int
	PairNoDecl   int
	PairBoundary int
	PairGt2      int
	PairSemantic int
	PairMultiRow int

	CreateDisplaced int
	CreateMaxDisp   int

	Minimal   [][]int
	Necessary map[int]int
}

// Measure 计算该组在给定视觉坐标下的统计。
func (g *Group) Measure(rects []Rect) Stats {
	v := g.Visual(rects)
	st := Stats{
		Group: g.Name, Elems: len(g.Items),
		Visual: v, Create: g.ReadingCreate(), NoDecl: g.ReadingNoDecl(),
	}
	st.PairCreate, _ = Inversions(v, st.Create)
	st.PairNoDecl, _ = Inversions(v, st.NoDecl)
	st.PairBoundary = g.PairCount(rects, DeclaredCrossBoundary)
	st.PairGt2 = g.PairCount(rects, DeclaredBoundaryGt2)
	st.PairSemantic = g.PairCount(rects, DeclaredCrossSemantic)
	st.PairMultiRow = g.PairCount(rects, DeclaredMultiRow)
	for _, d := range Displacements(v, st.Create) {
		if d != 0 {
			st.CreateDisplaced++
		}
		if d < 0 {
			d = -d
		}
		if d > st.CreateMaxDisp {
			st.CreateMaxDisp = d
		}
	}
	st.Minimal = g.MinimalDeclarations(rects)
	st.Necessary = map[int]int{}
	for i, it := range g.Items {
		if it.MultiRow() {
			st.Necessary[i] = g.Necessity(rects, i)
		}
	}
	return st
}

// CrossBoundarySet 返回跨越 ≥2 条边界的元素及边界数。
func (g *Group) CrossBoundarySet() ([]int, map[int]int) {
	var ids []int
	counts := map[int]int{}
	for i, it := range g.Items {
		if it.CrossBoundary() {
			ids = append(ids, i)
			counts[i] = it.Boundaries()
		}
	}
	return ids, counts
}

// CrossSemanticSet 返回行、列都跨 ≥1 格的元素及边界数。
func (g *Group) CrossSemanticSet() ([]int, map[int]int) {
	var ids []int
	counts := map[int]int{}
	for i, it := range g.Items {
		if it.CrossSemantic() {
			ids = append(ids, i)
			counts[i] = it.Boundaries()
		}
	}
	return ids, counts
}

// MultiRowSet 返回跨行元素（Rows≥2）及边界数。
func (g *Group) MultiRowSet() ([]int, map[int]int) {
	var ids []int
	counts := map[int]int{}
	for i, it := range g.Items {
		if it.MultiRow() {
			ids = append(ids, i)
			counts[i] = it.Boundaries()
		}
	}
	return ids, counts
}

// MinimalDeclarations 枚举所有「声明后朗读顺序恰为视觉顺序」的声明集，
// 返回其中按包含关系极小的那些。候选只取 Rows≥2 者。
func (g *Group) MinimalDeclarations(rects []Rect) [][]int {
	visual := g.Visual(rects)
	var cand []int
	for i, it := range g.Items {
		if it.MultiRow() {
			cand = append(cand, i)
		}
	}
	var feasible [][]int
	for mask := 0; mask < 1<<len(cand); mask++ {
		set := map[int]bool{}
		var ids []int
		for k, id := range cand {
			if mask&(1<<k) != 0 {
				set[id] = true
				ids = append(ids, id)
			}
		}
		if ordersEqual(visual, g.ReadingDeclaredSet(set)) {
			feasible = append(feasible, ids)
		}
	}
	var minimal [][]int
	for _, a := range feasible {
		hasSub := false
		for _, b := range feasible {
			if len(b) < len(a) && isSubset(b, a) {
				hasSub = true
				break
			}
		}
		if !hasSub {
			minimal = append(minimal, a)
		}
	}
	sort.Slice(minimal, func(a, b int) bool {
		if len(minimal[a]) != len(minimal[b]) {
			return len(minimal[a]) < len(minimal[b])
		}
		for k := range minimal[a] {
			if minimal[a][k] != minimal[b][k] {
				return minimal[a][k] < minimal[b][k]
			}
		}
		return false
	})
	return minimal
}

// Necessity 返回「除 id 外所有跨行元素都声明、只漏 id」时相对视觉顺序的错读对数。
// 0 表示该元素不需要显式声明。
func (g *Group) Necessity(rects []Rect, id int) int {
	visual := g.Visual(rects)
	set := map[int]bool{}
	for i, it := range g.Items {
		if it.MultiRow() && i != id {
			set[i] = true
		}
	}
	n, _ := Inversions(visual, g.ReadingDeclaredSet(set))
	return n
}

func isSubset(a, b []int) bool {
	in := map[int]bool{}
	for _, x := range b {
		in[x] = true
	}
	for _, x := range a {
		if !in[x] {
			return false
		}
	}
	return true
}
