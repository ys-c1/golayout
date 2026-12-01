package rebuild

import (
	"math"
	"testing"
)

// 标定基准（文档第 0 节）：F = 2ms，c = 91.667us（= 275/3）。
// 12 元素 = 240 节点，全量尖峰 24ms（超 16ms），总耗时 24ms。
func base() (CostModel, Frame) {
	return CostModel{FixedUs: 2000, PerNodeUs: 275.0 / 3}, Frame{BudgetUs: 16000, MaxDrops: 2}
}

func approx(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Fatalf("%s = %v，应为 %v", name, got, want)
	}
}

func TestPieces(t *testing.T) {
	cases := []struct {
		p    float64
		want int
	}{
		{1, 1}, {0.5, 2}, {1.0 / 3, 3}, {0.25, 4}, {0.125, 8}, {0.1, 10},
	}
	for _, c := range cases {
		if got := Pieces(c.p); got != c.want {
			t.Fatalf("Pieces(%g) = %d，应为 %d", c.p, got, c.want)
		}
	}
	if got := Pieces(0.11); got != 10 {
		t.Fatalf("Pieces(0.11) 应向上取整为 10，实为 %d", got)
	}
}

func TestSpikeAndTotal(t *testing.T) {
	m, _ := base()
	// 12 元素：全量 24ms，k=2 时每份 120 节点 13ms。
	approx(t, "k=1 尖峰", m.Spike(240, 1), 24000)
	approx(t, "k=2 尖峰", m.Spike(240, 2), 13000)
	approx(t, "k=8 尖峰", m.Spike(240, 8), 4750)
	// 总耗时 = kF + Nc。
	approx(t, "k=1 总耗时", m.Total(240, 1), 24000)
	approx(t, "k=8 总耗时", m.Total(240, 8), 38000)
	// 24 元素全量 46ms。
	approx(t, "24 全量", m.Spike(480, 1), 46000)
	// 份数超过节点数时封顶。
	approx(t, "封顶", m.Spike(10, 40), m.Spike(10, 10))
}

func TestFullVsIncrementalOnlyNodes(t *testing.T) {
	// 全量与增量尖峰之差只在节点数：spike(k) − spike(1) = (ceil(N/k)−N)c。
	m, _ := base()
	for _, N := range []int{240, 480, 960, 1920} {
		for _, k := range []int{2, 4, 8} {
			diff := m.Spike(N, k) - m.Spike(N, 1)
			want := float64(MaxPieceNodes(N, k)-N) * m.PerNodeUs
			approx(t, "尖峰差", diff, want)
		}
	}
}

func TestTotalRisesAsFiner(t *testing.T) {
	// 粒度越细，尖峰单调下降，总耗时单调上升——两条方向相反的要求。
	m, _ := base()
	N := 240
	prevSpike, prevTotal := math.Inf(1), 0.0
	for _, k := range []int{1, 2, 3, 4, 6, 8, 12, 16} {
		spike, total := m.Spike(N, k), m.Total(N, k)
		if spike >= prevSpike {
			t.Fatalf("k=%d 尖峰 %.2f 未低于上一档 %.2f", k, spike, prevSpike)
		}
		if total <= prevTotal && k != 1 {
			t.Fatalf("k=%d 总耗时 %.2f 未高于上一档 %.2f", k, total, prevTotal)
		}
		prevSpike, prevTotal = spike, total
	}
	// 总耗时的增长严格是 k·F：相邻两档差 = F（k 连号时）。
	approx(t, "k=2..3 差", m.Total(N, 3)-m.Total(N, 2), m.FixedUs)
}

