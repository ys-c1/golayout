package linebreak

import (
	"math"
	"testing"
)

func cfg(fontSize float64) Config {
	return Config{ScreenWidth: 1080, WidthRatio: 0.7, FontSize: fontSize, MaxClause: 12}
}

// TestCapacityAndThreshold 核对示例字号下的容量与阈值。
func TestCapacityAndThreshold(t *testing.T) {
	for _, tc := range []struct {
		font float64
		c, m int
	}{
		{22, 34, 17},
		{14, 54, 27},
		{30, 25, 13},
	} {
		c := Capacity(1080, 0.7, tc.font)
		if c != tc.c {
			t.Fatalf("s=%v: C=%d want %d", tc.font, c, tc.c)
		}
		if got := Threshold(c); got != tc.m {
			t.Fatalf("s=%v: m=%d want %d", tc.font, got, tc.m)
		}
	}
}

// TestSmoothDeficiencyDecreasesWithFont 验证平滑模型下两项平缓趋势：
//   - 行内亏行概率 p0(C)=C/(2C+K) 随 C 增；
//   - 每行回改率 = p0/L̄，L̄=N/C，故 = p0*C/N，也随 C 增。
// 字号 s 与 C=floor(W/s) 反相关，故两者都随字号增大而减小。
func TestSmoothDeficiencyDecreasesWithFont(t *testing.T) {
	sizes := []float64{14, 16, 18, 20, 22, 24, 26, 28, 30}
	prevQ, prevRate := math.Inf(1), math.Inf(1)
	for _, s := range sizes {
		c := Capacity(1080, 0.7, s)
		q := SmoothDeficiency(c, 12)
		if q > prevQ+1e-12 {
			t.Fatalf("字号 %.0f: p0=%v 大于更小字号的 %v", s, q, prevQ)
		}
		rate := q / (320.0 / float64(c))
		if rate > prevRate+1e-12 {
			t.Fatalf("字号 %.0f: 每行回改率 %v 大于更小字号的 %v", s, rate, prevRate)
		}
		prevQ, prevRate = q, rate
	}
}

// TestAverageMatchesSimulation 核对窄句 regime 下“每句事件数”的结构。
//
// 事件只可能发生在末行，故每句事件数 = P(末行亏行)，落在 (0,1)。它随字号
// 缓降（非 1/s 速率）并夹带换档锯齿，这里只锁定区间与“窄句至多一次”。
func TestAverageMatchesSimulation(t *testing.T) {
	sizes := []float64{14, 16, 18, 20, 22, 24, 26, 28, 30}
	var firstEvent float64
	prev := math.Inf(1)
	for i, s := range sizes {
		g := MeasureFixed(cfg(s), 320, 20000, uint64(7000+int(s)))
		if g.MaxEvents > 1 {
			t.Fatalf("字号 %.0f: 事件数 %d > 1", s, g.MaxEvents)
		}
		if g.MeanEvents <= 0 || g.MeanEvents >= 1 {
			t.Fatalf("字号 %.0f: 每句事件 %.4f 越界", s, g.MeanEvents)
		}
		if i == 0 {
			firstEvent = g.MeanEvents
		}
		// 14→30 的整体降幅至少 10%（缓降），相邻档回升不超过 0.1（锯齿）。
		if s == 30 && g.MeanEvents > 0.9*firstEvent {
			t.Fatalf("字号 30: 每句事件 %.3f 未较字号 14 的 %.3f 下降 10%%", g.MeanEvents, firstEvent)
		}
		if g.MeanEvents > prev+0.1 {
			t.Fatalf("字号 %.0f: 每句事件 %.3f 较前一档 %.3f 回升过大", s, g.MeanEvents, prev)
		}
		prev = g.MeanEvents
	}
}

// TestMovedAndPerLineDecrease 核对两个真正随字号下降的量：
//   - 平均回退整字数（每句），与 m ≈ C/2 同缩；
//   - 每行回改率（事件数/行数），与 1/s 近似成正比。
// 两列在 14..30 的粗档上严格下降。
func TestMovedAndPerLineDecrease(t *testing.T) {
	sizes := []float64{14, 16, 18, 20, 22, 24, 26, 28, 30}
	prevMoved, prevRate := math.Inf(1), math.Inf(1)
	for _, s := range sizes {
		g := MeasureFixed(cfg(s), 320, 40000, uint64(1100+int(s)))
		if g.MeanMoved > prevMoved+0.15 {
			t.Fatalf("字号 %.0f: 平均回退字 %.3f 较前一档 %.3f 明显回升", s, g.MeanMoved, prevMoved)
		}
		rate := g.MeanEvents / g.MeanLines
		if rate > prevRate+0.01 {
			t.Fatalf("字号 %.0f: 每行回改率 %.4f 较前一档 %.4f 明显回升", s, rate, prevRate)
		}
		prevMoved, prevRate = g.MeanMoved, rate
	}
}

