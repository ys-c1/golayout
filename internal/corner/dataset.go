package corner

import (
	"fmt"
	"sort"
)

// Element 是一个 HUD 元素：名字、锚定的屏幕角、尺寸，
// 以及相对该角安全区基准边距的额外偏移 DX、DY（沿屏幕向内为正）。
// 元素到屏幕两条边的实际距离是 Device.Margin + DX 与 Device.Margin + DY。
type Element struct {
	Name   string
	Corner Corner
	DX, DY float64
	W, H   float64
}

// RectIn 返回元素在机型 d 上的屏幕矩形。
func (e Element) RectIn(d Device) Rect {
	dx := d.Margin + e.DX
	dy := d.Margin + e.DY
	switch e.Corner {
	case TopLeft:
		return Rect{X: dx, Y: dy, W: e.W, H: e.H}
	case TopRight:
		return Rect{X: d.W - dx - e.W, Y: dy, W: e.W, H: e.H}
	case BottomLeft:
		return Rect{X: dx, Y: d.H - dy - e.H, W: e.W, H: e.H}
	default:
		return Rect{X: d.W - dx - e.W, Y: d.H - dy - e.H, W: e.W, H: e.H}
	}
}

// SampleElement 是示例 HUD 的 12 个四角元素（每角 3 个）。坐标单位 px。
// DX/DY 是相对安全区的偏移：最小的四个元素压在安全区基准线上（DX 或 DY 为 0）。
var SampleElement = []Element{
	{"TL.score_icon", TopLeft, 0, 0, 12, 12},
	{"TL.combo_label", TopLeft, 16, 0, 28, 12},
	{"TL.objective_bar", TopLeft, 0, 16, 60, 8},
	{"TR.radar_icon", TopRight, 2, 2, 10, 10},
	{"TR.ammo_label", TopRight, 0, 12, 30, 10},
	{"TR.menu_button", TopRight, 0, 24, 24, 24},
	{"BL.skill_icon", BottomLeft, 2, 0, 12, 12},
	{"BL.stamina_bar", BottomLeft, 0, 12, 16, 16},
	{"BL.chat_line", BottomLeft, 0, 28, 28, 10},
	{"BR.status_dot", BottomRight, 0, 2, 12, 12},
	{"BR.timer", BottomRight, 0, 12, 24, 16},
	{"BR.ping", BottomRight, 0, 28, 16, 10},
}

// Device 是一组机型参数。Margin 是安全区基准边距（元素到屏幕边的最小距离），
// Radius 是该机型的屏幕圆角半径。
type Device struct {
	Name   string
	W, H   float64
	Margin float64
	Radius float64
}

// SampleDevice 是四组对照机型：2 种基准边距 × 2 种圆角半径。
var SampleDevice = []Device{
	{"M1 720×1280", 720, 1280, 4, 24},
	{"M2 1080×2400", 1080, 2400, 4, 32},
	{"M3 1440×3120", 1440, 3120, 6, 24},
	{"M4 2208×1840", 2208, 1840, 6, 32},
}

// Measure 是单个元素在单台机型上的测量结果。
type Measure struct {
	Element  Element
	Rect     Rect
	A, B     float64 // 到对应角两条边的距离
	Touch    float64 // h(a,b)，裁切阈值半径
	Distance float64 // 到屏幕角的欧氏距离
	Analytic float64 // 解析裁切面积 px²
	Raster   float64 // 超采样栅格裁切面积 px²（独立实测）
	Pixels   int     // 1px 网格上被裁的像素中心数（实测像素）
	Depth    float64 // 最大裁切深度 px
	Inset    float64 // 使裁切归零的最小内缩 px
	Clipped  bool
}

// MeasureElement 计算一个元素在一台机型上的全部量。
func MeasureElement(e Element, d Device) Measure {
	rect := e.RectIn(d)
	a, b := Gap(rect, d.W, d.H, e.Corner)
	m := Measure{
		Element: e, Rect: rect, A: a, B: b,
		Touch: TouchRadius(a, b), Distance: CornerDistance(a, b),
	}
	m.Analytic = ClipArea(rect, d.W, d.H, d.Radius, e.Corner)
	m.Raster = RasterClipArea(rect, d.W, d.H, d.Radius, e.Corner, 64)
	m.Pixels = PixelCount(rect, d.W, d.H, d.Radius, e.Corner)
	m.Depth = ClipDepth(a, b, e.W, e.H, d.Radius)
	m.Clipped = m.Analytic > 0
	if m.Clipped {
		m.Inset = MinInset(a, b, d.Radius)
	}
	return m
}

