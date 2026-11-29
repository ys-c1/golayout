// Package safearea 统计窄屏下 HUD 元素被安全区裁剪的情况。
//
// 定义：元素与安全区相交（相交面积 > 0）但未完全落在安全区内，即为被裁。
// 是否落在区内按矩形四角是否都在安全区内判定；安全区是轴对齐矩形，
// 四角全在区内当且仅当四条边不等式成立。裁切比例 = 相交面积 / 元素面积，
// 相交面积按矩形相交计算。
package safearea

import (
	"math"

	"golayout/internal/model"
	"golayout/internal/solve"
)

// Area 描述安全区：左右各按屏宽比例留边，上下通栏。
type Area struct {
	LeftFrac  float64 // 左边距占屏宽比例
	RightFrac float64 // 右边距占屏宽比例
}

// Example 返回示例安全区：屏宽左侧留 4%，右侧留 6%。
func Example() Area { return Area{LeftFrac: 0.04, RightFrac: 0.06} }

// Rect 返回安全区矩形 l,t,r,b。
func (a Area) Rect(screenW, screenH float64) (l, t, r, b float64) {
	return a.LeftFrac * screenW, 0, (1 - a.RightFrac) * screenW, screenH
}

// Inside 判定矩形 (x,y,w,h) 四角是否都在安全区内。
// 安全区是轴对齐矩形（凸），四角即极值点，四角全在区内
// 当且仅当 x>=l、x+w<=r、y>=t、y+h<=b 同时成立。
func Inside(x, y, w, h, l, t, r, b float64) bool {
	return x >= l && x+w <= r && y >= t && y+h <= b
}

// InterArea 返回元素矩形与安全区矩形的相交面积。
func InterArea(x, y, w, h, l, t, r, b float64) float64 {
	iw := math.Min(x+w, r) - math.Max(x, l)
	ih := math.Min(y+h, b) - math.Max(y, t)
	if iw <= 0 || ih <= 0 {
		return 0
	}
	return iw * ih
}

// Ratio 返回元素留在安全区内的面积占比（相交面积 / 元素面积）。
func Ratio(x, y, w, h, l, t, r, b float64) float64 {
	if w <= 0 || h <= 0 {
		return 0
	}
	return InterArea(x, y, w, h, l, t, r, b) / (w * h)
}

// Clipped 按定义返回被裁元素编号：与安全区相交但四角不全在区内。
func Clipped(lay *model.Layout, screenW, screenH float64, a Area) []int {
	l, t, r, b := a.Rect(screenW, screenH)
	out := []int{}
	for i := 0; i < lay.Count; i++ {
		x, y, w, h := lay.Box(i)
		if Inside(x, y, w, h, l, t, r, b) {
			continue
		}
		if InterArea(x, y, w, h, l, t, r, b) > 0 {
			out = append(out, i)
		}
	}
	return out
}

// Constraints 生成全部元素的安全区约束，每元素四条：
// x>=l、x+w<=r、y>=t、y+h<=b。第 i 组只含元素 i 的变量。
func Constraints(count int, screenW, screenH float64, a Area) []model.Constraint {
	l, t, r, b := a.Rect(screenW, screenH)
	cs := make([]model.Constraint, 0, count*4)
	for i := 0; i < count; i++ {
		o := i * 4
		cs = append(cs,
			model.Constraint{Name: "sa.left", Terms: []model.Term{{Var: o, Coef: 1}}, Constant: -l, Kind: model.Ge, Priority: 1},
			model.Constraint{Name: "sa.right", Terms: []model.Term{{Var: o, Coef: 1}, {Var: o + 2, Coef: 1}}, Constant: -r, Kind: model.Le, Priority: 1},
			model.Constraint{Name: "sa.top", Terms: []model.Term{{Var: o + 1, Coef: 1}}, Constant: -t, Kind: model.Ge, Priority: 1},
			model.Constraint{Name: "sa.bottom", Terms: []model.Term{{Var: o + 1, Coef: 1}, {Var: o + 3, Coef: 1}}, Constant: -b, Kind: model.Le, Priority: 1},
		)
	}
	return cs
}

// Violations 把安全区约束单独求解，返回违规集（求解中被投影移动过的元素）。
//
// 为什么一次求解即可算全：第 i 组约束只含元素 i 的变量，各组变量互不相交，
// 投影迭代（solve.Step）逐条约束独立修正，组间无耦合；残差为零的组永不
// 被改动（lambda=-r/norm，r=0 时不动），残差非零的组必被移动。因此
// 被移动的元素集 = 初始残差非零的元素集 = 四角不全在区内的元素集。
// 在“每个元素都与安全区相交”的前提下（HUD 元素均在屏内，安全区上下通栏、
// 两侧仅留 4%/6%，正常配表恒成立），这正是被裁集合。
func Violations(lay *model.Layout, screenW, screenH float64, a Area, iters int) []int {
	cs := Constraints(lay.Count, screenW, screenH, a)
	cp := model.NewLayout(lay.Count)
	copy(cp.Vals, lay.Vals)
	ps := solve.Priorities(cs)
	for k := 0; k < iters; k++ {
		for _, p := range ps {
			solve.Step(cs, cp, p)
		}
	}
	out := []int{}
	for i := 0; i < lay.Count; i++ {
		o := i * 4
		for k := 0; k < 4; k++ {
			if math.Abs(cp.Vals[o+k]-lay.Vals[o+k]) > 1e-6 {
				out = append(out, i)
				break
			}
		}
	}
	return out
}