func TestKMinKMax(t *testing.T) {
	m, f := base()
	// 12 元素：240 节点全量 24ms 装不下，120 节点 13ms 装得下 → KMin=2。
	if got := KMin(m, 240, f); got != 2 {
		t.Fatalf("240 节点 KMin = %d，应为 2", got)
	}
	// 24 元素：480 节点，最细能压到 120 节点 13ms → KMin=4。
	if got := KMin(m, 480, f); got != 4 {
		t.Fatalf("480 节点 KMin = %d，应为 4", got)
	}
	// 掉帧上限：3 帧 × 16ms = 48ms，Nc=22ms，余 26ms → floor(26/2)=13，封顶 N。
	if got := KMax(m, 240, 2, f); got != 13 {
		t.Fatalf("240 节点 KMax = %d，应为 13", got)
	}
	// 24 元素：48ms − 44ms = 4ms → 2 份；但 KMin=4 > 2 → 区域为空。
	if got := KMax(m, 480, 2, f); got != 2 {
		t.Fatalf("480 节点 KMax = %d，应为 2", got)
	}
	if !RegionEmpty(m, 480, f) {
		t.Fatalf("24 元素区域应为空，实为 %v", Region(m, 480, f))
	}
}

func TestRegionFor12(t *testing.T) {
	m, f := base()
	reg := Region(m, 240, f)
	if len(reg) == 0 || reg[0] != 2 || reg[len(reg)-1] != 13 {
		t.Fatalf("12 元素区域 = %v，应为 [2..13]", reg)
	}
	for _, k := range reg {
		if !Feasible(m, 240, Granularity(k), f) {
			t.Fatalf("区域内 k=%d 应可行", k)
		}
	}
	// 区域外：k=1 尖峰超预算；k=14 总耗时 50ms 超过 3 帧。
	if Feasible(m, 240, 1, f) {
		t.Fatal("k=1 尖峰 24ms 应不可行")
	}
	if Feasible(m, 240, Granularity(14), f) {
		t.Fatal("k=14 总耗时 50ms 应超 3 帧")
	}
}

func TestBoundaryOf(t *testing.T) {
	m, f := base()
	b := BoundaryOf(m, 240, f)
	if !b.NonEmpty || b.KMin != 2 || b.KMax != 13 {
		t.Fatalf("边界 = %+v", b)
	}
	approx(t, "最粗粒度", b.PCoarse, 0.5)
	approx(t, "最细粒度", b.PFine, 1.0/13)
	// 最细粒度 13 份总耗时 48ms，恰好占 3 帧，掉 2 帧。
	if b.DLower != 2 || b.DUpper != 2 {
		t.Fatalf("下边界 = %d..%d，应为 2..2", b.DLower, b.DUpper)
	}
	// 24 元素：区域为空，但仍报出两侧的必要份数。
	b2 := BoundaryOf(m, 480, f)
	if b2.NonEmpty {
		t.Fatalf("24 元素区域应为空: %+v", b2)
	}
	if b2.KMin != 4 || b2.KMax != 2 {
		t.Fatalf("24 元素 KMin/KMax = %d/%d，应为 4/2", b2.KMin, b2.KMax)
	}
}

func TestTooFineEmptiesRegion(t *testing.T) {
	// 粒度过细 → 份数多 → 总耗时 kF+Nc 超掉帧上限。
	// 把 F 调大让「细」成为主要矛盾：F=3000us, N=240, c=91。
	m := CostModel{FixedUs: 3000, PerNodeUs: 275.0 / 3}
	f := Frame{BudgetUs: 16000, MaxDrops: 2}
	// 总耗时 ≤ 48ms：k·3 + 22 ≤ 48 → k ≤ 8.67 → KMax=8。
	if got := KMax(m, 240, 2, f); got != 8 {
		t.Fatalf("KMax = %d，应为 8", got)
	}
	// KMin：单份 ≤16ms → 3000+91n≤16000 → n≤141 → k≥2。
	if got := KMin(m, 240, f); got != 2 {
		t.Fatalf("KMin = %d，应为 2", got)
	}
	// 再细一档 k=9，总耗时 49ms > 48ms，不可行。
	if Feasible(m, 240, Granularity(9), f) {
		t.Fatal("k=9 总耗时 49ms 应超 3 帧")
	}
	// 极端细：k=240，总耗时 742ms，远远超限。
	if Feasible(m, 240, Granularity(240), f) {
		t.Fatal("极细粒度必然不可行")
	}
}

