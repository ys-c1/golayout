// Package main 验证呼吸按钮的可见边框与判定边框错位导致的点击死带。
//
// 模型约定（单位均为像素，按钮为正方形，中心固定在原点）：
//   - 判定边框 H 是静态命中矩形，呼吸动画不触碰它；
//   - 可见边框 V(t) 是玩家实际看到的按钮外框，按呼吸曲线整体缩放；
//   - 名义容器 C 是边长 L 的静止基准框，边距相对 C 计算。
package main

import "math"

// Rect 是一个轴对齐正方形矩形，字段为四条边的坐标。
// 可见边框与判定边框是两个独立的 Rect 值。
type Rect struct {
	Left   float64
	Bottom float64
	Right  float64
	Top    float64
}

// NewCentered 以原点为中心、half 为半边长构造矩形。
func NewCentered(half float64) Rect {
	return Rect{Left: -half, Bottom: -half, Right: half, Top: half}
}

// Half 返回半边长。
func (r Rect) Half() float64 { return (r.Right - r.Left) / 2 }

// Side 返回边长。
func (r Rect) Side() float64 { return r.Right - r.Left }

// Contains 判定点 (x,y) 是否落在矩形内（含边界）。
func (r Rect) Contains(x, y float64) bool {
	return x >= r.Left && x <= r.Right && y >= r.Bottom && y <= r.Top
}

// MarginTo 返回居中矩形 r 相对容器 c 的单侧外边距：
// 容器半边长减去 r 半边长。r 超出容器时边距为负。
func (r Rect) MarginTo(c Rect) float64 {
	return c.Half() - r.Half()
}

// Button 描述一个呼吸按钮的全部几何参数。
type Button struct {
	L      float64 // 名义边长（静止时可见边框边长），px
	A      float64 // 呼吸幅度：半边长相对偏移的分数 a，0<a<1
	P      float64 // 判定框单侧外扩边距 p，px（触摸热区外扩，默认 0）
	Period float64 // 呼吸周期 T，秒
}

// scale 返回 t 时刻的呼吸缩放因子 s(t)=1+a·cos(2πt/T)，取值 [1-a,1+a]。
func (b Button) scale(t float64) float64 {
	return 1 + b.A*math.Cos(2*math.Pi*t/b.Period)
}

// Container 返回名义容器 C：静止基准框，边长 L。
func (b Button) Container() Rect { return NewCentered(b.L / 2) }

// Hit 返回判定边框 H。它只依赖 L 与外扩边距 P，与时间 t 无关：
// 半边长恒为 L/2+p，呼吸动画不改判定边框。
func (b Button) Hit() Rect { return NewCentered(b.L/2 + b.P) }

// Visible 返回 t 时刻的可见边框 V(t)，半边长为 (L/2)·s(t)。
func (b Button) Visible(t float64) Rect {
	return NewCentered(b.L / 2 * b.scale(t))
}

// DeadBandWidth 返回 t 时刻单侧死带宽度：
// 可见边框超出判定边框多少；可见框未超出时死带为 0。
//
//	死带 D(t) = { 点属于 V(t) 但不属于 H }
//	w_db(t)  = max(half(V(t)) - half(H), 0)
func (b Button) DeadBandWidth(t float64) float64 {
	w := b.Visible(t).Half() - b.Hit().Half()
	if w < 0 {
		return 0
	}
	return w
}

// MaxDeadBand 返回一个呼吸周期内的最大单侧死带宽度，
// 出现在吸气峰值 t=kT（cos=+1）：
//
//	w_db,max = aL/2 - p（不为负时）
func (b Button) MaxDeadBand() float64 {
	return b.DeadBandWidth(0)
}

// RingArea 返回吸气峰值时死带环的面积（四边之和），
// 即固定 1 次/px² 点击密度下落在死带里的点击位置数：
//
//	A_db = [L(1+a)]² - (L+2p)²
func (b Button) RingArea() float64 {
	v := b.Visible(0).Side()
	h := b.Hit().Side()
	return v*v - h*h
}

// PeakFailFraction 返回峰值时刻「落在可见按钮上的点击」被判定框
// 拒绝的条件概率（点击在可见框内均匀分布）：
//
//	p_fail = 1 - area(H)/area(V)
func (b Button) PeakFailFraction() float64 {
	av := b.Visible(0).Side()
	ah := b.Hit().Side()
	return 1 - (ah*ah)/(av*av)
}

// AmpFractionBound 返回死带不超过 limit 像素时的分数幅度上限 a_max。
//
//	aL/2 - p <= limit  =>  a <= 2(limit+p)/L
func (b Button) AmpFractionBound(limit float64) float64 {
	return 2 * (limit + b.P) / b.L
}

// AmpPixelBound 返回同一约束下的整边像素幅度上限 A_max=a_max·L。
func (b Button) AmpPixelBound(limit float64) float64 {
	return b.AmpFractionBound(limit) * b.L
}
