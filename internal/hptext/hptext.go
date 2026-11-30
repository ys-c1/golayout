// Package hptext 分析血量数值文本的宽度、可读性与“小数位档位的可用集合”。
//
// 模型约定（与 analysis/hptext/REPORT.md 一致）：
//   - 文本宽 = 整数位宽 + 小数位宽 + 小数点宽；
//   - 示例字格宽 9px，小数点也占一格 9px；小数位为 0 时没有小数点；
//   - 以满血文本为最宽情形（当前值不超过上限，位数不超过上限）；
//   - rho 为最小可辨血量占比：显示量子（末位小数代表的血量占比）比 rho 还细时，
//     末位永远看不出变化，属于死精度，该档位不算可用。
package hptext

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Metrics 是等宽字格度量。
type Metrics struct {
	CellW float64 // 每个整数位/小数位的字格宽
	DotW  float64 // 小数点的宽度（places>0 时才计入）
}

// DefaultMetrics 返回示例度量：每格 9px，小数点也占一格。
func DefaultMetrics() Metrics { return Metrics{CellW: 9, DotW: 9} }

// DefaultRho 是示例的最小可辨血量占比（1e-5 = 0.001% 全血）。
//
// 真实门限应由可辨性实验标定；本文取这个较小的示例值，是为了让可用集合的上界
// 由“最小可辨占比”与“框宽”共同给出，而不是被过大的门限一刀切掉。
// 它恰好是“上限一千留两位、上限一万留一位”时末位能分辨的最大门限：
// 两位小数在上限一千时量子为 0.01 点 = 1e-5 全血，一位小数在上限一万时为
// 0.1 点 = 1e-5 全血。
const DefaultRho = 1e-5

// DefaultBoxW 是示例数字框宽（7 个字格 × 9px）。
// 与仓库既有的“血条布局最大宽 63px”同口径，便于与其它评审对照。
const DefaultBoxW = 63.0

// IntDigits 返回正整数 cap 的十进制整数位数；cap<1 按 1 位计。
func IntDigits(cap int) int {
	if cap < 1 {
		cap = 1
	}
	n := 1
	for cap >= 10 {
		cap /= 10
		n++
	}
	return n
}

// ClampPlaces 把非法的小数位（负数）夹到 0。
func ClampPlaces(places int) int {
	if places < 0 {
		return 0
	}
	return places
}

// Terms 返回文本宽的三部分：整数位宽 intW、小数位宽 fracW、小数点宽 dotW。
// places=0 时没有小数点，dotW=0。
func Terms(cap, places int, m Metrics) (intW, fracW, dotW float64) {
	places = ClampPlaces(places)
	intW = float64(IntDigits(cap)) * m.CellW
	fracW = float64(places) * m.CellW
	if places > 0 {
		dotW = m.DotW
	}
	return intW, fracW, dotW
}

// Width 返回文本宽，即整数位、小数位与小数点三部分之和。
func Width(cap, places int, m Metrics) float64 {
	i, f, d := Terms(cap, places, m)
	return i + f + d
}

// Chars 返回文本字符数：整数位 + 小数点 + 小数位（places=0 时无小数点）。
func Chars(cap, places int) int {
	places = ClampPlaces(places)
	if places == 0 {
		return IntDigits(cap)
	}
	return IntDigits(cap) + 1 + places
}

// StepProportion 返回末位小数代表的血量占比
//
//	f_p = 10^-places / cap
//
// 它随小数位每加一位缩小到 1/10，只由上限与小数位决定。
func StepProportion(cap, places int) float64 {
	places = ClampPlaces(places)
	if cap < 1 {
		cap = 1
	}
	return math.Pow10(-places) / float64(cap)
}

// PerceptualMaxPlaces 返回“末位仍可辨”的最大小数位：
// 最大 p≥0 使 10^-p/cap ≥ rho。若 p=0 都已低于门限（整数步长比可辨还细），
// 返回 -1，表示连整数位都没有可辨的余量。
func PerceptualMaxPlaces(cap int, rho float64) int {
	if cap < 1 {
		cap = 1
	}
	if rho <= 0 {
		return 64
	}
	for p := 0; p <= 64; p++ {
		f := math.Pow10(-p) / float64(cap)
		// 恰好等于门限算可辨；只有明确低于门限（超出浮点容差）才停。
		if f < rho && (rho-f) > 1e-9*rho {
			return p - 1
		}
	}
	return 64
}

// MaxPlaces 返回框宽内可容纳的最大小数位。
// 整数位加小数点都放不下时返回 -1；否则返回 ≥0。
func MaxPlaces(cap int, boxW float64, m Metrics) int {
	if boxW <= 0 {
		return -1
	}
	if Width(cap, 0, m) > boxW {
		return -1
	}
	best := 0
	for p := 1; p <= 64; p++ {
		if Width(cap, p, m) > boxW {
			break
		}
		best = p
	}
	return best
}

