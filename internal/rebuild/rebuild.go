// Package rebuild 建模 HUD 分辨率切换时的重建耗时、分帧可行区域与尖峰。
//
// 重建把 HUD（N 个节点）切成 k 份逐份做，粒度 p = 1/k。
// 一份（一次重建）的耗时：
//
//	spike(k) = F + ceil(N/k)·c
//
// F 是每次重建的固定开销（建上下文、分配缓冲、提交），c 是单节点开销。
// 整次重建的总耗时：
//
//	total(k) = k·F + N·c
//
// 两条要求方向相反：
//   - 粒度越细（k 越大），每份的节点越少、尖峰越低；
//   - 但固定开销 F 被支付 k 次，总耗时按 k·F 线性上升，要的帧数也上升。
//
// 可见全量重建就是 k=1；增量重建是 k>1。
package rebuild

import (
	"fmt"
	"math"
)

// CostModel 是一次重建的耗时模型（微秒）。
type CostModel struct {
	FixedUs   float64 `json:"fixed_us"`    // 每次重建的固定开销 F
	PerNodeUs float64 `json:"per_node_us"` // 每个子树节点的开销 c
}

// Frame 是分帧参数。
type Frame struct {
	BudgetUs float64 `json:"budget_us"` // 单帧预算 B
	MaxDrops int     `json:"max_drops"` // 整次重建允许丢掉的帧数 D
}

// Pieces 返回粒度 p 对应的份数 ceil(1/p)。
func Pieces(p float64) int {
	if p <= 0 {
		return math.MaxInt32
	}
	if p >= 1 {
		return 1
	}
	return int(math.Ceil(1 / p))
}

// Granularity 返回 k 份对应的粒度 p = 1/k。
func Granularity(k int) float64 {
	if k <= 0 {
		return 0
	}
	return 1 / float64(k)
}

// MaxPieceNodes 返回 k 份中最大一份的节点数 ceil(N/k)。
func MaxPieceNodes(N, k int) int {
	if N <= 0 || k <= 0 {
		return 0
	}
	if k > N {
		k = N
	}
	return (N + k - 1) / k
}

// Spike 返回单次重建（最大一份）的耗时。
func (m CostModel) Spike(N, k int) float64 {
	return m.FixedUs + float64(MaxPieceNodes(N, k))*m.PerNodeUs
}

// Total 返回整次重建的总耗时 k·F + N·c。
func (m CostModel) Total(N, k int) float64 {
	if N <= 0 || k <= 0 {
		return 0
	}
	if k > N {
		k = N
	}
	return float64(k)*m.FixedUs + float64(N)*m.PerNodeUs
}

// Frames 返回耗时 cost 占用的帧数 ceil(cost/B)（至少一帧）。
func Frames(cost float64, f Frame) int {
	if cost <= 0 {
		return 1
	}
	n := int(math.Ceil(cost / f.BudgetUs))
	if n < 1 {
		n = 1
	}
	return n
}

// TotalFrames 返回整次重建占用的帧数。
func TotalFrames(m CostModel, N, k int, f Frame) int { return Frames(m.Total(N, k), f) }

// Drops 返回粒度 p 下整次重建的掉帧数。
func Drops(m CostModel, N int, p float64, f Frame) int {
	return TotalFrames(m, N, Pieces(p), f) - 1
}

// KMin 返回把尖峰压进一帧所需的最少份数：最小的 k 使
// F + ceil(N/k)·c ≤ B。返回 0 表示连单个节点都装不进一帧。
func KMin(m CostModel, N int, f Frame) int {
	if N <= 0 || m.FixedUs+m.PerNodeUs > f.BudgetUs {
		return 0
	}
	for k := 1; k <= N; k++ {
		if m.Spike(N, k) <= f.BudgetUs {
			return k
		}
	}
	return N
}

// KMax 返回掉帧上限允许的最多份数：最大的 k 使
// k·F + N·c ≤ (D+1)·B。返回 0 表示连一份都排不下。
func KMax(m CostModel, N, maxDrops int, f Frame) int {
	if N <= 0 || m.FixedUs <= 0 {
		return 0
	}
	room := float64(maxDrops+1)*f.BudgetUs - float64(N)*m.PerNodeUs
	if room < 0 {
		return 0
	}
	k := int(math.Floor(room / m.FixedUs))
	if k > N {
		k = N
	}
	return k
}

