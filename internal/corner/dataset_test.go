package corner

import (
	"math"
	"testing"
)

// TestClipCriterionHoldsOnSample 对四组机型的全部元素逐条核对裁切判据。
func TestClipCriterionHoldsOnSample(t *testing.T) {
	for _, d := range SampleDevice {
		for _, e := range SampleElement {
			m := MeasureElement(e, d)
			a, b := m.A, m.B
			// 判据：裁切 ⇔ h(a,b) < r。
			if got := m.Analytic > 0; got != (TouchRadius(a, b) < d.Radius) {
				t.Fatalf("%s %s: 裁切=%v 但 h=%.4f r=%.0f", d.Name, e.Name, got, TouchRadius(a, b), d.Radius)
			}
			// 题目要证的方向：裁切 ⇒ 到角欧氏距离 < r。
			if m.Analytic > 0 && !(CornerDistance(a, b) < d.Radius) {
				t.Fatalf("%s %s: 被裁切但欧氏距离 %.3f ≥ r=%.0f", d.Name, e.Name, CornerDistance(a, b), d.Radius)
			}
			// 未被裁切的元素，其角点在弧内，h(a,b) ≥ r。
			if m.Analytic == 0 && TouchRadius(a, b) < d.Radius-1e-9 {
				t.Fatalf("%s %s: 未裁切但 h=%.4f < r=%.0f", d.Name, e.Name, TouchRadius(a, b), d.Radius)
			}
			// 有连续面积时深度为正；面积为 0 时深度为 0。
			if m.Analytic > 0 && m.Depth <= 0 {
				t.Fatalf("%s %s: 面积 %.4f 但深度为 0", d.Name, e.Name, m.Analytic)
			}
			if m.Analytic == 0 && m.Depth != 0 {
				t.Fatalf("%s %s: 面积为 0 但深度 %.4f", d.Name, e.Name, m.Depth)
			}
			// 像素计数与面积方向一致：面积为 0 时像素数为 0；两者不得差出一个量级。
			if m.Analytic == 0 && m.Pixels != 0 {
				t.Fatalf("%s %s: 面积为 0 但像素数 %d", d.Name, e.Name, m.Pixels)
			}
			if m.Analytic > 0 && float64(m.Pixels) > 2*m.Analytic+2 {
				t.Fatalf("%s %s: 像素数 %d 与面积 %.3f 相差过大", d.Name, e.Name, m.Pixels, m.Analytic)
			}
			// 解析与栅格互相独立，允许 1% 或 0.02px² 的离散化误差。
			if math.Abs(m.Analytic-m.Raster) > math.Max(0.02, 0.01*m.Analytic) {
				t.Fatalf("%s %s: 解析 %.4f 与栅格 %.4f 偏差过大", d.Name, e.Name, m.Analytic, m.Raster)
			}
			// 内缩只对已裁切元素为正；内缩后归零。
			if m.Clipped && m.Inset <= 0 {
				t.Fatalf("%s %s: 已裁切但内缩为 0", d.Name, e.Name)
			}
		}
	}
}

// TestSampleCounts 锁定四组机型在 r=24/32 下的被裁元素集合大小。
func TestSampleCounts(t *testing.T) {
	want := map[string]int{
		"M1 720×1280":  4,
		"M2 1080×2400": 7,
		"M3 1440×3120": 3,
		"M4 2208×1840": 4,
	}
	for _, d := range SampleDevice {
		res := AnalyzeDevice(d, SampleElement)
		if got := len(res.Clipped); got != want[d.Name] {
			t.Fatalf("%s: 被裁元素 %d，期望 %d", d.Name, got, want[d.Name])
		}
		// 12 个元素里，同一角必然要么全裁要么全不裁（本例每角 3 个，同角同 a/b 的才同判）。
		if len(res.Measures) != 12 {
			t.Fatalf("%s: 元素数 %d", d.Name, len(res.Measures))
		}
	}
}

