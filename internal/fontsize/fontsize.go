// Package fontsize 依据伤害数值决定伤害数字的字号，并判断该字号在给定
// 数字框内的适配、溢出与冲击感，供候选评估与实拍核对共用。
//
// 字号规则是基础字号乘以「伤害值对数的分段线性函数」：
//
//	s(D) = Base · g(log10 D)
//
// g 在可见分段点 10^3、10^4、10^5、10^6、10^7 处改变斜率，分段点本身连续。
// 斜率以「每增加一个数量级，字号放大多少倍基础字号」计。
//
// 字体度量取自 DejaVu Sans Bold（UPM 2048，数字步进 1425，行高 2384）。
// 所有长度单位均为 CSS 像素，伤害值取整数。
package fontsize

import (
	"math"
	"strconv"
)

const (
	// Base 是基础字号。
	Base = 12.0
	// DigitAdvance 是等宽数字的步进宽度，单位 em。
	DigitAdvance = 1425.0 / 2048.0
	// LineHeight 是 hhea 行高（ascent - descent + lineGap），单位 em。
	LineHeight = 2384.0 / 2048.0
	// MinExponent 与 MaxExponent 是字号函数的定义域（以 10 为底）。
	MinExponent = 0.0
	MaxExponent = 7.0
	// Epsilon 是适配判定的浮点容差。
	Epsilon = 1e-9
)

// Segment 是字号函数的一段：指数区间 [From, To] 上每数量级的放大增量。
type Segment struct {
	From  float64 `json:"from"`  // 起始指数（含）
	To    float64 `json:"to"`    // 结束指数（含）
	Slope float64 `json:"slope"` // 每数量级增量，单位为基础字号的倍数
}

// Segments 是分段函数，覆盖 [MinExponent, MaxExponent]。
// 0–10^3 不放大：三位数及以下统一用基础字号。
// 10^3–10^4 缓增，10^4–10^5 加快，10^5–10^6 最陡（六位伤害的主展示区间），
// 10^6–10^7 收尾，超过 10^7 由 MaxExponent 截断。
var Segments = []Segment{
	{From: 0, To: 3, Slope: 0.00},
	{From: 3, To: 4, Slope: 0.20},
	{From: 4, To: 5, Slope: 0.40},
	{From: 5, To: 6, Slope: 0.70},
	{From: 6, To: 7, Slope: 0.25},
}

// ClampLog 把伤害值换算为截断在定义域内的 log10。
func ClampLog(damage float64) float64 {
	l := math.Log10(damage)
	if l < MinExponent {
		return MinExponent
	}
	if l > MaxExponent {
		return MaxExponent
	}
	return l
}

// Scale 返回分段函数 g(log10 damage)，在分段点连续、单调不减。
func Scale(damage float64) float64 {
	l := ClampLog(damage)
	f := 1.0
	for _, s := range Segments {
		if l <= s.From {
			break
		}
		hi := math.Min(l, s.To)
		f += s.Slope * (hi - s.From)
		if l <= s.To {
			break
		}
	}
	return f
}

// Size 返回伤害值对应的字号（未设上限）。
func Size(damage float64) float64 { return Base * Scale(damage) }

// Capped 在 cap 为正时把字号压到不超过 cap；cap<=0 表示不设上限。
func Capped(damage, capSize float64) float64 {
	s := Size(damage)
	if capSize > 0 && s > capSize {
		return capSize
	}
	return s
}

// Digits 返回伤害值的十进制位数（伤害值按整数处理，最小 1 位）。
func Digits(damage float64) int {
	n := int64(math.Floor(damage))
	if n < 1 {
		return 1
	}
	return len(strconv.FormatInt(n, 10))
}

// MaxFont 返回在 w×h 的框内，n 位数字按 lines 行排布时能完整放下的最大字号。
// 每行至多 ceil(n/lines) 个数字，行高按 LineHeight 计。
func MaxFont(n, lines int, w, h float64) float64 {
	if n < 1 {
		n = 1
	}
	if lines < 1 {
		lines = 1
	}
	if lines > n {
		lines = n
	}
	perLine := (n + lines - 1) / lines
	byWidth := w / (float64(perLine) * DigitAdvance)
	byHeight := h / (float64(lines) * LineHeight)
	return math.Min(byWidth, byHeight)
}

// Wrap 是换行策略。Lines 为固定行数；PerDigit 表示逐字符断行（行数等于位数）。
type Wrap struct {
	Name     string `json:"name"`
	Lines    int    `json:"lines"`
	PerDigit bool   `json:"perDigit"`
}

// LineCount 返回该策略在 n 位数字下的行数。
func (w Wrap) LineCount(n int) int {
	if w.PerDigit {
		return n
	}
	return w.Lines
}

// Wraps 是参与搭配评估的换行策略。
var Wraps = []Wrap{
	{Name: "不换行", Lines: 1},
	{Name: "两行", Lines: 2},
	{Name: "三行", Lines: 3},
	{Name: "逐字符", PerDigit: true},
}

