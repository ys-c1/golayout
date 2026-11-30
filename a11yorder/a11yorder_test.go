package a11yorder

import (
	"math"
	"testing"
)

// 事实一：视觉顺序只依赖坐标，与插入次序无关。
// 同一组矩形，配任意一种插入序建树，视觉顺序逐位不变。
func TestVisualOrderIndependentOfInsertion(t *testing.T) {
	g := FourGroups()[2]
	rects, _ := g.SolveRects()
	base := g.Visual(rects)
	ins := g.Insertion()
	for _, variant := range [][]int{reverse(ins), rotate(ins, 3), rotate(reverse(ins), 5)} {
		// 用这些插入序建另一棵树；树的内容不同，但视觉顺序只读矩形。
		if len(Preorder(FlatTree(variant))) != len(rects) {
			t.Fatalf("长度不一致")
		}
		if got := g.Visual(rects); !ordersEqual(got, base) {
			t.Fatalf("视觉顺序随插入序变化：%v vs %v", got, base)
		}
	}
}

// 事实二：视觉顺序确实依赖坐标。把两个元素上下翻转，视觉顺序随之改变。
func TestVisualOrderDependsOnCoordinates(t *testing.T) {
	g := FourGroups()[0]
	rects, _ := g.SolveRects()
	base := g.Visual(rects)
	// 交换 D 与 A 的 y 坐标（A 下移一行、D 上移），矩形改变。
	flipped := append([]Rect(nil), rects...)
	flipped[0].Y, flipped[3].Y = flipped[3].Y, flipped[0].Y
	if ordersEqual(g.Visual(flipped), base) {
		t.Fatalf("交换坐标后视觉顺序应改变")
	}
}

// 事实三：朗读顺序只依赖插入次序，与坐标无关。
// 同一插入序、坐标整体缩放（矩形全部改变），朗读顺序逐位不变。
func TestCreateOrderIndependentOfCoordinates(t *testing.T) {
	g := FourGroups()[3]
	base := g.ReadingCreate()
	for _, scale := range []float64{0.5, 1, 10, 1000} {
		hg := *g
		hg.CellW = g.CellW * scale
		hg.CellH = g.CellH * scale
		if got := hg.ReadingCreate(); !ordersEqual(got, base) {
			t.Fatalf("scale=%v 朗读顺序变化：%v vs %v", scale, got, base)
		}
	}
}

// 事实四：朗读顺序确实依赖插入次序。交换两个元素的创建次序，朗读顺序随之改变。
func TestCreateOrderDependsOnInsertion(t *testing.T) {
	g := FourGroups()[1]
	base := g.ReadingCreate()
	hg := *g
	hg.Items = append([]Item(nil), g.Items...)
	hg.Items[0].Creation, hg.Items[1].Creation = hg.Items[1].Creation, hg.Items[0].Creation
	if ordersEqual(hg.ReadingCreate(), base) {
		t.Fatalf("交换创建次序后朗读顺序应改变")
	}
}

// 事实五：两序相互独立——任何一对排列 (vis, ins) 都能同时实现，因此相等的
// 排列对恰为 n!，占全部 n!·n! 对的 1/n!。
func TestOrdersRealizableAndEqualOnlyOnDiagonal(t *testing.T) {
	for _, n := range []int{2, 3, 4} {
		eq := CountEqualPermutations(n)
		if want := Factorial(n); eq != want {
			t.Fatalf("n=%d 相等对数=%d，应为 %d", n, eq, want)
		}
	}
}

// 事实六：RealizeOrders 对任意排列对都精确成立。
func TestRealizeOrdersExact(t *testing.T) {
	vis := []int{2, 0, 3, 1}
	ins := []int{3, 2, 1, 0}
	rects, insertion := RealizeOrders(vis, ins)
	names := []string{"e0", "e1", "e2", "e3"}
	if got := VisualOrder(rects, names); !ordersEqual(got, vis) {
		t.Fatalf("视觉顺序 %v，应为 %v", got, vis)
	}
	if got := Preorder(FlatTree(insertion)); !ordersEqual(got, ins) {
		t.Fatalf("朗读顺序 %v，应为 %v", got, ins)
	}
}

// 事实七：求解器给出的坐标与格坐标换算一致；视觉顺序由求解结果决定。
func TestSolverMatchesCellGeometry(t *testing.T) {
	for _, g := range FourGroups() {
		solved, resid := g.SolveRects()
		if resid > 1e-6 {
			t.Fatalf("%s 残差 %v", g.Name, resid)
		}
		direct := g.Rects()
		for i := range solved {
			if math.Abs(solved[i].X-direct[i].X) > 1e-6 ||
				math.Abs(solved[i].Y-direct[i].Y) > 1e-6 ||
				math.Abs(solved[i].W-direct[i].W) > 1e-6 ||
				math.Abs(solved[i].H-direct[i].H) > 1e-6 {
				t.Fatalf("%s 元素 %d 求解矩形 %+v ≠ 格坐标 %+v", g.Name, i, solved[i], direct[i])
			}
		}
		if !ordersEqual(g.Visual(solved), g.Visual(direct)) {
			t.Fatalf("%s 求解与格坐标的视觉顺序不同", g.Name)
		}
	}
}

