package fontsize

import (
	"math"
	"testing"
)

const tol = 1e-6

func TestSegmentsContinuous(t *testing.T) {
	breaks := []float64{1, 1e3, 1e4, 1e5, 1e6, 1e7}
	want := []float64{12, 12, 14.4, 19.2, 27.6, 30.6}
	for i, b := range breaks {
		if got := Size(b); math.Abs(got-want[i]) > tol {
			t.Errorf("Size(%g)=%v, 期望 %v", b, got, want[i])
		}
		below := Size(b * (1 - 1e-12))
		above := Size(b * (1 + 1e-12))
		if math.Abs(below-above) > 1e-8 {
			t.Errorf("在 %g 处不连续: %v vs %v", b, below, above)
		}
	}
}

func TestMonotone(t *testing.T) {
	prev := -1.0
	for e := MinExponent; e <= MaxExponent; e += 0.01 {
		s := Size(math.Pow(10, e))
		if s < prev-1e-12 {
			t.Fatalf("在 10^%.2f 处字号下降: %v < %v", e, s, prev)
		}
		prev = s
	}
}

func TestClampedOutsideDomain(t *testing.T) {
	if Size(1) != Base {
		t.Errorf("伤害值 <1 应取基础字号")
	}
	if Size(1e9) != Size(1e7) {
		t.Errorf("伤害值 >1e7 应截断到定义域上界")
	}
}

func TestGroups(t *testing.T) {
	cases := []struct {
		d      float64
		digits int
		size   float64
		width  float64
		over   float64
	}{
		{2048, 4, 12.7471918855, 35.4780242908, 0},
		{9500, 4, 14.3465366527, 39.9293256447, 0},
		{327680, 6, 23.5297794537, 98.2322335590, 2.2322335590},
		{999999, 6, 27.5999963519, 115.2245941450, 19.2245941450},
	}
	for _, c := range cases {
		if got := Digits(c.d); got != c.digits {
			t.Errorf("Digits(%g)=%d", c.d, got)
		}
		if got := Size(c.d); math.Abs(got-c.size) > 1e-8 {
			t.Errorf("Size(%g)=%.10f, 期望 %.10f", c.d, got, c.size)
		}
		if got := AdvanceWidth(c.d, Size(c.d)); math.Abs(got-c.width) > 1e-8 {
			t.Errorf("Width(%g)=%.10f, 期望 %.10f", c.d, got, c.width)
		}
		if got := AdvanceOverflow(c.d, Size(c.d), 96); math.Abs(got-c.over) > 1e-8 {
			t.Errorf("Overflow(%g)=%.10f, 期望 %.10f", c.d, got, c.over)
		}
	}
}

func TestMaxFont(t *testing.T) {
	// 六个数字、不换行、96×96 时最大字号。
	if got := MaxFont(6, 1, 96, 96); math.Abs(got-22.9950877193) > 1e-8 {
		t.Errorf("MaxFont(6,1,96,96)=%v", got)
	}
	// 换两行时宽度减半、高度加倍，高度成为约束。
	if got := MaxFont(6, 2, 96, 96); math.Abs(got-41.2348993289) > 1e-8 {
		t.Errorf("MaxFont(6,2,96,96)=%v", got)
	}
}

func TestImpactGrowsWithSize(t *testing.T) {
	d := 999999.0
	fit := MaxFont(Digits(d), 1, 96, 96)
	iFit := Impact(d, fit, 96, 96)
	iFull := Impact(d, Size(d), 96, 96)
	if iFull <= iFit {
		t.Fatalf("放大字号应提升冲击感: 适配 %v, 原字号 %v", iFit, iFull)
	}
	if math.Abs(iFit-0.0933789269367162) > 1e-10 {
		t.Errorf("冲击感基线=%v", iFit)
	}
}

func TestFeasibleSetShrinksWithWidth(t *testing.T) {
	widths := []float64{96, 80, 64, 48, 32}
	want := []int{25, 23, 21, 15, 9}
	prev := math.Inf(1)
	for i, w := range widths {
		set := FeasibleSet(1, 999999, w, 96)
		if len(set) != want[i] {
			t.Errorf("W=%.0f 集合大小=%d, 期望 %d: %+v", w, len(set), want[i], set)
		}
		if float64(len(set)) > prev {
			t.Errorf("W=%.0f 集合未随框宽收窄", w)
		}
		prev = float64(len(set))
	}
}