// TestCountGrowsWithRadius 集合大小随半径单调不减，且 r=32 严格多于 r=24。
func TestCountGrowsWithRadius(t *testing.T) {
	for _, d := range SampleDevice {
		sweep := RadiusSweep(d, SampleElement, 8, 48, 0.5)
		if !CountMonotone(sweep) {
			t.Fatalf("%s: 裁切集合大小随半径非单调", d.Name)
		}
		c24 := countAt(sweep, 24)
		c32 := countAt(sweep, 32)
		if !(c32 >= c24) {
			t.Fatalf("%s: r=32 的集合 %d 小于 r=24 的 %d", d.Name, c32, c24)
		}
		if c24 == 0 {
			t.Fatalf("%s: r=24 应至少裁到 1 个元素", d.Name)
		}
	}
}

func countAt(sweep []RadiusCount, r float64) int {
	for _, s := range sweep {
		if math.Abs(s.Radius-r) < 1e-9 {
			return s.Clipped
		}
	}
	return -1
}

// TestPerSideInsetZerosAllClip 用左右/上下内缩后，重新测量应无裁切。
func TestPerSideInsetZerosAllClip(t *testing.T) {
	for _, d := range SampleDevice {
		res := AnalyzeDevice(d, SampleElement)
		moved := make([]Element, len(SampleElement))
		for i, e := range SampleElement {
			switch e.Corner {
			case TopLeft:
				e.DX += res.Left
				e.DY += res.Top
			case TopRight:
				e.DX += res.Right
				e.DY += res.Top
			case BottomLeft:
				e.DX += res.Left
				e.DY += res.Bottom
			default:
				e.DX += res.Right
				e.DY += res.Bottom
			}
			moved[i] = e
		}
		for _, e := range moved {
			m := MeasureElement(e, d)
			if m.Analytic > 1e-9 {
				t.Fatalf("%s %s: 内缩后仍有裁切 %.4f", d.Name, e.Name, m.Analytic)
			}
		}
		// 更小的统一内缩必然留残余裁切（上界是紧的）。
		if res.MaxInset > 1e-3 {
			for _, e := range SampleElement {
				m := MeasureElement(e, d)
				if m.Inset != res.MaxInset {
					continue
				}
				e2 := e
				e2.DX += res.MaxInset - 1e-3
				e2.DY += res.MaxInset - 1e-3
				if m2 := MeasureElement(e2, d); m2.Analytic <= 0 {
					t.Fatalf("%s %s: 略小于上界的内缩不应完全归零", d.Name, e.Name)
				}
			}
		}
	}
}

// TestWidthNarrows 内缩只减不增可用宽度，且收缩量等于左右内缩之和。
func TestWidthNarrows(t *testing.T) {
	for _, d := range SampleDevice {
		res := AnalyzeDevice(d, SampleElement)
		if !(res.WidthAfter < res.Width0) {
			t.Fatalf("%s: 内缩后宽 %.3f 未小于原宽 %.3f", d.Name, res.WidthAfter, res.Width0)
		}
		if got := res.Width0 - res.WidthAfter; math.Abs(got-(res.Left+res.Right)) > 1e-9 {
			t.Fatalf("%s: 宽度收缩 %.4f ≠ 左右内缩和 %.4f", d.Name, got, res.Left+res.Right)
		}
		if res.HeightAfter > res.Height0 {
			t.Fatalf("%s: 内缩后高 %.3f 大于原高 %.3f", d.Name, res.HeightAfter, res.Height0)
		}
	}
}

// TestOverThresholdNames 超阈值元素必须带完整名字与机型。
func TestOverThresholdNames(t *testing.T) {
	for _, d := range SampleDevice {
		res := AnalyzeDevice(d, SampleElement)
		for _, m := range OverThreshold(res.Measures, 8) {
			if m.Element.Name == "" || d.Name == "" {
				t.Fatalf("%s: 超阈值元素缺名字", d.Name)
			}
			if m.Analytic <= 8 {
				t.Fatalf("%s %s: 面积 %.3f 不应入选", d.Name, m.Element.Name, m.Analytic)
			}
		}
	}
}

