// Package a11yorder 是屏幕阅读器朗读顺序的测量脚手架。
//
// 它不实现朗读，只把两种顺序的定义、判定与四组配表上的实测差异做成可复现实验。
//
// 两个顺序的来源互不相干：
//
//   - 视觉顺序 V：读元素在屏幕上的几何，上边界小者先，同高按左边界。
//     它是坐标 (x,y,w,h) 的纯函数。
//   - 朗读顺序 R：读可访问性树上叶节点的前序遍历，父节点先于子节点，
//     兄弟节点按插入次序。它是插入序列（DOM/视图树里 append 的先后）的纯函数。
//
// 仓库里的布局求解器（api.Solve）只解坐标、不产生遍历顺序；因此本包自己
// 持有网格投放与插入序列，二者可以独立给定。
package a11yorder

import (
	"fmt"
	"sort"
	"strings"
)

// Rect 是元素在屏幕上的像素矩形。
type Rect struct {
	X, Y, W, H float64
}

// Item 是一个 HUD 元素在网格上的投放。
//
// 左上角 (R0,C0)，跨 Rows 行、Cols 列（均 ≥1），Creation 是插入序位。
type Item struct {
	Name     string
	R0, C0   int
	Rows     int
	Cols     int
	Creation int
}

// Boundaries 是元素跨越的内部网格边界数：
//
//	(行跨度−1) + (列跨度−1)
//
// 1×1 跨 0 条；2×1 跨 1 条；1×3 跨 2 条；2×2 跨 2 条；3×3 跨 4 条。
func (it Item) Boundaries() int { return (it.Rows - 1) + (it.Cols - 1) }

// CrossBoundary 是题面给的判定：跨越 ≥2 条网格内部边界（「两个以上」含本数）。
func (it Item) CrossBoundary() bool { return it.Boundaries() >= 2 }

// CrossSemantic 是「跨行跨列」的字面含义：行、列两个方向都跨 ≥1 格。
func (it Item) CrossSemantic() bool { return it.Rows >= 2 && it.Cols >= 2 }

// MultiRow 表示元素纵向跨了多行，没有唯一所属的行容器。
func (it Item) MultiRow() bool { return it.Rows >= 2 }

// Group 是一块网格 HUD 配表。
type Group struct {
	Name         string
	Rows, Cols   int
	Items        []Item
	CellW, CellH float64
}

// VisualOrder 返回视觉顺序：上边界升序，同高按左边界升序，再按名字。
// 只读坐标，不读插入序位。
func VisualOrder(rects []Rect, names []string) []int {
	idx := make([]int, len(rects))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		ra, rb := rects[idx[a]], rects[idx[b]]
		if ra.Y != rb.Y {
			return ra.Y < rb.Y
		}
		if ra.X != rb.X {
			return ra.X < rb.X
		}
		return names[idx[a]] < names[idx[b]]
	})
	return idx
}

// Node 是可访问性树节点。Item<0 表示容器；Children 的次序就是插入次序。
type Node struct {
	Item     int
	Children []*Node
}

// FlatTree 按给定插入序建平铺树：根节点的子节点依次 append。
func FlatTree(insertion []int) *Node {
	root := &Node{Item: -1}
	for _, i := range insertion {
		root.Children = append(root.Children, &Node{Item: i})
	}
	return root
}

