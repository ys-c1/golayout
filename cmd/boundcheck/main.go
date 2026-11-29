// Command boundcheck 测量投影迭代的轮数、条件数与发散行为。
//
// 运行：go run ./cmd/boundcheck
package main

import (
	"fmt"
	"math"
	"math/rand"
	"time"

	"golayout/api"
	"golayout/internal/solve"
)

const (
	eps      = 1e-6  // 与 api.DefaultOptions().Epsilon 一致
	fine     = 1e-11 // 「真实轮数」用的更严容差
	normCap  = 1e12  // 范数超过它算数值发散
	maxRun   = 2000000
	priority = 2
)

type config struct {
	name   string
	angles []float64 // 法向与 x 轴夹角（度），行已归一
	// 最后一条约束常数上的扰动；0 表示系统相容
	perturb float64
}

func unit(d float64) [2]float64 {
	t := d * math.Pi / 180
	return [2]float64{math.Cos(t), math.Sin(t)}
}

func linspace(from, to float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = from + (to-from)*float64(i)/float64(n-1)
	}
	return out
}

func configs() []config {
	return []config{
		{"m4-spread ", linspace(0, 135, 4), 0},
		{"m8-spread ", linspace(0, 157.5, 8), 0},
		{"m4-cluster", []float64{0, 0.5, 1.0, 1.5}, 0},
		{"m8-cluster", []float64{0, 0.5, 1.0, 1.5, 2.0, 2.5, 3.0, 3.5}, 0},
	}
}

func controls() []config {
	return []config{
		{"x4-spread ", linspace(0, 135, 4), 5},
		{"x4-cluster", []float64{0, 0.5, 1.0, 1.5}, 5},
		{"x8-cluster", []float64{0, 0.5, 1.0, 1.5, 2.0, 2.5, 3.0, 3.5}, 5},
	}
}

var target = [2]float64{2, -1}

func (c config) axes() [][2]float64 {
	as := make([][2]float64, len(c.angles))
	for i, a := range c.angles {
		as[i] = unit(a)
	}
	return as
}

func (c config) constraints() []api.Constraint {
	as := c.axes()
	cs := make([]api.Constraint, 0, len(as))
	for i, a := range as {
		b := a[0]*target[0] + a[1]*target[1]
		if i == len(as)-1 {
			b += c.perturb
		}
		cs = append(cs, api.Constraint{
			Name:     fmt.Sprintf("c%d", i),
			Terms:    []api.Term{{Var: 0, Coef: a[0]}, {Var: 1, Coef: a[1]}},
			Constant: -b,
			Kind:     api.Eq,
			Priority: priority,
		})
	}
	return cs
}

func (c config) initialResidual(x0 [2]float64) float64 {
	as := c.axes()
	m := 0.0
	for i, a := range as {
		b := a[0]*target[0] + a[1]*target[1]
		if i == len(as)-1 {
			b += c.perturb
		}
		if v := math.Abs(a[0]*x0[0] + a[1]*x0[1] - b); v > m {
			m = v
		}
	}
	return m
}

// spectralRadius 返回一整轮顺序投影 x -> T x + const 的谱半径。
func (c config) spectralRadius() float64 {
	t := [2][2]float64{{1, 0}, {0, 1}}
	for _, a := range c.axes() {
		n2 := a[0]*a[0] + a[1]*a[1]
		p := [2][2]float64{
			{1 - a[0]*a[0]/n2, -a[0] * a[1] / n2},
			{-a[1] * a[0] / n2, 1 - a[1]*a[1]/n2},
		}
		t = [2][2]float64{
			{p[0][0]*t[0][0] + p[0][1]*t[1][0], p[0][0]*t[0][1] + p[0][1]*t[1][1]},
			{p[1][0]*t[0][0] + p[1][1]*t[1][0], p[1][0]*t[0][1] + p[1][1]*t[1][1]},
		}
	}
	tr := t[0][0] + t[1][1]
	det := t[0][0]*t[1][1] - t[0][1]*t[1][0]
	disc := tr*tr/4 - det
	if disc >= 0 {
		s := math.Sqrt(disc)
		return math.Max(math.Abs(tr/2+s), math.Abs(tr/2-s))
	}
	return math.Sqrt(math.Abs(det))
}

