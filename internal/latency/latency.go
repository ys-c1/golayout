// Package latency 量化 HUD 与投屏画面之间的同步偏差、补偿窗口与刷新率稳定性。
//
// 记号（以操作输入为时间零点，单位 ms）：
//   - Lh：HUD 反馈延迟（输入到 HUD 可见）；
//   - Ls：场景渲染延迟（输入到场景可见）；
//   - Lp：投屏链路延迟（编码 + 无线传输 + 面板扫描）；
//   - Lr = Ls - Lh：画面相对 HUD 多出的渲染延迟；
//   - D = Lp + Lr：HUD 领先投屏画面的时间（同步偏差）；
//   - C：人为加在 HUD 路径上的补偿延迟，C >= 0；
//   - R = D - C：补偿后的残余偏差，R > 0 表示 HUD 仍领先。
package latency

import (
	"math"
	"math/rand"
	"sort"
)

// FrameMS 是基准帧周期（60 帧/秒）。
const FrameMS = 1000.0 / 60.0

// Model 汇总同步判定与手感判定所需的阈值。
type Model struct {
	FrameMS  float64 // HUD 与基准画面的刷新周期，同时是一帧的时长
	SyncTol  float64 // 同步容差：超过一帧即视为可见不同步
	RenderMS float64 // 渲染延迟差 Lr，画面比 HUD 多出的渲染时间
	FeelMS   float64 // 手感预算：允许加在 HUD 反馈上的最大额外延迟
}

// DefaultModel 返回彩排机位的默认值：
// 60 Hz、一帧同步容差、半帧渲染差、50 ms 手感预算。
func DefaultModel() Model {
	return Model{
		FrameMS:  FrameMS,
		SyncTol:  FrameMS,
		RenderMS: FrameMS / 2,
		FeelMS:   50.0,
	}
}

// Deviation 返回同步偏差 D = Lp + Lr。
func (m Model) Deviation(lp float64) float64 { return lp + m.RenderMS }

// Residual 返回补偿后的残余偏差 R = D - C。
func (m Model) Residual(lp, c float64) float64 { return m.Deviation(lp) - c }

// SyncOK 判断残余偏差是否在同步容差内：|R| <= SyncTol。
func (m Model) SyncOK(r float64) bool { return math.Abs(r) <= m.SyncTol+1e-9 }

// Feedback 返回补偿带来的额外操作反馈延迟。
//
// HUD 路径整体延后 C 毫秒，输入到 HUD 可见反馈的延迟同样增加 C 毫秒，
// 即 F = C；未补偿时 F = 0。
func (m Model) Feedback(c float64) float64 { return c }

// Window 是补偿的可用区间 [Lo, Hi]；Feasible 为 false 时区间为空。
type Window struct {
	Lo, Hi   float64
	Feasible bool
	Width    float64 // Hi-Lo，区间为空时为 0
}

// CompensationWindow 求同时满足同步与手感两条约束的补偿区间。
//
// 同步：|D-C| <= SyncTol，即 C ∈ [D-SyncTol, D+SyncTol]；
// 手感：0 <= C <= FeelMS（补偿只增不减，且不得超过手感预算）。
//
// 取交集并截断到非负：
//
//	[max(0, D-SyncTol), min(D+SyncTol, FeelMS)]。
//
// 当 D > FeelMS-SyncTol 时上界恒等于 FeelMS，即区间上界由手感容忍度决定。
func (m Model) CompensationWindow(lp float64) Window {
	d := m.Deviation(lp)
	lo := math.Max(0, d-m.SyncTol)
	hi := math.Min(d+m.SyncTol, m.FeelMS)
	if lo > hi+1e-9 {
		return Window{Lo: lo, Hi: hi, Feasible: false}
	}
	return Window{Lo: lo, Hi: hi, Feasible: true, Width: hi - lo}
}

// MaxProjectionLatency 返回补偿窗口非空所允许的最大投屏延迟。
//
// 需要 D-SyncTol <= FeelMS，即 Lp <= FeelMS + SyncTol - RenderMS。
func (m Model) MaxProjectionLatency() float64 {
	return m.FeelMS + m.SyncTol - m.RenderMS
}

// BestComp 返回不超过手感预算、且尽可能对齐的补偿：
// 能完全对齐时取 D，否则把手感预算用满。
func (m Model) BestComp(lp float64) float64 {
	return math.Min(m.Deviation(lp), m.FeelMS)
}

// Frames 把毫秒换算成帧数。
func Frames(ms, frameMS float64) float64 { return ms / frameMS }

