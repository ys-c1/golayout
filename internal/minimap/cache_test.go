package minimap

import (
	"math"
	"testing"
)

func fullPresent() []Field { return RequiredFields() }

func TestRequiredFieldsAreUnion(t *testing.T) {
	req := RequiredFields()
	seen := map[Field]bool{}
	for _, f := range req {
		if seen[f] {
			t.Fatalf("字段 %s 重复", f)
		}
		seen[f] = true
	}
	for _, tf := range TerrainDeps() {
		for _, mf := range MarkerDeps() {
			if tf == mf {
				t.Fatalf("两类依赖不应相交，却共享 %s", tf)
			}
		}
	}
	if len(req) != len(TerrainDeps())+len(MarkerDeps()) {
		t.Fatalf("|K| 应为 |T|+|M|=%d，实为 %d", len(TerrainDeps())+len(MarkerDeps()), len(req))
	}
	if len(TerrainDeps())+len(MarkerDeps()) != 7 {
		t.Fatalf("示例应为 3+4=7 个字段，实为 %d", len(TerrainDeps())+len(MarkerDeps()))
	}
}

// 标记键只含地形字段：拖动不改变键，标记只在地形刷新时更新一次，之后停住。
func TestTerrainOnlyKeyStalls(t *testing.T) {
	d := Device{Name: "仅地形键", Present: TerrainDeps(), Zoom: 1,
		StartX: 240, StartY: 160, PanX: 120, PanY: 0, RefreshOff: 15}
	if miss := d.Missing(); len(miss) != 4 {
		t.Fatalf("应缺四个标记字段，实为 %v", miss)
	}
	st := Measure(d)
	if !st.MarkerStuck {
		t.Fatalf("仅地形键必定停住，实偏移 %v", st.MeasuredPx)
	}
	if st.LastUpdate != 15 {
		t.Fatalf("标记应只在地形刷新帧 15 更新一次，实为 %d", st.LastUpdate)
	}
	// 停住后的偏移 = 自最后一次更新以来走过的平移 = 120*(60-15)/60 = 90。
	want := d.PanX * float64(Frames-15) / float64(Frames)
	if math.Abs(st.PredictedPx-want) > 1 {
		t.Fatalf("停住偏移应约等于剩余平移 %v，实为 %v", want, st.PredictedPx)
	}
}

// 缺位置字段、只留身份与状态版本：投影坐标变了但键不变，标记停。
func TestMissingPositionStalls(t *testing.T) {
	pres := []Field{FMapID, FZoom, FRegionRev, FMarkerID, FMarkerRev}
	d := Device{Name: "缺位置", Present: pres, Zoom: 1,
		StartX: 240, StartY: 160, PanX: 120, PanY: 0, RefreshOff: 30}
	if miss := d.Missing(); len(miss) != 2 || miss[0] != FMarkerX || miss[1] != FMarkerY {
		t.Fatalf("应缺 marker_x/marker_y，实为 %v", miss)
	}
	st := Measure(d)
	if !st.MarkerStuck {
		t.Fatalf("缺位置字段时标记应停住，实偏移 %v", st.MeasuredPx)
	}
	if st.LastUpdate != 30 {
		t.Fatalf("标记应只在地形刷新帧 30 更新一次，实为 %d", st.LastUpdate)
	}
}

// 缺 marker_id/marker_rev、但位置字段在：拖动时键随位置每帧变化，标记跟得上。
// 这说明"缺一个标记字段就必停"是错的——缺的是哪个字段决定停不停。
func TestMissingIdentityStillTracksDuringDrag(t *testing.T) {
	pres := []Field{FMapID, FZoom, FRegionRev, FMarkerX, FMarkerY}
	d := Device{Name: "缺身份", Present: pres, Zoom: 1,
		StartX: 240, StartY: 160, PanX: 120, PanY: 0, RefreshOff: 15}
	if miss := d.Missing(); len(miss) != 2 {
		t.Fatalf("应缺 marker_id 与 marker_rev，实为 %v", miss)
	}
	st := Measure(d)
	if st.MarkerStuck {
		t.Fatalf("缺身份但位置在，拖动中不应停住，实偏移 %v", st.MeasuredPx)
	}
	if st.PredictedPx > 1e-9 {
		t.Fatalf("位置字段在时锚点应逐帧新鲜，预测偏移应为 0，实为 %v", st.PredictedPx)
	}
}

// 位置字段缺、region_rev 也缺：标记从第 0 帧起就停，地形刷新也拉不动它。
// 地形通道另走完整地形键，所以底图照常刷新——这就是"地形新、标记旧"。
func TestMissingRegionRevMarkerIgnoresRefresh(t *testing.T) {
	pres := []Field{FMapID, FZoom, FMarkerID}
	d := Device{Name: "缺 region_rev 与位置", Present: pres, Zoom: 1,
		StartX: 240, StartY: 160, PanX: 120, PanY: 0, RefreshOff: 18}
	if miss := d.Missing(); len(miss) != 4 {
		t.Fatalf("应缺 region_rev/marker_x/marker_y/marker_rev，实为 %v", miss)
	}
	st := Measure(d)
	if !st.TerrainOK {
		t.Fatalf("地形通道用完整地形键，底图应刷新：缓存 %d / 真值 %d",
			st.TerrainGot, st.TerrainWant)
	}
	if !st.MarkerStuck {
		t.Fatal("缺位置字段时标记应停住")
	}
	if st.LastUpdate != 0 {
		t.Fatalf("标记键不含 region_rev，应停在起始帧 0，实为 %d", st.LastUpdate)
	}
	if math.Abs(st.PredictedPx-d.PanX) > 1 {
		t.Fatalf("整段都停时偏移应约等于全程平移 %v，实为 %v", d.PanX, st.PredictedPx)
	}
}

