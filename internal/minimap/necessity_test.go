package minimap

import "testing"

// TestEveryFieldIsNecessary 逐字段证明 Necessity：
// 对每个必需字段 f，构造"只改变 f 的场景"，用去掉 f 的键查询，
// 必须命中旧条目；用含 f 的完整键查询，必须查出对应分量已更新。
// 这给出"缓存键必须包含哪些字段"的实证依据，而不是凭直觉列字段。
func TestEveryFieldIsNecessary(t *testing.T) {
	base := Scene{
		MapID: 7, Zoom: 1, RegionRev: 3, Terrain: 40,
		MarkerX: 240, MarkerY: 160, MarkerID: 1, MarkerRev: 1,
		PanX: 0, PanY: 0,
	}

	// 每个字段怎么变，以及对应的输出分量怎么取值。
	type probe struct {
		name    string
		mutate  func(*Scene)
		observe func(Bundle) int64
	}
	probes := map[Field]probe{
		FMapID:     {"map_id", func(s *Scene) { s.MapID = 8 }, func(b Bundle) int64 { return b.TerrainPix }},
		FZoom:      {"zoom", func(s *Scene) { s.Zoom = 2 }, func(b Bundle) int64 { return b.TerrainPix }},
		FRegionRev: {"region_rev", func(s *Scene) { s.RegionRev = 4 }, func(b Bundle) int64 { return b.TerrainPix }},
		FMarkerX:   {"marker_x", func(s *Scene) { s.MarkerX += 50 }, func(b Bundle) int64 { return int64(b.AnchorX) }},
		FMarkerY:   {"marker_y", func(s *Scene) { s.MarkerY += 50 }, func(b Bundle) int64 { return int64(b.AnchorY) }},
		FMarkerID:  {"marker_id", func(s *Scene) { s.MarkerID = 2 }, func(b Bundle) int64 { return b.MarkerID }},
		FMarkerRev: {"marker_rev", func(s *Scene) { s.MarkerRev = 2 }, func(b Bundle) int64 { return b.MarkerRev }},
	}

	for _, f := range RequiredFields() {
		p, ok := probes[f]
		if !ok {
			t.Fatalf("字段 %s 没有定义变化探针，说明它并不对应任何可观测输出", f)
		}

		// 不含 f 的键。
		without := make([]Field, 0, len(RequiredFields())-1)
		for _, x := range RequiredFields() {
			if x != f {
				without = append(without, x)
			}
		}

		c := NewCache()
		c.Put(KeyFor(without, base), compute(base))
		s1 := base
		p.mutate(&s1)

		if _, hit := c.Query(KeyFor(without, s1)); !hit {
			t.Fatalf("缺 %s 的键在 %s 变化后仍未命中，模型的假设不成立", f, p.name)
		}
		old := compute(base)
		got, _ := c.Query(KeyFor(without, s1))
		if p.observe(got) != p.observe(old) {
			t.Fatalf("缺 %s 时返回的条目应仍是旧值", f)
		}

		// 含 f 的键：应当未命中，重算后分量必然更新。
		c.Put(KeyFor(RequiredFields(), base), compute(base))
		if _, hit := c.Query(KeyFor(RequiredFields(), s1)); hit {
			t.Fatalf("含 %s 的完整键在 %s 变化后不应命中", f, p.name)
		}
		fresh := compute(s1)
		if p.observe(fresh) == p.observe(old) {
			t.Fatalf("%s 变化后输出分量没有改变，探针失效", p.name)
		}
	}
}

// TestFieldCountsDriveKeySize：键大小 = 地形依赖数 + 标记依赖数（两集不相交）。
// 少一个依赖，键小一位。
func TestFieldCountsDriveKeySize(t *testing.T) {
	if got := len(RequiredFields()); got != len(TerrainDeps())+len(MarkerDeps()) {
		t.Fatalf("|K|=%d，应为 |T|+|M|=%d", got, len(TerrainDeps())+len(MarkerDeps()))
	}
}

// TestSameFieldCountDifferentOutcome：字段数相同，字段不同，结论可以相反。
// 两个 4 字段键：一个含位置字段（跟得上），一个不含（停住）。
// 这说明"字段数够"不等于"字段对"，键的字段集合不可由字段数代替。
func TestSameFieldCountDifferentOutcome(t *testing.T) {
	withPos := Device{Name: "4 字段含位置", Zoom: 1,
		Present: []Field{FMapID, FZoom, FMarkerX, FMarkerY},
		StartX:  240, StartY: 160, PanX: 120, PanY: 0, RefreshOff: 10}
	withoutPos := Device{Name: "4 字段缺位置", Zoom: 1,
		Present: []Field{FMapID, FZoom, FMarkerID, FMarkerRev},
		StartX:  240, StartY: 160, PanX: 120, PanY: 0, RefreshOff: 10}

	if len(withPos.Present) != len(withoutPos.Present) {
		t.Fatalf("两个键应同为 4 字段：%d vs %d", len(withPos.Present), len(withoutPos.Present))
	}
	if Measure(withPos).MarkerStuck {
		t.Fatal("含位置字段的 4 字段键应跟得上")
	}
	if !Measure(withoutPos).MarkerStuck {
		t.Fatal("缺位置字段的 4 字段键应停住")
	}
}

// TestMissingMarkerRevFreezesIdentity：缺 marker_rev 时拖动照常，但标记的
// 状态版本（朝向/选中态）停在旧值——同一机制的另一个可观测面。
func TestMissingMarkerRevFreezesIdentity(t *testing.T) {
	pres := []Field{FMapID, FZoom, FRegionRev, FMarkerX, FMarkerY, FMarkerID}
	if d := (Device{Present: pres}); len(d.Missing()) != 1 || d.Missing()[0] != FMarkerRev {
		t.Fatalf("应只缺 marker_rev，实为 %v", d.Missing())
	}

	base := Scene{MapID: 7, Zoom: 1, RegionRev: 3, Terrain: 40,
		MarkerX: 240, MarkerY: 160, MarkerID: 1, MarkerRev: 1}
	c := NewCache()
	c.Put(KeyFor(pres, base), compute(base))

	turned := base
	turned.MarkerRev = 2 // 朝向变了，位置没变
	b, hit := c.Query(KeyFor(pres, turned))
	if !hit {
		t.Fatal("缺 marker_rev 的键应命中旧条目")
	}
	if b.MarkerRev != 1 {
		t.Fatalf("应返回旧状态版本 1，实为 %d", b.MarkerRev)
	}

	// 完整键则能察觉状态版本变化。
	c.Put(KeyFor(RequiredFields(), base), compute(base))
	if _, hit := c.Query(KeyFor(RequiredFields(), turned)); hit {
		t.Fatal("完整键在 marker_rev 变化后不应命中")
	}
}