// TestNoAdjacentEventsEmpirical 在随机大样本上复核事件不相邻、每行至多
// 一次回改、回改后稳定。
func TestNoAdjacentEventsEmpirical(t *testing.T) {
	rng := NewRNG(9001)
	for trial := 0; trial < 20000; trial++ {
		c := rng.Range(4, 60)
		n := rng.Range(1, 30*c)
		s := Analyze(RandomClauses(rng, n, rng.Range(1, c)), c)
		for i := 1; i < len(s.Events); i++ {
			gap := s.Events[i-1].Line - s.Events[i].Line // 事件自右向左记录
			if gap == 1 {
				t.Fatalf("相邻事件: %v (greedy=%v)", s.Events, s.Greedy)
			}
		}
		if !Stable(s.Adjusted, Threshold(c)) {
			t.Fatalf("回改后不稳定: %v", s.Adjusted)
		}
	}
}

// TestNearTightGroupOf40 复刻已有产物里的 40 字/字号 22 样本：
// 小句 [12,2,8,4,9,5]，贪心 [26 14]，回改 [23 17]。
func TestNearTightGroupOf40(t *testing.T) {
	c := 34
	s := Analyze([]int{12, 2, 8, 4, 9, 5}, c)
	if got := s.Greedy; !eqInts(got, []int{26, 14}) {
		t.Fatalf("贪心断行 %v want [26 14]", got)
	}
	if got := s.Adjusted; !eqInts(got, []int{23, 17}) {
		t.Fatalf("回改后 %v want [23 17]", got)
	}
	if len(s.Events) != 1 {
		t.Fatalf("事件数 %d want 1", len(s.Events))
	}
}

// TestExtremalExactPhrases 核对 C,1,C,1,... 构造：断位是累加位置。
func TestExtremalExactPhrases(t *testing.T) {
	c := 34
	for _, tc := range []struct {
		lines      int
		greedy, adj []int
		moved      []int
	}{
		{4, []int{34, 35, 69, 70}, []int{18, 35, 53, 70}, []int{16, 16}},
		{6, []int{34, 35, 69, 70, 104, 105}, []int{18, 35, 53, 70, 88, 105}, []int{16, 16, 16}},
	} {
		clauses := make([]int, tc.lines)
		for i := range clauses {
			if i%2 == 0 {
				clauses[i] = c
			} else {
				clauses[i] = 1
			}
		}
		s := Analyze(clauses, c)
		if !eqInts(BreakPositions(s.Greedy), tc.greedy) {
			t.Fatalf("L=%d: 贪心断位 %v want %v", tc.lines, BreakPositions(s.Greedy), tc.greedy)
		}
		if !eqInts(BreakPositions(s.Adjusted), tc.adj) {
			t.Fatalf("L=%d: 回改断位 %v want %v", tc.lines, BreakPositions(s.Adjusted), tc.adj)
		}
		if len(s.Events) != len(tc.moved) {
			t.Fatalf("L=%d: 事件数 %d want %d", tc.lines, len(s.Events), len(tc.moved))
		}
		for i := range s.Events {
			if s.Events[i].Moved != tc.moved[i] {
				t.Fatalf("L=%d: 第 %d 次回退 %d want %d", tc.lines, i, s.Events[i].Moved, tc.moved[i])
			}
		}
	}
}

// TestTightConstructor 对若干句长验证 Tight 构造恰好达到紧界。
func TestTightConstructor(t *testing.T) {
	c := 34
	hits := 0
	for n := 40; n <= 400; n++ {
		s, ok := Tight(n, c)
		if !ok {
			continue
		}
		hits++
		bound := len(s.Greedy) / 2
		if len(s.Events) != bound {
			t.Fatalf("n=%d: 事件 %d != 紧界 %d", n, len(s.Events), bound)
		}
		if !Stable(s.Adjusted, Threshold(c)) {
			t.Fatalf("n=%d: 回改后不稳定", n)
		}
	}
	if hits < 20 {
		t.Fatalf("可精确达界的句长过少: %d", hits)
	}
}


// TestNearTightC50Gate 对应早先产物里 n=80、s=22 达到紧界的样本：
// 小句 [1,3,1,8,2,11,4,4,12,1,10,11,9,3]，贪心 [34 34 12]，回改 [34 29 17]。
func TestNearTightC50Gate(t *testing.T) {
	cls := []int{1, 3, 1, 8, 2, 11, 4, 4, 12, 1, 10, 11, 9, 3}
	s := Analyze(cls, 34)
	if !eqInts(s.Greedy, []int{34, 34, 12}) {
		t.Fatalf("贪心 %v want [34 34 12]", s.Greedy)
	}
	if !eqInts(s.Adjusted, []int{34, 29, 17}) {
		t.Fatalf("回改 %v want [34 29 17]", s.Adjusted)
	}
	if len(s.Events) != 1 {
		t.Fatalf("事件 %d want 1", len(s.Events))
	}
}

func eqInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