// DeviceResult 是一台机型的完整测量。
type DeviceResult struct {
	Device     Device
	Measures   []Measure
	Clipped    []Measure
	SumClip    float64
	SumRaster  float64
	MaxInset   float64
	InsetElem  string
	PerCorner  [4]float64 // 各角所需最大内缩
	CornerElem [4]string  // 各角决定内缩的元素名
	// 左/右/上/下四侧内缩（同侧两个角取大），以及由它们决定的收缩量。
	Left, Right, Top, Bottom float64
	Width0                   float64 // 原始可用宽度 W - 2*Margin
	WidthAfter               float64 // 左右内缩后的可用宽度
	Height0                  float64 // 原始可用高度 H - 2*Margin
	HeightAfter              float64 // 上下内缩后的可用高度
}

// AnalyzeDevice 测量一台机型上的全部元素。
func AnalyzeDevice(d Device, els []Element) DeviceResult {
	res := DeviceResult{Device: d, Width0: d.W - 2*d.Margin, Height0: d.H - 2*d.Margin}
	for _, e := range els {
		m := MeasureElement(e, d)
		res.Measures = append(res.Measures, m)
		if m.Clipped {
			res.Clipped = append(res.Clipped, m)
			res.SumClip += m.Analytic
			res.SumRaster += m.Raster
		}
		if m.Inset > res.MaxInset {
			res.MaxInset, res.InsetElem = m.Inset, e.Name
		}
		if m.Inset > res.PerCorner[e.Corner] {
			res.PerCorner[e.Corner] = m.Inset
			res.CornerElem[e.Corner] = e.Name
		}
	}
	res.Left = maxf(res.PerCorner[TopLeft], res.PerCorner[BottomLeft])
	res.Right = maxf(res.PerCorner[TopRight], res.PerCorner[BottomRight])
	res.Top = maxf(res.PerCorner[TopLeft], res.PerCorner[TopRight])
	res.Bottom = maxf(res.PerCorner[BottomLeft], res.PerCorner[BottomRight])
	res.WidthAfter = res.Width0 - res.Left - res.Right
	res.HeightAfter = res.Height0 - res.Top - res.Bottom
	return res
}

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// RadiusCount 是半径扫描的一个采样点。
type RadiusCount struct {
	Radius   float64
	Clipped  int
	OverArea int // 面积 > 8 px²
	OverDeep int // 最大裁切深度 > 8 px
	SumClip  float64
}

// RadiusSweep 对一台机型按 step 扫描圆角半径，统计被裁元素个数。
func RadiusSweep(d Device, els []Element, lo, hi, step float64) []RadiusCount {
	var out []RadiusCount
	for r := lo; r <= hi+1e-9; r += step {
		dd := d
		dd.Radius = r
		rc := RadiusCount{Radius: r}
		for _, e := range els {
			rect := e.RectIn(dd)
			a, b := Gap(rect, dd.W, dd.H, e.Corner)
			A := ClipAreaLocal(a, b, e.W, e.H, r)
			if A > 0 {
				rc.Clipped++
			}
			if A > 8 {
				rc.OverArea++
			}
			if ClipDepth(a, b, e.W, e.H, r) > 8 {
				rc.OverDeep++
			}
			rc.SumClip += A
		}
		out = append(out, rc)
	}
	return out
}

// CountMonotone 检查裁切集合大小是否随半径单调不减。
func CountMonotone(sweep []RadiusCount) bool {
	for i := 1; i < len(sweep); i++ {
		if sweep[i].Clipped < sweep[i-1].Clipped {
			return false
		}
	}
	return true
}

// MaxInsetFor 返回使全部元素裁切归零的统一内缩量（各元素需求的最大值）。
func MaxInsetFor(d Device, els []Element) (float64, string) {
	best, name := 0.0, ""
	for _, e := range els {
		rect := e.RectIn(d)
		a, b := Gap(rect, d.W, d.H, e.Corner)
		if v := MinInset(a, b, d.Radius); v > best {
			best, name = v, e.Name
		}
	}
	return best, name
}

// OverThreshold 返回裁切面积 > thr px² 的元素，按面积降序。
func OverThreshold(ms []Measure, thr float64) []Measure {
	var out []Measure
	for _, m := range ms {
		if m.Analytic > thr {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Analytic > out[j].Analytic })
	return out
}

// Format 是 Measure 的一行文本，供命令行复用。
func (m Measure) Format() string {
	state := "—"
	if m.Clipped {
		state = "裁切"
	}
	return fmt.Sprintf("%-18s %s a=%5.1f b=%5.1f h=%7.3f dc=%6.3f A=%9.4f 栅格=%9.4f 像素=%3d 深=%5.2f 内缩=%5.3f %s",
		m.Element.Name, m.Element.Corner, m.A, m.B, m.Touch, m.Distance,
		m.Analytic, m.Raster, m.Pixels, m.Depth, m.Inset, state)
}