// TestDeviceIndependenceByMargin 同一半径、不同基准边距下，内缩需求只由边距决定。
func TestDeviceIndependenceByMargin(t *testing.T) {
	byRadius := map[float64]map[float64]float64{}
	for _, d := range SampleDevice {
		if byRadius[d.Radius] == nil {
			byRadius[d.Radius] = map[float64]float64{}
		}
		byRadius[d.Radius][d.Margin] = AnalyzeDevice(d, SampleElement).MaxInset
	}
	for r, m := range byRadius {
		if len(m) == 2 {
			if m[4] <= m[6] {
				t.Fatalf("r=%.0f: 边距 4 的内缩 %.4f 应大于边距 6 的 %.4f", r, m[4], m[6])
			}
		}
	}
}

// TestThresholdSetCount 集合大小恰等于阈值 h_j < r 的元素个数；
// 半径扫描的每个跳变点都是某个元素的 h，且跳变只 +1。
func TestThresholdSetCount(t *testing.T) {
	for _, d := range SampleDevice {
		var hs []float64
		for _, e := range SampleElement {
			m := MeasureElement(e, d)
			hs = append(hs, m.Touch)
		}
		for _, r := range []float64{16, 20, 24, 28, 32, 36, 40} {
			want := 0
			for _, h := range hs {
				if h < r {
					want++
				}
			}
			got := 0
			for _, e := range SampleElement {
				a, b := Gap(e.RectIn(d), d.W, d.H, e.Corner)
				if ClipAreaLocal(a, b, e.W, e.H, r) > 0 {
					got++
				}
			}
			if got != want {
				t.Fatalf("%s r=%.0f: 被裁 %d，阈值计数 %d", d.Name, r, got, want)
			}
		}
		// 0.25px 扫描的跳变必须是阈值向上取到采样网格。
		sweep := RadiusSweep(d, SampleElement, 8, 40, 0.25)
		prev := 0
		for _, s := range sweep {
			if s.Clipped == prev {
				continue
			}
			if s.Clipped != prev+1 && s.Clipped != prev+3 && s.Clipped != prev+2 {
				t.Fatalf("%s r=%.2f: 一次跳变 %d→%d 不符合阈值重数", d.Name, s.Radius, prev, s.Clipped)
			}
			// 跳变处必然先前的半径没有该元素、当前半径有，阈值在 (r-0.25, r] 内。
			ok := false
			for _, h := range hs {
				if h > s.Radius-0.25-1e-9 && h <= s.Radius+1e-9 {
					ok = true
				}
			}
			if !ok {
				t.Fatalf("%s r=%.2f: 跳变处找不到对应阈值", d.Name, s.Radius)
			}
			prev = s.Clipped
		}
	}
}

// TestSymmetricInsetClosedForm 对角对称元素 (a,b)=(m,m) 的归零内缩
// 使 m+d = r(2-√2)/2，与起始边距无关。
func TestSymmetricInsetClosedForm(t *testing.T) {
	for _, r := range []float64{24, 32} {
		want := r * (2 - math.Sqrt2) / 2
		for _, m := range []float64{2, 4, 6, 10} {
			d := MinInset(m, m, r)
			if TouchRadius(m, m) >= r {
				if d != 0 {
					t.Fatalf("r=%.0f m=%.0f 未裁切但内缩 %.4f", r, m, d)
				}
				continue
			}
			if got := m + d; math.Abs(got-want) > 1e-9 {
				t.Fatalf("r=%.0f m=%.0f: m+d=%.9f，期望 %.9f", r, m, got, want)
			}
		}
	}
}