// 键完整：地形与标记都跟得上，剩下的只是各标记的量化残差。
func TestCompleteKeyTracks(t *testing.T) {
	d := Device{Name: "满键", Present: fullPresent(), Zoom: 1,
		StartX: 240, StartY: 160, PanX: 120, PanY: -80, RefreshOff: 15}
	st := Measure(d)
	if !st.TerrainOK {
		t.Fatalf("地形应刷新，实得 %d / 应为 %d", st.TerrainGot, st.TerrainWant)
	}
	if st.MarkerStuck {
		t.Fatalf("完整键不应停住，偏移 %v px", st.MeasuredPx)
	}
	if st.PredictedPx > 1e-9 {
		t.Fatalf("完整键锚点应逐帧新鲜，预测偏移应为 0，实为 %v", st.PredictedPx)
	}
	slots := Slots()
	maxQ := 0.0
	for _, s := range slots {
		if s.QuantPx > maxQ {
			maxQ = s.QuantPx
		}
	}
	if st.MeasuredPx > maxQ*math.Sqrt2+1e-9 {
		t.Fatalf("完整键偏移应不超过量化步长对角值 %v，实为 %v", maxQ*math.Sqrt2, st.MeasuredPx)
	}
}

// 证明：缺字段时返回旧条目，而不是空值。
func TestStaleEntryNotMiss(t *testing.T) {
	s0 := Scene{MapID: 7, Zoom: 1, RegionRev: 3, Terrain: 40,
		MarkerX: 240, MarkerY: 160, MarkerID: 1, MarkerRev: 1}
	s1 := s0
	s1.Terrain = 41 // 地形像素已经重绘
	s1.MarkerID = 2 // 身份也变了
	s1.PanX = 60    // 场景里视口平移了

	pres := []Field{FMapID, FZoom, FRegionRev, FMarkerRev} // 缺位置与身份
	c := NewCache()
	c.Put(KeyFor(pres, s0), compute(s0))
	old := c.m[KeyFor(pres, s0).Serial()]

	b, ok := c.Query(KeyFor(pres, s1))
	if !ok {
		t.Fatal("缺字段的键应当命中旧条目，而不是未命中")
	}
	if b.Stamp != old.Stamp || b.Stamp == 0 {
		t.Fatalf("应返回有效旧条目（stamp=%d），实得 stamp=%d", old.Stamp, b.Stamp)
	}
	if b.TerrainVer != 40 || b.AnchorX != 240 {
		t.Fatalf("应返回旧地形(40)与旧锚点(240)，实为 (%d,%v)", b.TerrainVer, b.AnchorX)
	}

	// 严格查询对同一份场景会失败：缺字段时不是"旧值"，而是"查不到"。
	if _, ok := c.QueryStrict(KeyFor(pres, s1), RequiredFields()); ok {
		t.Fatal("严格查询对缺字段的键不应命中")
	}
	// 补全字段后严格查询才命中，且命中新写入的条目。
	c.Put(KeyFor(RequiredFields(), s1), compute(s1))
	nb, ok := c.QueryStrict(KeyFor(RequiredFields(), s1), RequiredFields())
	if !ok {
		t.Fatal("完整键的严格查询应当命中")
	}
	if nb.AnchorX != 180 {
		t.Fatalf("完整键应返回新锚点 180，实为 %v", nb.AnchorX)
	}
}

// 地形刷新与标记停住同时发生：地形像素版本在前进，标记快照仍是刷新时的旧值。
func TestTerrainFreshMarkerStale(t *testing.T) {
	pres := []Field{FMapID, FZoom, FRegionRev, FMarkerID, FMarkerRev} // 缺位置
	d := Device{Name: "地形新/标记旧", Present: pres, Zoom: 1,
		StartX: 240, StartY: 160, PanX: 120, PanY: 0, RefreshOff: 30}
	tl := Run(d)

	// 刷新帧 30 上标记重算一次，停在该帧应有的位置（240-120*30/60=180）。
	if got := tl.Frames[30].CachedX; math.Abs(got-180) > 1e-6 {
		t.Fatalf("刷新帧标记应停在该帧应有位置 180，实为 %v", got)
	}
	// 刷新之后：地形逐帧都是新的，标记却一直停在 180。
	for _, f := range tl.Frames[31:] {
		if f.CachedTerr != f.TrueTerrain {
			t.Fatalf("帧 %d 地形应已刷新：缓存 %d / 真值 %d",
				f.Index, f.CachedTerr, f.TrueTerrain)
		}
		if math.Abs(f.CachedX-180) > 1e-6 {
			t.Fatalf("帧 %d 标记应停在 180，实为 %v", f.Index, f.CachedX)
		}
		if math.Abs(f.CachedX-f.TrueX) < 1 {
			t.Fatalf("帧 %d 标记不应跟上：缓存 %v / 真值 %v", f.Index, f.CachedX, f.TrueX)
		}
	}
}

func TestQuant(t *testing.T) {
	if got := Quant(1.0, 2.0); got != 2 {
		t.Fatalf("Quant(1,2) 应为 2，实为 %v", got)
	}
	if got := Quant(0.4, 2.0); got != 0 {
		t.Fatalf("Quant(0.4,2) 应为 0，实为 %v", got)
	}
}