// Preorder 返回叶节点的前序遍历，即屏幕阅读器实际的朗读顺序：
// 父节点先于子节点，兄弟节点按插入次序。
func Preorder(root *Node) []int {
	var out []int
	var walk func(n *Node)
	walk = func(n *Node) {
		if n.Item >= 0 {
			out = append(out, n.Item)
			return
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(root)
	return out
}

// Pair 是一对错读元素：A 在朗读顺序里先于 B，但视觉顺序里 B 先于 A。
type Pair struct {
	A, B int
}

// Inversions 统计朗读顺序相对视觉顺序的逆序对，并返回具体元素对。
func Inversions(visual, reading []int) (int, []Pair) {
	pos := make([]int, len(visual))
	for p, i := range visual {
		pos[i] = p
	}
	var pairs []Pair
	for t := 0; t < len(reading); t++ {
		for u := t + 1; u < len(reading); u++ {
			if pos[reading[t]] > pos[reading[u]] {
				pairs = append(pairs, Pair{A: reading[t], B: reading[u]})
			}
		}
	}
	return len(pairs), pairs
}

// Displacements 返回每个元素的名次偏移 readingIdx−visualIdx。
func Displacements(visual, reading []int) []int {
	pos := make([]int, len(visual))
	for p, i := range visual {
		pos[i] = p
	}
	out := make([]int, len(reading))
	for t, i := range reading {
		out[i] = t - pos[i]
	}
	return out
}

// Names 把下标序列写成元素名序列。
func Names(items []Item, order []int) string {
	out := make([]string, len(order))
	for k, i := range order {
		out[k] = items[i].Name
	}
	return strings.Join(out, "→")
}

// PairLine 把一对错读写成「朗读中 A 先于 B、视觉中 B 先于 A」及各自名次与偏差。
func PairLine(items []Item, visual, reading []int, p Pair) string {
	vpos := make([]int, len(visual))
	for k, i := range visual {
		vpos[i] = k
	}
	rpos := make([]int, len(reading))
	for k, i := range reading {
		rpos[i] = k
	}
	dev := vpos[p.A] - vpos[p.B]
	if dev < 0 {
		dev = -dev
	}
	return fmt.Sprintf("%s≻%s｜朗读：%s 第%d、%s 第%d；视觉：%s 第%d、%s 第%d；名次偏差 %d",
		items[p.A].Name, items[p.B].Name,
		items[p.A].Name, rpos[p.A]+1, items[p.B].Name, rpos[p.B]+1,
		items[p.B].Name, vpos[p.B]+1, items[p.A].Name, vpos[p.A]+1, dev)
}

// FormatPairs 把错读对按 PairLine 连成一行。
func FormatPairs(items []Item, visual, reading []int) string {
	_, pairs := Inversions(visual, reading)
	if len(pairs) == 0 {
		return "无"
	}
	out := make([]string, len(pairs))
	for k, p := range pairs {
		out[k] = PairLine(items, visual, reading, p)
	}
	return strings.Join(out, "\n")
}

// RealizeOrders 构造一组坐标与插入序列，使视觉顺序恰为 vis、树顺序恰为 ins：
// 元素 i 的 y 取它在 vis 中的名次（互不相同），x 全为 0，插入按 ins。
//
// 这直接证明：任意一对排列 (vis, ins) 都可同时出现，视觉与朗读之间没有
// 任何函数依赖；相等只发生在 vis == ins 的对里。
func RealizeOrders(vis, ins []int) ([]Rect, []int) {
	n := len(vis)
	rects := make([]Rect, n)
	for p, i := range vis {
		rects[i] = Rect{X: 0, Y: float64(p), W: 1, H: 1}
	}
	out := make([]int, n)
	copy(out, ins)
	return rects, out
}

// CountEqualPermutations 枚举全部 (vis, ins) ∈ S_n × S_n，统计 RealizeOrders
// 能同时实现且两者逐位相等的排列对数。真实值由构造逐对验证，不靠计数公式。
func CountEqualPermutations(n int) int {
	perms := Permutations(n)
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("e%d", i)
	}
	equal := 0
	for _, vis := range perms {
		for _, ins := range perms {
			rects, insertion := RealizeOrders(vis, ins)
			if ordersEqual(VisualOrder(rects, names), Preorder(FlatTree(insertion))) {
				equal++
			}
		}
	}
	return equal
}

// Permutations 返回 0..n-1 的全部排列。
func Permutations(n int) [][]int {
	base := make([]int, n)
	for i := range base {
		base[i] = i
	}
	var out [][]int
	var rec func(k int)
	rec = func(k int) {
		if k == n {
			cp := make([]int, n)
			copy(cp, base)
			out = append(out, cp)
			return
		}
		for i := k; i < n; i++ {
			base[k], base[i] = base[i], base[k]
			rec(k + 1)
			base[k], base[i] = base[i], base[k]
		}
	}
	rec(0)
	return out
}

// Factorial 返回 n!（n≤20）。
func Factorial(n int) int {
	f := 1
	for i := 2; i <= n; i++ {
		f *= i
	}
	return f
}

func ordersEqual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