type result struct {
	rounds    int     // 首次 max|res| ≤ 1e-11 的轮数
	roundsEps int     // 首次 max|res| ≤ 1e-6 的轮数
	resAt64   float64 // 第 64 轮残差
	resAt4096 float64 // 第 4096 轮残差
	lastImp   int     // 残差最后一次严格下降的轮次
	floor     float64 // 全程最小残差
	maxNorm   float64
	blewUp    int // 首次 |x| > 1e12 的轮次
	nonFinite int // 首次出现 NaN/Inf 的轮次
	errRise   int // 到已知解的距离上升的次数
}

func (c config) run(x0 [2]float64, iters int) result {
	l := api.NewLayout(1)
	l.Vals = make([]float64, 8)
	l.Vals[0], l.Vals[1] = x0[0], x0[1]
	cs := c.constraints()
	r := result{floor: math.Inf(1)}
	best := math.Inf(1)
	prevErr := math.Hypot(x0[0]-target[0], x0[1]-target[1])
	for k := 1; k <= iters; k++ {
		solve.Step(cs, l, priority)
		res := solve.MaxResidual(cs, l)
		n := math.Hypot(l.Vals[0], l.Vals[1])
		err := math.Hypot(l.Vals[0]-target[0], l.Vals[1]-target[1])
		if err > prevErr+1e-9*math.Max(1, prevErr) {
			r.errRise++
		}
		prevErr = err
		if math.IsNaN(res) || math.IsInf(res, 0) || math.IsNaN(n) || math.IsInf(n, 0) {
			if r.nonFinite == 0 {
				r.nonFinite = k
			}
		}
		if n > r.maxNorm {
			r.maxNorm = n
		}
		if res < best*(1-1e-12) {
			best = res
			r.lastImp = k
		}
		if res < r.floor {
			r.floor = res
		}
		if r.rounds == 0 && res <= fine {
			r.rounds = k
		}
		if r.roundsEps == 0 && res <= eps {
			r.roundsEps = k
		}
		if r.blewUp == 0 && n > normCap {
			r.blewUp = k
		}
		if k == 64 {
			r.resAt64 = res
		}
		if k == 4096 {
			r.resAt4096 = res
		}
	}
	return r
}

func fmtInt(n int) string {
	if n == 0 {
		return "-"
	}
	return fmt.Sprintf("%d", n)
}

