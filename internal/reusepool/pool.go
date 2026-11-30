package reusepool

import "golayout/internal/model"

// Assign 按帧内顺序把可见元素分派到池对象，返回一帧结束时的快照与布局。
//
// 分派规则（回收复用的本质）：可见元素依次占用池对象 slot 0,1,2,…
//   - 若 k ≥ n，则元素 i 落到槽位 i，坐标写 x_i，无覆盖；
//   - 若 k < n，则槽位按 k 取模：元素 i 落到槽位 i mod k。后来的元素覆盖先来
//     元素的坐标，即“被回收后位置错乱”。
//
// xs 给出每个可见元素应有的 x 坐标（同屏放置，互不重叠、坐标各异）。
// 返回的快照里 VisibleSlots 记录被写过坐标的槽位，HiddenSlots 是剩余槽位。
func Assign(k int, xs []float64) (Snapshot, *model.Layout) {
	n := len(xs)
	l := model.NewLayout(k)
	written := make(map[int]bool, k)
	if k > 0 {
		for i, x := range xs {
			slot := i % k
			l.Set(slot, x, 0, 0, 0)
			written[slot] = true
		}
	}
	snap := Snapshot{K: k, VisibleElems: n}
	for slot := 0; slot < k; slot++ {
		if written[slot] {
			snap.VisibleSlots = append(snap.VisibleSlots, slot)
		} else {
			snap.HiddenSlots = append(snap.HiddenSlots, slot)
		}
	}
	return snap, l
}

// MisplacedCount 统计因回收而位置错乱的可见元素数。
//
// 把分派后的布局与“每个元素独占一个槽位”的参照布局逐元素比较：元素 i 在
// 参照布局里槽位 i 坐标 x_i；若 k < n，元素 i 落到槽位 i mod k，其最终坐标
// 是落在同一槽位的最后一个元素的 x。若元素 i 的期望 x（xs[i]）与它实际落在
// 的槽位最终坐标不同，就记为错乱。
//
// 等价地：错乱数 = n − |{槽位最终坐标恰为其首个写入元素期望坐标}|，在
// k ≥ n 时为 0，在 k < n 时恰为 n − k（证明见 docs/reuse-pool.md 第 2 节）。
func MisplacedCount(k int, xs []float64) int {
	n := len(xs)
	if k >= n {
		return 0
	}
	// 无槽位可用的退化情形：所有元素都无处安放。
	if k <= 0 {
		return n
	}
	// 每个槽位最终坐标 = 落在该槽位的最后一个元素的 x。
	final := make([]float64, k)
	for i, x := range xs {
		final[i%k] = x
	}
	misplaced := 0
	for i, x := range xs {
		if final[i%k] != x {
			misplaced++
		}
	}
	return misplaced
}

// ResidueCount 统计池中不可见残留对象数。
//
// 残留 = 从未被本帧任何可见元素写入过的槽位（隐藏但仍占槽位）。
// 当 k > n 时恰为 k − n；当 k ≤ n 时为 0（证明见 docs/reuse-pool.md 第 3 节）。
func ResidueCount(k int, n int) int {
	if k > n {
		return k - n
	}
	return 0
}

// PeakLayouts 为一帧同屏可见元素造 n 个坐标各异的 x：第 i 个元素 x = base + i*step。
// 用于把“同屏可见峰值 n”变成可实测的布局。
func PeakLayouts(n int, base, step float64) []float64 {
	xs := make([]float64, n)
	for i := 0; i < n; i++ {
		xs[i] = base + float64(i)*step
	}
	return xs
}
