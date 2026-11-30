package fold

import (
	"math"
	"testing"
)

// 测量出的露出像素应与连续模型相差不到一像素（取整误差）。
func TestMeasureMatchesModelAtAllHeights(t *testing.T) {
	for _, H := range []float64{120, 180, 240, 360} {
		buf := NewScene()
		for i := 0; i <= 20; i++ {
			p := float64(i) / 20
			if err := DrawFrame(buf, H, p, true); err != nil {
				t.Fatal(err)
			}
			m, err := Measure(buf, H, p)
			if err != nil {
				t.Fatalf("H=%v p=%v: %v", H, p, err)
			}
			if math.Abs(float64(m.Exposed)-m.Continuous) > 1.0 {
				t.Fatalf("H=%v p=%v: 像素露出 %d 与连续露出 %.3f 差超一像素", H, p, m.Exposed, m.Continuous)
			}
		}
	}
}

// 正确实现（内容与裁剪等高）逐帧量出的露出恒为 0。
func TestCorrectRenderExposesNothing(t *testing.T) {
	const H = 240.0
	buf := NewScene()
	for i := 0; i <= 15; i++ {
		p := float64(i) / 15
		if err := DrawFrame(buf, H, p, false); err != nil {
			t.Fatal(err)
		}
		m, err := Measure(buf, H, p)
		if p == 1 {
			continue
		}
		if err != nil {
			t.Fatalf("p=%v: %v", p, err)
		}
		if m.Exposed != 0 {
			t.Fatalf("正确实现 p=%v 仍露出 %d 像素", p, m.Exposed)
		}
	}
}

func TestRowSpan(t *testing.T) {
	cases := []struct {
		top, h float64
		lo, hi int
	}{
		{100, 60, 100, 160},
		{99.6, 2.8, 100, 102},
		{600, 0, 0, 0},
		{-0.2, 1, 0, 1},
	}
	for _, c := range cases {
		lo, hi := RowSpan(c.top, c.h)
		if lo != c.lo || hi != c.hi {
			t.Fatalf("RowSpan(%v,%v)=(%d,%d) 应为 (%d,%d)", c.top, c.h, lo, hi, c.lo, c.hi)
		}
	}
}
