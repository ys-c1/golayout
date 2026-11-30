package fold

import (
	"errors"
	"math"
	"testing"
)

func near(a, b, eps float64) bool { return math.Abs(a-b) <= eps }

func TestRectMismatchMidway(t *testing.T) {
	const H, W = 240.0, 360.0
	clip, err := ClipRect(12, 500, W, H, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	content, err := ContentRect(12, 500, W, H, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	if !near(clip.Bottom(), 500, 1e-12) || !near(content.Bottom(), 500, 1e-12) {
		t.Fatalf("底边应都在折线: clip=%.3f content=%.3f", clip.Bottom(), content.Bottom())
	}
	if !near(clip.H, 120, 1e-12) {
		t.Fatalf("进度一半时裁剪高应为 H/2=120，得 %.6f", clip.H)
	}
	if !near(content.H, 60, 1e-12) {
		t.Fatalf("进度一半时内容高应为 H/4=60，得 %.6f", content.H)
	}
	// 裁剪顶边在 content.Y 上方，两条顶边之间的条带就是露出部分。
	gap := content.Y - clip.Y
	if !near(gap, 60, 1e-12) {
		t.Fatalf("顶边不齐的高度应为 60，得 %.6f", gap)
	}
	d, err := Reveal(H, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	if !near(gap, d, 1e-12) {
		t.Fatalf("露出高度 %v 应等于矩形差 %v", d, gap)
	}
}

func TestRevealFormula(t *testing.T) {
	cases := []struct{ H, p float64 }{
		{240, 0}, {240, 0.25}, {240, 0.5}, {240, 0.75}, {240, 1},
		{120, 1.0 / 3.0}, {360, 0.2}, {180, 0.9},
	}
	for _, c := range cases {
		d, err := Reveal(c.H, c.p)
		if err != nil {
			t.Fatalf("H=%v p=%v: %v", c.H, c.p, err)
		}
		clip, _ := ClipRect(0, 0, 1, c.H, c.p)
		content, _ := ContentRect(0, 0, 1, c.H, c.p)
		if !near(d, c.H*c.p*(1-c.p), 1e-12) {
			t.Fatalf("H=%v p=%v: 露出 %v 不等于 Hp(1-p)=%v", c.H, c.p, d, c.H*c.p*(1-c.p))
		}
		if !near(d, clip.H-content.H, 1e-12) {
			t.Fatalf("H=%v p=%v: 露出 %v 不等于矩形高差 %v", c.H, c.p, d, clip.H-content.H)
		}
	}
}

// 中点最大，证明一：配方法。对任意 p，D(1/2)-D(p)=H(p-1/2)^2 ≥ 0，
// 等号仅在 p=1/2。这同时给出“最大量 = H/4”。
func TestPeakByCompletingSquare(t *testing.T) {
	const H = 240.0
	peak := H / 4
	for i := 0; i <= 1000; i++ {
		p := float64(i) / 1000
		d := H * p * (1 - p)
		gap := peak - d
		want := H * (p - 0.5) * (p - 0.5)
		if !near(gap, want, 1e-9) {
			t.Fatalf("p=%v: 峰值差 %v 不等于 H(p-1/2)^2=%v", p, gap, want)
		}
		if gap < -1e-12 {
			t.Fatalf("p=%v: 露出 %v 超过 H/4", p, d)
		}
	}
}

// 中点最大，证明二：求导。D'(p)=H(1-2p)，在 (0,1/2) 为正、(1/2,1) 为负，
// 故 p=1/2 为唯一极大点，也是最大点。
func TestPeakByDerivative(t *testing.T) {
	const H, h = 240.0, 1e-6
	for i := 0; i <= 2000; i++ {
		p := float64(i) / 2000 // 覆盖 [0,1]，含 p=0.5 两侧点
		deriv := (H*(p+h)*(1-p-h) - H*(p-h)*(1-p+h)) / (2 * h)
		if p < 0.5-1e-2 && deriv <= 0 {
			t.Fatalf("p=%v 处导数 %.6f 应为正", p, deriv)
		}
		if p > 0.5+1e-2 && deriv >= 0 {
			t.Fatalf("p=%v 处导数 %.6f 应为负", p, deriv)
		}
	}
}

func TestPeakValueAndSymmetry(t *testing.T) {
	for _, H := range []float64{120, 180, 240, 360} {
		d, err := Reveal(H, PeakProgress)
		if err != nil {
			t.Fatal(err)
		}
		if !near(d, H/4, 1e-12) {
			t.Fatalf("H=%v: 中点露出 %v 不等于 H/4=%v", H, d, H/4)
		}
		for i := 0; i <= 100; i++ {
			p := float64(i) / 100
			a, _ := Reveal(H, p)
			b, _ := Reveal(H, 1-p)
			if !near(a, b, 1e-9) {
				t.Fatalf("H=%v: 露出不对称 p=%v", H, p)
			}
		}
		if !near(d*2/H, 0.5, 1e-12) {
			t.Fatalf("H=%v: 露出占面板高度的比例峰值应为 1/2", H)
		}
	}
}

func TestToleranceRoots(t *testing.T) {
	const H = 240.0
	for _, tol := range []float64{1, 0.5, 0.01} {
		w, err := ForTolerance(H, tol)
		if err != nil {
			t.Fatal(err)
		}
		if w.All {
			t.Fatalf("tol=%v 不应覆盖全区间", tol)
		}
		if w.Lo <= 0 || w.Hi >= 1 || w.Hi <= w.Lo {
			t.Fatalf("tol=%v: 窗口端点不合理 %+v", tol, w)
		}
		if d := H * w.Lo * (1 - w.Lo); !near(d, tol, 1e-9) {
			t.Fatalf("tol=%v: 左端点露出 %v 不等于容差", tol, d)
		}
		if d := H * w.Hi * (1 - w.Hi); !near(d, tol, 1e-9) {
			t.Fatalf("tol=%v: 右端点露出 %v 不等于容差", tol, d)
		}
		// 窗口内处处不超容差，窗口外处处超出（且越靠近中点越大）。
		mid, _ := ForTolerance(H, tol)
		for i := 1; i < 1000; i++ {
			p := float64(i) / 1000
			d := H * p * (1 - p)
			inside := p <= mid.Lo || p >= mid.Hi
			if inside && d > tol+1e-9 {
				t.Fatalf("tol=%v: 窗口内 p=%v 露出 %v 超容差", tol, p, d)
			}
			if !inside && d < tol-1e-9 {
				t.Fatalf("tol=%v: 窗口外 p=%v 露出 %v 低于容差", tol, p, d)
			}
		}
	}
}

func TestToleranceEdgeCases(t *testing.T) {
	const H = 240.0
	if w, err := ForTolerance(H, H/4); err != nil || !w.All {
		t.Fatalf("tol=H/4 应覆盖全区间: %+v %v", w, err)
	}
	if w, err := ForTolerance(H, 100); err != nil || !w.All {
		t.Fatalf("tol>H/4 应覆盖全区间: %+v %v", w, err)
	}
	w, err := ForTolerance(H, 0)
	if err != nil || w.All || w.Lo != 0 || w.Hi != 1 {
		t.Fatalf("tol=0 应只剩两个端点: %+v %v", w, err)
	}
	if _, err := ForTolerance(H, -1); !errors.Is(err, ErrTolerance) {
		t.Fatalf("负容差应报错，得 %v", err)
	}
	if _, err := ForTolerance(0, 1); !errors.Is(err, ErrHeight) {
		t.Fatalf("零高度应报错，得 %v", err)
	}
}

func TestWindowsTime(t *testing.T) {
	const H, T = 240.0, 0.25
	ws, err := Windows(H, T, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) != 2 {
		t.Fatalf("一像素容差应给出两段窗口，得 %d 段", len(ws))
	}
	if !near(ws[0].Start, 0, 1e-12) || !near(ws[1].End, T, 1e-12) {
		t.Fatalf("窗口应贴住两端: %+v", ws)
	}
	if !near(ws[0].End, ws[0].ProgressHi*T, 1e-12) || !near(ws[1].Start, ws[1].ProgressLo*T, 1e-12) {
		t.Fatalf("窗口时间与进度不成比例: %+v", ws)
	}
	total := ws[0].End - ws[0].Start + ws[1].End - ws[1].Start
	if !near(total, 2*ws[0].ProgressHi*T, 1e-12) {
		t.Fatalf("两段窗口总长算错: %v", total)
	}
	if _, err := Windows(H, 0, 1); !errors.Is(err, ErrDuration) {
		t.Fatalf("零时长应报错")
	}
	all, err := Windows(H, T, 100)
	if err != nil || len(all) != 1 || all[0].Start != 0 || all[0].End != T {
		t.Fatalf("容差覆盖峰值应给出一整段: %+v %v", all, err)
	}
}

func TestFramesSampling(t *testing.T) {
	const H, T = 240.0, 0.25
	fs, err := Frames(H, T, 60)
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 16 {
		t.Fatalf("0.25s@60fps 应有 16 帧，得 %d", len(fs))
	}
	for i, s := range fs {
		if s.Frame != i {
			t.Fatalf("帧号错: %+v", s)
		}
		wantP := float64(i) / 15
		if !near(s.Progress, wantP, 1e-12) {
			t.Fatalf("帧 %d 进度 %v 应为 %v", i, s.Progress, wantP)
		}
		if !near(s.Time, float64(i)/60, 1e-12) {
			t.Fatalf("帧 %d 时刻 %v 不对", i, s.Time)
		}
		if !near(s.Reveal, H*s.Progress*(1-s.Progress), 1e-12) {
			t.Fatalf("帧 %d 露出与公式不符", i)
		}
	}
	if _, err := Frames(H, T, 0); !errors.Is(err, ErrRate) {
		t.Fatalf("零帧率应报错")
	}
	if _, err := Frames(H, 0.001, 1); !errors.Is(err, ErrRate) {
		t.Fatalf("不足一帧应报错")
	}
}

func TestBadInputs(t *testing.T) {
	if _, err := ClipRect(0, 0, 1, 240, -0.01); !errors.Is(err, ErrProgress) {
		t.Fatalf("负进度应报错")
	}
	if _, err := ContentRect(0, 0, 1, 240, 1.01); !errors.Is(err, ErrProgress) {
		t.Fatalf("进度超一应报错")
	}
	if _, err := ContentRect(0, 0, 1, 240, math.NaN()); !errors.Is(err, ErrProgress) {
		t.Fatalf("NaN 进度应报错")
	}
	if _, err := Reveal(-240, 0.5); !errors.Is(err, ErrHeight) {
		t.Fatalf("负高度应报错")
	}
	if _, err := PeakReveal(math.Inf(1)); !errors.Is(err, ErrHeight) {
		t.Fatalf("无穷高度应报错")
	}
}