// Feasible 报告粒度 p 能否同时满足两条要求：
// 尖峰装进一帧，且总帧数不超过 d+1。
func Feasible(m CostModel, N int, p float64, f Frame) bool {
	k := Pieces(p)
	if k <= 0 || k > N {
		return false
	}
	return m.Spike(N, k) <= f.BudgetUs && TotalFrames(m, N, k, f)-1 <= f.MaxDrops
}

// Region 返回可行份数区间 [KMin, KMax]，空切片表示区域为空。
func Region(m CostModel, N int, f Frame) []int {
	lo, hi := KMin(m, N, f), KMax(m, N, f.MaxDrops, f)
	if lo == 0 || hi == 0 || lo > hi {
		return nil
	}
	out := make([]int, 0, hi-lo+1)
	for k := lo; k <= hi; k++ {
		out = append(out, k)
	}
	return out
}

// RegionEmpty 报告可行区域是否为空。
func RegionEmpty(m CostModel, N int, f Frame) bool { return len(Region(m, N, f)) == 0 }

// PCoarse 返回可行的最粗粒度：p ≤ 1/KMin。
func PCoarse(m CostModel, N int, f Frame) float64 {
	k := KMin(m, N, f)
	if k <= 0 {
		return 0
	}
	return Granularity(k)
}

// PFine 返回掉帧上限 D 下可行的最细粒度：p ≥ 1/KMax。
// 返回 0 表示该 D 下没有任何粒度可行。
func PFine(m CostModel, N int, f Frame) float64 {
	k := KMax(m, N, f.MaxDrops, f)
	if k <= 0 {
		return 0
	}
	return Granularity(k)
}

// Boundary 描述 (粒度 p, 允许掉帧数 d) 平面上可行区域的四条边：
//
//	右边界（最粗）：p = 1/KMin    —— 尖峰 F+ceil(N/k)c 装进一帧
//	左边界（最细）：p = 1/KMax(D) —— 总耗时 kF+Nc ≤ (D+1)B
//	下边界：粒度 p 下最小掉帧数 drops(p)
//	上边界：d = D
//
// 区域非空当且仅当 KMin ≤ KMax。
type Boundary struct {
	KMin     int     `json:"kmin"`
	KMax     int     `json:"kmax"`
	PCoarse  float64 `json:"p_coarse"`
	PFine    float64 `json:"p_fine"`
	DLower   int     `json:"d_lower"` // 最细可行粒度的掉帧数
	DUpper   int     `json:"d_upper"`
	NonEmpty bool    `json:"non_empty"`
}

// BoundaryOf 计算给定帧参数下的区域边界。
func BoundaryOf(m CostModel, N int, f Frame) Boundary {
	lo, hi := KMin(m, N, f), KMax(m, N, f.MaxDrops, f)
	b := Boundary{
		KMin:     lo,
		KMax:     hi,
		DUpper:   f.MaxDrops,
		NonEmpty: lo > 0 && hi > 0 && lo <= hi,
	}
	if lo > 0 {
		b.PCoarse = Granularity(lo)
	}
	if hi > 0 {
		b.PFine = Granularity(hi)
		b.DLower = TotalFrames(m, N, hi, f) - 1
	}
	return b
}

// MaxNodes 返回掉帧上限内可行区域非空所允许的最大 HUD 节点数。
//
// 固定份数 k 时，非空要求同时满足：
//
//	k·F + N·c ≤ (D+1)B        （总耗时）
//	F + ceil(N/k)·c ≤ B       （尖峰）
//
// 即 N ≤ min(⌊((D+1)B−kF)/c⌋, k·⌊(B−F)/c⌋)。对 k=1..D+1 取最大。
// 超过这个节点数，无论怎么分帧都做不到。
func MaxNodes(m CostModel, f Frame) int {
	if m.PerNodeUs <= 0 || m.FixedUs <= 0 || f.BudgetUs <= m.FixedUs {
		return 0
	}
	per := int(math.Floor((f.BudgetUs - m.FixedUs) / m.PerNodeUs))
	best := 0
	for k := 1; k <= f.MaxDrops+1; k++ {
		nTotal := int(math.Floor((float64(f.MaxDrops+1)*f.BudgetUs - float64(k)*m.FixedUs) / m.PerNodeUs))
		n := k * per
		if nTotal < n {
			n = nTotal
		}
		if n > best {
			best = n
		}
	}
	return best
}