// Caps 是参与搭配评估的字号上限；0 表示不设上限。
// 12 等于基础字号，等价于关闭放大，作为对照保留。
var Caps = []float64{12, 14, 16, 18, 20, 22, 24, 26, 28, 0}

// CapName 返回上限的可读名称。
func CapName(cap float64) string {
	if cap <= 0 {
		return "不设上限"
	}
	return strconv.FormatFloat(cap, 'f', 0, 64)
}

// Pair 是「字号上限 × 换行策略」的一个搭配。
type Pair struct {
	Cap  float64 `json:"cap"` // 0 表示不设上限
	Wrap Wrap    `json:"wrap"`
}

// EffectiveSize 返回该搭配在伤害值下的实际字号。
func (p Pair) EffectiveSize(damage float64) float64 { return Capped(damage, p.Cap) }

// Fits 判断该搭配在伤害值下能否完整放入 w×h 的框。
func (p Pair) Fits(damage, w, h float64) bool {
	n := Digits(damage)
	limit := MaxFont(n, p.Wrap.LineCount(n), w, h)
	return p.EffectiveSize(damage) <= limit+Epsilon
}

// FitsDomain 判断该搭配在 [lo, hi] 的整数伤害值域内是否处处不溢出。
// 字号随伤害值单调不减，行内上限只依赖位数，因此只需检查每个位数区间的
// 上界（10^n-1）与位数下界对应的高位伤害值；实现上取每个位数区间的最大字号。
func (p Pair) FitsDomain(lo, hi, w, h float64) bool {
	if lo < 1 {
		lo = 1
	}
	if hi < lo {
		return true
	}
	dLo, dHi := Digits(lo), Digits(hi)
	for n := dLo; n <= dHi; n++ {
		upper := math.Pow(10, float64(n)) - 1
		if upper > hi {
			upper = hi
		}
		if upper < lo {
			continue
		}
		if !p.Fits(upper, w, h) {
			return false
		}
	}
	return true
}

// FeasibleSet 返回在给定值域与框尺寸下、处处不溢出的搭配集合。
// 集合按上限从小到大、换行策略的声明顺序排列。
func FeasibleSet(lo, hi, w, h float64) []Pair {
	out := make([]Pair, 0, len(Caps)*len(Wraps))
	for _, c := range Caps {
		for _, ww := range Wraps {
			p := Pair{Cap: c, Wrap: ww}
			if p.FitsDomain(lo, hi, w, h) {
				out = append(out, p)
			}
		}
	}
	return out
}

// AdvanceWidth 返回伤害值在给定字号下的排版宽度（n 个数字步进之和）。
func AdvanceWidth(damage, size float64) float64 {
	return float64(Digits(damage)) * DigitAdvance * size
}

// AdvanceOverflow 返回排版宽度超出框宽的总像素数；未超出为 0。
func AdvanceOverflow(damage, size, w float64) float64 {
	return math.Max(0, AdvanceWidth(damage, size)-w)
}

// 数字 0–9 在 DejaVu Sans Bold 下的墨迹面积，单位 em²（由轮廓面积测得）。
var inkArea = [10]float64{
	0: 0.277705113,
	1: 0.194511890,
	2: 0.228628635,
	3: 0.234324892,
	4: 0.241493464,
	5: 0.246882697,
	6: 0.271140575,
	7: 0.183981419,
	8: 0.291460772,
	9: 0.271250129,
}

// InkArea 返回伤害值各数字的墨迹面积，单位 em²。
func InkArea(damage float64) float64 {
	s := strconv.FormatInt(int64(math.Floor(damage)), 10)
	sum := 0.0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			sum += inkArea[r-'0']
		}
	}
	return sum
}

// Impact 把「冲击感」量化为数字墨迹覆盖框面积的比例：
// 墨迹面积 = Σ(单字墨迹面积)·size²，冲击感 = 墨迹面积 / (w·h)。
func Impact(damage, size, w, h float64) float64 {
	if w <= 0 || h <= 0 {
		return 0
	}
	return InkArea(damage) * size * size / (w * h)
}

// ModelDocument 是为对外展示准备的模型说明。
type ModelDocument struct {
	Base         float64   `json:"base"`
	MinExponent  float64   `json:"minExponent"`
	MaxExponent  float64   `json:"maxExponent"`
	Segments     []Segment `json:"segments"`
	DigitAdvance float64   `json:"digitAdvance"`
	LineHeight   float64   `json:"lineHeight"`
}

// Document 返回字号模型说明。
func Document() ModelDocument {
	return ModelDocument{
		Base:         Base,
		MinExponent:  MinExponent,
		MaxExponent:  MaxExponent,
		Segments:     Segments,
		DigitAdvance: DigitAdvance,
		LineHeight:   LineHeight,
	}
}
