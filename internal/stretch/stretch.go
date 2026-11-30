// Package stretch 刻画"窗口拉伸中 HUD 按旧约束缩放"的布局，
// 以及由它导出的两条重排触发判据。
//
// 模型：拉伸中每个框的中心停在旧布局的绝对位置——旧约束只按窗口尺寸的
// 比例锁定位置与尺寸，间隙并不随窗口一起放大；框宽按 s 线性放大。于是
// 相邻净距
//
//	gap_i(s) = g_i − (s−1)·(w_i+w_{i+1})/2
//
// 对 s>1 严格递减，且 gap_i(s)/g_i = 1 − (s−1)·(w_i+w_{i+1})/(2g_i) < 1，
// 即每个间距都被按比例压小。g_i>0、宽度为正时总有某个 s 使 gap_i(s)=0，
// 所以"拉伸中压住"是缩放模型的必然结果，与求解器无关。
package stretch

import (
	"math"
	"sort"

	"golayout/internal/model"
)

// HUD 是拉伸前的参考布局，也是拉伸中按旧约束缩放的对象。
// 这里取单行 HUD：相邻元素水平排布，元素宽度与水平净距如下。
type HUD struct {
	OldW []float64 // 参考宽度
	Gap  []float64 // 相邻元素水平净距，len = len(OldW)-1
}

// MinGap 是示例里允许的最小间距（像素）。
const MinGap = 4.0

// MinGapTarget 是松手后重排使用的设计间距下限（像素）。
const MinGapTarget = 8.0

// Example 返回示例 HUD：宽度 32~44，间距 9~14，均不低于最小间距 4。
func Example() HUD {
	return HUD{
		OldW: []float64{40, 36, 44, 32, 40, 36},
		Gap:  []float64{14, 10, 12, 9, 11},
	}
}

// Centers 返回旧布局里每个框的中心坐标（间距按旧布局的绝对像素）。
func (h HUD) Centers() []float64 {
	cx := make([]float64, len(h.OldW))
	cx[0] = h.OldW[0] / 2
	for i := 0; i+1 < len(cx); i++ {
		cx[i+1] = cx[i] + h.OldW[i]/2 + h.Gap[i] + h.OldW[i+1]/2
	}
	return cx
}

// Widths 返回按 s 缩放后的宽度。
func (h HUD) Widths(s float64) []float64 {
	out := make([]float64, len(h.OldW))
	for i := range h.OldW {
		out[i] = s * h.OldW[i]
	}
	return out
}

// SpectatorGaps 返回拉伸中录到的净间距（中心不动，尺寸按 s 缩放）。
func (h HUD) SpectatorGaps(s float64) []float64 {
	cx := h.Centers()
	w := h.Widths(s)
	gap := make([]float64, len(w)-1)
	for i := 0; i+1 < len(w); i++ {
		gap[i] = cx[i+1] - cx[i] - w[i]/2 - w[i+1]/2
	}
	return gap
}

// CrowdThreshold 返回第 i 对元素压到最小间距时的拉伸比：
// gap_i(s) = MinGap ⇔ s = 1 + 2(g_i−MinGap)/(w_i+w_{i+1})。
// 旧间距本就不足 MinGap 时返回 1。
func (h HUD) CrowdThreshold(i int) float64 {
	if h.Gap[i] <= MinGap {
		return 1
	}
	return 1 + 2*(h.Gap[i]-MinGap)/(h.OldW[i]+h.OldW[i+1])
}

// CrowdAt 返回压住对数首次超过 maxCrowd 的拉伸比。
// 压住对数随 s 单调不减，所以它就是第 (maxCrowd+1) 小的临界比；
// 数量不够时返回 +Inf。
func (h HUD) CrowdAt(maxCrowd int) float64 {
	th := make([]float64, len(h.Gap))
	for i := range th {
		th[i] = h.CrowdThreshold(i)
	}
	sort.Float64s(th)
	if maxCrowd+1 > len(th) {
		return math.Inf(1)
	}
	return th[maxCrowd]
}

// MaxDisplacement 返回拉伸中元素相对旧布局的最大边缘位移（像素）：
// 中心不动、宽度按 s 放大，每条边各外移 (s−1)·w/2，取最大宽度者。
func (h HUD) MaxDisplacement(s float64) float64 {
	m := 0.0
	for _, v := range h.OldW {
		m = math.Max(m, (s-1)*v/2)
	}
	return m
}

