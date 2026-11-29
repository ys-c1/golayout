// Command incrbench 对比每帧全量重解与增量求解的总耗时。
//
// 验证三件事：
//  1. 依赖图维护开销 M = α·N + β·E（N 元素数、E 边数分别统计，与改动数 K 无关）
//  2. 增量求解开销 S(K) = σ·K（与改动数成正比，直到脏区饱和）
//  3. 由 T_incr = M + σ·K 与全量 F 反推增量更慢的阈值，并用用例核对
package main

import (
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"time"

	"golayout/api"
)

var sink uint64
var fsink float64

// projectOne 与 solve.Step 的单约束投影一致。
func projectOne(c api.Constraint, vals []float64) {
	r := c.Constant
	for _, t := range c.Terms {
		r += t.Coef * vals[t.Var]
	}
	switch c.Kind {
	case api.Eq:
	case api.Le:
		if r <= 0 {
			return
		}
	default:
		if r >= 0 {
			return
		}
	}
	norm := 0.0
	for _, t := range c.Terms {
		norm += t.Coef * t.Coef
	}
	if norm < 1e-12 {
		return
	}
	lambda := -r / norm
	for _, t := range c.Terms {
		vals[t.Var] += lambda * t.Coef
	}
}

// problem 是一个布局问题及其依赖图（变量-约束关联）。
type problem struct {
	n       int
	cons    []api.Constraint
	edges   int // 依赖图边数 = 变量-约束关联总数
	varCons [][]int
}

// build 造 N 个元素的链式布局：每元素 2 条钉住约束，相邻元素 1 条链式约束。
// extra 额外加 w 关联约束，只增边数 E、不增元素数 N，用于把两个变量分开。
func build(n, extra int) *problem {
	cons := make([]api.Constraint, 0, 3*n+extra)
	for i := 0; i < n; i++ {
		cons = append(cons,
			api.Constraint{Name: fmt.Sprintf("x%d", i), Terms: []api.Term{{Var: i * 4, Coef: 1}}, Constant: -float64(i * 50), Kind: api.Eq, Priority: 2},
			api.Constraint{Name: fmt.Sprintf("w%d", i), Terms: []api.Term{{Var: i*4 + 2, Coef: 1}}, Constant: -40, Kind: api.Eq, Priority: 2},
		)
	}
	for i := 0; i+1 < n; i++ {
		cons = append(cons, api.Constraint{
			Name:     fmt.Sprintf("chain%d", i),
			Terms:    []api.Term{{Var: (i + 1) * 4, Coef: 1}, {Var: i * 4, Coef: -1}, {Var: i*4 + 2, Coef: -1}},
			Constant: -10, Kind: api.Eq, Priority: 1,
		})
	}
	// 多个步长循环加边，extra 可远超单一 stride 的上限。
	for stride := 2; extra > 0 && stride <= 16; stride++ {
		for i := 0; i+stride < n && extra > 0; i, extra = i+1, extra-1 {
			cons = append(cons, api.Constraint{
				Name:  fmt.Sprintf("extra%d_%d", stride, i),
				Terms: []api.Term{{Var: (i+stride)*4 + 2, Coef: 1}, {Var: i*4 + 2, Coef: -1}},
				Kind:  api.Eq, Priority: 1,
			})
		}
	}
	p := &problem{n: n, cons: cons, varCons: make([][]int, n*4)}
	for ci, c := range cons {
		for _, t := range c.Terms {
			p.varCons[t.Var] = append(p.varCons[t.Var], ci)
			p.edges++
		}
	}
	return p
}

// maint 是依赖图的每帧维护：每个元素一条版本记录（O(N)），每条关联边一次回写（O(E)）。
// 不触碰改动集，结构上就与 K 无关。
type maint struct {
	version []uint64 // 每元素一条
	stamp   []uint64 // 每约束一条，按边回写
	varCons [][]int
	n       int
}

