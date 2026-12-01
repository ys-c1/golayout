// Package margin 做屏宽在「两侧留白 + 中间内容」之间的水平分配。
//
// 约定：屏宽 W，内容宽 C，左留白 mL，右留白 mR，三者满足
//
//	mL + C + mR = W
//
// 两种分配方式：
//
//   - FixedRatio：可见比例固定（内容占 κW），余量按比例 p:(1-p) 分给左右，
//     即「两侧按比例取余」。p 不随屏宽变化，是调参日志里带鱼屏翻车的写法。
//   - Adaptive：留白以屏高 H 为参照（每侧 gH），比例随宽高比 r=W/H 变化，
//     是随屏宽收窄留白比例的写法。
package margin

import "fmt"

// Alloc 是一次水平分配的结果。
type Alloc struct {
	W        float64 // 屏宽
	H        float64 // 屏高
	ContentL float64 // 内容区左边界（= 左留白）
	ContentW float64 // 内容区宽度
	MarginL  float64 // 左留白宽
	MarginR  float64 // 右留白宽
}

// MarginTotal 返回两侧留白总量。
func (a Alloc) MarginTotal() float64 { return a.MarginL + a.MarginR }

// Split 把余量 rem 按 p:(1-p) 分给左右两侧（按比例取余）。
// p 是左留白占余量的比例，p=0.5 即对称居中。
func Split(rem, p float64) (left, right float64) {
	if p < 0 || p > 1 {
		panic(fmt.Sprintf("margin: 左留白比例越界 p=%v", p))
	}
	left = rem * p
	right = rem - left // 用减法取余，保证 left+right 恒等于 rem
	return left, right
}

// FixedRatio 是固定可见比例的分配：内容宽固定占屏宽的 κ，
// 剩下的余量按 p:(1-p) 分给左右。κ、p 都与屏宽无关。
func FixedRatio(W, H, kappa, p float64) Alloc {
	if W <= 0 || H <= 0 {
		panic(fmt.Sprintf("margin: 屏幕尺寸非法 W=%v H=%v", W, H))
	}
	if kappa <= 0 || kappa > 1 {
		panic(fmt.Sprintf("margin: 内容占比越界 κ=%v", kappa))
	}
	content := kappa * W
	left, right := Split(W-content, p)
	return Alloc{
		W:        W,
		H:        H,
		ContentL: left,
		ContentW: content,
		MarginL:  left,
		MarginR:  right,
	}
}

// Adaptive 是随宽高比变化的分配：每侧留白锚定屏高（gH），
// 内容只受兜底下限 kappaMin*W 约束（通常比固定比例 κ 宽松）。
// 左右对称故拆分比例恒为 p=0.5；随 r=W/H 变化的是每侧留白占屏宽的
// 比例 m/W = g/r，r 越大留白占比越小，多出的宽度全部还给内容。
//
// 屏越宽，固定比例 κ 让余量线性堆到两侧；这里改成留白只随高度走，
// 避免带鱼屏上两侧空、中间挤。
func Adaptive(W, H, g, kappaMin float64) Alloc {
	if W <= 0 || H <= 0 {
		panic(fmt.Sprintf("margin: 屏幕尺寸非法 W=%v H=%v", W, H))
	}
	if g < 0 || kappaMin <= 0 || kappaMin > 1 {
		panic(fmt.Sprintf("margin: 自适应参数非法 g=%v κMin=%v", g, kappaMin))
	}
	// 每侧目标留白 gH；仅在窄屏放不下、会击穿内容下限时夹紧，保持对称。
	side := g * H
	if max := (1 - kappaMin) * W / 2; side > max {
		side = max
	}
	content := W - 2*side
	return Alloc{
		W:        W,
		H:        H,
		ContentL: side,
		ContentW: content,
		MarginL:  side,
		MarginR:  side,
	}
}
