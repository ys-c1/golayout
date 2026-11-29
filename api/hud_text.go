package api

import (
	"math"
	"sort"
)

// 本文件回答一个产品问题：HUD 整体缩放动画播放时，文字要不要重排，重排会不会卡在动画中途。
//
// 模型：缩放比 s 连续变化，但上屏字号是离散的。两种常见量化方式：
//
//   - 档位吸附：BaseFontSize*s 先吸附到最近的字号档位，再按 PixelStep 取整；
//   - 直接取整：BaseFontSize*s 直接按 PixelStep 取整（FontSizes 留空）。
//
// 两者都让字宽成为缩放比的阶梯函数：
//
//	W(s) = F(s) * (CharAdvance + TrackSpacing) * len(Text)
//
// F(s) 只取有限个字号水平。相邻水平之间 W 是常数平台，平台边界就是会触发重排的缩放比。
// 若扫描范围内出现 m 个不同字号水平，则触发重排的缩放比有 m-1 个；档位吸附且所有档位
// 都出现时，m 就是档位数 n，触发点数为 n-1。它们把缩放轴切成 n 个字宽恒定的平台区间。
//
// 边界规则：吸附等距时取低档（平局向下）。因此从 a 缩到 b（a<b）时，恰好落在 a 上的跳变
// 会在下一帧显现、算一次重排；恰好落在 b 上的跳变永远到不了上档、不算。即触发点按
// 半开区间 [a,b) 归属。反向动画同理，重排次数与方向无关。
//
// 避免中途重排：整段动画沿用起始字号，只在末帧切到终止字号（DeferredWidth）。动画期间
// 重排 0 次，代价是末帧字宽一次性跳变；起止同属一个字号水平时跳变量为 0，推迟免费。

// TextScaleModel 描述一处 HUD 文本在整体缩放下的字号与字宽。
type TextScaleModel struct {
	// FontSizes 是预设字号档位（像素）。留空表示不吸附档位，直接对 BaseFontSize*s 取整。
	// 非空时内部排序去重；等距时吸附到下档。
	FontSizes []float64
	// BaseFontSize 是缩放比为 1 时的字号，缩放后的原始字号 = BaseFontSize*s。
	BaseFontSize float64
	// PixelStep 是字号取整粒度：1 表示整像素，0.5 表示半像素，默认 1。
	PixelStep float64
	// CharAdvance 是每字符宽度占字号的比例（如等宽字体 0.6）。
	CharAdvance float64
	// TrackSpacing 是字距占字号的比例。
	TrackSpacing float64
	// Text 是文本，按 rune 计数。
	Text string
}

// Interval 是缩放比区间 [Lo, Hi)。
type Interval struct {
	Lo, Hi float64
}

// tieEps 是浮点平局容差。0.7 在 float64 里是 0.69999999999999996，乘 20 后为
// 13.999999999999998，直接比距离会把数学上的平局判给上档；这里把相对误差内的距离
// 视为平局，保证“等距取下档”的规则不被浮点噪声破坏。
const tieEps = 1e-9

func (m TextScaleModel) step() float64 {
	if m.PixelStep <= 0 {
		return 1
	}
	return m.PixelStep
}

// tiers 返回排序去重后的档位；留空表示直接取整模式。
func (m TextScaleModel) tiers() []float64 {
	if len(m.FontSizes) == 0 {
		return nil
	}
	out := append([]float64(nil), m.FontSizes...)
	sort.Float64s(out)
	dst := out[:0]
	for _, v := range out {
		if len(dst) == 0 || v != dst[len(dst)-1] {
			dst = append(dst, v)
		}
	}
	return dst
}

// TierCount 返回配置的档位数；直接取整模式下返回 0。
func (m TextScaleModel) TierCount() int { return len(m.tiers()) }

// FontSizeAt 返回缩放比 s 下实际使用的字号（已吸附档位并按 PixelStep 取整）。
// 等距时取低档；s<=0 或 BaseFontSize<=0 时返回 0。
func (m TextScaleModel) FontSizeAt(s float64) float64 {
	if s <= 0 || m.BaseFontSize <= 0 {
		return 0
	}
	step := m.step()
	raw := m.BaseFontSize * s
	ts := m.tiers()
	if len(ts) == 0 {
		return math.Round(raw/step) * step
	}
	best, bestDist := ts[0], math.Abs(raw-ts[0])
	eps := tieEps * math.Max(1, math.Abs(raw))
	for _, t := range ts[1:] {
		if d := math.Abs(raw - t); d < bestDist-eps { // 平局保留较低档
			best, bestDist = t, d
		}
	}
	return math.Round(best/step) * step
}

// ScaledWidth 返回缩放比 s 下文本的行宽（像素）。
func (m TextScaleModel) ScaledWidth(s float64) float64 {
	fs := m.FontSizeAt(s)
	if fs == 0 {
		return 0
	}
	return fs * (m.CharAdvance + m.TrackSpacing) * float64(len([]rune(m.Text)))
}

const probeEps = 1e-6 // 探测跳变时在两侧取样，远大于 tieEps 对字号判定的影响

func (m TextScaleModel) jumpsAt(p float64) bool {
	return m.ScaledWidth(p-probeEps*math.Max(1, p)) != m.ScaledWidth(p+probeEps*math.Max(1, p))
}

