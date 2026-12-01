package render

import (
	"math"
	"testing"

	"golayout/internal/margin"
)

// 像素反量的密度偏差应与公式理论值一致（仅受取整噪声影响）。
func TestMeasureMatchesTheory(t *testing.T) {
	for _, r := range []float64{16.0 / 10, 16.0 / 9, 21.0 / 9, 32.0 / 9} {
		a := margin.FixedRatio(1000*r, 1000, margin.KappaFixed, 0.5)
		fr := NewFrame(a, margin.GutterG, 360)
		m := fr.Measure()
		want := a.Deviation(margin.GutterG)
		// 取整噪声：360px 高下边界 ±1px，偏差误差控制在 2 个百分点内。
		if math.Abs(m.Deviation-want) > 0.02 {
			t.Fatalf("r=%.4f 实测偏差=%.4f 理论=%.4f", r, m.Deviation, want)
		}
		// 左右对称，像素相等。
		if m.LeftPx != m.RightPx {
			t.Fatalf("r=%.4f 左右留白像素不等: %d vs %d", r, m.LeftPx, m.RightPx)
		}
		// 守恒：三段像素之和等于图宽。
		if m.LeftPx+m.BandPx+m.RightPx != m.PxW {
			t.Fatalf("r=%.4f 像素不守恒", r)
		}
	}
}

// 自适应分配的实测偏差应恒为 0（取整噪声内）。
func TestMeasureAdaptive(t *testing.T) {
	for _, r := range []float64{16.0 / 9, 21.0 / 9, 32.0 / 9} {
		a := margin.Adaptive(1000*r, 1000, margin.GutterG, margin.KappaMin)
		fr := NewFrame(a, margin.GutterG, 360)
		m := fr.Measure()
		if m.Deviation > 0.02 {
			t.Fatalf("r=%.4f 自适应偏差=%.4f，应≈0", r, m.Deviation)
		}
	}
}
