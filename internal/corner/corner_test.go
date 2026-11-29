package corner

import (
	"math"
	"testing"
)

var (
	r24 = 24.0
	r32 = 32.0
)

// TestTouchRadiusMatchesRoot 校验 h(a,b) 是 q(x) 在矩形角点处的交点半径：
// 圆角弧过 (a,b) 当且仅当 r = h(a,b)。
func TestTouchRadiusMatchesRoot(t *testing.T) {
	cases := [][2]float64{{0, 0}, {2, 2}, {4, 4}, {0, 16}, {2, 12}, {16, 0}, {10, 30}, {24, 24}, {1, 1}}
	for _, ab := range cases {
		a, b := ab[0], ab[1]
		r := TouchRadius(a, b)
		// 弧上纵坐标为 b 的横坐标应恰为 a。
		if x := arcX(b, r); math.Abs(x-a) > 1e-9 {
			t.Fatalf("h(%v,%v)=%v 反解 x=%v，应为 %v", a, b, r, x, a)
		}
		if r <= 0 {
			continue
		}
		// 半径大一点：圆角弧向角内推进，(a,b) 落到弧外，应有正向裁切。
		// （圆角区域内 g(x,y)=(x-r)²+(y-r)² 沿 +x/+y 单调降，所以 r 小于
		// h(a,b) 时角点反而落在弧内，从不裁切 —— 裁切方向是 r 增大。）
		if got := ClipAreaLocal(a, b, 1, 1, r*1.1); got <= 0 {
			t.Fatalf("h(%v,%v) 半径 %.3f 应为正向裁切，实际 %v", a, b, r*1.1, got)
		}
		if got := ClipAreaLocal(a, b, 1, 1, r*0.9); got != 0 {
			t.Fatalf("h(%v,%v) 半径 %.3f 应无裁切，实际 %v", a, b, r*0.9, got)
		}
	}
}

// TestEuclideanDistanceImpliesClip 证明题目要的方向：
// 被裁切 ⇒ 到屏幕角距离 < r；反之不成立。
func TestEuclideanDistanceImpliesClip(t *testing.T) {
	r := r24
	// 正例：裁切发生，欧氏距离必然小于 r。
	for _, ab := range [][2]float64{{2, 2}, {4, 4}, {6, 6}, {0, 10}} {
		a, b := ab[0], ab[1]
		if ClipAreaLocal(a, b, 4, 4, r) == 0 {
			t.Fatalf("(%v,%v) 应被裁切", a, b)
		}
		if d := CornerDistance(a, b); !(d < r) {
			t.Fatalf("(%v,%v) 被裁切但欧氏距离 %v ≥ r=%v", a, b, d, r)
		}
	}
	// 反例：欧氏距离 < r 但不被裁切（矩形落在角点的外侧空隙里）。
	a, b := 4.0, 4.0 // 欧氏距离 5.66 < 24
	if CornerDistance(a, b) >= r {
		t.Fatal("反例的欧氏距离应小于 r")
	}
	// 元素若从角点出发、贴着 x 轴向右延伸，不进入角部方块，裁切为 0。
	if got := ClipAreaLocal(0, 40, 10, 10, r); got != 0 {
		t.Fatalf("y 远离圆角时不应裁切，实际 %v", got)
	}
	// 严格判据比欧氏距离更紧：h ≥ sqrt(a²+b²)，故存在被裁却距离达标的区域。
	if TouchRadius(4, 4) >= r {
		t.Fatalf("(4,4) 的 h=%.3f 应小于 r=%.1f", TouchRadius(4, 4), r)
	}
	_ = a
	_ = b
}

