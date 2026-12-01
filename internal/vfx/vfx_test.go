package vfx

import (
	"math"
	"testing"
)

func approx(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// TestProductForm 校验可见性确实是“层级透过率 × 透射量”的乘积，
// 且峰值处 V = rho(1-A) 与层级只差一个常数因子。
func TestProductForm(t *testing.T) {
	for _, l := range Layers() {
		for _, h := range []float64{0, 0.2, 0.65} {
			for _, u := range []float64{0, 0.1, 0.5, 0.9, 1} {
				T := 0.6
				got := Visibility(l, h, T, u*T)
				want := l.Rho * (1 - APeak*(1-h)*Envelope(u*T, T))
				if !approx(got, want, 1e-12) {
					t.Fatalf("%s h=%v u=%v: V=%v want %v", l.Name, h, u, got, want)
				}
			}
		}
	}
	if !approx(Highest.Rho/Second.Rho, 1/0.6, 1e-12) {
		t.Fatal("层级透过率之比应等于显示对比度之比")
	}
}

// TestPeakInvisibleAtAnyLayer：a 接近 1 时任何层级都低于门限。
func TestPeakInvisibleAtAnyLayer(t *testing.T) {
	for _, l := range Layers() {
		v := Visibility(l, 0, 1, 0.5)
		if v >= Theta {
			t.Fatalf("%s 峰值 V=%v 应低于门限 %v", l.Name, v, Theta)
		}
	}
	if !approx(AMax(Highest), 0.5, 1e-12) || !approx(AMax(Second), 1-0.5/0.6, 1e-12) {
		t.Fatal("层级可见的峰值不透明度上限不对")
	}
}

// TestLayerPromotionPartial：调层级只能挽回固定比例的时长，峰值附近仍盲。
func TestLayerPromotionPartial(t *testing.T) {
	gain := PromoteGain()
	if !approx(gain, 0.249816, 1e-5) {
		t.Fatalf("层级带宽度应为 0.249816，实为 %v", gain)
	}
	// 提升到最高层后 h=0 的盲区占比仍达 0.6342，且与时长无关。
	if !approx(BlindFraction(Highest, 0), 0.634214, 1e-5) {
		t.Fatalf("最高层 h=0 盲区占比不对: %v", BlindFraction(Highest, 0))
	}
	// 时长翻倍，层级带宽度不变：层级不是时长的函数。
	if !approx(gain, PromoteGain(), 0) {
		t.Fatal("层级带宽度不应随时长变化")
	}
}

// TestTransparentZoneRequired：峰值处要可见必须留出透出区 h >= HFull。
func TestTransparentZoneRequired(t *testing.T) {
	if !approx(HFull(Highest), 0.456522, 1e-6) {
		t.Fatalf("最高层所需透出区应为 0.456522，实为 %v", HFull(Highest))
	}
	if !approx(HFull(Second), 0.818841, 1e-6) {
		t.Fatalf("次高层所需透出区应为 0.818841，实为 %v", HFull(Second))
	}
	// 严格的单调性：h 每增加一点，峰值可见性单调上升。
	prev := -1.0
	for h := 0.0; h <= 1.0; h += 0.01 {
		v := Visibility(Highest, h, 1, 0.5)
		if v < prev-1e-12 {
			t.Fatalf("h=%v 处可见性不单调", h)
		}
		prev = v
	}
}

// TestFeasibleSet 校验示例时长/层级的可行区间数值。
func TestFeasibleSet(t *testing.T) {
	if !approx(HCap(), 0.652174, 1e-6) {
		t.Fatalf("透出区上限应为 0.652174，实为 %v", HCap())
	}
	cases := []struct {
		l         Layer
		T         float64
		lo, width float64
		ok        bool
	}{
		{Highest, 0.3, 0.0, 0.652174, true},
		{Second, 0.3, 0.637681, 0.014493, true},
		{Highest, 0.6, 0.372445, 0.279729, true},
		{Second, 0.6, 0.790815, -0.138641, false},
	}
	for _, c := range cases {
		lo, hi, ok := Feasible(c.l, c.T)
		if ok != c.ok {
			t.Fatalf("%s T=%v 可行性应为 %v，实为 %v（区间 [%v,%v]）",
				c.l.Name, c.T, c.ok, ok, lo, hi)
		}
		if !approx(lo, c.lo, 1e-5) || !approx(hi-lo, c.width, 1e-5) {
			t.Fatalf("%s T=%v 区间应为 [%v, %v]，实为 [%v, %v]",
				c.l.Name, c.T, c.lo, c.lo+c.width, lo, hi)
		}
	}
}

// TestFeasibleShrinksWithDuration：可行区间宽度随时长单调不增（连续包络，逐帧严格）。
func TestFeasibleShrinksWithDuration(t *testing.T) {
	for _, l := range Layers() {
		prev := math.Inf(1)
		for n := 12; n <= 480; n++ {
			T := float64(n) / FPS
			lo, _, _ := Feasible(l, T)
			width := HCap() - lo
			if width > prev+1e-9 {
				t.Fatalf("%s 在 T=%v 宽度 %v 大于上一档 %v", l.Name, T, width, prev)
			}
			prev = width
		}
	}
}

// TestCriticalDuration：次高层的可行区间在 T_crit≈0.3071 s 之后为空；最高层不会空。
func TestCriticalDuration(t *testing.T) {
	if !approx(TCrit(Second), 0.307105, 1e-5) {
		t.Fatalf("次高层临界时长应为 0.307105 s，实为 %v", TCrit(Second))
	}
	if _, _, ok := Feasible(Second, 0.30); !ok {
		t.Fatal("0.30 s 时次高层应仍可行")
	}
	if _, _, ok := Feasible(Second, 0.315); ok {
		t.Fatal("0.315 s 时次高层应已不可行")
	}
	if !math.IsInf(TCrit(Highest), 1) {
		t.Fatalf("最高层在任意时长都可留出透出区，实为 T_crit=%v", TCrit(Highest))
	}
}

// TestFourGroups 锁定四组录像的可见帧数与最长盲区。
func TestFourGroups(t *testing.T) {
	cases := []struct {
		layer      Layer
		T          float64
		visible    int
		maxBlind   int
		deviation  int
		blindStart int
		blindEnd   int
	}{
		{Highest, 0.3, 6, 12, 0, 3, 14},
		{Second, 0.3, 2, 16, -4, 1, 16},
		{Highest, 0.6, 14, 22, -10, 7, 28},
		{Second, 0.6, 4, 32, -20, 2, 33},
	}
	for _, c := range cases {
		n := Frames(c.T)
		if got := VisibleCount(c.layer, 0, c.T); got != c.visible {
			t.Fatalf("%s T=%v 可见帧应为 %d，实为 %d", c.layer.Name, c.T, c.visible, got)
		}
		if got := MaxBlind(c.layer, 0, c.T); got != c.maxBlind {
			t.Fatalf("%s T=%v 最长盲区应为 %d，实为 %d", c.layer.Name, c.T, c.maxBlind, got)
		}
		if dev := c.visible - (n - BMax); dev != c.deviation {
			t.Fatalf("%s T=%v 偏差应为 %d，实为 %d", c.layer.Name, c.T, c.deviation, dev)
		}
		runs := BlindRuns(c.layer, 0, c.T)
		if len(runs) != 1 || runs[0] != [2]int{c.blindStart, c.blindEnd} {
			t.Fatalf("%s T=%v 盲区应恰为 [%d,%d]，实为 %v",
				c.layer.Name, c.T, c.blindStart, c.blindEnd, runs)
		}
	}
}

// TestHMinFrameCheck：在 h_min 下逐帧盲区不超过 13 帧，且任何连续盲区
// 的时长都不超过 0.2 s（13 帧时首末帧相距恰为 0.2 s）。
func TestHMinFrameCheck(t *testing.T) {
	checked, thirteen := 0, 0
	for n := 12; n <= 480; n++ {
		T := float64(n) / FPS
		for _, l := range Layers() {
			h := HMin(l, T)
			if h > HCap() {
				continue
			}
			checked++
			runs := BlindRuns(l, h, T)
			for _, r := range runs {
				frames := r[1] - r[0] + 1
				span := float64(frames-1) / FPS
				if frames > BMax+1 {
					t.Fatalf("%s T=%v h_min=%v 盲区 %d 帧，超过 %d+1", l.Name, T, h, frames, BMax)
				}
				if span > float64(BMax)/FPS+1e-12 {
					t.Fatalf("%s T=%v 盲区时长 %vs 超过 0.2s", l.Name, T, span)
				}
				if frames == BMax+1 {
					thirteen++
				}
			}
		}
	}
	if checked == 0 || thirteen == 0 {
		t.Fatalf("校验组合 %d、13 帧对齐 %d，应都大于 0", checked, thirteen)
	}
	// 示例四组在 h=0 时盲区为 12/16/22/32 帧：其中三组超过 0.2 s 上限。
	if got := MaxBlind(Highest, 0, 0.3); got != 12 {
		t.Fatalf("最高 0.3 s h=0 盲区应 12，实为 %d", got)
	}
	if got := MaxBlind(Second, 0, 0.3); got != 16 {
		t.Fatalf("次高 0.3 s h=0 盲区应 16，实为 %d", got)
	}
}