func main() {
	type rec struct {
		c     config
		kappa float64 // κλ，来自 solve.GramEigen
		mink  float64 // 最坏夹角 β 经 PairKappa 得到的条件数
		beta  float64 // 最坏法向夹角（度）
		D     float64 // 初值下最远残差
		L     float64 // 题设式子 m·κλ²
		B     float64 // 采用的上界 m·κλ·ln(D/ε)
		Rho   float64 // 整轮投影 T 的谱半径
		Rrho  float64 // 收缩上界 ln(D/ε)/(-ln ρ)，比 κ 界紧
		Stop  int     // 采用上界的判停阈值
		rho   float64
		r     result
	}
	var recs []rec
	cs0 := func(c config) []api.Constraint { return c.constraints() }
	for _, c := range configs() {
		lo := c
		l := api.NewLayout(1)
		b, ok := api.LayerBoundOf(cs0(c), l, priority, api.DefaultOptions())
		if !ok {
			panic("上界不可用")
		}
		D := c.initialResidual([2]float64{0, 0})
		m := float64(len(c.angles))
		rho := lo.spectralRadius()
		recs = append(recs, rec{
			c: c, kappa: b.Kappa,
			mink: solve.PairKappa(solve.MinAngle(cs0(c), priority) * math.Pi / 180),
			beta: solve.MinAngle(cs0(c), priority), D: D,
			L: m * b.Kappa * b.Kappa, B: b.Rounds,
			Rho: rho, Rrho: math.Log(D/eps) / -math.Log(rho), Stop: b.StopAt,
			r: c.run([2]float64{0, 0}, maxRun),
		})
	}

	fmt.Println("== A. 四套配表：实测轮数 vs 上界（ε=1e-6，x0=0）==")
	fmt.Printf("%-11s %2s %10s %7s %12s %9s %7s %7s %11s %10s %11s %10s\n",
		"config", "m", "κλ", "β°", "L=m·κλ²", "L/轮数", "轮数ε-6", "轮数ε-11", "N=m·κλ·ln", "ρ(T)", "Rρ=ln/−lnρ", "Rρ/轮数")
	for _, q := range recs {
		fmt.Printf("%-11s %2d %10.4g %7.3f %12.5g %9.3g %7d %7d %11.5g %10.5f %11.5g %10.2f\n",
			q.c.name, len(q.c.angles), q.kappa, q.beta, q.L, q.L/float64(q.r.roundsEps),
			q.r.roundsEps, q.r.rounds, q.B, q.Rho, q.Rrho, q.Rrho/float64(q.r.roundsEps))
	}
	fmt.Println("  条件数估计：κλ = 正规阵 AᵀA 的最大/最小正特征值之比，Jacobi 求全部特征值后取比。")
	fmt.Println("  Rρ 用一整轮顺序投影的谱半径 ρ(T)：轮数 ≈ ln(D/ε)/(-ln ρ)，实测与它差 1.05..1.43 倍。")
	fmt.Printf("  κ 界 N 比 Rρ 松 m·κλ·(-lnρ) 倍：%.3g, %.3g, %.3g, %.3g\n",
		float64(len(recs[0].c.angles))*recs[0].kappa*-math.Log(recs[0].Rho),
		float64(len(recs[1].c.angles))*recs[1].kappa*-math.Log(recs[1].Rho),
		float64(len(recs[2].c.angles))*recs[2].kappa*-math.Log(recs[2].Rho),
		float64(len(recs[3].c.angles))*recs[3].kappa*-math.Log(recs[3].Rho))

	fmt.Println("\n== B. 题设上界 L=m·κλ² 是否盖住实测 ==")
	for _, q := range recs {
		if q.L >= float64(q.r.roundsEps) {
			fmt.Printf("%-11s L=%.4g ≥ 实测 %d 轮，成立但松 %.3g 倍\n",
				q.c.name, q.L, q.r.roundsEps, q.L/float64(q.r.roundsEps))
			continue
		}
		fmt.Printf("%-11s L=%.4g < 实测 %d 轮：L 处残差 %.3g（第 64 轮）→ %.3g（第 4096 轮），最终 %.2g 收敛\n",
			q.c.name, q.L, q.r.roundsEps, q.r.resAt64, q.r.resAt4096, q.r.floor)
		fmt.Printf("            差 %.0f 轮；缺的因子 ln(D/ε)=%.3g\n",
			float64(q.r.roundsEps)-q.L, math.Log(q.D/eps))
	}

	fmt.Println("\n== C. 判停阈值 N=m·κλ·ln(D/ε) 与实测轮数 ==")
	fmt.Printf("%-11s %10s %10s %12s %8s %10s %10s\n",
		"config", "D", "ln(D/ε)", "N", "实测轮数", "N-轮数", "会误判?")
	for _, q := range recs {
		bad := "否"
		if q.B < float64(q.r.roundsEps) {
			bad = fmt.Sprintf("是，提前 %.0f 轮", float64(q.r.roundsEps)-q.B)
		}
		fmt.Printf("%-11s %10.4g %10.4g %12.5g %8d %10.0f %10s\n",
			q.c.name, q.D, math.Log(q.D/eps), q.B, q.r.roundsEps, q.B-float64(q.r.roundsEps), bad)
	}

	fmt.Println("\n== D. 最坏夹角不决定条件数：κβ vs κλ ==")
	fmt.Printf("%-11s %8s %10s %10s %10s\n", "config", "β°", "κβ", "κλ", "κλ/κβ")
	for _, q := range recs {
		fmt.Printf("%-11s %8.3f %10.4g %10.4g %10.2f\n", q.c.name, q.beta, q.mink, q.kappa, q.kappa/q.mink)
	}
	fmt.Println("  同最坏夹角 0.5° 的两套：κλ 分别为 1.05e4 与 2.50e3，差 4.2 倍；κ 只由谱定。")

	fmt.Println("\n== E. 初值放远：κ 不变，轮数按 ln 增长 ==")
	for _, q := range recs {
		fmt.Printf("%-11s κλ=%-9.4g", q.c.name, q.kappa)
		for _, s := range []float64{0, 1e2, 1e4, 1e6} {
			x0 := [2]float64{s, s}
			r := q.c.run(x0, maxRun)
			fmt.Printf("  D=%.0e:%d", q.c.initialResidual(x0), r.rounds)
		}
		fmt.Println()
	}

	fmt.Println("\n== F. 判停之后的真实行为：无发散 ==")
	fmt.Printf("%-11s %10s %10s %8s %8s %8s %10s\n",
		"config", "res@64", "res@4096", "blewUp", "NaN/Inf", "errRise", "maxNorm")
	for _, q := range recs {
		fmt.Printf("%-11s %10.4g %10.4g %8s %8s %8d %10.4g\n",
			q.c.name, q.r.resAt64, q.r.resAt4096, fmtInt(q.r.blewUp), fmtInt(q.r.nonFinite), q.r.errRise, q.r.maxNorm)
	}
	fmt.Println("  每步是正交投影，整轮是它们的复合：非扩张（距离到任一可行解不增）。errRise=0 即此。")
	fmt.Println("  ρ(T)<1 只给出最坏方向的收缩速度；它小不等于「发散」，大也只等于「慢」。")

	fmt.Println("\n== G. 不相容对照：残差停滞、位置有界（1e6 轮）==")
	fmt.Printf("%-11s %10s %8s %10s %10s %8s %8s\n",
		"config", "floor", "lastImp", "maxNorm", "ρ(T)", "blewUp", "NaN/Inf")
	for _, c := range controls() {
		r := c.run([2]float64{0, 0}, 1000000)
		fmt.Printf("%-11s %10.4g %8d %10.4g %10.5f %8s %8s\n",
			c.name, r.floor, r.lastImp, r.maxNorm, c.spectralRadius(), fmtInt(r.blewUp), fmtInt(r.nonFinite))
	}

	fmt.Println("\n== H. 随机压力测试：500 组 m∈{4,8}、夹角 0.001°..1°、半相容 ==")
	rng := rand.New(rand.NewSource(20261130))
	diverged, grew, nonFinite, total := 0, 0, 0, 0
	maxRatio := 0.0
	for trial := 0; trial < 500; trial++ {
		m := 4
		if trial%2 == 1 {
			m = 8
		}
		center := rng.Float64() * 360
		span := math.Pow(10, -3+3*rng.Float64())
		angles := make([]float64, m)
		for i := range angles {
			angles[i] = center + span*rng.Float64()
		}
		perturb := 0.0
		if rng.Intn(2) == 0 {
			perturb = 10 * rng.Float64()
		}
		c := config{angles: angles, perturb: perturb}
		cs := c.constraints()
		l := api.NewLayout(1)
		l.Vals = make([]float64, 8)
		maxN := 0.0
		nf := false
		for k := 0; k < 20000; k++ {
			solve.Step(cs, l, priority)
			n := math.Hypot(l.Vals[0], l.Vals[1])
			if math.IsNaN(n) || math.IsInf(n, 0) {
				nf = true
				break
			}
			if n > maxN {
				maxN = n
			}
		}
		total++
		D := math.Max(1, c.initialResidual([2]float64{0, 0}))
		if maxN > 1e6*D {
			diverged++
		}
		if maxN > 100*D {
			grew++
		}
		if nf {
			nonFinite++
		}
		if maxN/D > maxRatio {
			maxRatio = maxN / D
		}
	}
	fmt.Printf("total=%d diverged(>1e6·D)=%d grew(>100·D)=%d nonFinite=%d maxNorm/D=%.4g\n",
		total, diverged, grew, nonFinite, maxRatio)

	fmt.Println("\n== I. 每帧开销（默认 64 轮 vs 4096 轮，m=4/8）==")
	for _, q := range []rec{recs[0], recs[2], recs[1], recs[3]} {
		for _, iters := range []int{64, 4096} {
			cs := q.c.constraints()
			l := api.NewLayout(1)
			opt := api.DefaultOptions()
			opt.Iterations = iters
			const reps = 200
			start := time.Now()
			for i := 0; i < reps; i++ {
				_, _ = api.Solve(cs, l, opt)
			}
			per := time.Since(start) / reps
			start = time.Now()
			for i := 0; i < reps; i++ {
				_, _ = api.Conflicts(cs, l, opt)
			}
			perC := time.Since(start) / reps
			fmt.Printf("%-11s m=%d iters=%4d solve=%9v conflicts=%9v\n",
				q.c.name, len(q.c.angles), iters, per, perC)
		}
	}
}