func TestFeasibleSetMembersReallyFit(t *testing.T) {
	for _, p := range FeasibleSet(1, 999999, 96, 96) {
		for _, d := range []float64{2048, 9500, 327680, 999999} {
			if !p.Fits(d, 96, 96) {
				t.Errorf("%v 应适配伤害值 %g", p, d)
			}
			if p.EffectiveSize(d) > MaxFont(Digits(d), p.Wrap.LineCount(Digits(d)), 96, 96)+1e-9 {
				t.Errorf("%v 在 %g 处溢出", p, d)
			}
		}
	}
}

func TestWrapCount(t *testing.T) {
	if got := (Wrap{Lines: 2}).LineCount(6); got != 2 {
		t.Errorf("两行策略=%d", got)
	}
	if got := (Wrap{PerDigit: true}).LineCount(6); got != 6 {
		t.Errorf("逐字符策略=%d", got)
	}
}

// TestOpposingDirections 把「放大提升冲击感、但撑破框」写成两个单调性：
// 冲击感随字号严格递增；溢出在适配上限之前恒为 0，之后随字号严格递增。
// 因而在六位伤害（公式字号高于上限）上，任何消除溢出的字号都会降低冲击感。
func TestOpposingDirections(t *testing.T) {
	d := 999999.0
	n := Digits(d)
	fit := MaxFont(n, 1, 96, 96)
	prevImpact, prevOverflow := -1.0, -1.0
	for s := Base; s <= Size(d)+1e-12; s += 0.01 {
		im := Impact(d, s, 96, 96)
		ov := AdvanceOverflow(d, s, 96)
		if im <= prevImpact {
			t.Fatalf("s=%.3f 冲击感未严格上升", s)
		}
		if s <= fit && ov > Epsilon {
			t.Fatalf("s=%.3f 未到适配上限却溢出 %v", s, ov)
		}
		if s > fit && ov <= 0 {
			t.Fatalf("s=%.3f 已过适配上限却无溢出", s)
		}
		if ov < prevOverflow-1e-12 {
			t.Fatalf("s=%.3f 溢出下降", s)
		}
		prevImpact, prevOverflow = im, ov
	}
	// 无溢出前提下的最大冲击感恰在适配上限处取得。
	if math.Abs(Impact(d, fit, 96, 96)-0.0933789269367162) > 1e-10 {
		t.Errorf("适配上限处冲击感应为 0.093379")
	}
	if Impact(d, Size(d), 96, 96) <= Impact(d, fit, 96, 96) {
		t.Errorf("公式字号应带来更高冲击感")
	}
}

// TestSixDigitThreshold 96 px 框内不换行的精确撑破阈值。
func TestSixDigitThreshold(t *testing.T) {
	// Size(D) = 22.995087719 时 D ≈ 283006.3，故 283006 适配、283007 溢出。
	if !(Pair{Cap: 0, Wrap: Wrap{Lines: 1}}).Fits(283006, 96, 96) {
		t.Errorf("283006 应适配")
	}
	if (Pair{Cap: 0, Wrap: Wrap{Lines: 1}}).Fits(283007, 96, 96) {
		t.Errorf("283007 应撑破")
	}
}

// TestPerDigitOnlyBaseCap 逐字符断行在 96 px 高的框里受高度限制，
// 最大字号约 13.745 px，因而只能与 12 px 上限搭配。
func TestPerDigitOnlyBaseCap(t *testing.T) {
	limit := MaxFont(6, 6, 96, 96)
	if math.Abs(limit-13.74496644295302) > 1e-9 {
		t.Fatalf("逐字符上限=%v", limit)
	}
	for _, c := range fontsizeCapsExceptBase() {
		p := Pair{Cap: c, Wrap: Wrap{PerDigit: true}}
		if p.Fits(999999, 96, 96) {
			t.Errorf("逐字符不应适配上限 %v", c)
		}
	}
}

func fontsizeCapsExceptBase() []float64 {
	out := make([]float64, 0, len(Caps))
	for _, c := range Caps {
		if c != 12 {
			out = append(out, c)
		}
	}
	return out
}
