package minimap

import "math"

// 示例标定参数（报告中所有数值都可换参复算）。
const (
	DefaultGridPx = 20.0 // 一格的基准像素宽（px/格）
	MarkerCount   = 8    // 动态标记个数
	Frames        = 60   // 一次拖动的刷新帧数
)

// Slot 是八个标记中的一个：相对锚点的固定偏移、图标边长、渲染量化步长。
// 八个标记共用同一个锚点，所以锚点一旧，八个标记一起停在旧位置。
type Slot struct {
	DX, DY  float64 // 相对锚点的固定偏移 px
	SizePx  float64 // 图标边长
	QuantPx float64 // 该标记的渲染量化步长 q_i
}

// Slots 返回示例的八个标记槽位，尺寸 16..30 px，量化步长取边长的 1/8。
func Slots() [MarkerCount]Slot {
	var out [MarkerCount]Slot
	ring := 18.0
	for i := 0; i < MarkerCount; i++ {
		a := 2 * math.Pi * float64(i) / MarkerCount
		size := 16.0 + 2.0*float64(i)
		out[i] = Slot{
			DX:      ring * math.Cos(a),
			DY:      ring * math.Sin(a),
			SizePx:  size,
			QuantPx: math.Max(1, size/8),
		}
	}
	return out
}

// minSlotQuant 是八个标记里最细的量化步长，作为"算不算停住"的门槛。
func minSlotQuant(slots [MarkerCount]Slot) float64 {
	m := slots[0].QuantPx
	for _, s := range slots[1:] {
		if s.QuantPx < m {
			m = s.QuantPx
		}
	}
	return m
}

// Device 是一台机型在兼容性矩阵里的渲染配置。
type Device struct {
	Name    string
	Present []Field // 该机型标记查询键实际填入的字段（可见键）

	Zoom float64 // 缩放档位，决定一格像素宽 g

	StartX, StartY float64 // 拖动前标记在视口里的位置
	PanX, PanY     float64 // 一次拖动的视口累计平移（px，向右下为正）

	// RefreshOff 是该机型第一次地形刷新发生的帧号（0..Frames）。
	// 地形刷新只改 region_rev；region_rev 不在标记键里时，它不会让标记重查。
	RefreshOff int
}

// Matrix 是兼容性矩阵上的四台机型。完整键是 地形 3 字段 + 标记 4 字段 = 7 字段。
// 各机型标记键的字段数取 7、4、3、4，覆盖三种与四种字段两档：
//
//	Pixel 7     7 字段（满键，对照）                      → 不停
//	Galaxy S21  4 字段 map_id/zoom/region_rev/marker_id  → 停（缺位置与状态版本）
//	iPhone 13   3 字段 map_id/zoom/marker_id             → 停（缺位置、状态版本、region_rev）
//	Xiaomi 12   4 字段 map_id/zoom/marker_x/marker_y     → 不停（位置在键里）
func Matrix() []Device {
	return []Device{
		{Name: "Pixel 7", Present: RequiredFields(), Zoom: 1,
			StartX: 240, StartY: 160, PanX: 120, PanY: 0, RefreshOff: 15},
		{Name: "Galaxy S21", Present: []Field{FMapID, FZoom, FRegionRev, FMarkerID}, Zoom: 1,
			StartX: 240, StartY: 160, PanX: 120, PanY: 0, RefreshOff: 13},
		{Name: "iPhone 13", Present: []Field{FMapID, FZoom, FMarkerID}, Zoom: 1.5,
			StartX: 240, StartY: 160, PanX: 120, PanY: 0, RefreshOff: 18},
		{Name: "Xiaomi 12", Present: []Field{FMapID, FZoom, FMarkerX, FMarkerY}, Zoom: 1,
			StartX: 240, StartY: 160, PanX: 120, PanY: 0, RefreshOff: 11},
	}
}

// Missing 返回该机型标记键缺少的字段，按 RequiredFields 的顺序。
func (d Device) Missing() []Field {
	have := map[Field]bool{}
	for _, f := range d.Present {
		have[f] = true
	}
	out := make([]Field, 0, len(fieldNames))
	for _, f := range RequiredFields() {
		if !have[f] {
			out = append(out, f)
		}
	}
	return out
}

// Has 报告机型键里是否含某字段。
func (d Device) Has(f Field) bool {
	for _, x := range d.Present {
		if x == f {
			return true
		}
	}
	return false
}

// GridPx 返回该机型下小地图一格的像素宽度 g。
func (d Device) GridPx() float64 { return DefaultGridPx * d.Zoom }

