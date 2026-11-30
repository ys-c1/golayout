package reusepool

import "testing"

func eqInts(a, b []int) bool {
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

// TestPoolStateIsUnion 证明池状态是可见元素集合与隐藏元素集合的并：
// V 与 H 不相交，且 V∪H 恰等于全部槽位 0..K-1。
func TestPoolStateIsUnion(t *testing.T) {
	for _, tc := range []struct {
		n, k int
	}{{9, 14}, {14, 16}, {3, 3}, {5, 7}} {
		snap, _ := Assign(tc.k, PeakLayouts(tc.n, 0, 1))
		if !snap.Disjoint() {
			t.Fatalf("n=%d k=%d: V 与 H 应不相交", tc.n, tc.k)
		}
		if !snap.UnionIsPool() {
			t.Fatalf("n=%d k=%d: V∪H 应等于全部槽位", tc.n, tc.k)
		}
		if got := snap.V() + snap.H(); got != tc.k {
			t.Fatalf("n=%d k=%d: |V|+|H|=%d 应等于 k", tc.n, tc.k, got)
		}
	}
}

// TestHiddenStillOccupySlots 是“隐藏元素仍占布局槽位”的直接证据：
// 隐藏对象数恰等于池中从未被写入的槽位数，且写入的槽位连同未写入槽位
// 覆盖整个布局（每个槽位都占着）。隐藏数与 k−n 吻合。
func TestHiddenStillOccupySlots(t *testing.T) {
	const k, n = 14, 9
	snap, l := Assign(k, PeakLayouts(n, 0, 1))
	if snap.H() != k-n {
		t.Fatalf("隐藏对象 |H|=%d 应为 k−n=%d", snap.H(), k-n)
	}
	// 布局槽位数 = k（Layout 每槽 4 个变量），隐藏槽位在其中仍存在。
	if len(l.Vals) != 4*k {
		t.Fatalf("布局按 k=%d 个槽位分配，实得变量数 %d", k, len(l.Vals))
	}
	// 隐藏槽位下标都在布局范围内：它们确实占着槽位。
	for _, h := range snap.HiddenSlots {
		if h < 0 || h >= k {
			t.Fatalf("隐藏槽位 %d 越界，未占布局", h)
		}
	}
	// 可见槽位与隐藏槽位恰好铺满 0..k-1。
	if !eqInts(append(append([]int{}, snap.VisibleSlots...), snap.HiddenSlots...), seq(k)) {
		t.Fatalf("可见+隐藏槽位并未铺满 0..k-1")
	}
}

func seq(k int) []int {
	out := make([]int, k)
	for i := range out {
		out[i] = i
	}
	return out
}

// TestTooSmallRecyclesAndMisplaces 证明池过小 (k<峰值) 时元素被回收复用，
// 位置错乱数恰为 n−k。
func TestTooSmallRecyclesAndMisplaces(t *testing.T) {
	for _, tc := range []struct{ n, k int }{{9, 8}, {14, 10}, {14, 9}, {5, 2}} {
		got := MisplacedCount(tc.k, PeakLayouts(tc.n, 0, 1))
		if got != tc.n-tc.k {
			t.Fatalf("n=%d k=%d: 错乱=%d，应为 n−k=%d", tc.n, tc.k, got, tc.n-tc.k)
		}
	}
	// k≥n 时无错乱。
	for _, tc := range []struct{ n, k int }{{9, 9}, {9, 14}, {14, 16}} {
		if got := MisplacedCount(tc.k, PeakLayouts(tc.n, 0, 1)); got != 0 {
			t.Fatalf("n=%d k=%d 不应错乱，实得 %d", tc.n, tc.k, got)
		}
	}
}

// TestTooLargeLeavesResidue 证明池过大 (k>n) 时残留 k−n 个不可见元素。
func TestTooLargeLeavesResidue(t *testing.T) {
	for _, tc := range []struct{ n, k int }{{9, 14}, {14, 20}, {14, 16}} {
		if got := ResidueCount(tc.k, tc.n); got != tc.k-tc.n {
			t.Fatalf("n=%d k=%d: 残留=%d，应为 k−n=%d", tc.n, tc.k, got, tc.k-tc.n)
		}
	}
}

// TestWindowLowerBoundIsPeak 证明可用区间下界由同屏可见峰值决定：k=n 恰在界内，
// k=n−1 越下界。
func TestWindowLowerBoundIsPeak(t *testing.T) {
	for _, peak := range []int{0, 9, 14, 100} {
		w := WindowFor(peak)
		if w.KMin != peak {
			t.Fatalf("峰值 %d 的下界应为 %d，实为 %d", peak, peak, w.KMin)
		}
		if !w.Contains(peak) {
			t.Fatalf("峰值 %d：k=峰值 应在区间内", peak)
		}
		if w.Contains(peak - 1) {
			t.Fatalf("峰值 %d：k=峰值−1 应越下界", peak)
		}
	}
}

// TestIntervalBounds 验证区间上下界与残留上限耦合：k=峰值+R 在内，+R+1 在外。
func TestIntervalBounds(t *testing.T) {
	for _, peak := range []int{9, 14} {
		w := WindowFor(peak)
		if !w.Contains(peak + ResidualTolerance) {
			t.Fatalf("峰值 %d：k=峰值+R 应在区间内", peak)
		}
		if w.Contains(peak + ResidualTolerance + 1) {
			t.Fatalf("峰值 %d：k=峰值+R+1 应越上界", peak)
		}
	}
}

// TestCheckClassification 逐组核对四组示例：错乱/残留数与类别。
func TestCheckClassification(t *testing.T) {
	want := []struct {
		id       string
		peak, k  int
		mis, res int
		kind     string
	}{
		{"G1", 9, 8, 1, 0, KindTiny},
		{"G2", 9, 14, 0, 5, KindBig},
		{"G3", 14, 16, 0, 2, KindOK},
		{"G4", 14, 20, 0, 6, KindBig},
	}
	rows := Reconcile(SampleGroups())
	if len(rows) != len(want) {
		t.Fatalf("组数 %d != %d", len(rows), len(want))
	}
	for i, w := range want {
		v := rows[i].Verdict
		if rows[i].ID != w.id || v.Peak != w.peak || v.K != w.k ||
			v.Misplaced != w.mis || v.Residue != w.res || v.Kind != w.kind {
			t.Fatalf("%s: got{id=%s peak=%d k=%d 错乱=%d 残留=%d 类别=%s} want{%s %d %d %d %d %s}",
				w.id, rows[i].ID, v.Peak, v.K, v.Misplaced, v.Residue, v.Kind,
				w.id, w.peak, w.k, w.mis, w.res, w.kind)
		}
	}
}

// TestOverResidueIsExactlyDeltaOverTolerance 证明“残留超两个”时，
// 残留数与峰值的差值恰为 k − n：仅当 k − n > 2 触发，且此时
// 残留数 = (k − n)，即“峰值与池大小的差值”正好是超出的残留本身。
func TestOverResidueIsExactlyDeltaOverTolerance(t *testing.T) {
	for _, peak := range []int{9, 14} {
		for k := 0; k <= peak+5; k++ {
			v := Check(peak, k)
			over := v.Residue > ResidualTolerance
			if v.OverResidue != over {
				t.Fatalf("peak=%d k=%d: OverResidue 应为 %v", peak, k, over)
			}
			if over {
				if v.DeltaK() != v.Residue {
					t.Fatalf("peak=%d k=%d: 超残时 Δ=k−n=%d 应等于残留 %d", peak, k, v.DeltaK(), v.Residue)
				}
				if v.DeltaK() <= ResidualTolerance {
					t.Fatalf("peak=%d k=%d: 超残却 Δ≤R", peak, k)
				}
			}
		}
	}
}