func newMaint(p *problem) *maint {
	return &maint{
		version: make([]uint64, p.n),
		stamp:   make([]uint64, len(p.cons)),
		varCons: p.varCons,
		n:       p.n,
	}
}

func (m *maint) run(frame uint64) {
	for i := 0; i < m.n; i++ {
		m.version[i] = frame
	}
	for v := 0; v < len(m.varCons); v++ {
		for _, ci := range m.varCons[v] {
			m.stamp[ci] = frame
		}
	}
	sink += m.version[0] + m.stamp[0]
}

// incr 是增量求解器：从改动元素出发标脏（含一跳扩散），只重投影脏约束。
type incr struct {
	p     *problem
	dirty []bool
	list  []int
}

func newIncr(p *problem) *incr {
	return &incr{p: p, dirty: make([]bool, len(p.cons))}
}

func (ic *incr) mark(changed []int) {
	ic.list = ic.list[:0]
	add := func(ci int) {
		if !ic.dirty[ci] {
			ic.dirty[ci] = true
			ic.list = append(ic.list, ci)
		}
	}
	for _, e := range changed {
		for k := 0; k < 4; k++ {
			for _, ci := range ic.p.varCons[e*4+k] {
				add(ci)
			}
		}
	}
	// 一跳扩散：只从初始脏集扩一层（base 固定，不随 list 增长）。
	base := len(ic.list)
	for i := 0; i < base; i++ {
		for _, t := range ic.p.cons[ic.list[i]].Terms {
			for _, ci := range ic.p.varCons[t.Var] {
				add(ci)
			}
		}
	}
}

func (ic *incr) solve(vals []float64, iters int) {
	for k := 0; k < iters; k++ {
		for _, ci := range ic.list {
			projectOne(ic.p.cons[ci], vals)
		}
	}
	fsink += vals[0]
	for _, ci := range ic.list {
		ic.dirty[ci] = false
	}
}

func fullSolve(p *problem, vals []float64, iters int) {
	for k := 0; k < iters; k++ {
		for _, c := range p.cons {
			projectOne(c, vals)
		}
	}
	fsink += vals[0]
}

// best 跑 batches 批、每批 frames 帧，取单帧最短耗时（秒）。
func best(frames, batches int, f func()) float64 {
	b := math.MaxFloat64
	for i := 0; i < batches; i++ {
		t0 := time.Now()
		for j := 0; j < frames; j++ {
			f()
		}
		if d := time.Since(t0).Seconds() / float64(frames); d < b {
			b = d
		}
	}
	return b
}

// slope 拟合过原点斜率。
func slope(xs, ys []float64) float64 {
	var sxx, sxy float64
	for i := range xs {
		sxx += xs[i] * xs[i]
		sxy += xs[i] * ys[i]
	}
	return sxy / sxx
}