// Counts 返回标记键里地形字段数与标记字段数，以及总字段数。
func (d Device) Counts() (terrain, marker, total int) {
	for _, f := range d.Present {
		if f.IsTerrain() {
			terrain++
		} else {
			marker++
		}
	}
	return terrain, marker, terrain + marker
}

// Scene 是某一时刻的场景真实状态。
type Scene struct {
	MapID     int64
	Zoom      float64
	RegionRev int64
	Terrain   int64   // 地形像素版本，仅用于核对
	MarkerX   float64 // 标记世界坐标
	MarkerY   float64
	MarkerID  int64
	MarkerRev int64
	PanX      float64
	PanY      float64
}

// MarkerScreen 返回标记在当前场景下应显示的视口坐标：世界坐标减视口平移。
func (s Scene) MarkerScreen() (x, y float64) { return s.MarkerX - s.PanX, s.MarkerY - s.PanY }

// KeyFor 用一组字段从场景构造键。
// 标记位置取视口坐标（世界坐标减视口平移），拖动时它才随帧变化；
// 用世界坐标作键的话，拖动期间键根本不会变，任何机型都会停住。
func KeyFor(present []Field, s Scene) Key {
	mx, my := s.MarkerScreen()
	all := map[Field]int64{
		FMapID:     s.MapID,
		FZoom:      int64(math.Round(s.Zoom * 100)),
		FRegionRev: s.RegionRev,
		FMarkerX:   int64(math.Round(mx * 100)),
		FMarkerY:   int64(math.Round(my * 100)),
		FMarkerID:  s.MarkerID,
		FMarkerRev: s.MarkerRev,
	}
	k := NewKey()
	for _, f := range present {
		k = k.With(f, all[f])
	}
	return k
}

// Frame 是一次刷新后的观测：场景真值 + 缓存返回的快照。
type Frame struct {
	Index       int     // 帧号（0..Frames）
	TrueX       float64 // 标记应有的视口位置
	TrueY       float64
	CachedX     float64 // 标记查询返回的位置
	CachedY     float64
	TrueTerrain int64 // 地形通道本帧应有的地形指纹
	CachedTerr  int64 // 地形通道本帧取到的地形指纹
	MarkerHit   bool  // 标记查询是否命中旧条目
	TerrainHit  bool  // 地形通道是否命中
}

// Timeline 是一次拖动的逐帧观测。
type Timeline struct {
	Device Device
	Frames []Frame
}

// fingerprint 把地形三字段混合成一个指纹：任一字段变了，指纹就变。
// 地形通道据此判断底图是否需要重绘。
func fingerprint(s Scene) int64 {
	z := int64(math.Round(s.Zoom * 100))
	return s.MapID*1_000_003 ^ z*10_007 ^ s.RegionRev*101
}

// compute 是缓存未命中时的重算：从当前场景算出整条渲染快照。
func compute(s Scene) Bundle {
	x, y := s.MarkerScreen()
	return Bundle{
		TerrainPix: fingerprint(s), TerrainVer: s.Terrain,
		AnchorX: x, AnchorY: y, MarkerID: s.MarkerID, MarkerRev: s.MarkerRev,
	}
}

// terrainKey 是地形通道的键：始终包含全部地形依赖，故地形永远是最新版。
func terrainKey(s Scene) Key { return KeyFor(TerrainDeps(), s) }

// Run 跑一次拖动。
//
// 每帧走两条键路径，查的是同一个缓存：
//   - 地形通道用完整地形键（地形依赖齐全）→ 命中或重算，永远是当前地形版本；
//   - 标记查询用机型可见键 → 缺标记位置字段时，拖动期间键不变，命中旧条目。
//
// 这就是"地形刷新了、标记却停在旧位置"的机制：两条路径的键不同，
// 缓存对地形是新鲜的，对标记却一直是同一把钥匙。
func Run(d Device) Timeline {
	base := Scene{
		MapID: 7, Zoom: d.Zoom, RegionRev: 3, Terrain: 40,
		MarkerX: d.StartX, MarkerY: d.StartY, MarkerID: 1, MarkerRev: 1,
	}
	c := NewCache()
	tl := Timeline{Device: d}

	for i := 0; i <= Frames; i++ {
		s := base
		s.PanX = d.PanX * float64(i) / float64(Frames)
		s.PanY = d.PanY * float64(i) / float64(Frames)
		if d.RefreshOff > 0 && i >= d.RefreshOff {
			s.RegionRev = base.RegionRev + 1
			s.Terrain = base.Terrain + 1 // 地形重绘一版
		}

		tb, tRecomputed := c.Resolve(terrainKey(s), func() Bundle { return compute(s) })
		// 标记查询与地形通道用同一把缓存、不同的键。为了不让两条键路径互相"搭便车"
		// （标记键恰好等于地形键时地形刷新会顺带重算标记），标记键统一加一个命名空间位。
		markerKey := markerNamespace(KeyFor(d.Present, s))
		mb, mRecomputed := c.Resolve(markerKey, func() Bundle { return compute(s) })

		x, y := s.MarkerScreen()
		tl.Frames = append(tl.Frames, Frame{
			Index: i, TrueX: x, TrueY: y,
			CachedX: mb.AnchorX, CachedY: mb.AnchorY,
			TrueTerrain: fingerprint(s), CachedTerr: tb.TerrainPix,
			MarkerHit: !mRecomputed, TerrainHit: !tRecomputed,
		})
	}
	return tl
}

