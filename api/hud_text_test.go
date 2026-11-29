package api

import (
	"math"
	"testing"
)

// 示例：三档字号 20/28/40，基准字号 32，缩放比 0.6..1.4。
// 缩放后原始字号 32s 在 19.2..44.8 之间，三档各出现一段：
//
//	[0.6, 0.75)   → 20px   行宽 143
//	[0.75, 1.0625)→ 28px   行宽 200.2
//	[1.0625, 1.4) → 40px   行宽 286
//
// 跳变比：0.75 = (20+28)/(2*32)，1.0625 = (28+40)/(2*32)。共 2 个 = 档位数 3 - 1。
func exampleModel() TextScaleModel {
	return TextScaleModel{
		FontSizes:    []float64{20, 28, 40},
		BaseFontSize: 32,
		PixelStep:    1,
		CharAdvance:  0.6,
		TrackSpacing: 0.05,
		Text:         "SCORE 12345", // 11 个 rune
	}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// 字宽 = 字号取整值 × 每字符宽 × 字符数，是缩放比的阶梯函数：
// 平台内任意两点字宽相等；跳变比两侧字宽不等，差量即末帧/中途跳变量。
func TestScaledWidthIsStepFunction(t *testing.T) {
	m := exampleModel()
	want := map[float64]float64{20: 143, 28: 200.2, 40: 286}
	for fs, w := range want {
		if !near(m.ScaledWidth(fs/float64(m.BaseFontSize)), w) {
			t.Fatalf("字号 %v 处行宽=%v，应为 %v", fs, m.ScaledWidth(fs/float64(m.BaseFontSize)), w)
		}
	}

	pts := m.SnapPoints()
	if len(pts) != 2 || !near(pts[0], 0.75) || !near(pts[1], 1.0625) {
		t.Fatalf("跳变比=%v，应为 [0.75 1.0625]", pts)
	}
	for _, p := range pts {
		if m.JumpAt(p) == 0 {
			t.Fatalf("s=%v 处字宽未跳变", p)
		}
	}
	if !near(m.JumpAt(0.75), 200.2-143) || !near(m.JumpAt(1.0625), 286-200.2) {
		t.Fatalf("跳变量不对: 0.75→%v, 1.0625→%v", m.JumpAt(0.75), m.JumpAt(1.0625))
	}
	// 平台内部字宽恒定。
	if m.ScaledWidth(0.8) != m.ScaledWidth(1.0) {
		t.Fatalf("同一平台内字宽应相等: %v vs %v", m.ScaledWidth(0.8), m.ScaledWidth(1.0))
	}
}

// 跳变比个数 = 档位数 - 1；它把缩放轴切成“档位数”个字宽恒定的平台区间。
func TestIntervalCountEqualsTierCountMinusOne(t *testing.T) {
	m := exampleModel()
	const lo, hi = 0.6, 1.4
	if got := m.TierCount(); got != 3 {
		t.Fatalf("档位数=%d，应为 3", got)
	}
	jumps := m.JumpPointsInRange(lo, hi)
	if len(jumps) != m.TierCount()-1 {
		t.Fatalf("跳变比个数=%d，应为档位数-1=%d", len(jumps), m.TierCount()-1)
	}
	ivs := m.ReflowIntervalsInRange(lo, hi)
	if len(ivs) != m.TierCount() {
		t.Fatalf("平台区间数=%d，应等于档位数=%d", len(ivs), m.TierCount())
	}
	wantLo := []float64{0.6, 0.75, 1.0625}
	for i, iv := range ivs {
		if !near(iv.Lo, wantLo[i]) {
			t.Fatalf("第 %d 个区间左端=%v，应为 %v", i, iv.Lo, wantLo[i])
		}
	}
}

// 四组缩放区间的重排次数：解析计数与逐帧实测一一相扣。
// 实测用 MeasureReflows，只看相邻帧字宽是否变化，不引用跳变点列表。
func TestFourGroupsMatchMeasurement(t *testing.T) {
	m := exampleModel()
	cases := []struct {
		name        string
		lo, hi      float64
		frames      int
		wantCount   int
		wantJumps   []float64 // 本区间实际触发的跳变比
		wantTiers   int       // 区间内出现的字号水平数
		boundaryArg string
	}{
		{
			name: "G1 全程", lo: 0.6, hi: 1.4, frames: 401,
			wantCount: 2, wantJumps: []float64{0.75, 1.0625}, wantTiers: 3,
			boundaryArg: "两端都在平台内，两处跳变都跨过",
		},
		{
			name: "G2 止于上跳变比", lo: 0.6, hi: 1.0625, frames: 401,
			wantCount: 1, wantJumps: []float64{0.75}, wantTiers: 2,
			boundaryArg: "1.0625 恰为终点，[lo,hi) 归属规则下不计；若按闭区间数会多算成 2",
		},
		{
			name: "G3 止于下跳变比", lo: 0.6, hi: 0.75, frames: 401,
			wantCount: 0, wantJumps: nil, wantTiers: 1,
			boundaryArg: "0.75 恰为终点，不计；若按闭区间数会多算成 1",
		},
		{
			name: "G4 起于上跳变比", lo: 1.0625, hi: 1.4, frames: 401,
			wantCount: 1, wantJumps: []float64{1.0625}, wantTiers: 2,
			boundaryArg: "同一个 1.0625 在这里是起点，[lo,hi) 下计入",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// 1) 解析：跳变比列表。
			gotJumps := m.JumpPointsInRange(c.lo, c.hi)
			if len(gotJumps) != len(c.wantJumps) {
				t.Fatalf("跳变比=%v，应为 %v", gotJumps, c.wantJumps)
			}
			for i := range gotJumps {
				if !near(gotJumps[i], c.wantJumps[i]) {
					t.Fatalf("跳变比=%v，应为 %v", gotJumps, c.wantJumps)
				}
			}
			// 2) 解析计数 = 跳变比个数 = 字号水平数 - 1。
			if got := m.ReflowCount(c.lo, c.hi); got != c.wantCount {
				t.Fatalf("解析重排次数=%d，应为 %d", got, c.wantCount)
			}
			if gotTiers := len(m.distinctTiers(c.lo, c.hi)); gotTiers != c.wantTiers {
				t.Fatalf("字号水平数=%d，应为 %d", gotTiers, c.wantTiers)
			}
			if c.wantCount != c.wantTiers-1 {
				t.Fatalf("次数 %d 应等于水平数 %d - 1", c.wantCount, c.wantTiers)
			}
			// 3) 实测：逐帧采样，统计相邻帧字宽变化次数。
			got, idx, at := m.MeasureReflows(c.lo, c.hi, c.frames)
			if got != c.wantCount {
				t.Fatalf("实测重排次数=%d（帧 %v，位置 %v），应为 %d", got, idx, at, c.wantCount)
			}
			// 实测只能把跳变定位到发生变化的相邻两帧之间；报告值是区间中点，
			// 因此与理论跳变比的偏差上界是半个采样步长。
			step := (c.hi - c.lo) / float64(c.frames-1)
			for i, p := range at {
				if math.Abs(p-c.wantJumps[i]) > step/2+1e-12 {
					t.Fatalf("第 %d 次实测跳变发生在 s≈%v，应在 %v 的半个采样步长内（步长 %v）",
						i, p, c.wantJumps[i], step)
				}
			}
		})
	}
}

