// Package damage 实现连续暴击伤害数字的合并显示。
//
// 合并规则（证明与录像核对见 docs/crit-merge-report.md）：
//   - 合并值 = 各条数字数值之和；
//   - 合并标记 = 各条标记的并集（去重）。只取首条标记在标记不同的合并中必然丢标记；
//   - 并集显示宽随标记种类数 k 线性增长：W(k) = d·wd + k·(wm + wg)；
//   - 合并需保留的标记集合 S 是各条标记的并集，|S| 以暴击等级数 L 为上界；
//   - 一旦内联宽 W 超过数字框宽，标记整体降级为右上角角标。
package damage

import (
	"sort"
	"strconv"
)

// Marker 是暴击标记，取值等于暴击等级；0 表示无标记。
type Marker int

// NoMarker 表示该条数字不带暴击标记。
const NoMarker Marker = 0

// Label 返回标记的展示名。
func (m Marker) Label() string {
	if m <= 0 {
		return "-"
	}
	return "暴击L" + strconv.Itoa(int(m))
}

// Hit 是一条浮动伤害数字。
type Hit struct {
	Value  int    // 数值
	Marker Marker // 暴击标记（暴击等级），0 为无标记
}

// Merged 是合并后的一条伤害数字。
type Merged struct {
	Value   int      // 各条数值之和
	Markers []Marker // 保留标记集合（并集，去重、升序）
	N       int      // 合并条数
}

// Merge 按正确规则合并：数值求和、标记取并集。
func Merge(hits []Hit) Merged {
	m := Merged{N: len(hits)}
	seen := make(map[Marker]struct{}, len(hits))
	for _, h := range hits {
		m.Value += h.Value
		if h.Marker == NoMarker {
			continue
		}
		if _, ok := seen[h.Marker]; !ok {
			seen[h.Marker] = struct{}{}
			m.Markers = append(m.Markers, h.Marker)
		}
	}
	sort.Slice(m.Markers, func(i, j int) bool { return m.Markers[i] < m.Markers[j] })
	return m
}

// MergeFirstOnly 复现线上旧实现：数值仍求和，但标记只取首条。
// 用于与录像观测对照、量化标记丢失。
func MergeFirstOnly(hits []Hit) Merged {
	m := Merged{N: len(hits)}
	for _, h := range hits {
		m.Value += h.Value
	}
	if len(hits) > 0 && hits[0].Marker != NoMarker {
		m.Markers = []Marker{hits[0].Marker}
	}
	return m
}

// Missing 返回“应有而未展示”的标记：want 与 got 的集合差 want\got。
func Missing(want, got []Marker) []Marker {
	have := make(map[Marker]struct{}, len(got))
	for _, m := range got {
		have[m] = struct{}{}
	}
	var out []Marker
	for _, m := range want {
		if _, ok := have[m]; !ok {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// RetainSet 返回合并时必须保留的标记集合，即各条标记的并集。
func RetainSet(hits []Hit) []Marker {
	return Merge(hits).Markers
}

// MaxRetained 返回 L 个暴击等级下保留集合的大小上界。
// 等级编号为 1..L，每级至多贡献一种标记，故 |S| ≤ L。
func MaxRetained(levels int) int {
	if levels < 0 {
		return 0
	}
	return levels
}

// Metrics 是宽度模型的字形度量。
type Metrics struct {
	DigitW   float64 // 单个数字位宽 wd
	MarkW    float64 // 单个标记宽 wm
	GapW     float64 // 数字与标记、标记之间的间隙 wg
	BoxW     float64 // 数字框可用宽
	BadgeW   float64 // 角标模式下单个角标宽
	BadgeCap int     // 角标最多并列个数，超出折叠为 +n
}

// digits 返回十进制位数（0 按 1 位计）。
func digits(v int) int {
	if v == 0 {
		return 1
	}
	if v < 0 {
		v = -v
	}
	n := 0
	for v > 0 {
		n++
		v /= 10
	}
	return n
}

// InlineWidth 返回标记内联展示时的总宽：
//
//	W(k) = d·wd + k·(wm + wg)
//
// 其中 d 为数值位数、k 为标记种类数。W 关于 k 是一次函数（线性增长），
// 与合并条数无关，只与去重后的标记种类数有关。
func InlineWidth(m Merged, mt Metrics) float64 {
	k := len(m.Markers)
	return float64(digits(m.Value))*mt.DigitW + float64(k)*(mt.MarkW+mt.GapW)
}

// Mode 是合并数字的标记展示模式。
type Mode int

const (
	// Inline 是标记跟在数字后内联展示。
	Inline Mode = iota
	// Badge 是标记缩成数字框右上角的角标。
	Badge
)

// Fit 是宽度适配的结果。
type Fit struct {
	Mode      Mode
	InlineW   float64  // 内联模式所需宽
	Badges    []Marker // 角标顺序（与保留集合同序）；Inline 模式为 nil
	OverflowN int      // 超过 BadgeCap 被折叠进 +n 的标记数
	BadgeW    float64  // 角标区总宽（含可能的 +n 折叠角标）
	FellBack  bool     // 是否因超框触发了降级
}

// LayoutFit 按数字框宽决定展示方式：
// 内联放得下就内联；一旦内联宽超过 BoxW，标记整体降级为角标。
func LayoutFit(m Merged, mt Metrics) Fit {
	w := InlineWidth(m, mt)
	if w <= mt.BoxW {
		return Fit{Mode: Inline, InlineW: w}
	}

	k := len(m.Markers)
	cap := mt.BadgeCap
	if cap <= 0 || cap > k {
		cap = k
	}
	shown := append([]Marker(nil), m.Markers[:cap]...)
	overflow := k - cap
	badgeW := float64(cap) * mt.BadgeW
	if overflow > 0 {
		badgeW += mt.BadgeW // +n 折叠角标按一个角标位计
	}
	return Fit{
		Mode:      Badge,
		InlineW:   w,
		Badges:    shown,
		OverflowN: overflow,
		BadgeW:    badgeW,
		FellBack:  true,
	}
}
