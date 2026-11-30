// Package minimap 小地图渲染缓存：地形与动态标记共享一条渲染快照。
//
// 缺陷模型：标记位置不是每帧从场景状态直接取的，而是走一次"地形缓存"的键控查询。
// 缓存是 cache-aside：键命中就返回已存的快照，未命中才重算并写入。
// 如果查询键缺了标记位置字段，拖动期间键就保持不变（地形字段也不变），
// 查询会一直命中上一次写入的快照——标记停在旧位置，而不是查不到而消失。
package minimap

import (
	"fmt"
	"sort"
	"strings"
)

// Field 是渲染快照的依赖字段。
type Field int

const (
	// 地形部分依赖三种字段。
	FMapID     Field = iota // 地图/区域编号
	FZoom                   // 缩放档位（决定格宽 g）
	FRegionRev              // 地形瓦片集版本（每次地形重绘 +1）

	// 标记部分依赖四种字段。
	FMarkerX   // 标记在视口里的 X（世界坐标减视口平移）
	FMarkerY   // 标记在视口里的 Y
	FMarkerID  // 标记身份（目标类型/图标集）
	FMarkerRev // 标记状态版本（朝向、选中态、闪烁相位）
)

var fieldNames = [...]string{
	FMapID:     "map_id",
	FZoom:      "zoom",
	FRegionRev: "region_rev",
	FMarkerX:   "marker_x",
	FMarkerY:   "marker_y",
	FMarkerID:  "marker_id",
	FMarkerRev: "marker_rev",
}

// String 返回字段名。
func (f Field) String() string {
	if int(f) >= 0 && int(f) < len(fieldNames) {
		return fieldNames[f]
	}
	return fmt.Sprintf("field(%d)", int(f))
}

// TerrainDeps 是地形部分依赖的字段（三种）。
func TerrainDeps() []Field { return []Field{FMapID, FZoom, FRegionRev} }

// MarkerDeps 是标记部分依赖的字段（四种）。
func MarkerDeps() []Field { return []Field{FMarkerX, FMarkerY, FMarkerID, FMarkerRev} }

// RequiredFields 是渲染快照必须进键的字段：地形依赖 ∪ 标记依赖。
// 两类依赖不相交，所以 |K| = |T|+|M|；本例 3+4=7。
// 任一类多一个依赖，键就大一位——集合大小由地形与标记各自的依赖数共同决定。
func RequiredFields() []Field {
	return []Field{FMapID, FZoom, FRegionRev, FMarkerX, FMarkerY, FMarkerID, FMarkerRev}
}

// Key 是查询键。Values 只记录调用方实际填入的字段，缺席字段不参与序列化。
type Key struct {
	Values map[Field]int64
}

// NewKey 建空键。
func NewKey() Key { return Key{Values: map[Field]int64{}} }

// With 返回填入了某字段的新键（不改原键）。
func (k Key) With(f Field, v int64) Key {
	n := NewKey()
	for kk, vv := range k.Values {
		n.Values[kk] = vv
	}
	n.Values[f] = v
	return n
}

// Has 报告键里是否含某字段。
func (k Key) Has(f Field) bool {
	_, ok := k.Values[f]
	return ok
}

// Serial 把键序列化成缓存索引。只有出现的字段参与，缺席字段被整个跳过——
// 这正是缺字段的键会与不同状态的键相等、命中旧条目的原因。
func (k Key) Serial() string {
	fs := make([]int, 0, len(k.Values))
	for f := range k.Values {
		fs = append(fs, int(f))
	}
	sort.Ints(fs)
	var b strings.Builder
	for _, fi := range fs {
		f := Field(fi)
		fmt.Fprintf(&b, "%s=%d;", f, k.Values[f])
	}
	return b.String()
}

// Missing 返回键相对 required 缺了哪些字段，按 required 的顺序。
func (k Key) Missing(required []Field) []Field {
	out := make([]Field, 0, len(required))
	for _, f := range required {
		if !k.Has(f) {
			out = append(out, f)
		}
	}
	return out
}

// Complete 报告键是否覆盖 required 的全部字段。
func (k Key) Complete(required []Field) bool { return len(k.Missing(required)) == 0 }

// Bundle 是缓存里的一条渲染快照：地形指纹 + 标记层锚点 + 标记身份与状态。
// 八个标记共用同一锚点（各自再加固定偏移），所以锚点一旧，整层标记一起停。
// 每个依赖字段都对应一个可观测的输出分量：
//
//	map_id/zoom/region_rev → TerrainPix（地形指纹）
//	marker_x/marker_y      → AnchorX/AnchorY
//	marker_id              → MarkerID
//	marker_rev             → MarkerRev（朝向/选中态）
type Bundle struct {
	TerrainPix int64   // 地形指纹，由 map_id/zoom/region_rev 混合而成
	TerrainVer int64   // 地形版本号，仅便于人读
	AnchorX    float64 // 标记在视口里的位置
	AnchorY    float64
	MarkerID   int64
	MarkerRev  int64
	Stamp      int64 // 写入序号，用来确认命中的是旧条目
}

// Cache 是按 Key.Serial 索引的 cache-aside 缓存。
type Cache struct {
	m      map[string]Bundle
	serial int64
	Hits   int
	Misses int
	Writes int
}

// NewCache 建空缓存。
func NewCache() *Cache { return &Cache{m: map[string]Bundle{}} }

// Query 只做查表，不重算。命中返回旧快照；未命中返回零值与 false。
// 注意：缺字段本身不会让查询失败——缺席字段不参与索引，键因此可能与旧条目相等。
func (c *Cache) Query(k Key) (Bundle, bool) {
	b, ok := c.m[k.Serial()]
	if ok {
		c.Hits++
	} else {
		c.Misses++
	}
	return b, ok
}

// QueryStrict 是修复后的语义：键必须覆盖 required，且索引全等才命中。
// 缺字段的键在这里必然未命中。用它可反证线上是宽松匹配：
// 宽松匹配给出旧条目，严格匹配给出未命中。
func (c *Cache) QueryStrict(k Key, required []Field) (Bundle, bool) {
	if !k.Complete(required) {
		c.Misses++
		return Bundle{}, false
	}
	b, ok := c.m[k.Serial()]
	if ok {
		c.Hits++
	} else {
		c.Misses++
	}
	return b, ok
}

// Put 写入快照。
func (c *Cache) Put(k Key, b Bundle) {
	c.serial++
	b.Stamp = c.serial
	c.m[k.Serial()] = b
	c.Writes++
}

// Resolve 是 cache-aside 查询入口：命中直接用旧值，未命中才调用 compute 重算并写入。
// 第二个返回值报告本次是否重算。
func (c *Cache) Resolve(k Key, compute func() Bundle) (Bundle, bool) {
	if b, ok := c.Query(k); ok {
		return b, false
	}
	b := compute()
	c.Put(k, b)
	return b, true
}

// Len 返回缓存条目数。
func (c *Cache) Len() int { return len(c.m) }
