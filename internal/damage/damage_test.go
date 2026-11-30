package damage

import (
	"math"
	"testing"
)

func TestMergeSumsValueAndUnionsMarkers(t *testing.T) {
	hits := []Hit{
		{Value: 100, Marker: 1},
		{Value: 200, Marker: 2},
		{Value: 50, Marker: 1}, // 与首条同标记，并集去重
		{Value: 30, Marker: 0}, // 无标记
	}
	m := Merge(hits)
	if m.Value != 380 {
		t.Fatalf("数值之和应为 380，实为 %d", m.Value)
	}
	if m.N != 4 {
		t.Fatalf("合并条数应为 4，实为 %d", m.N)
	}
	want := []Marker{1, 2}
	if len(m.Markers) != len(want) {
		t.Fatalf("并集应为 %v，实为 %v", want, m.Markers)
	}
	for i := range want {
		if m.Markers[i] != want[i] {
			t.Fatalf("并集升序应为 %v，实为 %v", want, m.Markers)
		}
	}
}

// TestFirstOnlyLosesMarker 构造首条不带标记、后续带标记的合并，
// 证明取首条会丢标记，并集不丢。
func TestFirstOnlyLosesMarker(t *testing.T) {
	hits := []Hit{
		{Value: 60, Marker: 0},
		{Value: 90, Marker: 1},
		{Value: 70, Marker: 2},
	}
	first := MergeFirstOnly(hits)
	if len(first.Markers) != 0 {
		t.Fatalf("取首条应无标记，实为 %v", first.Markers)
	}
	miss := Missing(Merge(hits).Markers, first.Markers)
	if len(miss) != 2 || miss[0] != 1 || miss[1] != 2 {
		t.Fatalf("应缺 [1 2]，实为 %v", miss)
	}
	if got := Missing(Merge(hits).Markers, Merge(hits).Markers); len(got) != 0 {
		t.Fatalf("并集对自身的集合差应为空，实为 %v", got)
	}
}

func TestInlineWidthLinearInMarkerKinds(t *testing.T) {
	mt := Metrics{DigitW: 10, MarkW: 12, GapW: 3}
	base := InlineWidth(Merged{Value: 1000, Markers: nil}, mt) // d=4, k=0
	step := mt.MarkW + mt.GapW
	prev := base
	for k := 1; k <= 4; k++ {
		markers := make([]Marker, k)
		for i := range markers {
			markers[i] = Marker(i + 1)
		}
		w := InlineWidth(Merged{Value: 1000, Markers: markers}, mt)
		if math.Abs((w-prev)-step) > 1e-9 {
			t.Fatalf("k=%d 宽度增量应为 %v，实为 %v", k, step, w-prev)
		}
		prev = w
	}
}

func TestRetainSetBoundedByLevels(t *testing.T) {
	hits := []Hit{
		{Value: 1, Marker: 2},
		{Value: 1, Marker: 4},
		{Value: 1, Marker: 4}, // 重复
		{Value: 1, Marker: 1},
	}
	set := RetainSet(hits)
	if len(set) != 3 {
		t.Fatalf("并集大小应为 3，实为 %d (%v)", len(set), set)
	}
	for L := 1; L <= 4; L++ {
		if got := MaxRetained(L); got != L {
			t.Fatalf("L=%d 上界应为 %d，实为 %d", L, L, got)
		}
		if len(set) > MaxRetained(4) {
			t.Fatalf("保留集合 %v 超过等级数上界", set)
		}
	}
}

func TestLayoutFitInlineThenBadge(t *testing.T) {
	mt := Metrics{DigitW: 10, MarkW: 12, GapW: 3, BoxW: 90, BadgeW: 8, BadgeCap: 2}
	// 数值 1000（4 位=40）+ 2 标记(2*15=30) = 70 ≤ 90，内联
	small := Merge([]Hit{{Value: 500, Marker: 1}, {Value: 500, Marker: 2}})
	fit := LayoutFit(small, mt)
	if fit.Mode != Inline || fit.FellBack {
		t.Fatalf("应内联，实为 %+v", fit)
	}
	// 4 标记：40 + 4*15 = 100 > 90，降级角标，cap=2，折叠 2 个
	big := Merge([]Hit{
		{Value: 500, Marker: 1},
		{Value: 200, Marker: 2},
		{Value: 200, Marker: 3},
		{Value: 100, Marker: 4},
	})
	fit = LayoutFit(big, mt)
	if fit.Mode != Badge || !fit.FellBack {
		t.Fatalf("应降级角标，实为 %+v", fit)
	}
	if len(fit.Badges) != 2 || fit.OverflowN != 2 {
		t.Fatalf("角标应并列 2 个折叠 2 个，实为 %+v", fit)
	}
	if math.Abs(fit.BadgeW-3*mt.BadgeW) > 1e-9 { // 2 角标 + 1 个 +n
		t.Fatalf("角标区宽应为 %v，实为 %v", 3*mt.BadgeW, fit.BadgeW)
	}
}
