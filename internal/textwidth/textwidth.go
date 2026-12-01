// Package textwidth 按像素测量昵称宽度，并按像素预算截断。
//
// 背景：隐私影响评估要求 HUD 昵称只显示一行，超长昵称会挤掉血条。
// 字符数乘平均字宽的模型对中英文混排不成立，必须按像素宽截断。
package textwidth

import "unicode"

// 简化字体度量，以字号为 1em 的相对宽度。
const (
	latinEm    = 0.5  // 拉丁字母、数字等半角字符
	spaceEm    = 0.25 // 空格
	cjkEm      = 1.0  // CJK 表意文字与假名等全角字符
	ellipsisEm = 1.0  // U+2026 …，约 1 个汉字宽；部分字体中占 1~2 个字宽
)

// Ellipsis 是截断后追加的省略号。
const Ellipsis = "…"

// runeEm 返回单字符的相对字宽，可见宽度与字符种类有关。
func runeEm(r rune) float64 {
	switch {
	case r == '…':
		return ellipsisEm
	case unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r):
		return cjkEm
	case r == ' ':
		return spaceEm
	case r < 128:
		return latinEm
	default:
		return cjkEm // 其余非 ASCII 按全角处理
	}
}

// Width 返回 s 在 fontSize 字号下的像素宽。
func Width(s string, fontSize float64) float64 {
	w := 0.0
	for _, r := range s {
		w += runeEm(r) * fontSize
	}
	return w
}

// EllipsisWidth 返回省略号在 fontSize 字号下的像素宽。
func EllipsisWidth(fontSize float64) float64 { return ellipsisEm * fontSize }

// Truncate 按像素预算截断，返回保留的字符数 k 与截断结果。
//
// 预算包含省略号：保留前缀宽 + 省略号宽 <= budget。
// 整串不超预算时 k 为全串字符数，原样返回，不追加省略号。
func Truncate(s string, budget, fontSize float64) (int, string) {
	rs := []rune(s)
	if Width(s, fontSize) <= budget {
		return len(rs), s
	}
	inner := budget - EllipsisWidth(fontSize)
	if inner < 0 {
		inner = 0
	}
	w := 0.0
	k := 0
	for k < len(rs) {
		cw := runeEm(rs[k]) * fontSize
		if w+cw > inner {
			break
		}
		w += cw
		k++
	}
	return k, string(rs[:k]) + Ellipsis
}

// TruncateByCount 是按字符数截断的旧规则：保留前 keep 个字符再加省略号。
// 保留它只为对照，证明该规则对混排无效，新代码不得使用。
func TruncateByCount(s string, keep int) string {
	rs := []rune(s)
	if len(rs) <= keep {
		return s
	}
	return string(rs[:keep]) + Ellipsis
}
