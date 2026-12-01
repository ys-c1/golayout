// Package margin 的 density.go 定义「两侧 vs 中间」视觉密度的度量，
// 以及让两侧密度接近中间密度的留白比例区间。
//
// 为什么锚定屏高 H：人眼对留白松紧的判断参照的是一个边长等于屏高的
// 「视野方格」。以屏宽为参照时，所有宽度比都与宽高比 r=W/H 无关，
// 不可能解释带鱼屏（r 大）翻车；只有锚定 H 的绝对尺度能让结论随 r 变化。
package margin

// 密度模型参数（设计取值，集中在一处便于调参核对）：
const (
	// KappaFixed 是固定比例分配的内容占比：内容宽取屏宽的六成。
	KappaFixed = 0.6
	// KappaMin 是自适应分配的内容兜底下限，刻意宽松（0.15），
	// 仅在极窄屏（r < 16/51 ≈ 0.314）锚定留白放不下时才夹紧，
	// 常规与带鱼屏宽高比下留白锚定均可完全释放。
	KappaMin = 0.15
	// GutterG 是中间内容区内部沟槽（卡片间距/内边距）相对屏高的比例。
	// 取 16/45：在基准宽高比 r0=16/9、内容占六成、对称留白（p=0.5）下，
	// 单侧留白指数 0.2*r0 = 16/45，取沟槽同值则基准屏两侧与中间密度天然一致。
	GutterG = 16.0 / 45.0
	// DensityTol 是密度接近的判定容差：偏差超一成（10%）即判不接近。
	DensityTol = 0.10
)

// Density 描述一次分配在「视野方格（边长 H）」尺度下的空白强度，
// 数值越大表示越空（密度越低）。
type Density struct {
	Side   float64 // 单侧留白指数：单侧留白宽 / 屏高 = m/H
	Center float64 // 中间空白指数：内容区内部沟槽宽 / 屏高 = gutter/H
}

// SideIndex 返回单侧留白指数 m/H。
func (a Alloc) SideIndex() float64 { return a.MarginL / a.H }

// CenterIndex 返回中间空白指数。内容区内部沟槽锚定屏高，恒为 gH。
func CenterIndex(g float64) float64 { return g }

// Deviation 返回两侧相对中间密度的偏差：|m/H - g| / g。
// 0 表示密度一致，> DensityTol 表示偏差超一成。
func (a Alloc) Deviation(g float64) float64 {
	d := a.SideIndex() - g
	if d < 0 {
		d = -d
	}
	return d / g
}

// Ratio 返回本次分配的左留白比例 p = 左留白 / 留白总量。
func (a Alloc) Ratio() float64 {
	t := a.MarginTotal()
	if t == 0 {
		return 0
	}
	return a.MarginL / t
}

// Interval 是宽高比 r 下、让两侧与中间密度接近的左留白比例 p 的可行区间。
type Interval struct {
	R      float64 // 宽高比 W/H
	PLow   float64 // p 下界（夹紧到 [0,1] 前）
	PHigh  float64 // p 上界（夹紧到 [0,1] 前）
	LoClip float64 // 实际可行下界 = max(0, PLow)
	HiClip float64 // 实际可行上界 = min(1, PHigh)
	Width  float64 // 实际区间宽度 HiClip-LoClip
}

// ComfortInterval 计算宽高比 r 下的密度接近区间。
//
// 推导（κ 为内容占比，固定比例分配下单侧留白 m = p(1-κ)W = p(1-κ)rH）：
//
//	密度接近要求 |m/H - g| ≤ τg，即 g(1-τ) ≤ p(1-κ)r ≤ g(1+τ)
//	⇒ p ∈ [ g(1-τ)/((1-κ)r), g(1+τ)/((1-κ)r) ]
//
// 区间上下界都正比于 1/r，宽度随 r 增大而收窄；
// 与 [0,1] 相交后，宽高比越大可用比例越少，r 超过极限后无可行解。
func ComfortInterval(r, kappa, g, tau float64) Interval {
	denom := (1 - kappa) * r
	lo := g * (1 - tau) / denom
	hi := g * (1 + tau) / denom
	clippedLo := lo
	if clippedLo < 0 {
		clippedLo = 0
	}
	clippedHi := hi
	if clippedHi > 1 {
		clippedHi = 1
	}
	return Interval{
		R:      r,
		PLow:   lo,
		PHigh:  hi,
		LoClip: clippedLo,
		HiClip: clippedHi,
		Width:  clippedHi - clippedLo,
	}
}
