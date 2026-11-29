// Package corner 计算 HUD 元素矩形与圆角屏幕裁切区域的相交面积，
// 给出裁切判据、最小内缩量，以及裁切集合随圆角半径变化的统计。
//
// 坐标约定：屏幕为 [0,W]×[0,H]，像素。圆角半径为 r，
// 四个角各切掉一块“圆角外”区域；TopLeft 角的那块是
//
//	C(r) = { (x,y) : 0≤x<r, 0≤y<r, (x-r)²+(y-r)² > r² }。
//
// 元素矩形按角锚定，Gap 返回矩形到该角两条边的距离 (a,b)，
// 矩形自身向屏幕内部延伸。其余三个角由对称性复用同一套公式。
package corner

import "math"

// Rect 是屏幕像素坐标下的轴对齐矩形。
type Rect struct {
	X, Y, W, H float64
}

// Corner 标识屏幕的一个角。
type Corner int

const (
	TopLeft Corner = iota
	TopRight
	BottomLeft
	BottomRight
)

// String 返回 TL/TR/BL/BR。
func (c Corner) String() string {
	switch c {
	case TopLeft:
		return "TL"
	case TopRight:
		return "TR"
	case BottomLeft:
		return "BL"
	default:
		return "BR"
	}
}

// Gap 返回矩形到角 c 两条边的距离 (a,b)。矩形在屏幕内时两者非负。
func Gap(r Rect, sw, sh float64, c Corner) (a, b float64) {
	switch c {
	case TopLeft:
		return r.X, r.Y
	case TopRight:
		return sw - r.X - r.W, r.Y
	case BottomLeft:
		return r.X, sh - r.Y - r.H
	default:
		return sw - r.X - r.W, sh - r.Y - r.H
	}
}

// TouchRadius 返回使角点 (a,b) 恰好落在圆角弧上的半径：
//
//	h(a,b) = a + b + sqrt(2ab).
//
// 元素被裁切当且仅当 h(a,b) < r。它总是 ≥ 角点到屏幕角的欧氏距离
// sqrt(a²+b²)，所以“被裁切 ⇒ 角点距离 < r”；反过来不成立。
func TouchRadius(a, b float64) float64 {
	if a < 0 {
		a = 0
	}
	if b < 0 {
		b = 0
	}
	return a + b + math.Sqrt(2*a*b)
}

// CornerDistance 返回矩形到屏幕角的最近距离。
func CornerDistance(a, b float64) float64 {
	if a < 0 {
		a = 0
	}
	if b < 0 {
		b = 0
	}
	return math.Hypot(a, b)
}

// arcX 返回圆角弧上纵坐标为 c 的点的横坐标（取靠屏幕角的一支）：
// q(x) = r - sqrt(2rx - x²)，反解 x = r - sqrt(2rc - c²)。
func arcX(c, r float64) float64 {
	if c <= 0 {
		return r
	}
	if c >= r {
		return 0
	}
	return r - math.Sqrt(2*r*c-c*c)
}

// arcIntegral 是 ∫ sqrt(2rx - x²) dx 的原函数。
func arcIntegral(x, r float64) float64 {
	u := (x - r) / r
	if u < -1 {
		u = -1
	}
	if u > 1 {
		u = 1
	}
	s := math.Sqrt(math.Max(0, 1-u*u))
	return 0.5 * r * r * (u*s + math.Asin(u))
}

// ClipAreaLocal 返回角部局部坐标下矩形 [a,a+w]×[b,b+h] 与圆角外区域的
// 相交面积（px²）。要求 a,b ≥ 0；w,h ≥ 0；0 < r ≤ min(W,H)/2。
//
// 弧线 q(x)=r-sqrt(2rx-x²) 在 [0,r] 上单调下降。对每个 x，被裁掉的高度是
// max(0, min(b+h, q(x)) - b)，所以
//
//	A = ∫_{x=a}^{min(a+w,r)} max(0, min(b+h, q(x)) - b) dx.
func ClipAreaLocal(a, b, w, h, r float64) float64 {
	if w <= 0 || h <= 0 || r <= 0 {
		return 0
	}
	x0 := math.Max(a, 0)
	y0 := math.Max(b, 0)
	if x0 >= r || y0 >= r {
		return 0
	}
	x1 := math.Min(x0+w, r)
	if x1 <= x0 {
		return 0
	}
	y1 := y0 + h

	var area float64
	start := x0
	if y1 < r {
		// q(x) ≥ y1 的区间内整段矩形高度都被裁掉。
		xc := arcX(y1, r)
		fullEnd := math.Min(x1, math.Max(x0, xc))
		if fullEnd > x0 {
			area += h * (fullEnd - x0)
		}
		start = math.Max(x0, xc)
	}
	// q(x) 落在 [y0,y1] 内的区间：被裁高度为 q(x)-y0。
	end := math.Min(x1, arcX(y0, r))
	if end > start {
		area += (r-y0)*(end-start) - (arcIntegral(end, r) - arcIntegral(start, r))
	}
	if area < 0 {
		area = 0
	}
	if max := w * h; area > max {
		area = max
	}
	return area
}

// ClipArea 返回矩形在角 c 的裁切面积。
func ClipArea(rect Rect, sw, sh, r float64, c Corner) float64 {
	a, b := Gap(rect, sw, sh, c)
	return ClipAreaLocal(a, b, rect.W, rect.H, r)
}

