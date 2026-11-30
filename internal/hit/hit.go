// Package hit 把元素可点击性写成透明度的函数，并量化“淡出后仍可点”造成的误触。
//
// 技术债背景：淡出元素只改渲染透明度，命中标志没有随透明度清除，
// 于是 alpha=0 的元素依然吃掉点击。本包给出修复后的命中函数、
// 不可见可点面积、误触概率模型，以及可复现的蒙特卡洛实测。
package hit

import "math/rand"

// VisibleAlpha 是可见性门限：透明度低于该值时人眼已不可见。
// 0.30 是常见 UI 经验值，应由实测感知阈值校准；修复门限应不低于它。
const VisibleAlpha = 0.30

// Clickable 是修复后的可点击性，完全由透明度决定：
// alpha 不低于门限 tau 才可命中，alpha=0 恒为 false。
func Clickable(alpha, tau float64) bool {
	return alpha >= tau
}

// StaleClickable 复现技术债：可点击标志 flag 未随淡出清除时，
// 哪怕可见透明度已降到零，元素照样命中——返回值与 alpha 无关。
func StaleClickable(flag bool, alpha float64) bool {
	return flag
}

// InvisibleClickableFrac 返回某一时刻“不可见但仍可点”的面积占屏幕比例。
// areaFrac 是元素面积占屏幕的比例；不在鬼影区间时返回 0。
// 门限 tau 低于可见门限 VisibleAlpha 时，alpha 落在 [tau, VisibleAlpha)
// 之间的整个元素都是不可见可点区域。
func InvisibleClickableFrac(areaFrac, alpha, tau float64) float64 {
	if alpha < VisibleAlpha && alpha >= tau {
		return areaFrac
	}
	return 0
}

// MisfireProb 是一次随机落点误触鬼影元素的概率。
// 落点在屏幕上均匀分布，概率等于不可见可点面积占屏幕的比例，
// 与透明度数值本身无关：同一面积下 alpha=0.05 与 alpha=0.25 的概率相同。
func MisfireProb(invisibleClickableFrac float64) float64 {
	return invisibleClickableFrac
}

// GhostWindow 返回归一化淡出时间 [0,1] 上不可见可点窗口的长度。
// 采用线性淡出 alpha(t)=1-t：t>1-VisibleAlpha 起不可见，
// t=1-tau 时标志才清除。tau>=VisibleAlpha 时窗口为 0。
func GhostWindow(tau float64) float64 {
	w := VisibleAlpha - tau
	if w < 0 {
		return 0
	}
	return w
}

// ExpectedMisfires 是一次完整淡出中 n 次均匀随机点击的期望误触次数：
// n * 鬼影窗口长度 * 元素面积占比。
func ExpectedMisfires(n int, areaFrac, tau float64) float64 {
	return float64(n) * GhostWindow(tau) * areaFrac
}

// Simulate 做一次确定性蒙特卡洛实测：n 次点击在淡出时间与屏幕位置上
// 均均匀随机，返回落入不可见可点区域的次数。seed 固定则结果可复现。
func Simulate(seed int64, n int, areaFrac, tau float64) int {
	r := rand.New(rand.NewSource(seed))
	enterGhost := 1 - VisibleAlpha // 自此不可见
	clearAt := 1 - tau             // 自此命中标志清除
	hits := 0
	for i := 0; i < n; i++ {
		t := r.Float64()
		invisible := t >= enterGhost
		stillFlagged := t < clearAt
		// 落点在屏幕上均匀分布：落入元素的概率即其面积占比 areaFrac。
		landed := r.Float64() < areaFrac
		if invisible && stillFlagged && landed {
			hits++
		}
	}
	return hits
}
