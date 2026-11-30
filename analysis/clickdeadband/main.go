package main

import (
	"fmt"
	"math"
	"math/rand"
)

const (
	limitPx   = 2.0 // 死带宽度上限 2px
	ampA      = 0.08
	period    = 1.0
	mcTaps    = 200000
	mcWindow  = 160.0 // 固定像素采样窗口边长，px
	mcSeed    = 20261201
	eps       = 1e-9
)

var sizes = []float64{36, 48, 72, 96}

func main() {
	proofOne()
	proofTwo()
	proofThree()
	fourSizeTable()
	monteCarlo()
	paddingVariant()
}

// 证明一：呼吸动画只改可见边框，不改判定边框。
func proofOne() {
	fmt.Println("== 证明一：两个矩形，呼吸只动可见边框 ==")
	b := Button{L: 48, A: ampA, P: 0, Period: period}
	h0 := b.Hit()
	hHalf := h0.Half()
	fmt.Printf("判定边框 H 半边长恒定 %.3f px，不接收时间参数\n", hHalf)
	for _, t := range []float64{0, 0.25, 0.5, 0.75, 1.0} {
		v := b.Visible(t)
		h := b.Hit()
		s := b.scale(t)
		fmt.Printf("t=%4.2fT  s(t)=%6.4f  half(V)=%7.4f  half(H)=%.1f  H 变化=%.1e\n",
			t, s, v.Half(), h.Half(), math.Abs(h.Half()-hHalf))
	}
	// 断言：任意时刻判定框都等于初始判定框，可见框则随 s(t) 变化。
	for k := 0; k <= 1000; k++ {
		t := period * float64(k) / 1000
		if math.Abs(b.Hit().Half()-hHalf) > eps {
			panic("判定边框被呼吸动画修改")
		}
		want := b.L/2*b.scale(t)
		if math.Abs(b.Visible(t).Half()-want) > eps {
			panic("可见边框未按 s(t) 缩放")
		}
	}
	fmt.Println("断言通过：1000 个采样时刻 H 恒定，V(t)=(L/2)s(t)。")
	fmt.Println()
}

// 证明二：两矩形错开时存在点击死带，宽度等于两边距之差。
func proofTwo() {
	fmt.Println("== 证明二：死带宽度 = 两矩形边距之差 ==")
	b := Button{L: 48, A: ampA, P: 0, Period: period}
	c := b.Container()
	t := 0.0 // 吸气峰值，错开最大
	mV := b.Visible(t).MarginTo(c)
	mH := b.Hit().MarginTo(c)
	w := b.DeadBandWidth(t)
	fmt.Printf("容器半边长 %.1f；可见框边距 m_V=%.4f；判定框边距 m_H=%.4f\n",
		c.Half(), mV, mH)
	fmt.Printf("边距差 m_H-m_V = %.4f；直接测得死带宽度 = %.4f；相等: %v\n",
		mH-mV, w, math.Abs((mH-mV)-w) < eps)

	// 死带里的点：可见框内、判定框外，点击被拒绝。
	x := b.Hit().Right + w/2
	insideVisible := b.Visible(t).Contains(x, 0)
	insideHit := b.Hit().Contains(x, 0)
	fmt.Printf("取样点 (%.3f,0) 在可见框内=%v，在判定框内=%v => 点击无响应\n",
		x, insideVisible, insideHit)
	if !insideVisible || insideHit {
		panic("死带取样点不满足 V 内 H 外")
	}
	// 代数恒等式：w_db(t)=max(half(V)-half(H),0)=max(m_H-m_V,0)。
	for k := 0; k <= 1000; k++ {
		tt := period * float64(k) / 1000
		fromMargin := b.Hit().MarginTo(c) - b.Visible(tt).MarginTo(c)
		if fromMargin < 0 {
			fromMargin = 0
		}
		if math.Abs(fromMargin-b.DeadBandWidth(tt)) > eps {
			panic("死带宽度与边距差不一致")
		}
	}
	fmt.Println("断言通过：1000 个采样时刻 w_db(t)=max(m_H-m_V,0) 恒成立。")
	fmt.Println()
}