// distinctTiers 返回 [lo,hi) 内实际出现的不同字号水平，升序。
func (m TextScaleModel) distinctTiers(lo, hi float64) []float64 {
	seen := map[float64]bool{}
	add := func(s float64) {
		if fs := m.FontSizeAt(s); fs > 0 {
			seen[fs] = true
		}
	}
	add(lo)
	add(math.Nextafter(hi, 0))
	for _, p := range m.JumpPointsInRange(lo, hi) {
		add(math.Nextafter(p, 0))
		add(p)
	}
	out := make([]float64, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	// 小规模，直接选择排序，避免引入额外依赖。
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// 推迟重排：动画期间字宽恒定、中途 0 次重排；末帧一次性跳变。
// 跨档动画跳变量 = 起止行宽差；同档动画跳变量为 0，推迟免费。
func TestDeferredReflow(t *testing.T) {
	m := exampleModel()

	// 跨两档：0.6 → 1.4，沿用 0.6 的 20px。
	frames := []float64{0.6, 0.8, 1.0, 1.2, 1.4}
	widths, jump := m.DeferredWidth(0.6, 1.4, frames)
	for i := 1; i+1 < len(widths); i++ {
		if widths[i] != widths[0] {
			t.Fatalf("第 %d 帧字宽=%v，应保持起始值 %v", i, widths[i], widths[0])
		}
	}
	if !near(jump, 286-143) {
		t.Fatalf("末帧跳变=%v，应为 286-143=143", jump)
	}
	if !near(widths[len(widths)-1], 286) {
		t.Fatalf("末帧字宽=%v，应为 286", widths[len(widths)-1])
	}
	// 动画期间（除末帧）重排 0 次。
	for i := 1; i < len(widths)-1; i++ {
		if widths[i] != widths[i-1] {
			t.Fatalf("第 %d 帧中途发生了重排", i)
		}
	}

	// 同档：0.62 → 0.70，都在 20px 平台内，推迟没有代价。
	_, freeJump := m.DeferredWidth(0.62, 0.70, []float64{0.62, 0.66, 0.70})
	if freeJump != 0 {
		t.Fatalf("同档动画末帧跳变=%v，应为 0", freeJump)
	}

	// 对照：不推迟时，同一段 0.6→1.4 逐帧重排 2 次，且都发生在动画中途
	// （最后两次采样的字宽已稳定在末档，末帧不再变化）。
	got, idx, _ := m.MeasureReflows(0.6, 1.4, len(frames))
	if got != 2 {
		t.Fatalf("逐帧重排次数=%d，应为 2", got)
	}
	for _, i := range idx {
		if i == len(frames)-1 {
			t.Fatalf("第 %d 帧是末帧，重排不应落在末帧", i)
		}
	}
}

// 直接取整模式（不配置档位）同样成立：字宽在整数字号处跳变，
// 0.6..1.4 内 32s 从 19.2 到 44.8，不同字号水平数减一就是重排次数。
func TestDirectRoundingMode(t *testing.T) {
	m := TextScaleModel{
		BaseFontSize: 32, PixelStep: 1,
		CharAdvance: 0.6, TrackSpacing: 0.05, Text: "SCORE 12345",
	}
	lo, hi := 0.6, 1.4
	jumps := m.JumpPointsInRange(lo, hi)
	levels := m.distinctTiers(lo, hi)
	if len(jumps) != len(levels)-1 {
		t.Fatalf("跳变比=%d，字号水平=%d，应差一", len(jumps), len(levels))
	}
	got, _, _ := m.MeasureReflows(lo, hi, 2001)
	if got != len(jumps) {
		t.Fatalf("实测=%d，解析=%d", got, len(jumps))
	}
}
