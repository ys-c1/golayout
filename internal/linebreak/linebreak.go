// Package linebreak 实现整字断行：贪心断行之后，自右向左逐行回改。
//
// 行以“整字数”计；回改一次只移动整字，因此小句在回改阶段可被拆开。
// 本包只关心每行字数，不关心字形。
package linebreak

import "math"

// Config 是一次断行的几何参数。
type Config struct {
	ScreenWidth float64 // 屏宽，像素
	WidthRatio  float64 // 行宽占屏宽的比例
	FontSize    float64 // 字号，像素
	MaxClause   int     // 小句最大字数（语料参数）
}

// Capacity 返回每行能容纳的整字数：floor(屏宽*比例/字号)。
func Capacity(screenWidth, widthRatio, fontSize float64) int {
	if fontSize <= 0 || widthRatio <= 0 || screenWidth <= 0 {
		return 0
	}
	return int(math.Floor(screenWidth*widthRatio/fontSize + 1e-9))
}

// Threshold 返回亏行阈值：ceil(C/2)。行长小于它的行视为“亏行”。
func Threshold(capacity int) int { return (capacity + 1) / 2 }

// Greedy 返回贪心断行后每行的字数，行序自左向右。
// 小句是原子的；若某个小句长于整行容量，则退化为按容量硬切。
func Greedy(clauses []int, capacity int) []int {
	if capacity <= 0 {
		return nil
	}
	lines := make([]int, 0, len(clauses))
	cur := 0
	for _, n := range clauses {
		if n <= 0 {
			continue
		}
		for n > capacity {
			if cur > 0 {
				lines = append(lines, cur)
				cur = 0
			}
			lines = append(lines, capacity)
			n -= capacity
		}
		if cur+n > capacity {
			if cur > 0 {
				lines = append(lines, cur)
			}
			cur = 0
		}
		cur += n
	}
	if cur > 0 {
		lines = append(lines, cur)
	}
	return lines
}

// Event 是一次回改：第 Line 行（1 基）从左侧邻行接收了 Moved 个整字。
type Event struct {
	Line  int // 接收行，1 基
	Moved int // 回退的整字数
}

// Retreat 做且只做一遍自右向左的逐行调整。
//
// 行从左到右编号 1..L（1 基）。对 i=L..2，若第 i 行亏行（<threshold）
// 且第 i-1 行有余量（>threshold），就从 i-1 挪
// d=min(threshold-a[i], a[i-1]-threshold) 个整字到 i。每行在一次遍历里
// 只被查看一次，故每个下标至多参与一次事件。
//
// 返回调整后的行字数（新切片，不改入参）与事件列表，事件按处理顺序即
// 自右向左排列。
func Retreat(lines []int, threshold int) ([]int, []Event) {
	a := append([]int(nil), lines...)
	ev := make([]Event, 0, len(a)/2)
	if threshold <= 0 || len(a) < 2 {
		return a, ev
	}
	for i := len(a) - 1; i >= 1; i-- {
		if a[i] >= threshold || a[i-1] <= threshold {
			continue
		}
		d := threshold - a[i]
		if surplus := a[i-1] - threshold; surplus < d {
			d = surplus
		}
		if d <= 0 {
			continue
		}
		a[i] += d
		a[i-1] -= d
		ev = append(ev, Event{Line: i + 1, Moved: d})
	}
	return a, ev
}

// Stable 报告是否已无任何可再回改的相邻行对：
// 不存在 i 使 a[i]<threshold 且 a[i-1]>threshold（0 基）。
func Stable(lines []int, threshold int) bool {
	if threshold <= 0 {
		return true
	}
	for i := 1; i < len(lines); i++ {
		if lines[i] < threshold && lines[i-1] > threshold {
			return false
		}
	}
	return true
}

// BreakPositions 返回各行末尾的累计字数（1 基、半开区间意义下的右端点），
// 即正文第 pos 个整字处断行。
func BreakPositions(lines []int) []int {
	out := make([]int, len(lines))
	s := 0
	for i, n := range lines {
		s += n
		out[i] = s
	}
	return out
}