// 证明三：死带不超过 2px 的幅度上限，及其随边长的变化方向。
func proofThree() {
	fmt.Println("== 证明三：w_db<=2px 的幅度上限 ==")
	fmt.Println("峰值死带 w_db,max = aL/2 - p；令其 <= 2：")
	fmt.Println("  分数幅度上限  a_max = 2(2+p)/L")
	fmt.Println("  整边像素上限  A_max = a_max·L = 2(2+p)")
	for _, L := range sizes {
		b := Button{L: L, A: ampA, P: 0, Period: period}
		fmt.Printf("L=%4.0f px => a_max=%6.3f%% (A_max=%.1f px)\n",
			L, 100*b.AmpFractionBound(limitPx), b.AmpPixelBound(limitPx))
	}
	b36 := Button{L: 36, P: 0}
	b96 := Button{L: 96, P: 0}
	fmt.Printf("p=0 时 A_max 恒为 %.1f px；a_max 从 %.2f%% 降到 %.2f%%，即分数上限随边长收紧。\n",
		b36.AmpPixelBound(limitPx),
		100*b36.AmpFractionBound(limitPx),
		100*b96.AmpFractionBound(limitPx))
	fmt.Println()
}

// 四组边长核对：死带宽度 vs 实测点击失败次数。
func fourSizeTable() {
	fmt.Println("== 四组边长核对（a=8%, T=1s, p=0，吸气峰值） ==")
	fmt.Printf("%4s %8s %9s %9s %10s %12s %s\n",
		"L", "a", "w_db,max", "超2px差", "a_max", "死带面积", "实测失败次数(MC)")
	rng := rand.New(rand.NewSource(mcSeed))
	for _, L := range sizes {
		b := Button{L: L, A: ampA, P: 0, Period: period}
		w := b.MaxDeadBand()
		over := w - limitPx
		mark := ""
		if over > eps {
			mark = " 超标"
		}
		fails := monteCarloFails(b, rng)
		fmt.Printf("%4.0f %7.2f%% %9.4f %9.4f %9.3f%% %12.2f %8d/%-6d%s\n",
			L, 100*b.A, w, over, 100*b.AmpFractionBound(limitPx),
			b.RingArea(), fails, mcTaps, mark)
	}
	fmt.Println()
}

// monteCarloFails 在固定 mcWindow×mcWindow 像素窗口内均匀撒点，
// 只统计吸气峰值时刻「可见却不可点」的死带点击，返回失败次数。
func monteCarloFails(b Button, rng *rand.Rand) int {
	t := 0.0
	fails := 0
	for i := 0; i < mcTaps; i++ {
		x := (rng.Float64() - 0.5) * mcWindow
		y := (rng.Float64() - 0.5) * mcWindow
		if b.Visible(t).Contains(x, y) && !b.Hit().Contains(x, y) {
			fails++
		}
	}
	return fails
}

// 蒙特卡洛失败次数与死带面积（密度 1 次/px²）核对。
func monteCarlo() {
	fmt.Println("== 实测失败次数核对（固定窗口，密度 1 次/px²） ==")
	rng := rand.New(rand.NewSource(mcSeed))
	density := float64(mcTaps) / (mcWindow * mcWindow)
	for _, L := range sizes {
		b := Button{L: L, A: ampA, P: 0, Period: period}
		fails := monteCarloFails(b, rng)
		want := b.RingArea() * density
		relErr := math.Abs(float64(fails)-want) / want
		fmt.Printf("L=%4.0f 实测=%5d 期望(面积×密度)=%8.1f 相对偏差=%.2f%% 峰值条件失败率=%.3f%%\n",
			L, fails, want, 100*relErr, 100*b.PeakFailFraction())
		if relErr > 0.06 {
			panic("蒙特卡洛与面积期望偏差过大")
		}
	}
	fmt.Println()
}

// 变体：判定框按边长比例外扩 p=kL 时，幅度上限随边长放宽。
func paddingVariant() {
	fmt.Println("== 上限随边长放宽的条件：判定框比例外扩 p=kL（取 k=2%） ==")
	const k = 0.02
	fmt.Printf("%4s %8s %12s %12s %14s\n", "L", "p=kL", "a_max", "A_max(px)", "半边行程 aL/2(px)")
	var first, last float64
	for i, L := range sizes {
		b := Button{L: L, A: ampA, P: k * L, Period: period}
		if i == 0 {
			first = b.AmpPixelBound(limitPx)
		}
		last = b.AmpPixelBound(limitPx)
		fmt.Printf("%4.0f %8.2f %11.3f%% %12.3f %14.3f\n",
			L, b.P, 100*b.AmpFractionBound(limitPx),
			b.AmpPixelBound(limitPx), b.AmpFractionBound(limitPx)*L/2)
	}
	fmt.Printf("A_max 从 %.3f px 放宽到 %.3f px（随 L 线性增大）；", first, last)
	fmt.Printf("但分数 a_max 仍随 L 收紧（趋近 2k=%.2f%%）。\n", 100*2*k)
}