func main() {
	const targetFull = 5e-3 // 题设：全量重解 5ms
	rng := rand.New(rand.NewSource(42))

	// 校准迭代次数，使 N=32 的全量重解 ≈ 5ms。
	p32 := build(32, 0)
	vals := make([]float64, p32.n*4)
	round := best(2000, 3, func() {
		for _, c := range p32.cons {
			projectOne(c, vals)
		}
	})
	iters := int(targetFull / round)
	if iters < 1 {
		iters = 1
	}
	F := best(20, 5, func() { fullSolve(p32, vals, iters) })
	fmt.Printf("校准: N=32, E=%d, iters=%d, 全量 F=%.3f ms（题设 5 ms）\n\n", p32.edges, iters, F*1e3)

	// 实验 1：维护开销 vs 元素数 N（链式图，E=5N-3，密度固定）。
	fmt.Println("== 实验1: 维护开销 M vs 元素数 N（链式图，E=5N-3） ==")
	fmt.Println("N\tE\tM(µs)\t\tM/N(ns)")
	var xsN, ysM []float64
	for _, n := range []int{32, 64, 128, 256, 512, 1024, 2048, 4096, 8192} {
		p := build(n, 0)
		m := newMaint(p)
		frames := 3000000 / n
		if frames < 200 {
			frames = 200
		}
		var frame uint64
		t := best(frames, 5, func() { frame++; m.run(frame) })
		fmt.Printf("%d\t%d\t%.3f\t\t%.2f\n", n, p.edges, t*1e6, t*1e9/float64(n))
		xsN = append(xsN, float64(n))
		ysM = append(ysM, t)
	}
	slopeN := slope(xsN, ysM) // = α + 5β（链式图 E≈5N）
	fmt.Printf("-> M 随 N 线性，斜率 %.2f ns/元素（含 E=5N 的边项）\n\n", slopeN*1e9)

	// 实验 2：维护开销 vs 边数 E（N=2048 固定，只加边；N=32 时 M 太小会被噪声淹没）。
	fmt.Println("== 实验2: 维护开销 M vs 边数 E（N=2048 固定） ==")
	fmt.Println("N\tE\tM(µs)")
	var xsE, ysE []float64
	for _, extra := range []int{0, 512, 1024, 2048, 4096} {
		p := build(2048, extra)
		m := newMaint(p)
		var frame uint64
		t := best(2000, 5, func() { frame++; m.run(frame) })
		fmt.Printf("%d\t%d\t%.3f\n", p.n, p.edges, t*1e6)
		xsE = append(xsE, float64(p.edges))
		ysE = append(ysE, t)
	}
	beta := slope(xsE, ysE)
	alpha := slopeN - 5*beta
	fmt.Printf("-> β=%.3f ns/边，反解 α=%.3f ns/元素（M = α·N + β·E，两项分开）\n\n", beta*1e9, alpha*1e9)

	// 实验 3：维护开销与改动数 K 无关（独立实例，避免改动落账污染后续实验）。
	fmt.Println("== 实验3: 维护开销 vs 改动数 K（N=32, E=157，含 K 条改动落账） ==")
	fmt.Println("N\tE\tK\tM(µs)")
	p32m := build(32, 0)
	m32 := newMaint(p32m)
	for _, k := range []int{1, 4, 16} {
		changed := rng.Perm(32)[:k]
		var frame uint64
		t := best(100000, 5, func() {
			frame++
			for _, e := range changed { // 改动落账：O(K)，属于应用改动而非图遍历
				p32m.cons[2*e].Constant += 0.5
			}
			m32.run(frame)
		})
		fmt.Printf("%d\t%d\t%d\t%.3f\n", 32, p32m.edges, k, t*1e6)
	}
	fmt.Println("-> M 不随 K 变化（图维护遍历全部 N 个元素、全部 E 条边，与改了多少无关）")
	fmt.Println()

	// 实验 4：增量求解开销 vs 改动数 K（N=32）。
	fmt.Println("== 实验4: 增量求解 S(K) vs 改动数 K（N=32, E=157, iters 同上） ==")
	fmt.Println("K\t脏约束数\tS(K)(ms)\tS(K)/K(ms)")
	ic := newIncr(p32)
	var xsK, ysS []float64
	for _, k := range []int{1, 2, 4, 8, 16, 24, 32} {
		changed := rng.Perm(32)[:k]
		ic.mark(changed)
		dirty := len(ic.list)
		t := best(20, 5, func() { ic.solve(vals, iters) })
		fmt.Printf("%d\t%d\t\t%.3f\t\t%.4f\n", k, dirty, t*1e3, t*1e3/float64(k))
		if k <= 8 { // 线性段，K 再大脏区开始饱和
			xsK = append(xsK, float64(k))
			ysS = append(ysS, t)
		}
	}
	sigma := slope(xsK, ysS)
	fmt.Printf("-> 线性段 σ=%.4f ms/改动；K≥16 脏区饱和，S(K) 趋近全量 F\n\n", sigma*1e3)

	// 阈值推导。F 在与用例相邻的时间窗内重测，抵消机器降频漂移。
	F = best(20, 5, func() { fullSolve(p32, vals, iters) })
	M32 := alpha*32 + beta*float64(p32.edges)
	kStarA := (F - M32) / sigma // 每帧一次全量：K 高于此值增量更慢
	kStarB := M32 / (F - sigma) // 每个改动一次全量：K 低于此值增量更慢
	fmt.Println("== 阈值推导（N=32, E=157） ==")
	fmt.Printf("M = α·32 + β·157 = %.4f ms,  σ = %.4f ms/改动,  F = %.3f ms（同时窗重测）\n", M32*1e3, sigma*1e3, F*1e3)
	fmt.Println("记账A（每帧一次全量，T_full=F）：增量更慢 <=> M+σK > F <=> K > (F-M)/σ")
	fmt.Printf("  >>> K*_A = %.1f —— 改动数高于 %.0f 时增量反而更慢\n", kStarA, kStarA)
	fmt.Println("记账B（每个改动一次全量，T_full=K·F，收益=K(F-σ)-M 与 K 成正比）：")
	fmt.Println("        增量更慢 <=> M+σK > K·F <=> K < M/(F-σ)")
	fmt.Printf("  >>> K*_B = %.5f —— 改动数低于此值增量反而更慢（N=32 时远小于 1，任何 K≥1 都赚）\n", kStarB)
	nStar := (F - sigma) / (alpha + 5*beta)
	fmt.Printf("维护主导区：M(N) 单独超过 F-σ 需要 N > %.0f（链式图），此时连 K=1 都是增量更慢\n\n", nStar)

	// 用例核对：N=32，K=1/4/16，阈值两侧。增量与全量交替测，抵消漂移。
	fmt.Println("== 用例核对: N=32, E=157, K=1/4/16（K=1 最能暴露维护开销） ==")
	fmt.Println("K\tM+S预测(ms)\t增量实测(ms)\t全量实测(ms)\tΔ=增-全(ms)\t模型偏差(ms)")
	maxDev := 0.0
	maxDevK := 0
	for _, k := range []int{1, 4, 16} {
		changed := rng.Perm(32)[:k]
		ic.mark(changed)
		dirtyN := len(ic.list)
		var frame uint64
		comb := best(20, 5, func() {
			frame++
			m32.run(frame)
			ic.solve(vals, iters)
		})
		fnow := best(20, 5, func() { fullSolve(p32, vals, iters) })
		pred := M32 + sigma*float64(k)
		dev := comb - pred
		if math.Abs(dev) > maxDev {
			maxDev, maxDevK = math.Abs(dev), k
		}
		fmt.Printf("%d\t%.4f\t\t%.4f\t\t%.4f\t\t%+.4f\t\t%+.4f\t(脏约束%d)\n",
			k, pred*1e3, comb*1e3, fnow*1e3, (comb-fnow)*1e3, dev*1e3, dirtyN)
	}
	fmt.Printf("模型偏差最大 |实测-(M+σK)| = %.4f ms（K=%d, N=32）\n", maxDev*1e3, maxDevK)
	if maxDev > 1e-3 {
		fmt.Printf("!! 偏差超过 1ms 的用例：N=32, K=%d（偏差 %.4f ms）\n", maxDevK, maxDev*1e3)
	} else {
		fmt.Println("-> 所有用例偏差均 < 1ms，无需单列")
	}
	s1 := sigma * 1
	s16 := sigma * 16
	fmt.Printf("维护占增量总耗时：K=1 时 %.4f%%, K=16 时 %.4f%% —— 占比随 K 减小而升高，K=1 最能暴露维护开销\n",
		M32/(M32+s1)*100, M32/(M32+s16)*100)

	runtime.KeepAlive(sink)
	runtime.KeepAlive(fsink)
}