// JumpAt 返回跳变比 p 处的字宽跳变量；p 不是跳变点时返回 0。
func (m TextScaleModel) JumpAt(p float64) float64 {
	return math.Abs(m.ScaledWidth(p+probeEps*math.Max(1, p)) - m.ScaledWidth(p-probeEps*math.Max(1, p)))
}

// SnapPoints 返回档位吸附模式下所有可能的重排跳变比，升序；直接取整模式返回 nil。
// 候选只有相邻档位的吸引域中点 (f_i+f_{i+1})/(2*BaseFontSize)。档位内部字号是常数，
// 取整不产生额外跳变；若相邻两档取整后相同，该中点也不是跳变点，会被剔除。
func (m TextScaleModel) SnapPoints() []float64 {
	ts := m.tiers()
	if len(ts) < 2 || m.BaseFontSize <= 0 {
		return nil
	}
	out := make([]float64, 0, len(ts)-1)
	for i := 0; i+1 < len(ts); i++ {
		p := (ts[i] + ts[i+1]) / (2 * m.BaseFontSize)
		if m.jumpsAt(p) {
			out = append(out, p)
		}
	}
	sort.Float64s(out)
	return out
}

// JumpPointsInRange 返回半开区间 [lo,hi) 内所有触发重排的缩放比，升序。
// 档位吸附模式取 SnapPoints 落在区间内的部分；直接取整模式在 (k+0.5)*step/BaseFontSize 处跳变。
func (m TextScaleModel) JumpPointsInRange(lo, hi float64) []float64 {
	if lo <= 0 || hi <= lo || m.BaseFontSize <= 0 {
		return nil
	}
	eps := tieEps * math.Max(1, math.Max(lo, hi))
	if ts := m.tiers(); len(ts) > 0 {
		out := make([]float64, 0, len(ts)-1)
		for _, p := range m.SnapPoints() {
			if p >= lo-eps && p < hi-eps {
				out = append(out, p)
			}
		}
		return out
	}
	step := m.step()
	rawLo, rawHi := m.BaseFontSize*lo, m.BaseFontSize*hi
	kMin := int(math.Floor(rawLo/step-0.5)) + 1
	kMax := int(math.Floor(rawHi/step - 0.5))
	out := make([]float64, 0, kMax-kMin+1)
	for k := kMin; k <= kMax; k++ {
		p := (float64(k) + 0.5) * step / m.BaseFontSize
		if p >= lo-eps && p < hi-eps && m.jumpsAt(p) {
			out = append(out, p)
		}
	}
	return out
}

// ReflowCount 返回缩放比从 lo 到 hi（方向可反）期间的累计重排次数。
// 等于半开区间 [min,max) 内的跳变比个数；扫过全部 n 个档位时为 n-1。
func (m TextScaleModel) ReflowCount(lo, hi float64) int {
	if hi < lo {
		lo, hi = hi, lo
	}
	return len(m.JumpPointsInRange(lo, hi))
}

// MeasureReflows 是“实测”路径：把缩放比从 from 到 to 按 frames 帧（含首尾）逐帧采样，
// 统计相邻帧之间行宽发生变化的次数以及发生帧号（零基）。它与 ReflowCount 的解析计数
// 相互独立——只依赖逐帧的字宽，不引用跳变点列表。
func (m TextScaleModel) MeasureReflows(from, to float64, frames int) (count int, frameIdx []int, at []float64) {
	if frames < 2 {
		frames = 2
	}
	prevS := from
	prevW := m.ScaledWidth(from)
	for i := 1; i < frames; i++ {
		s := from + (to-from)*float64(i)/float64(frames-1)
		w := m.ScaledWidth(s)
		if w != prevW {
			count++
			frameIdx = append(frameIdx, i)
			at = append(at, (prevS+s)/2)
		}
		prevS, prevW = s, w
	}
	return count, frameIdx, at
}

// ReflowIntervalsInRange 把 [lo,hi) 按跳变比切成字宽恒定的平台区间；每个区间内部不需要重排。
func (m TextScaleModel) ReflowIntervalsInRange(lo, hi float64) []Interval {
	if lo <= 0 || hi <= lo {
		return nil
	}
	bounds := []float64{lo}
	bounds = append(bounds, m.JumpPointsInRange(lo, hi)...)
	bounds = append(bounds, hi)
	out := make([]Interval, 0, len(bounds)-1)
	for i := 0; i+1 < len(bounds); i++ {
		out = append(out, Interval{Lo: bounds[i], Hi: bounds[i+1]})
	}
	return out
}

// DeferredWidth 实现“把重排推迟到动画结束”：整段动画沿用起始缩放比 start 的字号，
// 只在末帧切到 end 的字号。frames 是逐帧缩放比（含首尾）。
//
// 返回每帧应使用的字宽与末帧字宽跳变量。动画期间字宽恒定，不会在动画中途重排；
// 代价是末帧一次性跳变。若 start 与 end 落在同一字号水平，跳变量为 0，推迟没有代价。
func (m TextScaleModel) DeferredWidth(start, end float64, frames []float64) (widths []float64, jump float64) {
	if len(frames) == 0 {
		return nil, 0
	}
	hold := m.ScaledWidth(start)
	endW := m.ScaledWidth(end)
	widths = make([]float64, len(frames))
	for i := range widths {
		widths[i] = hold
	}
	widths[len(widths)-1] = endW
	return widths, math.Abs(endW - hold)
}