// TotalClip 返回矩形在四个角的裁切面积之和，以及逐角面积。
// 四块圆角区域互不相交（r ≤ min(W,H)/2 时），可直接相加。
func TotalClip(rect Rect, sw, sh, r float64) (total float64, per [4]float64) {
	for c := TopLeft; c <= BottomRight; c++ {
		per[c] = ClipArea(rect, sw, sh, r, c)
		total += per[c]
	}
	return total, per
}

// ClipDepth 返回矩形在角部局部坐标下被裁掉的最大高度（px）：
//
//	max(0, q(a) - b)，截断到矩形高度 h。
//
// 它是“元素被切掉多少”的深度口径，与面积口径独立。a ≥ r 时为 0。
func ClipDepth(a, b, w, h, r float64) float64 {
	if a < 0 {
		a = 0
	}
	if b < 0 {
		b = 0
	}
	if a >= r || b >= r || w <= 0 || h <= 0 || r <= 0 {
		return 0
	}
	d := arcX(a, r) - b
	if d < 0 {
		return 0
	}
	if d > h {
		return h
	}
	return d
}

// PixelCount 在真实屏幕像素网格上数被裁的像素：像素 (ix,iy) 的中心是
// (ix+0.5, iy+0.5)，中心落在矩形内且落在圆角外则计 1。返回整数像素数。
// 它和连续面积口径不同，用来回答“几个像素被切掉”。
func PixelCount(rect Rect, sw, sh, r float64, c Corner) int {
	a, b := Gap(rect, sw, sh, c)
	if a < 0 || b < 0 || a >= r || b >= r || r <= 0 {
		return 0
	}
	x0 := math.Ceil(a - 0.5)
	x1 := math.Floor(a + rect.W - 0.5)
	y0 := math.Ceil(b - 0.5)
	y1 := math.Floor(b + rect.H - 0.5)
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= r {
		x1 = math.Ceil(r) - 1
	}
	if y1 >= r {
		y1 = math.Ceil(r) - 1
	}
	n := 0
	for ix := int(x0); float64(ix) <= x1; ix++ {
		u := float64(ix) + 0.5 - r
		if u*u > r*r {
			continue
		}
		for iy := int(y0); float64(iy) <= y1; iy++ {
			v := float64(iy) + 0.5 - r
			if u*u+v*v > r*r {
				n++
			}
		}
	}
	return n
}

// MinInset 返回使角部 (a,b) 的裁切归零的最小内缩 d：
//
//	h(a+d, b+d) = r
//
// 的较小根。令 s=a+b、p=ab，解得
//
//	d = ( 2r - s - sqrt(2r² - s² + 4p) ) / 2.
//
// 未发生裁切时返回 0。所有 d ≥ 该值都使裁切为零，且 d 再大只缩小可用宽度。
func MinInset(a, b, r float64) float64 {
	if a < 0 {
		a = 0
	}
	if b < 0 {
		b = 0
	}
	if TouchRadius(a, b) >= r {
		return 0
	}
	s := a + b
	p := a * b
	disc := 2*r*r - s*s + 4*p
	if disc < 0 {
		disc = 0
	}
	d := (2*r - s - math.Sqrt(disc)) / 2
	if d < 0 {
		return 0
	}
	return d
}

// MinInsetAny 返回矩形四个角所需的最大内缩量及其对应角。
// 数据集中每个元素只贴近一个角，其余角的需求为 0。
func MinInsetAny(rect Rect, sw, sh, r float64) (d float64, c Corner) {
	for k := TopLeft; k <= BottomRight; k++ {
		a, b := Gap(rect, sw, sh, k)
		if v := MinInset(a, b, r); v > d {
			d, c = v, k
		}
	}
	return d, c
}

// RasterClipArea 用超采样栅格独立测量角 c 的裁切面积。
// samplesPerPixel 是每像素每轴的采样数；返回 px²。
// 它不引用 ClipAreaLocal 的积分公式，用来交叉核对解析值。
func RasterClipArea(rect Rect, sw, sh, r float64, c Corner, samplesPerPixel int) float64 {
	if samplesPerPixel <= 0 {
		samplesPerPixel = 16
	}
	a, b := Gap(rect, sw, sh, c)
	if a < 0 || b < 0 || a >= r || b >= r || r <= 0 {
		return 0
	}
	rw := math.Min(rect.W, r-a)
	rh := math.Min(rect.H, r-b)
	if rw <= 0 || rh <= 0 {
		return 0
	}
	n := int(math.Ceil(float64(samplesPerPixel) * math.Max(rw, rh)))
	if n < 1 {
		n = 1
	}
	if n > 8192 {
		n = 8192
	}
	dx := rw / float64(n)
	dy := rh / float64(n)
	var inside int
	for i := 0; i < n; i++ {
		x := a + (float64(i)+0.5)*dx
		u := x - r
		for j := 0; j < n; j++ {
			y := b + (float64(j)+0.5)*dy
			v := y - r
			if u*u+v*v > r*r {
				inside++
			}
		}
	}
	return float64(inside) * dx * dy
}

// RasterTotalClip 用栅格测量四个角的裁切面积之和与逐角面积。
func RasterTotalClip(rect Rect, sw, sh, r float64, samplesPerPixel int) (total float64, per [4]float64) {
	for c := TopLeft; c <= BottomRight; c++ {
		per[c] = RasterClipArea(rect, sw, sh, r, c, samplesPerPixel)
		total += per[c]
	}
	return total, per
}
