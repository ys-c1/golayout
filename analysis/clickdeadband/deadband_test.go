package main

import (
	"math"
	"testing"
)

func approx(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

// 判定边框在整个周期内恒定，可见边框按 s(t) 缩放。
func TestHitRectInvariantUnderBreathing(t *testing.T) {
	b := Button{L: 48, A: 0.08, P: 0, Period: 1}
	want := b.Hit().Half()
	for k := 0; k <= 200; k++ {
		tt := float64(k) / 200
		approx(t, "hit half", b.Hit().Half(), want)
		approx(t, "visible half", b.Visible(tt).Half(),
			b.L/2*(1+b.A*math.Cos(2*math.Pi*tt)))
	}
}

// 死带宽度恒等于两矩形边距之差（截断到 0）。
func TestDeadBandEqualsMarginDifference(t *testing.T) {
	b := Button{L: 72, A: 0.08, P: 0, Period: 1}
	c := b.Container()
	for k := 0; k <= 200; k++ {
		tt := float64(k) / 200
		diff := b.Hit().MarginTo(c) - b.Visible(tt).MarginTo(c)
		if diff < 0 {
			diff = 0
		}
		approx(t, "dead band vs margin diff", b.DeadBandWidth(tt), diff)
	}
	// 峰值死带 = aL/2。
	approx(t, "peak dead band L=72 a=0.08", b.MaxDeadBand(), 0.08*72/2)
	// 48px 按钮峰值死带 = 1.92px，不超过 2px。
	b48 := Button{L: 48, A: 0.08, P: 0, Period: 1}
	approx(t, "peak dead band L=48", b48.MaxDeadBand(), 1.92)
}

// 幅度上限：a_max=2(2+p)/L，A_max=2(2+p)。
func TestAmplitudeBound(t *testing.T) {
	for _, tc := range []struct {
		L, p, wantA float64
	}{
		{36, 0, 4.0 / 36},
		{48, 0, 4.0 / 48},
		{72, 0, 4.0 / 72},
		{96, 0, 4.0 / 96},
		{48, 0.96, 2 * 2.96 / 48}, // p=0.02L
	} {
		b := Button{L: tc.L, P: tc.p}
		approx(t, "a_max", b.AmpFractionBound(2), tc.wantA)
		approx(t, "A_max", b.AmpPixelBound(2), 2*(2+tc.p))
	}
}

// 比例外扩 p=kL 时像素上限随边长放宽。
func TestBoundRelaxesWithSizeUnderProportionalPadding(t *testing.T) {
	small := Button{L: 36, P: 0.02 * 36}.AmpPixelBound(2)
	large := Button{L: 96, P: 0.02 * 96}.AmpPixelBound(2)
	if !(large > small) {
		t.Fatalf("pixel bound did not relax: %v vs %v", small, large)
	}
}

// 死带里的点必然 V 内 H 外；判定框内的点必然命中。
func TestDeadBandPointRejected(t *testing.T) {
	b := Button{L: 72, A: 0.08, P: 0, Period: 1}
	x := b.Hit().Right + b.MaxDeadBand()/2
	if !b.Visible(0).Contains(x, 0) || b.Hit().Contains(x, 0) {
		t.Fatal("dead-band point is not V-inside/H-outside")
	}
	if b.Hit().Contains(0, 0) != true {
		t.Fatal("center point must hit")
	}
}
