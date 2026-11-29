// 文件 spectrum.go：同层约束的谱信息，供上界与判停使用。
package solve

import (
	"math"

	"golayout/internal/model"
)

// unit 返回约束的单位法向，按变量编号索引；零约束返回 nil。
func unit(c model.Constraint) map[int]float64 {
	n2 := 0.0
	for _, t := range c.Terms {
		n2 += t.Coef * t.Coef
	}
	if n2 < 1e-24 {
		return nil
	}
	n := math.Sqrt(n2)
	u := make(map[int]float64, len(c.Terms))
	for _, t := range c.Terms {
		u[t.Var] += t.Coef / n
	}
	return u
}

func dot(a, b map[int]float64) float64 {
	s := 0.0
	for k, v := range a {
		s += v * b[k]
	}
	return s
}

// units 返回同层约束的单位法向。
func units(cs []model.Constraint, priority int) []map[int]float64 {
	us := make([]map[int]float64, 0, len(cs))
	for _, c := range cs {
		if c.Priority != priority {
			continue
		}
		if u := unit(c); u != nil {
			us = append(us, u)
		}
	}
	return us
}

// MinAngle 返回同层任意两条法向的最小夹角（度）；不足两条时返回 90。
// 这就是「最坏法向夹角」β。
func MinAngle(cs []model.Constraint, priority int) float64 {
	us := units(cs, priority)
	worst := math.Inf(1)
	for i := 0; i < len(us); i++ {
		for j := i + 1; j < len(us); j++ {
			d := math.Min(1, math.Abs(dot(us[i], us[j])))
			if a := math.Acos(d) * 180 / math.Pi; a < worst {
				worst = a
			}
		}
	}
	if math.IsInf(worst, 1) {
		return 90
	}
	return worst
}

// PairKappa 返回两条单位法向 β 张成面上正规阵的条件数
// κλ=(1+|cos β|)/(1−|cos β|)，β 小时约为 4/β²。
// 它只描述这一对法向；整层条件数还取决于其余法向的分布，不能由 β 单独定。
func PairKappa(betaRad float64) float64 {
	c := math.Abs(math.Cos(betaRad))
	if c > 1-1e-15 {
		return math.Inf(1)
	}
	return (1 + c) / (1 - c)
}

// GramEigen 返回同层正规阵 AᵀA 的最小正特征值与最大特征值。
// 只在同层实际用到的变量上求谱，规模不超过变量总数。
func GramEigen(cs []model.Constraint, priority, nvars int) (lmin, lmax float64, ok bool) {
	seen := make([]bool, nvars)
	for _, c := range cs {
		if c.Priority != priority {
			continue
		}
		for _, t := range c.Terms {
			if t.Var >= 0 && t.Var < nvars {
				seen[t.Var] = true
			}
		}
	}
	idx := make([]int, 0, nvars)
	for v, s := range seen {
		if s {
			idx = append(idx, v)
		}
	}
	if len(idx) == 0 {
		return 0, 0, false
	}
	pos := make([]int, nvars)
	for i := range pos {
		pos[i] = -1
	}
	for i, v := range idx {
		pos[v] = i
	}
	g := make([][]float64, len(idx))
	for i := range g {
		g[i] = make([]float64, len(idx))
	}
	for _, c := range cs {
		if c.Priority != priority {
			continue
		}
		for _, ti := range c.Terms {
			if ti.Var < 0 || ti.Var >= nvars || pos[ti.Var] < 0 {
				continue
			}
			for _, tj := range c.Terms {
				if tj.Var < 0 || tj.Var >= nvars || pos[tj.Var] < 0 {
					continue
				}
				g[pos[ti.Var]][pos[tj.Var]] += ti.Coef * tj.Coef
			}
		}
	}
	return pickSpectrum(SymEigen(g))
}

// pickSpectrum 从全部特征值里取最小的正值与最大值，忽略数值零。
func pickSpectrum(ev []float64) (lmin, lmax float64, ok bool) {
	scale := 0.0
	for _, v := range ev {
		if v > scale {
			scale = v
		}
	}
	if scale == 0 {
		return 0, 0, false
	}
	lmin = math.Inf(1)
	for _, v := range ev {
		if v > 1e-12*scale {
			if v < lmin {
				lmin = v
			}
			if v > lmax {
				lmax = v
			}
		}
	}
	if math.IsInf(lmin, 1) {
		return 0, 0, false
	}
	return lmin, lmax, true
}

// SymEigen 用循环 Jacobi 求实对称阵的全部特征值。
func SymEigen(in [][]float64) []float64 {
	n := len(in)
	if n == 0 {
		return nil
	}
	a := make([][]float64, n)
	for i := range a {
		a[i] = append([]float64(nil), in[i]...)
	}
	for sweep := 0; sweep < 100; sweep++ {
		off := 0.0
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				off += a[i][j] * a[i][j]
			}
		}
		if off < 1e-30 {
			break
		}
		for p := 0; p < n; p++ {
			for q := p + 1; q < n; q++ {
				if math.Abs(a[p][q]) < 1e-18 {
					continue
				}
				theta := (a[q][q] - a[p][p]) / (2 * a[p][q])
				t := 1.0
				if theta < 0 {
					t = -1.0
				}
				t /= math.Abs(theta) + math.Sqrt(theta*theta+1)
				c := 1 / math.Sqrt(t*t+1)
				s := t * c
				app, aqq, apq := a[p][p], a[q][q], a[p][q]
				a[p][p] = c*c*app - 2*s*c*apq + s*s*aqq
				a[q][q] = s*s*app + 2*s*c*apq + c*c*aqq
				a[p][q], a[q][p] = 0, 0
				for k := 0; k < n; k++ {
					if k == p || k == q {
						continue
					}
					akp, akq := a[k][p], a[k][q]
					a[k][p], a[p][k] = c*akp-s*akq, c*akp-s*akq
					a[k][q], a[q][k] = s*akp+c*akq, s*akp+c*akq
				}
			}
		}
	}
	d := make([]float64, n)
	for i := range a {
		d[i] = a[i][i]
	}
	return d
}
