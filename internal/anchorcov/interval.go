package anchorcov

import "math"

// 设计带（配表编制规则推出，与实测无关，见教材第 3 节）：
//
//	规则 R3：相对定位元素 S 不少于锚定元素 C 的 2/3，即 S ≥ (2/3) C，
//	         代入 C = n − S 得 ρ ≥ 2/5；
//	规则 R2：全局 S 不超过 C 的 2 倍，即 S ≤ 2 C，得 ρ ≤ 2/3。
//
// 设计带在连续空间是 [2/5, 2/3]。它先于四套实测存在，因此“某套越界”
// 不是空话：窗口不依赖被测表的占比。
const (
	BandRhoMin = 2.0 / 5.0
	BandRhoMax = 2.0 / 3.0
)

// AcceptanceWindow 把连续设计带按“整元素”夹到 n 元素表的整数窗口：
//
//	s_min = ceil(2n/5)，s_max = floor(2n/3)，ρ 窗口 = [s_min/n, s_max/n]。
//
// 占比只能以 1/n 为步长移动，整数窗口才是真正能判合格的刻度；连续设计带
// 负责给规则来源，整数窗口负责逐套判定。
func AcceptanceWindow(n int) (sMin, sMax int, rhoLo, rhoHi float64) {
	sMin = int(math.Ceil(BandRhoMin * float64(n)))
	sMax = int(math.Floor(BandRhoMax * float64(n)))
	rhoLo = float64(sMin) / float64(n)
	rhoHi = float64(sMax) / float64(n)
	return
}

// EvaluateInterval 判定一张 n 元素、含 s 个 S 类元素的表是否在窗口内，
// 并给出带符号越界量。
//
// ErrCount 约定（站在“把表修回窗口需要动几个元素”的角度）：
//   - s < s_min：ErrCount = s_min − s > 0，需把这么多元素补进 S，
//     占比误差 ErrRho = ErrCount/n（正向，占比不足）；
//   - s > s_max：ErrCount = s − s_max > 0，需把这么多元素清出 S，
//     占比误差 ErrRho = −ErrCount/n（负向，占比超标）；
//   - 在窗口内：两者皆 0。
func EvaluateInterval(n, s int) IntervalVerdict {
	sMin, sMax, rhoLo, rhoHi := AcceptanceWindow(n)
	v := IntervalVerdict{SMin: sMin, SMax: sMax, RhoLo: rhoLo, RhoHi: rhoHi}
	switch {
	case s < sMin:
		v.InInterval = false
		v.ErrCount = sMin - s
		v.ErrRho = float64(v.ErrCount) / float64(n)
	case s > sMax:
		v.InInterval = false
		v.ErrCount = s - sMax
		v.ErrRho = -float64(v.ErrCount) / float64(n)
	default:
		v.InInterval = true
	}
	return v
}