// FineBoundary 返回每个允许掉帧数 d 下最细可行粒度 p = 1/KMax(d)；
// 0 表示该 d 下没有任何粒度可行。这就是 (p, d) 平面上的左边界。
func FineBoundary(m CostModel, N, dMax int, f Frame) []float64 {
	out := make([]float64, dMax+1)
	for d := 0; d <= dMax; d++ {
		if k := KMax(m, N, d, f); k > 0 {
			out[d] = Granularity(k)
		}
	}
	return out
}

// CurvePoint 是粒度-最小掉帧曲线上的一个采样点。
type CurvePoint struct {
	P        float64 `json:"p"`
	Pieces   int     `json:"pieces"`
	SpikeUs  float64 `json:"spike_us"`
	TotalUs  float64 `json:"total_us"`
	Frames   int     `json:"frames"`
	MinDrops int     `json:"min_drops"`
	SpikeOK  bool    `json:"spike_ok"`
}

// Curve 返回一组粒度上的尖峰、总耗时与最小掉帧，用来画下边界曲线。
func Curve(m CostModel, N int, ps []float64, f Frame) []CurvePoint {
	out := make([]CurvePoint, len(ps))
	for i, p := range ps {
		k := Pieces(p)
		if k > N {
			k = N
		}
		frames := TotalFrames(m, N, k, f)
		out[i] = CurvePoint{
			P:        Granularity(k),
			Pieces:   k,
			SpikeUs:  m.Spike(N, k),
			TotalUs:  m.Total(N, k),
			Frames:   frames,
			MinDrops: frames - 1,
			SpikeOK:  m.Spike(N, k) <= f.BudgetUs,
		}
	}
	return out
}

// Peak 是一组元素数、一个粒度下的尖峰记录。
type Peak struct {
	Case      string  `json:"case"`       // 可见全量 / 增量
	Elements  int     `json:"elements"`   // HUD 元素数
	Pieces    int     `json:"pieces"`     // 份数 k
	P         float64 `json:"p"`          // 粒度 1/k
	Nodes     int     `json:"nodes"`      // 最大一份的节点数
	ModelUs   float64 `json:"model_us"`   // 模型尖峰
	SampleUs  float64 `json:"sample_us"`  // 实测采样
	Deviation float64 `json:"deviation"`  // 模型相对实测的偏差
	OverRatio float64 `json:"over_ratio"` // 尖峰相对帧预算的超出比例
	Frames    int     `json:"frames"`     // 整次重建帧数
	Drops     int     `json:"drops"`      // 整次重建掉帧
	Over      bool    `json:"over"`       // 尖峰是否超帧预算
}

// String 把一条尖峰写成可读行。
func (p Peak) String() string {
	state := "未超"
	if p.Over {
		state = "超限"
	}
	return fmt.Sprintf("%s 元素=%d 粒度=%g(1/%d) 节点=%d 尖峰=%.2fms 采样=%.2fms 偏差=%+.2f%% 帧=%d 掉帧=%d %s",
		p.Case, p.Elements, p.P, p.Pieces, p.Nodes, p.ModelUs/1000, p.SampleUs/1000,
		p.Deviation*100, p.Frames, p.Drops, state)
}

// Deviation 返回模型相对实测的相对偏差（实测为 0 时返回 NaN）。
func Deviation(model, sample float64) float64 {
	if sample == 0 {
		return math.NaN()
	}
	return (model - sample) / sample
}

// PeakFor 生成一条尖峰记录。sampleUs 是尖峰的实测采样。
func PeakFor(label string, m CostModel, elements, N int, p float64, sampleUs float64, f Frame) Peak {
	k := Pieces(p)
	if k > N {
		k = N
	}
	spike := m.Spike(N, k)
	frames := TotalFrames(m, N, k, f)
	return Peak{
		Case:      label,
		Elements:  elements,
		Pieces:    k,
		P:         Granularity(k),
		Nodes:     MaxPieceNodes(N, k),
		ModelUs:   spike,
		SampleUs:  sampleUs,
		Deviation: Deviation(spike, sampleUs),
		OverRatio: spike/f.BudgetUs - 1,
		Frames:    frames,
		Drops:     frames - 1,
		Over:      spike > f.BudgetUs,
	}
}

// OverLimitLine 把超限尖峰写成一行：元素数、粒度、耗时偏差。
func OverLimitLine(p Peak) string {
	return fmt.Sprintf("元素=%d 粒度=%g(1/%d) 尖峰=%.2fms 超预算=%+.2f%% 模型/采样偏差=%+.2f%%",
		p.Elements, p.P, p.Pieces, p.ModelUs/1000, p.OverRatio*100, p.Deviation*100)
}
