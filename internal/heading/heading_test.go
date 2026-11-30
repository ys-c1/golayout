package heading

import (
	"fmt"
	"math"
	"sort"
	"testing"
)

func nearly(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// TestDeviationIsConstantInAlpha 证明两条朝向相减后目标方位被完全消去，
// 测量值（屏幕几何）与化简值恒差（mapSub-arrowSub）一致。
func TestDeviationIsConstantInAlpha(t *testing.T) {
	mapSub, arrowSub := 90.0, 10.0
	for deg := -720.0; deg <= 720.0; deg += 7.5 {
		got := MeasureDeviation(mapSub, deg, arrowSub)
		want := ConstantDeviation(mapSub, arrowSub)
		if math.Abs(Wrap180(got-want)) > 1e-9 {
			t.Fatalf("alpha=%v: 实测偏差 %v，恒差 %v", deg, got, want)
		}
	}
}

// TestDeviationEqualsMapMinusArrow 核对“恒差等于旋转角本身”：
// 箭头完全不减去任何角（arrowSub=0）时，恒差就是地图旋转角 theta。
// 屏幕朝向为 alpha-theta，箭头为 alpha，箭头朝向减目标朝向得 theta。
func TestDeviationEqualsMapMinusArrow(t *testing.T) {
	for _, th := range []float64{0, 90, 180, 270, 360, 450, 720, 810, 90 + 1080} {
		got := MeasureDeviation(th, 45, 0)
		want := Wrap180(th)
		if !nearly(Wrap180(got-want), 0) {
			t.Fatalf("theta=%v: 实测偏差 %v，theta 折算 %v", th, got, want)
		}
	}
}

func TestBearingConvention(t *testing.T) {
	for _, c := range []struct {
		v    Vec
		want float64
	}{
		{Vec{0, 1}, 0},    // 北
		{Vec{1, 0}, 90},   // 东
		{Vec{0, -1}, 180}, // 南
		{Vec{-1, 0}, 270}, // 西
	} {
		if b := Bearing(c.v); !nearly(Wrap180(b-c.want), 0) {
			t.Fatalf("%+v 方位应 %v，实为 %v", c.v, c.want, b)
		}
	}
}

// TestCorrectSetPeriodic 验证正确旋转角集合 {theta = arrowSub + 360k}：
// 每个周期内恰有一个值，且不同周期内同一余角的偏差完全一致。
func TestCorrectSetPeriodic(t *testing.T) {
	const arrowSub = 0.0
	const step = 0.25
	countPerPeriod := map[int]int{}
	for th := 0.0; th <= 3*Period+step/2; th += step {
		if !CorrectRotation(th, arrowSub) {
			continue
		}
		k := PeriodIndex(th + step/2) // 步长不会跨过整周期，取半格避免边界抖动
		countPerPeriod[k]++
		if want := float64(k)*Period + arrowSub; !nearly(th, want) {
			t.Fatalf("周期 k=%d 的命中值 %v 不等于 %v", k, th, want)
		}
	}
	if len(countPerPeriod) != 4 {
		t.Fatalf("应有 4 个周期各命中一次，实际 %v", countPerPeriod)
	}
	for k, n := range countPerPeriod {
		if n != 1 {
			t.Fatalf("周期 k=%d 命中 %d 次，应为 1", k, n)
		}
	}
	// 周期内任何非整周期的角都不应被判正确。
	for _, th := range []float64{0.25, 359.75, 360.25, 719.75, 721.0} {
		if CorrectRotation(th, arrowSub) {
			t.Fatalf("theta=%v 不应被判正确", th)
		}
	}
	// 箭头减去的角不是 0 时，正确集整体平移 arrowSub。
	const as2 = 17.5
	for k := 0; k < 4; k++ {
		if th := as2 + float64(k)*Period; !CorrectRotation(th, as2) {
			t.Fatalf("arrowSub=%v, k=%d 的 theta=%v 应正确", as2, k, th)
		}
	}
}

func TestDeviationTable(t *testing.T) {
	// 四组旋转角 × 四个出屏目标，箭头不减去任何角：偏差全部等于 theta 的主值。
	targets := []float64{45, 135, 225, 315}
	groups := []float64{0, 90, 180, 270}
	for _, th := range groups {
		for _, a := range targets {
			got := MeasureDeviation(th, a, 0)
			want := Wrap180(th)
			if math.Abs(Wrap180(got-want)) > 1e-9 {
				t.Errorf("theta=%v alpha=%v: 偏差 %v，理论 %v", th, a, got, want)
			}
		}
	}
}

func TestDeviationSpreadIsZero(t *testing.T) {
	// 同一 theta 下，不同目标方位的偏差互差为 0（恒差与目标无关）。
	targets := []float64{20, 110, 200, 290, 350}
	for _, th := range []float64{0, 33, 90, 177, 270, 359} {
		ds := make([]float64, len(targets))
		for i, a := range targets {
			ds[i] = MeasureDeviation(th, a, 0)
		}
		sort.Float64s(ds)
		if spread := ds[len(ds)-1] - ds[0]; spread > 1e-9 {
			t.Fatalf("theta=%v: 偏差极差 %v，应恒为 0", th, spread)
		}
	}
}

// TestOppositeSignDoublesOffset 记录一种“看似恒差”的错误变体：
// 箭头改用 α+θ（符号反了）而不是 α−θ，偏差恒为 2θ——
// 仍是与目标无关的恒差，但大小翻倍，说明只靠“恒差”判断不够，
// 还要核对恒差是否恰等于旋转角本身。
func TestOppositeSignDoublesOffset(t *testing.T) {
	const th = 90.0
	for _, a := range []float64{45, 135, 225, 315} {
		arrow := Unit(a)            // 世界向量
		drawn := Rotate(arrow, th)  // 错误方向：加上 theta
		truth := Rotate(arrow, -th) // 正确方向
		if d := SignedBearingDiff(truth, drawn); math.Abs(Wrap180(d-2*th)) > 1e-9 {
			t.Fatalf("alpha=%v: 加号变体偏差 %v，应为 2theta=%v", a, d, 2*th)
		}
	}
}

// TestLiteralRotationMinusAzimuthVaries 记录另一种变体：把箭头朝向直接写成
// “旋转角 - 方位角”（θ-α），偏差是 2(θ-α)，随目标象限在 ±90° 间翻动。
// 四象限实测的偏差极差为 180°，与恒差情形（极差 0）可区分。
func TestLiteralRotationMinusAzimuthVaries(t *testing.T) {
	const th = 90.0
	spread := 0.0
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, a := range []float64{45, 135, 225, 315} {
		trueHeading := Wrap360(a - th)
		badHeading := Wrap360(th - a)
		d := Wrap180(badHeading - trueHeading)
		lo, hi = math.Min(lo, d), math.Max(hi, d)
	}
	spread = hi - lo
	if !nearly(spread, 180) {
		t.Fatalf("字面“旋转-方位”变体偏差极差应为 180°，实为 %v", spread)
	}
}

// TestSameSubGivesZero 验证地图与箭头减去同一个角时，任何目标、任何旋转角都无偏差。
func TestSameSubGivesZero(t *testing.T) {
	for _, th := range []float64{0, 17, 90, 180, 270, 359, 360, 450, 720} {
		for deg := -720.0; deg <= 720.0; deg += 15 {
			if d := ArrowDeviation(deg, th, th); d != 0 {
				t.Fatalf("theta=%v alpha=%v: 同角相减仍有偏差 %v", th, deg, d)
			}
		}
	}
}

// TestOverFiveGroupsAndPeriods 用四组旋转角 × 四个出屏目标核对超 5° 清单，
// 并把同一余角推到后续周期，确认偏差与周期号无关、每周期重复一次。
func TestOverFiveGroupsAndPeriods(t *testing.T) {
	targets := []float64{45, 135, 225, 315}
	const arrowSub = 0.0
	type want struct {
		base  float64
		delta float64
	}
	over := []want{{90, 90}, {180, 180}, {270, -90}}
	// 四组中唯一不超 5° 的 0° 组。
	for _, a := range targets {
		if d := MeasureDeviation(0, a, arrowSub); math.Abs(d) > ToleranceDeg {
			t.Fatalf("theta=0 alpha=%v: 偏差 %v 不应超 5°", a, d)
		}
	}
	for _, w := range over {
		for k := 0; k < 4; k++ {
			theta := w.base + float64(k)*Period
			if kIdx := PeriodIndex(theta); kIdx != k {
				t.Fatalf("theta=%v 的周期号应为 %d，实为 %d", theta, k, kIdx)
			}
			for _, a := range targets {
				d := MeasureDeviation(theta, a, arrowSub)
				if math.Abs(Wrap180(d-w.delta)) > 1e-9 {
					t.Fatalf("theta=%v alpha=%v: 偏差 %v，应为 %v", theta, a, d, w.delta)
				}
				if math.Abs(d) <= ToleranceDeg {
					t.Fatalf("theta=%v alpha=%v: 偏差 %v 应超 5°", theta, a, d)
				}
			}
		}
	}
}

// TestToleranceSet 验证容差集合：每个周期内 |theta-arrowSub| 的主值 <= tau，
// 即中心 ±tau 的闭区间，左右端点恰好 5° 仍算通过，6° 起超限。
func TestToleranceSet(t *testing.T) {
	const arrowSub = 0.0
	cases := []struct {
		theta float64
		ok    bool
	}{
		{0, true}, {5, true}, {-5, true}, {355, true}, {365, true},
		{6, false}, {-6, false}, {354, false}, {90, false}, {270, false},
		{355 + Period, true}, {360 + 6, false},
	}
	for _, c := range cases {
		if got := WithinTolerance(c.theta, arrowSub, ToleranceDeg); got != c.ok {
			t.Errorf("theta=%v: 容差判定 %v，应为 %v", c.theta, got, c.ok)
		}
	}
	// 每个周期内可接受窗口总宽 2*tau = 10°。
	for k := 0; k < 4; k++ {
		lo := arrowSub - ToleranceDeg + float64(k)*Period
		hi := arrowSub + ToleranceDeg + float64(k)*Period
		if !WithinTolerance(lo, arrowSub, ToleranceDeg) || !WithinTolerance(hi, arrowSub, ToleranceDeg) {
			t.Fatalf("周期 k=%d 的窗口端点 [%v,%v] 应可接受", k, lo, hi)
		}
		if WithinTolerance(lo-0.001, arrowSub, ToleranceDeg) || WithinTolerance(hi+0.001, arrowSub, ToleranceDeg) {
			t.Fatalf("周期 k=%d 的窗口外一点应超限", k)
		}
	}
}

func TestOffscreen(t *testing.T) {
	for _, dist := range []float64{1.2, 2.5, 3.0} {
		if !Offscreen(dist, 1.0) {
			t.Fatalf("dist=%v 应视为出屏", dist)
		}
	}
	if Offscreen(0.8, 1.0) {
		t.Fatal("视口内目标不应视为出屏")
	}
}

func ExampleConstantDeviation() {
	fmt.Printf("theta=90, arrowSub=0  -> %+.0f°\n", ConstantDeviation(90, 0))
	fmt.Printf("theta=90, arrowSub=10 -> %+.0f°\n", ConstantDeviation(90, 10))
	fmt.Printf("theta=90, arrowSub=90 -> %+.0f°\n", ConstantDeviation(90, 90))
	fmt.Printf("theta=270,arrowSub=0  -> %+.0f°\n", ConstantDeviation(270, 0))
	// Output:
	// theta=90, arrowSub=0  -> +90°
	// theta=90, arrowSub=10 -> +80°
	// theta=90, arrowSub=90 -> +0°
	// theta=270,arrowSub=0  -> -90°
}
