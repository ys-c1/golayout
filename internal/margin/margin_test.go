package margin

import (
	"math"
	"testing"
)

func approx(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("%s = %.6f，应为 %.6f", name, got, want)
	}
}

func TestSplitRemainder(t *testing.T) {
	// 按比例取余：左右之和恒等于余量，右侧用减法取余。
	for _, p := range []float64{0, 0.3, 0.5, 1} {
		left, right := Split(100, p)
		approx(t, "left", left, 100*p)
		approx(t, "right", right, 100*(1-p))
		approx(t, "left+right", left+right, 100)
	}
}

func TestFixedRatioKeepsKappaAndP(t *testing.T) {
	// 内容宽取屏宽六成，余量 0.4W 按 p:(1-p) 分，与屏宽无关。
	a := FixedRatio(3440, 1440, KappaFixed, 0.5)
	approx(t, "内容宽", a.ContentW, 0.6*3440)
	approx(t, "左留白", a.MarginL, 0.2*3440)
	approx(t, "右留白", a.MarginR, 0.2*3440)
	approx(t, "守恒", a.MarginL+a.ContentW+a.MarginR, 3440)

	b := FixedRatio(5120, 1440, KappaFixed, 0.3)
	approx(t, "非对称左", b.MarginL, 0.4*5120*0.3)
	approx(t, "非对称右", b.MarginR, 0.4*5120*0.7)
	approx(t, "比例固定", b.Ratio(), 0.3)
}

func TestFixedRatioFailsDensityOnUltrawide(t *testing.T) {
	// 固定比例下 m/H = p(1-κ)r，随 r 线性增长，带鱼屏偏差必然超一成。
	cases := []struct {
		r    float64
		want float64
	}{
		{16.0 / 10, 0.1},   // 偏差恰好 10.0%，压在容差边界
		{16.0 / 9, 0.0},    // 基准宽高比，密度一致
		{21.0 / 9, 0.3125}, // 21:9，偏差 31.25%，超一成
		{32.0 / 9, 1.0},    // 32:9，偏差 100%
	}
	for _, c := range cases {
		a := FixedRatio(1000*c.r, 1000, KappaFixed, 0.5)
		if got := a.Deviation(GutterG); math.Abs(got-c.want) > 1e-9 {
			t.Fatalf("r=%.4f 偏差=%.4f，应为 %.4f", c.r, got, c.want)
		}
	}
}

func TestAdaptiveAnchorsHeight(t *testing.T) {
	// 自适应：每侧留白锚定屏高 gH，左右对称 p=0.5，密度偏差恒为 0。
	// 随 r 变化的是留白占屏宽比例 m/W = g/r，而不是左右拆分比例。
	for _, r := range []float64{16.0 / 9, 21.0 / 9, 32.0 / 9} {
		a := Adaptive(1000*r, 1000, GutterG, KappaMin)
		approx(t, "左留白锚定屏高", a.MarginL, GutterG*1000)
		approx(t, "右留白锚定屏高", a.MarginR, GutterG*1000)
		approx(t, "密度偏差", a.Deviation(GutterG), 0)
		approx(t, "左右对称", a.Ratio(), 0.5)
		approx(t, "留白占屏宽 g/r", a.MarginL/a.W, GutterG/r)
	}
	// 极窄屏触发夹紧：内容不低于 κMin*W，留白保持对称。
	for _, W := range []float64{300, 200} {
		a := Adaptive(W, 1000, GutterG, KappaMin)
		approx(t, "窄屏内容下限", a.ContentW, KappaMin*W)
		approx(t, "窄屏左留白", a.MarginL, (1-KappaMin)/2*W)
		approx(t, "窄屏右留白", a.MarginR, (1-KappaMin)/2*W)
	}
}

func TestComfortIntervalNarrows(t *testing.T) {
	// 区间宽度随 r 上升而收窄；宽度公式 2τg/((1-κ)r)。
	var prev float64
	for i, r := range []float64{16.0 / 10, 16.0 / 9, 21.0 / 9, 32.0 / 9} {
		iv := ComfortInterval(r, KappaFixed, GutterG, DensityTol)
		wantWidth := 2 * DensityTol * GutterG / ((1 - KappaFixed) * r)
		if math.Abs(iv.Width-wantWidth) > 1e-9 {
			t.Fatalf("r=%.4f 区间宽=%.4f，应为 %.4f", r, iv.Width, wantWidth)
		}
		if i > 0 && iv.Width >= prev {
			t.Fatalf("区间未随 r 收窄: %.4f -> %.4f", prev, iv.Width)
		}
		// 区间中心 = g/((1-κ)r)。
		center := (iv.LoClip + iv.HiClip) / 2
		wantCenter := GutterG / ((1 - KappaFixed) * r)
		if math.Abs(center-wantCenter) > 1e-9 {
			t.Fatalf("r=%.4f 区间中心=%.4f，应为 %.4f", r, center, wantCenter)
		}
		prev = iv.Width
	}
}

func TestFeasibilityLimit(t *testing.T) {
	// 对称分配 p=0.5 可行要求 g(1+τ)/((1-κ)r) ≥ 0.5，
	// 即 r ≤ 2g(1+τ)/(1-κ) = 88/45 ≈ 1.9556。
	rMax := 2 * GutterG * (1 + DensityTol) / (1 - KappaFixed)
	if math.Abs(rMax-88.0/45.0) > 1e-9 {
		t.Fatalf("可行极限 r=%v，应为 88/45", rMax)
	}
	// 21:9 与 32:9 都超过极限，对称固定比例无可行 p。
	for _, r := range []float64{21.0 / 9, 32.0 / 9} {
		iv := ComfortInterval(r, KappaFixed, GutterG, DensityTol)
		if iv.LoClip > 0.5 || iv.HiClip < 0.5 {
			// p=0.5 落在区间外
			continue
		}
		t.Fatalf("r=%.4f 下 p=0.5 不应可行", r)
	}
}
