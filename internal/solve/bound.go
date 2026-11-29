// 文件 bound.go：单层投影迭代的轮数上界与判停依据。
package solve

import (
	"math"

	"golayout/internal/model"
)

// Bound 是一层约束投影迭代的轮数上界及其依据。
//
// 对同层 m 条约束，设正规阵 AᵀA 的最小、最大正特征值为 λmin、λmax，
// κλ = λmax/λmin，κσ = sqrt(κλ)（谱条件数），D 为初值下该层最远残差，
// ε 为残差容差，则收缩型上界为
//
//	Rounds = m·κσ²·ln(D/ε) = m·κλ·ln(D/ε)
//
// 题设式子 m·κλ² 相当于把 κσ² 写成了 κλ²，少了 ln(D/ε)：
// κλ=1 时它会低于真实轮数，κλ 大时又松出 κλ 倍。
// 条件数只能由谱定；最坏法向夹角只约束其中一对约束的 2×2 子阵，
// 最远初值只进对数项，都不足以单独定 κ。
//
// 这一上界同时是判停阈值的依据：逐条投影的复合映射非扩张，
// 不会数值发散；超过上界仍不收敛只说明没有进展（不相容或谱估计偏乐观）。
type Bound struct {
	Priority int
	M        int     // 同层非零约束条数
	Vars     int     // 同层涉及变量数
	Kappa    float64 // κλ = λmax/λmin
	KappaSig float64 // κσ = sqrt(κλ)
	D        float64 // 初值下该层最远残差
	Log      float64 // ln(D/ε)
	Rounds   float64 // m·κσ²·ln(D/ε)
	Naive    float64 // m·κλ²，题设式子，仅用于对照
	OK       bool
}

// LayerResidual 返回某一优先级下所有约束的最大残差绝对值。
func LayerResidual(cs []model.Constraint, l *model.Layout, priority int) float64 {
	m := 0.0
	for _, c := range cs {
		if c.Priority != priority {
			continue
		}
		if v := math.Abs(Residual(c, l.Vals)); v > m {
			m = v
		}
	}
	return m
}

// RoundBound 计算一层约束的轮数上界。
// D 为该层初值下的最远残差；D ≤ ε 时已收敛，上界取 0。
func RoundBound(cs []model.Constraint, priority, nvars int, D, eps float64) Bound {
	b := Bound{Priority: priority, D: D}
	m := 0
	for _, c := range cs {
		if c.Priority != priority {
			continue
		}
		n2 := 0.0
		for _, t := range c.Terms {
			n2 += t.Coef * t.Coef
		}
		if n2 > 1e-24 {
			m++
		}
	}
	b.M = m
	if m == 0 {
		return b
	}
	lmin, lmax, ok := GramEigen(cs, priority, nvars)
	if !ok {
		return b
	}
	b.Kappa = lmax / lmin
	b.KappaSig = math.Sqrt(b.Kappa)
	b.Naive = float64(m) * b.Kappa * b.Kappa
	if D <= eps {
		return b
	}
	b.Log = math.Log(D / eps)
	b.Rounds = float64(m) * b.KappaSig * b.KappaSig * b.Log
	b.OK = true
	return b
}