// ShiftAt 返回最大位移首次超过 lim 的拉伸比。
func (h HUD) ShiftAt(lim float64) float64 {
	mw := 0.0
	for _, v := range h.OldW {
		mw = math.Max(mw, v)
	}
	return 1 + 2*lim/mw
}

// CountBelow 统计 gap 中小于 lim 的个数，eps 吸收浮点误差。
func CountBelow(gap []float64, lim, eps float64) int {
	n := 0
	for _, g := range gap {
		if g < lim-eps {
			n++
		}
	}
	return n
}

// TargetGaps 返回松手后按设计下限重排的净间距。
func (h HUD) TargetGaps() []float64 {
	gap := make([]float64, len(h.OldW)-1)
	for i := range gap {
		gap[i] = MinGapTarget
	}
	return gap
}

// ReflowConstraintSet 把"松手后按最终尺寸重排一次"写成线性约束。
// 变量 4i..4i+3 是框 i 的 x,y,w,h，这里只用到 x 与 w。
// 尺寸取最终尺寸 s·OldW，相邻净距 = MinGapTarget；Layout 初值是旧布局。
func (h HUD) ReflowConstraintSet(s float64) (cs []model.Constraint, l *model.Layout) {
	n := len(h.OldW)
	l = model.NewLayout(n)
	cx := h.Centers()
	for i := range h.OldW {
		l.Set(i, cx[i]-h.OldW[i]/2, 0, h.OldW[i], 0)
	}
	// 优先级 3：尺寸锚定到最终尺寸。
	for i := range h.OldW {
		cs = append(cs, model.Constraint{
			Name: "w=", Terms: []model.Term{{Var: 4*i + 2, Coef: 1}},
			Constant: -s * h.OldW[i], Kind: model.Eq, Priority: 3,
		})
	}
	// 优先级 2：首元素定位。重排前没有隐藏锚点，让间隙从旧位置开始均匀张开。
	cs = append(cs, model.Constraint{
		Name: "x0=", Terms: []model.Term{{Var: 0, Coef: 1}},
		Constant: -(cx[0] - h.OldW[0]/2), Kind: model.Eq, Priority: 2,
	})
	// 优先级 1：相邻净距 ≥ 设计下限。
	for i := 0; i+1 < n; i++ {
		cs = append(cs, model.Constraint{
			Name: "gap>=",
			Terms: []model.Term{
				{Var: 4*(i+1) + 0, Coef: 1},
				{Var: 4*i + 0, Coef: -1},
				{Var: 4*i + 2, Coef: -1},
			},
			Constant: -MinGapTarget, Kind: model.Ge, Priority: 1,
		})
	}
	return cs, l
}

// Policy 是重排触发判据的参数。
type Policy struct {
	MaxCrowd int     // 压住对数上限
	MaxShift float64 // 位移上限（像素）
	Eps      float64 // 浮点容差
}

// DefaultPolicy 返回默认判据参数：压住对数 > 2 即重排，位移 > 8 像素才重排。
func DefaultPolicy() Policy {
	return Policy{MaxCrowd: 2, MaxShift: 8, Eps: 1e-9}
}

// Crowded 返回拉伸中的压住对数（净距小于 MinGap 的相邻对）。
func (p Policy) Crowded(gaps []float64) int {
	return CountBelow(gaps, MinGap, p.Eps)
}

// Overlaps 返回已经真正重叠的相邻对数（净距小于 0）。
func (p Policy) Overlaps(gaps []float64) int {
	return CountBelow(gaps, 0, p.Eps)
}

// Triggers 返回在拉伸比 s 下两条判据是否要求重排。
func (p Policy) Triggers(h HUD, s float64) (crowd, shift bool) {
	return p.Crowded(h.SpectatorGaps(s)) > p.MaxCrowd, h.MaxDisplacement(s) > p.MaxShift
}

// Decide 返回按"压住判据优先"仲裁后的结论：true 表示该重排。
// 压住判据要求早重排，位移判据要求晚重排；两者在冲突区间内结论相反时，
// 采用压住判据，牺牲这段区间里的位移稳定性。
func (p Policy) Decide(h HUD, s float64) bool {
	crowd, shift := p.Triggers(h, s)
	return crowd || shift
}