// markerNamespace 把标记查询键与地形键隔开：地形键不含标记字段，标记键不含
// 除地形字段外的额外字段；两者若恰好相等，地形刷新会让标记顺带重算，掩盖缺陷。
// 用一个保留字段充当命名空间，序列化后两把键必然不同。
const FNamespace Field = 100

func markerNamespace(k Key) Key { return k.With(FNamespace, 1) }

// Last 返回最后一帧。
func (t Timeline) Last() Frame { return t.Frames[len(t.Frames)-1] }

// Stall 汇总一台机型的停住判定与偏移。
type Stall struct {
	Device      string
	Missing     []Field
	TerrainOK   bool // 底图是否刷新到新版本
	MarkerStuck bool // 是否有标记停在旧位置
	// PredictedPx 是连续量预测：最后一帧应有位置与查询位置之差（px）。
	PredictedPx float64
	// MeasuredPx 是逐个标记量化后测得的最大偏移（px）。
	MeasuredPx float64
	// DeviationPx = MeasuredPx - PredictedPx，即量化带来的偏差。
	DeviationPx float64
	// OffsetCells 把测得偏移折成格数。
	OffsetCells float64
	// TerrainGot / TerrainWant 区分"地形刷新了"与"只标记停"。
	TerrainGot, TerrainWant int64
	// StuckMarker 是偏移最大的标记序号；PerMarker 是逐标记偏移。
	StuckMarker int
	PerMarker   [MarkerCount]float64
	// LastRecompute 是标记查询最后一次重算的帧号；-1 表示整段都命中（键与地形键重合）。
	LastRecompute int
	// LastUpdate 是标记快照最后一次变化的帧号；之后标记就停在那里了。
	LastUpdate int
	// MarkerHits 是标记查询命中旧条目的帧数。
	MarkerHits int
}

// Measure 对一台机型跑一次拖动并给出结论。
func Measure(d Device) Stall {
	tl := Run(d)
	last := tl.Last()
	slots := Slots()

	predicted := math.Hypot(last.TrueX-last.CachedX, last.TrueY-last.CachedY)

	var per [MarkerCount]float64
	measured, arg := 0.0, 0
	for i, s := range slots {
		gx, gy := last.CachedX+s.DX, last.CachedY+s.DY
		wx, wy := last.TrueX+s.DX, last.TrueY+s.DY
		off := math.Hypot(Quant(gx, s.QuantPx)-Quant(wx, s.QuantPx),
			Quant(gy, s.QuantPx)-Quant(wy, s.QuantPx))
		per[i] = off
		if off > measured {
			measured, arg = off, i
		}
	}

	lastRe, hits := -1, 0
	lastUp := 0
	for k, f := range tl.Frames {
		if !f.MarkerHit {
			lastRe = f.Index
		}
		if k > 0 && (f.CachedX != tl.Frames[k-1].CachedX || f.CachedY != tl.Frames[k-1].CachedY) {
			lastUp = f.Index
		}
		if k > 0 && f.MarkerHit {
			hits++
		}
	}

	return Stall{
		Device:        d.Name,
		Missing:       d.Missing(),
		TerrainOK:     last.CachedTerr == last.TrueTerrain,
		MarkerStuck:   measured >= minSlotQuant(slots)-1e-9,
		PredictedPx:   predicted,
		MeasuredPx:    measured,
		DeviationPx:   measured - predicted,
		OffsetCells:   measured / d.GridPx(),
		TerrainGot:    last.CachedTerr,
		TerrainWant:   last.TrueTerrain,
		StuckMarker:   arg,
		PerMarker:     per,
		LastRecompute: lastRe,
		LastUpdate:    lastUp,
		MarkerHits:    hits,
	}
}

// Quant 把标记位置按最小可见步长 q 量化，模拟渲染层取整。
func Quant(v, q float64) float64 { return math.Round(v/q) * q }

// IsTerrain 报告字段是否属于地形依赖。
func (f Field) IsTerrain() bool {
	for _, t := range TerrainDeps() {
		if f == t {
			return true
		}
	}
	return false
}
