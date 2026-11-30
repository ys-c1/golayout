// Package reusepool 建模 UI 元素对象复用池，回答三个问题：
//
//  1. 池的状态是什么？——池状态是可见对象集合 V 与隐藏对象集合 H 的并，
//     每个对象固定占一个布局槽位，隐藏对象并不释放槽位（H 仍占用布局）。
//  2. 池过小会怎样？——同屏可见峰值 n 超过池大小 k 时，元素被回收（对象被
//     改派给后来的元素），被回收元素的坐标被覆盖，位置错乱 n−k 个。
//  3. 池过大又怎样？——k 超过 n 时，k−n 个对象永远轮不到显示，作为不可见
//     元素残留在池里，同时仍占着布局槽位。
//
// 由 2、3 得到池大小的可用区间：下界由同屏可见峰值决定（k ≥ n），上界由
// 允许残留的不可见元素数决定（k ≤ n + ResidualTolerance）。
package reusepool

// ResidualTolerance 是允许残留的不可见元素数上限；残留超过它即不合格。
// 这是“残留超两个”这条验收线的数值来源。
const ResidualTolerance = 2

// Object 是池中的一个元素对象，固定占有一个布局槽位。
//
// Slot 是它占用的布局槽位号；Elem 是当前经它渲染的可见元素名（空串表示
// 隐藏，仍占槽位）；X 是该槽位当前写入的 x，凡经此槽位渲染的元素都落在
// 这个坐标上；Visible 表示该对象此刻是否被某个可见元素占用。
type Object struct {
	Slot    int
	Elem    string
	X       float64
	Visible bool
}

// Snapshot 是某一时刻的池状态，按槽位把对象分成可见集合与隐藏集合。
//
// 不变量：VisibleSlots 与 HiddenSlots 不相交，且二者之并恰为 0..K-1，
// 即池状态 = V ∪ H（见 StateUnion）。
type Snapshot struct {
	K            int
	VisibleSlots []int // V：被可见元素占用的槽位
	HiddenSlots  []int // H：隐藏但仍占槽位的对象
	VisibleElems int   // 同屏可见元素数 v（可大于 |V|，当对象被共享时）
}

// V 返回可见对象数 |V|。
func (s Snapshot) V() int { return len(s.VisibleSlots) }

// H 返回隐藏对象数 |H|。
func (s Snapshot) H() int { return len(s.HiddenSlots) }

// Disjoint 报告 V 与 H 是否不相交。
func (s Snapshot) Disjoint() bool {
	seen := make(map[int]bool, len(s.VisibleSlots))
	for _, v := range s.VisibleSlots {
		if seen[v] {
			return false // V 内自重复
		}
		seen[v] = true
	}
	for _, h := range s.HiddenSlots {
		if seen[h] {
			return false // V、H 相交
		}
	}
	return true
}

// UnionIsPool 报告 V∪H 是否恰好覆盖全部槽位 0..K-1。
func (s Snapshot) UnionIsPool() bool {
	if len(s.VisibleSlots)+len(s.HiddenSlots) != s.K {
		return false
	}
	seen := make(map[int]bool, s.K)
	for _, v := range s.VisibleSlots {
		seen[v] = true
	}
	for _, h := range s.HiddenSlots {
		seen[h] = true
	}
	if len(seen) != s.K {
		return false
	}
	for i := 0; i < s.K; i++ {
		if !seen[i] {
			return false
		}
	}
	return true
}