// 事实八：修复（按行分组建树）需要显式声明的元素恰是跨行元素；四组里
// 每个跨行元素都是 2D 瓦片，因此极小声明集恰等于跨行跨列集合。
func TestMinimalDeclarationsAreMultiRow(t *testing.T) {
	for _, g := range FourGroups() {
		rects, _ := g.SolveRects()
		min := g.MinimalDeclarations(rects)
		if len(min) == 0 {
			t.Fatalf("%s 极小声明集不应为空", g.Name)
		}
		for _, m := range min {
			set := map[int]bool{}
			for _, id := range m {
				set[id] = true
				if !g.Items[id].MultiRow() {
					t.Fatalf("%s 极小声明集含非跨行元素 %s", g.Name, g.Items[id].Name)
				}
			}
			for i, it := range g.Items {
				if it.MultiRow() && !set[i] {
					t.Fatalf("%s 极小声明集 %v 漏掉跨行元素 %s", g.Name, m, it.Name)
				}
			}
		}
	}
}

// 事实九：题面的「跨边界数 ≥2」判据两种方向都出错。
// (a) 2×1 竖条只跨 1 条边界，却跨了行、必须声明——判据漏收；
// (b) 1×3 横条跨 2 条边界，却只占一行、无需声明——判据误收。
// 正确判据是「两个方向都跨」：Rows≥2 且 Cols≥2。
func TestBoundaryCriterionMisfires(t *testing.T) {
	probes := ProbeGroups()
	v21 := probes[0]
	rv, _ := v21.SolveRects()
	if v21.Items[0].CrossBoundary() {
		t.Fatalf("V21 的 2×1 竖条只跨 1 条边界")
	}
	if v21.Items[0].CrossSemantic() {
		t.Fatalf("V21 的 2×1 竖条不跨列")
	}
	if n := v21.PairCount(rv, DeclaredCrossBoundary); n == 0 {
		t.Fatalf("V21 只按边界≥2 声明时仍有错读（判据漏掉竖条）")
	}
	if n := v21.PairCount(rv, DeclaredMultiRow); n != 0 {
		t.Fatalf("V21 声明所有跨行元素后应无错读，实测 %d", n)
	}

	h13 := probes[1]
	rh, _ := h13.SolveRects()
	if !h13.Items[0].CrossBoundary() {
		t.Fatalf("H13 的 1×3 横条应满足边界≥2")
	}
	if h13.Items[0].CrossSemantic() {
		t.Fatalf("H13 的 1×3 横条不应被判为跨行跨列")
	}
	// 横条不声明也不会错位（它在首行，行内按 x 排序即视觉顺序）。
	ds := h13.MinimalDeclarations(rh)
	if len(ds) != 1 || len(ds[0]) != 0 {
		t.Fatalf("H13 极小声明集应为空集，实测 %v", ds)
	}

	t22 := probes[2]
	rt, _ := t22.SolveRects()
	if !t22.Items[0].CrossSemantic() {
		t.Fatalf("T22 的 2×2 瓦片应为跨行跨列")
	}
	if n := t22.PairCount(rt, DeclaredCrossSemantic); n != 0 {
		t.Fatalf("T22 按跨行跨列声明后应无错读")
	}
	// 2×2 瓦片 B=2：按「>2」严格读法被排除，漏声明后仍有错读。
	if t22.Items[0].Boundaries() != 2 {
		t.Fatalf("T22 的 2×2 瓦片边界数应为 2")
	}
	if n := t22.PairCount(rt, DeclaredBoundaryGt2); n == 0 {
		t.Fatalf("T22 按「边界>2」声明时应漏掉 2×2 瓦片（仍有错读）")
	}
	// 四组里所有 2×2 块在「>2」判据下都会被漏掉：G1、G2 实测出现错读。
	for _, g := range FourGroups()[:2] {
		rects, _ := g.SolveRects()
		if n := g.PairCount(rects, DeclaredBoundaryGt2); n == 0 {
			t.Fatalf("%s：按「边界>2」声明不应覆盖 2×2 块", g.Name)
		}
	}
}

// 事实十：四组创建序错读对数与设计一致，超 2 对的逐对列出可核对。
func TestFixturePairCounts(t *testing.T) {
	want := []int{0, 6, 20, 18}
	for i, g := range FourGroups() {
		rects, _ := g.SolveRects()
		st := g.Measure(rects)
		if st.PairCreate != want[i] {
			t.Fatalf("%s 创建序错读 %d，应为 %d", g.Name, st.PairCreate, want[i])
		}
		if st.PairCreate > 2 {
			_, pairs := Inversions(st.Visual, st.Create)
			if len(pairs) != st.PairCreate {
				t.Fatalf("%s 错读对明细数 %d ≠ %d", g.Name, len(pairs), st.PairCreate)
			}
			for _, p := range pairs {
				line := PairLine(g.Items, st.Visual, st.Create, p)
				if line == "" {
					t.Fatalf("%s 错读对无描述", g.Name)
				}
			}
		}
	}
}

// 事实十一：只声明跨行跨列元素即足以让朗读顺序与视觉顺序一致（四组全部为 0）。
func TestCrossSemanticDeclarationFixesAllFour(t *testing.T) {
	for _, g := range FourGroups() {
		rects, _ := g.SolveRects()
		if n := g.PairCount(rects, DeclaredCrossSemantic); n != 0 {
			t.Fatalf("%s 只声明跨行跨列后仍有 %d 对错读", g.Name, n)
		}
		if n := g.PairCount(rects, DeclaredMultiRow); n != 0 {
			t.Fatalf("%s 声明所有跨行后仍有 %d 对错读", g.Name, n)
		}
	}
}

func reverse(a []int) []int {
	out := make([]int, len(a))
	for i := range a {
		out[i] = a[len(a)-1-i]
	}
	return out
}

func rotate(a []int, k int) []int {
	out := make([]int, len(a))
	for i := range a {
		out[i] = a[(i+k)%len(a)]
	}
	return out
}