func TestGranularityBoundaryIndependentOfBudget(t *testing.T) {
	// 粒度过细时，把帧预算放大也救不回来：总耗时 kF+Nc 随 k 无界增长，
	// 掉帧上限固定在 D，预算终会被追上。
	m, _ := base()
	N := 240
	for _, B := range []float64{16000, 1e5, 1e6} {
		f := Frame{BudgetUs: B, MaxDrops: 2}
		// 找一个 k 使 kF > (D+1)B：此时任何更细的粒度空。
		kEmpty := int(math.Floor((float64(f.MaxDrops+1)*B)/m.FixedUs)) + 2
		if Feasible(m, N, Granularity(kEmpty), f) {
			t.Fatalf("B=%v k=%d 应不可行", B, kEmpty)
		}
	}
	// 固定的 KMax 随预算单调不降（预算越大越允许细），
	// 但对每个预算都存在有限的 KMax。
	prev := 0
	for _, B := range []float64{16000, 32000, 64000} {
		f := Frame{BudgetUs: B, MaxDrops: 2}
		k := KMax(m, N, 2, f)
		if k < prev {
			t.Fatalf("预算上升 KMax 反而下降: %d -> %d", prev, k)
		}
		if k == 0 || k > N {
			t.Fatalf("B=%v KMax=%d 应在 (0,N]", B, k)
		}
		prev = k
	}
}

func TestMaxNodes(t *testing.T) {
	m, f := base()
	// min((3B−kF)/c, k·floor((B−F)/c)) 对 k=1..3 取最大 → 456 节点
	// （k=3，尖峰侧 3×152=456；总耗时侧 458）。
	if got := MaxNodes(m, f); got != 456 {
		t.Fatalf("MaxNodes = %d，应为 456", got)
	}
	// 21 元素 420 节点应能装下，24 元素 480 节点应超。
	if RegionEmpty(m, 420, f) {
		t.Fatal("420 节点应可行")
	}
	if !RegionEmpty(m, 480, f) {
		t.Fatal("480 节点应不可行")
	}
}

func TestCurve(t *testing.T) {
	m, f := base()
	ps := []float64{1, 0.5, 0.25, 1.0 / 8, 1.0 / 16}
	pts := Curve(m, 240, ps, f)
	for i, p := range pts {
		if p.Pieces != PiecesPer(ps[i]) {
			t.Fatalf("第 %d 点份数 = %d", i, p.Pieces)
		}
		if i > 0 && p.SpikeUs >= pts[i-1].SpikeUs {
			t.Fatalf("尖峰未随粒度变细下降")
		}
		if i > 0 && p.TotalUs <= pts[i-1].TotalUs {
			t.Fatalf("总耗时未随粒度变细上升")
		}
		if p.MinDrops != p.Frames-1 {
			t.Fatalf("掉帧 = %d，帧 = %d", p.MinDrops, p.Frames)
		}
	}
}

func PiecesPer(p float64) int { return Pieces(p) }

func TestDeviationAndPeak(t *testing.T) {
	approx(t, "偏差", Deviation(24, 20), 0.2)
	if !math.IsNaN(Deviation(24, 0)) {
		t.Fatal("采样为 0 应返回 NaN")
	}
	m, f := base()
	p := PeakFor("可见全量", m, 12, 240, 1, 24000, f)
	if !p.Over {
		t.Fatal("24ms 应超 16ms 预算")
	}
	approx(t, "超出比例", p.OverRatio, 0.5)
	if p.Frames != 2 || p.Drops != 1 {
		t.Fatalf("全量 24ms 占 2 帧、掉 1 帧: %+v", p)
	}
	p8 := PeakFor("增量", m, 12, 240, 0.125, 4750, f)
	if p8.Over || p8.Drops != 2 {
		t.Fatalf("1/8 尖峰未超、总耗时 38ms 掉 2 帧: %+v", p8)
	}
	approx(t, "采样偏差", p8.Deviation, 0)
}