// UsablePlaces 返回小数位档位的可用集合
//
//	U = { p ≥ 0 : 10^-p/cap ≥ rho } ∩ { p : Width(cap,p) ≤ boxW }
//	  = {0, 1, …, min(P_percept, P_width)}
//
// 上界先由最小可辨占比给出 P_percept：连整数位都比可辨门限还细时
// P_percept=-1，集合为空（任何精度都看不出变化）。否则上界再被框宽截到
// P_width，下界恒为 0（整数显示）。集合永远是整数区间。
func UsablePlaces(cap int, rho, boxW float64, m Metrics) []int {
	hi := PerceptualMaxPlaces(cap, rho)
	if hi < 0 {
		return nil
	}
	if w := MaxPlaces(cap, boxW, m); w < hi {
		hi = w
	}
	if hi < 0 {
		return nil
	}
	out := make([]int, 0, hi+1)
	for p := 0; p <= hi; p++ {
		out = append(out, p)
	}
	return out
}

// Readability 返回以整数显示（p=0）为零点的可读性指数 R(p)∈[0,1)。
//
// 末位占比 f_p=10^-p/cap；人眼能分辨的最小占比为 rho。比 rho 更细的步长
// 不会带来新的可辨信息，故“有效末位占比”取 e_p=max(f_p, rho)，
// 再以整数步长 f_0=1/cap 归一化：
//
//	R(p) = 1 - max(10^-p, cap·rho)
//
// R 单调不减，到 p=P_percept 后饱和。
func Readability(cap, places int, rho float64) float64 {
	places = ClampPlaces(places)
	if cap < 1 {
		cap = 1
	}
	x := math.Pow10(-places)
	if y := float64(cap) * rho; y > x {
		x = y
	}
	if r := 1 - x; r > 0 {
		return r
	}
	return 0
}

// ReadabilityGain 返回从 p 位加到 p+1 位带来的可读性增量 R(p+1)-R(p)。
// 未饱和时等于 9·10^-(p+1)，每档按 1/10 递减；饱和后为 0。
func ReadabilityGain(cap, places int, rho float64) float64 {
	return Readability(cap, places+1, rho) - Readability(cap, places, rho)
}

// Format 返回满血时的小数文本，例如 cap=1000, places=2 → "1000.00"。
func Format(cap, places int) string {
	places = ClampPlaces(places)
	s := strconv.Itoa(cap)
	if places == 0 {
		return s
	}
	return s + "." + strings.Repeat("0", places)
}

// Group 是一组（上限, 小数位）的核对结果。
type Group struct {
	Cap       int     // 血量上限
	Places    int     // 小数位
	Chars     int     // 字符数（整数位+小数点+小数位）
	IntDigits int     // 整数位数
	IntW      float64 // 整数位宽
	FracW     float64 // 小数位宽
	DotW      float64 // 小数点宽
	Width     float64 // 文本宽
	StepProp  float64 // 末位代表的血量占比
	Readable  bool    // StepProp ≥ rho（末位仍可辨）
	Fits      bool    // Width ≤ boxW
	Slack     float64 // 框内剩余量 max(0, boxW-Width)
	OverBy    float64 // 超框量 max(0, Width-boxW)
	Usable    bool    // Readable && Fits
	Text      string  // 满血文本
}

// NewGroup 计算一组核对结果。
func NewGroup(cap, places int, rho, boxW float64, m Metrics) Group {
	places = ClampPlaces(places)
	iw, fw, dw := Terms(cap, places, m)
	w := iw + fw + dw
	g := Group{
		Cap:       cap,
		Places:    places,
		Chars:     Chars(cap, places),
		IntDigits: IntDigits(cap),
		IntW:      iw,
		FracW:     fw,
		DotW:      dw,
		Width:     w,
		StepProp:  StepProportion(cap, places),
		Text:      Format(cap, places),
	}
	g.Readable = g.StepProp >= rho
	g.Fits = w <= boxW
	if w > boxW {
		g.OverBy = w - boxW
	} else {
		g.Slack = boxW - w
	}
	g.Usable = g.Readable && g.Fits
	return g
}

// Groups 按上限、小数位的笛卡尔积生成核对结果（四组 = 两个上限 × 两个小数位）。
func Groups(caps, places []int, rho, boxW float64, m Metrics) []Group {
	out := make([]Group, 0, len(caps)*len(places))
	for _, c := range caps {
		for _, p := range places {
			out = append(out, NewGroup(c, p, rho, boxW, m))
		}
	}
	return out
}

// OverFrame 返回超框的组，用于报告“上限、位数与宽度偏差”。
func OverFrame(gs []Group) []Group {
	var out []Group
	for _, g := range gs {
		if !g.Fits {
			out = append(out, g)
		}
	}
	return out
}

// GroupName 返回形如 "G2（上限 10000，两位小数）" 的组名。
func GroupName(i int, g Group) string {
	return fmt.Sprintf("G%d（上限 %d，%d 位小数）", i+1, g.Cap, g.Places)
}