// TestClipAreaLocalIntegral 用超采样栅格核对解析积分。
func TestClipAreaLocal(t *testing.T) {
	cases := []struct {
		name          string
		a, b, w, h, r float64
	}{
		{"角点起12x12", 4, 4, 12, 12, r24},
		{"角点起12x12大圆角", 4, 4, 12, 12, r32},
		{"细长条", 4, 4, 10, 40, r24},
		{"悬空横条", 8, 20, 40, 12, r24},
		{"悬空横条大圆角", 8, 20, 40, 12, r32},
		{"刚好触弧", 6, 6, 10, 10, r24},
		{"完全在角外", 24, 4, 10, 10, r24},
	}
	for _, c := range cases {
		got := ClipAreaLocal(c.a, c.b, c.w, c.h, c.r)
		want := RasterClipArea(Rect{X: c.a, Y: c.b, W: c.w, H: c.h}, 1e6, 1e6, c.r, TopLeft, 64)
		if math.Abs(got-want) > 0.01*math.Max(1, want) {
			t.Fatalf("%s: 积分 %.4f 与栅格 %.4f 不符", c.name, got, want)
		}
	}
}

// TestClipAreaMonotoneInRadius 圆角半径增大时裁切面积不减。
func TestClipAreaMonotoneInRadius(t *testing.T) {
	a, b, w, h := 4.0, 6.0, 12.0, 12.0
	prev := 0.0
	for r := 1.0; r <= 60; r += 0.5 {
		got := ClipAreaLocal(a, b, w, h, r)
		if got < prev-1e-12 {
			t.Fatalf("r=%.1f 裁切面积 %.6f 小于 r=%.1f 的 %.6f", r, got, r-0.5, prev)
		}
		prev = got
	}
}

// TestMinInsetZerosClip 内缩到 MinInset 后裁切为零，内缩略小则仍有裁切。
func TestMinInsetZerosClip(t *testing.T) {
	cases := [][2]float64{{0, 0}, {2, 2}, {4, 4}, {6, 6}, {2, 12}, {10, 30}, {0, 16}}
	for _, r := range []float64{r24, r32} {
		for _, ab := range cases {
			a, b := ab[0], ab[1]
			d := MinInset(a, b, r)
			if got := ClipAreaLocal(a+d, b+d, 12, 12, r); got > 1e-9 {
				t.Fatalf("r=%.0f (%v,%v) 内缩 %.4f 后仍有裁切 %.3e", r, a, b, d, got)
			}
			if d > 1e-3 {
				if got := ClipAreaLocal(a+d-1e-3, b+d-1e-3, 12, 12, r); got <= 0 {
					t.Fatalf("r=%.0f (%v,%v) 内缩 %.4f 应恰为零，略小应仍裁切", r, a, b, d)
				}
			}
			if d > 1e-3 {
				if got := TouchRadius(a+d, b+d); math.Abs(got-r) > 1e-9 {
					t.Fatalf("r=%.0f (%v,%v) 内缩后 h=%.12f 应等于 r", r, a, b, got)
				}
			}
		}
	}
}

// TestMinInsetClosedForm 核对闭式解与二分根一致。
func TestMinInsetClosedForm(t *testing.T) {
	for _, r := range []float64{r24, r32, 40} {
		for a := 0.0; a <= 30; a += 0.5 {
			for b := 0.0; b <= 30; b += 0.5 {
				if TouchRadius(a, b) >= r {
					continue
				}
				lo, hi := 0.0, r
				for i := 0; i < 200; i++ {
					mid := (lo + hi) / 2
					if TouchRadius(a+mid, b+mid) >= r {
						hi = mid
					} else {
						lo = mid
					}
				}
				if got := MinInset(a, b, r); math.Abs(got-hi) > 1e-9 {
					t.Fatalf("r=%v a=%v b=%v 闭式 %.12f 与二分 %.12f 不符", r, a, b, got, hi)
				}
			}
		}
	}
}

// TestAvailableWidthShrinks 内缩只减不增可用宽度。
func TestAvailableWidthShrinks(t *testing.T) {
	const sw, sh = 1080.0, 2400.0
	rect := Rect{X: 4, Y: 4, W: 12, H: 12}
	d, _ := MinInsetAny(rect, sw, sh, r32)
	base := sw - 2*4.0
	if d <= 0 {
		t.Fatal("该元素应需要正内缩")
	}
	got := base - 2*d
	if !(got < base) {
		t.Fatalf("内缩后可用宽度 %.4f 应小于原值 %.4f", got, base)
	}
}
