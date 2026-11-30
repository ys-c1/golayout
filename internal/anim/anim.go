// Package anim 把 HUD 进场动画的位移叠加到求解结果上，逐帧核对约束。
//
// 合成模型：求解器输出布局 p̂（满足全部约束），动画在首帧向障碍方向
// 额外位移 A，随后线性衰减到 0。第 k 帧（共 n 帧）的合成位置是
//
//	p(k) = p̂ + s(k)·d,  s(k) = A·(1 - k/(n-1))
//
// 障碍约束是半空间 n·p + c <= 0，其残差关于 s 仿射：
// r(k) = r̂ + s(k)·(n·d)。因此幅度 A 不超过到最近障碍的距离 D 时
// 全程满足约束；超过时从越过边界的帧起连续穿模。
package anim

import (
	"golayout/internal/model"
	"golayout/internal/solve"
)

// MinMargin 是最小安全余量（像素）。幅度取上界 D 时末帧恰好贴住
// 障碍（残差为 0），求解器又有残差容差，故需二次修正留出余量。
const MinMargin = 2.0

// Frames 是默认动画帧数。
const Frames = 24

// eps 与求解器容差一致的判定阈值。
const eps = 1e-9

// Measure 是一组元素的实测结果。
type Measure struct {
	Group      string  // 组名
	Distance   float64 // 到最近障碍的距离 D
	Amplitude  float64 // 动画幅度 A
	ClipFrames int     // 穿模帧数
	MaxPen     float64 // 最大穿模深度（偏差）
	Margin     float64 // 余量 D - A
}

// Safe 返回二次修正后的安全幅度：D - MinMargin，不为负。
func Safe(d float64) float64 {
	a := d - MinMargin
	if a < 0 {
		return 0
	}
	return a
}

// Displacement 返回第 k 帧（共 n 帧）向障碍方向的位移，线性进场，
// 首帧位移最大为 a，末帧为 0。
func Displacement(a float64, k, n int) float64 {
	return a * (1 - float64(k)/float64(n-1))
}

// Run 把 vars 中的变量整体加上逐帧位移 s(k)，对 cs 逐帧求残差，
// 统计穿模帧数与最大穿模深度。l 必须是求解后的布局。
func Run(group string, cs []model.Constraint, l *model.Layout, vars []int, d, a float64, n int) Measure {
	m := Measure{Group: group, Distance: d, Amplitude: a, Margin: d - a}
	vals := make([]float64, len(l.Vals))
	for k := 0; k < n; k++ {
		copy(vals, l.Vals)
		s := Displacement(a, k, n)
		for _, v := range vars {
			vals[v] += s
		}
		clip := false
		for _, c := range cs {
			if r := solve.Residual(c, vals); r > eps {
				clip = true
				if r > m.MaxPen {
					m.MaxPen = r
				}
			}
		}
		if clip {
			m.ClipFrames++
		}
	}
	return m
}