// PhaseCDF 返回两个独立均匀相位之和 W = Wp + Wh 的分布函数，
// 其中 Wp ~ U(-a, a)，Wh ~ U(-b, b)。
//
// 卷积为梯形分布（a >= b 时）：
//
//	s <= -(a+b)           : 0
//	-(a+b) <= s <= -(a-b) : (s+a+b)^2 / (8ab)
//	-(a-b) <= s <= a-b    : 1/2 + s/(2a)
//	a-b <= s <= a+b       : 1 - (a+b-s)^2 / (8ab)
//	s >= a+b              : 1
func PhaseCDF(s, a, b float64) float64 {
	if a < b {
		a, b = b, a
	}
	if b <= 0 {
		if s < 0 {
			return 0
		}
		return 1
	}
	switch {
	case s <= -(a + b):
		return 0
	case s <= -(a - b):
		t := s + a + b
		return t * t / (8 * a * b)
	case s <= a-b:
		return 0.5 + s/(2*a)
	case s < a+b:
		t := a + b - s
		return 1 - t*t/(8*a*b)
	default:
		return 1
	}
}

// PhaseStd 返回相位量化之和 W = Wp + Wh 的标准差：
//
//	σ = sqrt(Tp^2 + Th^2) / sqrt(12)。
//
// Tp 为投屏刷新周期，Th 为 HUD 刷新周期；刷新率越低（Tp 越大），σ 越大。
func PhaseStd(panelMS, hudMS float64) float64 {
	return math.Sqrt(panelMS*panelMS+hudMS*hudMS) / math.Sqrt(12)
}

// OverRatio 返回残余偏差均值为 r 时，逐帧测量值 |r+W| 超过同步容差的概率。
// 面板相位 Wp ~ U(-panelMS/2, panelMS/2)，HUD 相位 Wh ~ U(-hudMS/2, hudMS/2)。
func (m Model) OverRatio(r, panelMS, hudMS float64) float64 {
	a := panelMS / 2
	b := hudMS / 2
	return 1 - PhaseCDF(m.SyncTol-r, a, b) + PhaseCDF(-m.SyncTol-r, a, b)
}

// MeanDrift 返回投屏刷新率从 baseMS 变到 panelMS 时，按帧锁存的投屏链路
// 造成的平均延迟漂移。
//
// 帧锁存的链路平均要等半个投屏周期，故 Lp(Tp) = Lp0 + (Tp - T0)/2，
// 漂移量 ΔLp = (Tp - T0)/2。
func MeanDrift(panelMS, baseMS float64) float64 { return (panelMS - baseMS) / 2 }

// Stats 是一组录屏测量值的统计量，单位均为 ms（Over 为比例）。
type Stats struct {
	Mean   float64 // 平均偏差
	Std    float64 // 标准差
	P95Abs float64 // |偏差| 的 95 分位
	MaxAbs float64 // |偏差| 的最大值
	Over   float64 // |偏差| 超过 SyncTol 的帧占比
}

// Record 模拟录屏逐帧测量。
//
// 每个样本的测量值为 r + Wp - Wh，其中 Wp ~ U(-panelMS/2, panelMS/2)、
// Wh ~ U(-hudMS/2, hudMS/2) 是投屏面板与 HUD 刷新的相位量化；
// r 是残余偏差均值（未补偿时传 D，补偿 C 后传 R = D-C）。
func (m Model) Record(r, panelMS, hudMS float64, n int, seed int64) Stats {
	rng := rand.New(rand.NewSource(seed))
	v := make([]float64, n)
	for i := range v {
		w := (rng.Float64()-0.5)*panelMS - (rng.Float64()-0.5)*hudMS
		v[i] = r + w
	}
	return m.stats(v)
}

func (m Model) stats(v []float64) Stats {
	n := len(v)
	mean := 0.0
	for _, x := range v {
		mean += x
	}
	mean /= float64(n)
	varSum := 0.0
	abs := make([]float64, n)
	over := 0
	for i, x := range v {
		varSum += (x - mean) * (x - mean)
		abs[i] = math.Abs(x)
		if abs[i] > m.SyncTol {
			over++
		}
	}
	sort.Float64s(abs)
	p95 := abs[int(math.Floor(0.95*float64(n-1)))]
	return Stats{
		Mean:   mean,
		Std:    math.Sqrt(varSum / float64(n)),
		P95Abs: p95,
		MaxAbs: abs[n-1],
		Over:   float64(over) / float64(n),
	}
}
