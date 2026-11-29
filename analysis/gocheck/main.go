// 独立的 float32/float64 投影求解器，用于交叉验证 Python/numpy 移植。
// 与 internal/solve/solve.go 同构，但把所有中间量换成可切换精度。
// 用法：go run ./analysis/gocheck
package main

import (
	"fmt"
	"math"
	"math/rand"
)

type term struct {
	v    int
	coef float64
}
type cons struct {
	terms []term
	b     float64
	prio  int
}

// solve 逐算子按 bit 精度（32/64）舍入，复刻 numpy 的 float32 路径。
// perturb：每条约束常量的额外扰动（与 Python hud3 的 rj 注入对齐）。
func solve(cs []cons, nvar int, bits int, perturb []float64) []float64 {
	r32 := func(x float64) float64 {
		if bits == 32 {
			return float64(float32(x))
		}
		return x
	}
	x := make([]float64, nvar)
	for it := 0; it < 64; it++ {
		for ci, c := range cs {
			r := r32(c.b + perturb[ci])
			for _, t := range c.terms {
				r = r32(r + r32(t.coef*x[t.v]))
			}
			nrm := 0.0
			for _, t := range c.terms {
				nrm = r32(nrm + r32(t.coef*t.coef))
			}
			if nrm == 0 {
				continue
			}
			lam := r32(-r / nrm)
			for _, t := range c.terms {
				x[t.v] = r32(x[t.v] + r32(lam*t.coef))
			}
		}
	}
	return x
}

func hud3(s float64) ([]cons, int) {
	return []cons{
		{[]term{{0, 1}}, -10 * s, 2},
		{[]term{{2, 1}}, -40 * s, 2},
		{[]term{{4, 1}, {0, -1}}, -150 * s, 1},
		{[]term{{8, 1}, {4, -10}}, 1200 * s, 1},
		{[]term{{8, 100}, {0, -100}}, -279000 * s, 0},
		{[]term{{6, 1}, {2, -1}}, 0, 1},
		{[]term{{10, 1}, {6, -1}}, -20 * s, 1},
	}, 12
}

func main() {
	u32 := math.Pow(2, -24)
	scales := []float64{1e3, 1e5}
	// 确定性扰动序列（Box-Muller），与 Python 端用同一组数值注入
	rng := rand.New(rand.NewSource(20261130))
	for _, s := range scales {
		cs, nv := hud3(s)
		ref := solve(cs, nv, 64, make([]float64, len(cs)))
		fixed := solve(cs, nv, 32, make([]float64, len(cs)))
		X := 0.0
		for _, z := range ref {
			if math.Abs(z) > X {
				X = math.Abs(z)
			}
		}
		sig := u32 * X
		F := 400
		var sumSq float64
		for f := 0; f < F; f++ {
			rj := rng.NormFloat64() * sig
			pert := make([]float64, len(cs))
			pert[4] = -100 * rj // 与 Python hud3 的 -100*rj 完全一致
			out := solve(cs, nv, 32, pert)
			for i := range out {
				d := out[i] - fixed[i]
				sumSq += d * d
			}
		}
		rms := math.Sqrt(sumSq / float64(F*nv))
		fmt.Printf("Go  s=%g X=%.4g f32 jitter RMS=%.5g px (k=%.4f)\n",
			s, X, rms, rms/(u32*X))
	}
	cs, nv := hud3(1e3)
	a := solve(cs, nv, 32, make([]float64, len(cs)))
	b := solve(cs, nv, 32, make([]float64, len(cs)))
	same := true
	for i := range a {
		if float32(a[i]) != float32(b[i]) {
			same = false
		}
	}
	fmt.Println("Go 冻结输入两次 f32 求解逐位相同:", same)
}
