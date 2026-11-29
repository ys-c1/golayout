// Package anim 建模"血条掉血动画期间不重算布局、动画结束补算"的两段式调度。
//
// 所有时间量都以 60fps 的帧为单位（1 帧 = 1/60 秒）。
//
// 两段：
//   - 动画段（长度 N 帧）：血量变化只驱动填充宽度的动画曲线，布局标记 dirty，
//     不触发 api.Solve 级别的重算，避免每帧重排卡顿。
//   - 补算段（窗口 W 帧）：动画结束后做一次完整布局重算，工作量 R（以"帧预算"
//     为单位，R=1 表示恰好占用一个 60fps 帧的全部预算），在 W 帧内切片消化。
package anim

import "math"

// FrameRate 是目标帧率。
const FrameRate = 60

// SecondsToFrames 秒转帧（四舍五入到整数帧）。
func SecondsToFrames(sec float64) int {
	return int(math.Round(sec * FrameRate))
}

// FramesToSeconds 帧转秒。
func FramesToSeconds(n int) float64 {
	return float64(n) / FrameRate
}

// Policy 决定补算工作量 R 在窗口 W 内如何切片。
type Policy int

const (
	// FrontLoaded 朴素策略：动画一结束就尽快把 R 压进最早的帧（忙等式补算），
	// 每帧最多吃 1.0 帧预算，超出的顺延到下一帧。
	FrontLoaded Policy = iota
	// EvenSliced 生产策略：把 R 均匀摊到 W 帧，每帧只吃 R/W，给渲染留预算。
	EvenSliced
)

// Event 是一段掉血动画的到达事件。
type Event struct {
	Start int // 起始帧（绝对帧号）
	N     int // 动画长度（帧）
}

// WindowLower 由稳定性（每帧可用补算预算 u）给出窗口下界：W >= R/u。
// u 是补算段单帧可用于布局工作的预算比例（0,1）；基础渲染已占 (1-u)。
func WindowLower(r float64, u float64) float64 {
	return r / u
}

// WindowUpper 由可接受脱节比例 T 给出上界：W <= T*N。
// 脱节 = 动画结束后脏布局仍未被补算覆盖的持续时间，T 是其相对动画时长的最大容忍占比。
func WindowUpper(n int, t float64) float64 {
	return t * float64(n)
}

// UsableRange 返回窗口可用区间（帧，浮点），ok=false 表示该动画长度下无可行窗口。
func UsableRange(n int, r, u, t float64) (lo, hi float64, ok bool) {
	lo = WindowLower(r, u)
	hi = WindowUpper(n, t)
	return lo, hi, hi >= lo
}

// Overlap 按题目口径判定重叠：两次补算的起始间隔 < 窗口 W。
// prevN/curN 为相邻两段动画长度，gap 为两段之间的空闲帧数（背靠背为 0）。
// 返回是否重叠，以及重叠帧数：上一段补算在下次补算开始时还剩多少帧工作量未消化。
func Overlap(prevN, curN, gap, w int, r float64, p Policy) (overlap bool, overlapFrames float64) {
	interval := gap + curN // 两次补算起始间隔（上一段补算在 prevN 结束处开始）
	if interval >= w {
		return false, 0
	}
	var consumed float64
	switch p {
	case EvenSliced:
		consumed = math.Min(float64(interval), float64(w)) * (r / float64(w))
	case FrontLoaded:
		consumed = math.Min(r, float64(interval))
	}
	remaining := r - consumed
	if remaining < 1e-12 {
		remaining = 0
	}
	return true, remaining
}

// RunResult 是一次仿真的汇总。
type RunResult struct {
	AnimFrames    int     // 动画总帧数
	CatchupFrames int     // 处于补算窗口内的帧数
	JankFrames    int     // 实测卡顿帧（帧总工作量 > 1 帧预算）
	OverlapCount  int     // 重叠发生次数
	OverlapFrames float64 // 累计重叠帧（未消化工作量口径）
	MaxStaleness  int     // 补算窗口相对动画时长的最大脱节帧数（=窗口被占满的最长跨度）
}

// Run 跑一次帧级离散仿真。
//   - events：动画到达序列（Start 为绝对帧号）
//   - r：单次补算工作量（帧预算单位）
//   - w：补算窗口（帧）
//   - base：每帧固定渲染/游戏逻辑工作量（帧预算单位）
//   - p：切片策略
func Run(events []Event, r float64, w int, base float64, p Policy) RunResult {
	if len(events) == 0 {
		return RunResult{}
	}
	last := events[len(events)-1]
	horizon := last.Start + last.N + w + 2
	work := make([]float64, horizon)
	catchup := make([]bool, horizon)

	for _, e := range events {
		end := e.Start + e.N // 动画结束帧 = 补算起始帧
		for k := 0; k < w; k++ {
			f := end + k
			if f >= horizon {
				break
			}
			catchup[f] = true
			switch p {
			case EvenSliced:
				work[f] += r / float64(w)
			case FrontLoaded:
				// 不在这里铺，统一在事件循环后按队列压缩。
			}
		}
	}

	if p == FrontLoaded {
		// 每个补算块独立地把 R 压进最早可用帧，每帧封顶 1.0 帧预算，
		// 消化不完的顺延；多个块在同一帧叠加时直接相加（体现忙等堆积）。
		for _, e := range events {
			remaining := r
			end := e.Start + e.N
			for k := 0; k < w && remaining > 1e-12; k++ {
				f := end + k
				if f >= horizon {
					break
				}
				put := math.Min(remaining, 1.0)
				work[f] += put
				remaining -= put
			}
		}
	}

	res := RunResult{}
	for f := 0; f < horizon; f++ {
		if catchup[f] {
			res.CatchupFrames++
		}
		if base+work[f] > 1.0+1e-12 {
			res.JankFrames++
		}
	}

	// 重叠按题目口径逐对事件精确统计：间隔 < W。
	for idx := 1; idx < len(events); idx++ {
		prev := events[idx-1]
		cur := events[idx]
		gap := cur.Start - (prev.Start + prev.N)
		if ov, rem := Overlap(prev.N, cur.N, gap, w, r, p); ov {
			res.OverlapCount++
			res.OverlapFrames += rem
		}
	}

	for _, e := range events {
		if w > res.MaxStaleness {
			res.MaxStaleness = w
		}
		_ = e
	}
	res.AnimFrames = 0
	for _, e := range events {
		res.AnimFrames += e.N
	}
	return res
}

// BackToBack 构造背靠背动画序列：每段长度 n 帧，相邻间隔 gap 帧，共 count 段。
func BackToBack(n, gap, count int) []Event {
	ev := make([]Event, count)
	at := 0
	for i := 0; i < count; i++ {
		ev[i] = Event{Start: at, N: n}
		at += n + gap
	}
	return ev
}
