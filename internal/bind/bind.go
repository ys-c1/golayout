// Package bind 是一个最小的数据绑定模拟：
// 数据源按字段名投递值，元素按绑定的字段名匹配后才更新；
// 改名后旧名收不到值，匹配失败的元素保持上一帧的值（停住而非损坏）。
package bind

import "math"

// Frame 是上游一帧发布的记录：字段名 -> 值。
type Frame map[string]float64

// DataSource 按字段名保存上游最近一次投递的值。
// cur/ok 是客户端实际能按名字取到的视图；truth 是上游真值，
// 仅用于核对“停住期间显示值与真值的偏差”。
type DataSource struct {
	cur   map[string]float64
	ok    map[string]bool
	truth map[string]float64
}

// NewDataSource 建空数据源。
func NewDataSource() *DataSource {
	return &DataSource{
		cur:   map[string]float64{},
		ok:    map[string]bool{},
		truth: map[string]float64{},
	}
}

// Publish 投递一帧。delivered 按客户端读取的字段名命名（改名后旧名缺席），
// truth 按规范字段名命名（改名后上游仍在产生该值）。
func (d *DataSource) Publish(delivered, truth Frame) {
	// 每帧先清空投递视图：缺席的字段本帧就是“取不到”，而不是沿用旧值。
	d.cur = map[string]float64{}
	d.ok = map[string]bool{}
	for k, v := range delivered {
		d.cur[k] = v
		d.ok[k] = true
	}
	for k, v := range truth {
		d.truth[k] = v
	}
}

// Get 按绑定的字段名取值。这就是“更新条件 = 字段名匹配”：
// 名字对不上时 ok=false，调用方不得更新元素。
func (d *DataSource) Get(name string) (float64, bool) {
	ok := d.ok[name]
	if !ok {
		return 0, false
	}
	return d.cur[name], true
}

// Truth 取规范字段的上游真值，仅用于偏差核对。
func (d *DataSource) Truth(canonical string) float64 { return d.truth[canonical] }

// Element 是可被逐帧驱动的绑定元素。
type Element interface {
	// ID 是元素名。
	ID() string
	// Kind 是 直连 / 派生。
	Kind() string
	// Fields 是该元素按名读取的全部字段（派生元素有多个）。
	Fields() []string
	// Tick 推进一帧；frame 为帧号。
	Tick(frame int, d *DataSource)
	// Current 是当前显示值。
	Current() float64
	// Updates 是成功更新的帧数。
	Updates() int
	// Stalls 是匹配失败、保持上一帧的帧数。
	Stalls() int
	// StallFrame 是第一次停住的帧号，从未停住为 -1。
	StallFrame() int
	// Held 是停住期间每一帧的显示值，用于证明“值保持不变”。
	Held() []float64
	// MaxGap 是停住期间显示值与上游真值的最大绝对偏差。
	MaxGap() float64
}

// 公共统计字段。
type stats struct {
	updates    int
	stalls     int
	stallFrame int
	held       []float64
	maxGap     float64
}

func newStats() stats { return stats{stallFrame: -1} }

// recordStall 记录一次停住：显示值不动，累计与真值的偏差。
func (s *stats) recordStall(frame int, displayed, truthVal float64) {
	if s.stallFrame == -1 {
		s.stallFrame = frame
	}
	s.stalls++
	s.held = append(s.held, displayed) // 存的是当前显示值本身
	if g := math.Abs(displayed - truthVal); g > s.maxGap {
		s.maxGap = g
	}
}

// DirectElement 直连一个字段：字段名匹配上才更新，否则保持上一帧的值。
type DirectElement struct {
	Name      string
	Field     string // 绑定的字段名（按此名匹配）
	Canonical string // 规范字段名（核对真值用）
	Value     float64
	st        stats
}

// NewDirect 建直连元素。
func NewDirect(name, field, canonical string) *DirectElement {
	return &DirectElement{Name: name, Field: field, Canonical: canonical, st: newStats()}
}

func (e *DirectElement) ID() string       { return e.Name }
func (e *DirectElement) Kind() string     { return "直连" }
func (e *DirectElement) Fields() []string { return []string{e.Field} }
func (e *DirectElement) Current() float64 { return e.Value }
func (e *DirectElement) Updates() int     { return e.st.updates }
func (e *DirectElement) Stalls() int      { return e.st.stalls }
func (e *DirectElement) StallFrame() int  { return e.st.stallFrame }
func (e *DirectElement) Held() []float64  { return e.st.held }
func (e *DirectElement) MaxGap() float64  { return e.st.maxGap }

// Tick 一帧：更新条件就是字段名匹配。
func (e *DirectElement) Tick(frame int, d *DataSource) {
	v, ok := d.Get(e.Field)
	if !ok {
		// 名字匹配失败：不写 e.Value，保持上一帧的值。
		e.st.recordStall(frame, e.Value, d.Truth(e.Canonical))
		return
	}
	e.Value = v
	e.st.updates++
}

// DerivedElement 依赖多个字段计算派生值：任一依赖按名取不到就保持上一帧的派生值。
type DerivedElement struct {
	Name          string
	Deps          []string // 按名读取的依赖字段
	CanonicalDeps []string // 对应的规范字段（核对真值用）
	Fn            func(vals []float64) float64
	Value         float64
	st            stats
}

// NewDerived 建派生元素。
func NewDerived(name string, deps, canonical []string, fn func([]float64) float64) *DerivedElement {
	return &DerivedElement{
		Name: name, Deps: deps, CanonicalDeps: canonical, Fn: fn, st: newStats(),
	}
}

func (e *DerivedElement) ID() string       { return e.Name }
func (e *DerivedElement) Kind() string     { return "派生" }
func (e *DerivedElement) Fields() []string { return append([]string(nil), e.Deps...) }
func (e *DerivedElement) Current() float64 { return e.Value }
func (e *DerivedElement) Updates() int     { return e.st.updates }
func (e *DerivedElement) Stalls() int      { return e.st.stalls }
func (e *DerivedElement) StallFrame() int  { return e.st.stallFrame }
func (e *DerivedElement) Held() []float64  { return e.st.held }
func (e *DerivedElement) MaxGap() float64  { return e.st.maxGap }

// Tick 一帧：所有依赖都按名匹配上才重算派生值，否则保持上一帧的值。
func (e *DerivedElement) Tick(frame int, d *DataSource) {
	vals := make([]float64, len(e.Deps))
	for i, f := range e.Deps {
		v, ok := d.Get(f)
		if !ok {
			// 间接来源：依赖字段改名，派生值同样停住。
			truthVals := make([]float64, len(e.CanonicalDeps))
			for j, c := range e.CanonicalDeps {
				truthVals[j] = d.Truth(c)
			}
			e.st.recordStall(frame, e.Value, e.Fn(truthVals))
			return
		}
		vals[i] = v
	}
	e.Value = e.Fn(vals)
	e.st.updates++
}

// Affected 按“字段名匹配”静态推算受影响元素集合：
// 直连元素的绑定字段、派生元素的任一依赖命中改名字段即受影响。
func Affected(els []Element, renamedField string) []Element {
	var out []Element
	for _, e := range els {
		for _, f := range e.Fields() {
			if f == renamedField {
				out = append(out, e)
				break
			}
		}
	}
	return out
}
