// Package heading 计算旋转小地图上目标朝向箭头的屏幕朝向与偏差。
//
// 角度单位统一为度。约定：
//
//   - 方位角（bearing）以正北为 0、顺时针为正；屏幕“向上”也是 0。
//   - 地图旋转角 theta 是地图内容相对屏幕基准转过的量：世界里方位为
//     alpha 的方向，画到屏幕上时方位变为 alpha - theta。
//   - 箭头绘制若减去角 arrowSub，则箭头屏幕朝向为 alpha - arrowSub。
//
// 于是“正确”等价于箭头与地图减去同一个角；两者不相等时偏差与目标方位
// 无关，恒等于 theta - arrowSub（按 360° 取主值）。
package heading

import "math"

// Period 是一个完整圆周的度数。
const Period = 360.0

// ToleranceDeg 是考核判据：偏差绝对值超过 5° 视为可见错误。
const ToleranceDeg = 5.0

// Wrap180 把角度折算到 (-180°, 180°]，正号表示顺时针偏向。
func Wrap180(d float64) float64 {
	d = math.Mod(d, Period)
	if d <= -180 {
		d += Period
	}
	if d > 180 {
		d -= Period
	}
	return d
}

// Wrap360 把角度折算到 [0°, 360°)。
func Wrap360(d float64) float64 {
	d = math.Mod(d, Period)
	if d < 0 {
		d += Period
	}
	return d
}

// ScreenHeading 返回世界方位 alpha 在减去角 sub 之后的屏幕朝向，[0,360°)。
// 地图与箭头各用自己的减去角调用此函数：地图用 mapSub，箭头用 arrowSub。
func ScreenHeading(alpha, sub float64) float64 { return Wrap360(alpha - sub) }

// ArrowDeviation 返回箭头相对真实屏幕朝向的偏差（箭头朝向 - 目标朝向），
// 折算到 (-180°, 180°]。alpha 为目标的出屏方位。
func ArrowDeviation(alpha, mapSub, arrowSub float64) float64 {
	return Wrap180(ScreenHeading(alpha, arrowSub) - ScreenHeading(alpha, mapSub))
}

// ConstantDeviation 是 ArrowDeviation 化简后的恒差：alpha 被消去，
// 只剩地图与箭头两个减去角之差，折算到 (-180°, 180°]。
func ConstantDeviation(mapSub, arrowSub float64) float64 {
	return Wrap180(mapSub - arrowSub)
}

// PeriodIndex 返回 theta 所在的 360° 周期号 k = floor(theta/360)。
// 同一周期号内 residue = theta - 360k 落在 [0°, 360°)。
func PeriodIndex(theta float64) int { return int(math.Floor(theta / Period)) }

// Residue 返回 theta 去掉整周期后的余角，[0°, 360°)。
func Residue(theta float64) float64 { return theta - Period*float64(PeriodIndex(theta)) }

// CorrectRotation 报告地图旋转角 theta 在箭头减去 arrowSub 时是否精确正确，
// 即 theta 与 arrowSub 是否相差整周期。
func CorrectRotation(theta, arrowSub float64) bool {
	return Wrap180(theta-arrowSub) == 0
}

// WithinTolerance 报告偏差是否落在容差内（闭区间）。
func WithinTolerance(theta, arrowSub, tol float64) bool {
	return math.Abs(ConstantDeviation(theta, arrowSub)) <= tol
}

// Vec 是屏幕平面上的向量：X 向东、Y 向北。
type Vec struct{ X, Y float64 }

// Unit 返回方位 alpha 的单位向量。
func Unit(alpha float64) Vec {
	r := alpha * math.Pi / 180
	return Vec{X: math.Sin(r), Y: math.Cos(r)}
}

// Rotate 把向量绕屏幕中心转过 delta 个方位角（正为顺时针）。
// 方位从 b 变为 b+delta：x' = x cosδ + y sinδ，y' = y cosδ - x sinδ。
func Rotate(v Vec, delta float64) Vec {
	r := delta * math.Pi / 180
	s, c := math.Sin(r), math.Cos(r)
	return Vec{X: v.X*c + v.Y*s, Y: v.Y*c - v.X*s}
}

// Bearing 返回向量的方位角，[0°, 360°)。
func Bearing(v Vec) float64 {
	return Wrap360(math.Atan2(v.X, v.Y) * 180 / math.Pi)
}

// SignedBearingDiff 返回从 from 转到 to 的带符号方位差，(-180°, 180°]，正为顺时针。
func SignedBearingDiff(from, to Vec) float64 {
	return Wrap180(Bearing(to) - Bearing(from))
}

// MeasureDeviation 用屏幕几何实测箭头偏差：
// 目标世界向量按地图减去角 mapSub 旋转，箭头世界向量按箭头减去角 arrowSub 旋转，
// 最后量两者在屏幕上的带符号方位差。它不直接用化简公式，用于与理论值核对。
func MeasureDeviation(theta, alpha, arrowSub float64) float64 {
	world := Unit(alpha)
	target := Rotate(world, -theta)   // 地图内容转过 -theta，屏幕方位 alpha-theta
	arrow := Rotate(world, -arrowSub) // 箭头按自己的减去角绘制
	return SignedBearingDiff(target, arrow)
}

// Offscreen 报告目标是否在小地图视口之外：世界距离 dist 大于视口半径 viewR。
// 绕视口中心的旋转不改变距离，所以出屏判断与地图旋转角无关。
func Offscreen(dist, viewR float64) bool { return dist > viewR }
