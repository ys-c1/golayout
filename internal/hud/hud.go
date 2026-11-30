// Package hud 做 HUD 元素的顺次避让，并统计所需轮数。
//
// 模型：元素是轴对齐矩形，两矩形相交即为一对遮挡；边界接触不算。
//
// 一轮避让 = 按优先级从高到低扫一遍。处理元素 i 时，若它压住了本轮已处理
// 过的元素（优先级更高，或同优先级编号更小），就尝试挪它：候选是贴着某个
// 阻挡者的上/下/左/右背离位，且须仍在视口内；排序时先看挪后遮挡数，再看
// 压住的高优先级元素数，最后看位移。只有遮挡数严格减少才接受。
//
// 关键性质：一轮里同一时刻只有一个元素在动，所以
//
//	P = (与 i 无关的遮挡对) + deg(i)，
//
// 接受挪动时前项不变、deg(i) 至少减 1，故每轮只要挪动就至少消掉一对遮挡，
// 且遮挡对数逐轮单调不增。于是轮数 R<=P0（可证），而实测远小于该上界。
package hud

import "sort"

// Rect 是 HUD 元素：左上角坐标、宽高，以及优先级（数值越大越先满足）。
type Rect struct {
	X, Y, W, H float64
	Priority   int
}

// Right 返回右边界。
func (r Rect) Right() float64 { return r.X + r.W }

// Bottom 返回下边界。
func (r Rect) Bottom() float64 { return r.Y + r.H }

// Viewport 是元素必须留在其中的可视区域。
type Viewport struct {
	W, H float64
}

// Overlap 判断两矩形是否相交。边界接触不算遮挡。
func Overlap(a, b Rect) bool {
	return a.X < b.Right() && b.X < a.Right() &&
		a.Y < b.Bottom() && b.Y < a.Bottom()
}

// Pairs 返回遮挡对数。
func Pairs(bs []Rect) int {
	n := 0
	for i := range bs {
		for j := i + 1; j < len(bs); j++ {
			if Overlap(bs[i], bs[j]) {
				n++
			}
		}
	}
	return n
}

// Degree 返回元素 i 的遮挡数。
func Degree(bs []Rect, i int) int {
	n := 0
	for j := range bs {
		if j != i && Overlap(bs[i], bs[j]) {
			n++
		}
	}
	return n
}

// Order 返回避让顺序：优先级从高到低，同优先级按编号从小到大。
func Order(bs []Rect) []int {
	ord := make([]int, len(bs))
	for i := range ord {
		ord[i] = i
	}
	sort.SliceStable(ord, func(a, b int) bool {
		pa, pb := bs[ord[a]].Priority, bs[ord[b]].Priority
		if pa != pb {
			return pa > pb
		}
		return ord[a] < ord[b]
	})
	return ord
}

// EscapeCandidates 返回元素 r 贴着阻挡者 b 的四个背离位中仍在视口内的那些。
// 每个候选都保证与 b 不再相交，但可能压到别的元素。
func EscapeCandidates(r, b Rect, v Viewport) []Rect {
	out := make([]Rect, 0, 4)
	positions := [4][2]float64{
		{b.Right(), r.Y},  // 贴右
		{b.X - r.W, r.Y},  // 贴左
		{r.X, b.Bottom()}, // 贴下
		{r.X, b.Y - r.H},  // 贴上
	}
	for _, p := range positions {
		c := r
		c.X, c.Y = p[0], p[1]
		if c.X < 0 || c.Y < 0 || c.Right() > v.W || c.Bottom() > v.H {
			continue
		}
		out = append(out, c)
	}
	return out
}

// Sweep 做一轮从高到低的顺次避让，返回实际挪动的元素数。
//
// 处理元素 i 时，若它没有压住任何本轮已处理的元素，就不动它。若压住了，
// 就在贴着某个阻挡者的背离位里挑候选。候选的排序键依次是：
//
//  1. 挪过去后 i 的遮挡数（越小越好）；
//  2. 其中仍压住的"本轮已处理的元素"个数（越少越尊重优先级）；
//  3. 位移（越小越好）。
//
// 只有第 1 项严格小于当前遮挡数时才接受。
//
// 性质：一轮里除 i 以外谁都不动，于是
//
//	P = (与 i 无关的遮挡对) + deg(i)，
//
// 接受一次挪动时第一项不变、deg(i) 至少减 1，所以全局遮挡对数至少减 1。
// 这正是一轮至少解决一对遮挡的来源，也是 R<=P0 的来源。
func Sweep(bs []Rect, v Viewport) int {
	ord := Order(bs)
	moved := 0
	for k, i := range ord {
		if Step(bs, ord[:k], i, v) {
			moved++
		}
	}
	return moved
}

// Step 处理本轮中排在 earlier 之后的一个元素 i：若 i 压住 earlier 中某个元素，
// 就按 Sweep 的规则找最合适的背离位并（满足严格减少时）落到那里，返回是否挪动。
// 单独拆出来，便于单步验证"每次挪动至少消掉一对遮挡"。
func Step(bs []Rect, earlier []int, i int, v Viewport) bool {
	blocked := false
	for _, j := range earlier {
		if Overlap(bs[i], bs[j]) {
			blocked = true
			break
		}
	}
	if !blocked {
		return false
	}
	cur := bs[i]
	have := Degree(bs, i)
	type pick struct {
		rect  Rect
		deg   int
		onPri int
		disp  float64
	}
	var best pick
	found := false
	for _, j := range earlier {
		if !Overlap(bs[i], bs[j]) {
			continue
		}
		for _, c := range EscapeCandidates(cur, bs[j], v) {
			bs[i] = c
			d := Degree(bs, i)
			bs[i] = cur
			onPri := hitsEarlier(bs, c, earlier)
			disp := abs(c.X-cur.X) + abs(c.Y-cur.Y)
			if !found || better(d, onPri, disp, best.deg, best.onPri, best.disp) {
				best = pick{rect: c, deg: d, onPri: onPri, disp: disp}
				found = true
			}
		}
	}
	if found && best.deg < have {
		bs[i] = best.rect
		return true
	}
	return false
}

// better 按 (遮挡数, 压住的高优先元素数, 位移) 字典序比较。
func better(d1, p1 int, s1 float64, d2, p2 int, s2 float64) bool {
	if d1 != d2 {
		return d1 < d2
	}
	if p1 != p2 {
		return p1 < p2
	}
	return s1 < s2
}

// hitsEarlier 返回候选矩形与 listed 中多少个元素相交。
func hitsEarlier(bs []Rect, c Rect, listed []int) int {
	n := 0
	for _, j := range listed {
		if Overlap(c, bs[j]) {
			n++
		}
	}
	return n
}

// Round 记录一轮前后的遮挡对数与本轮挪动次数。
type Round struct {
	Before, After, Moves int
}

// Report 是一轮轮避让的完整记录。
type Report struct {
	Initial  int     // 初始遮挡对数 P0
	Rounds   []Round // 每轮一条
	Residual int     // 停下时剩余的遮挡对数
	Stalled  bool    // 是否因为挪不动而停（而非因为已无遮挡）
}

// R 返回实际轮数。
func (r Report) R() int { return len(r.Rounds) }

// Solve 反复做顺次避让直到无遮挡或挪不动。
//
// 只有真正挪动过、且遮挡对数严格减少的一轮才计入 Rounds——这与"每轮至少
// 解决一对遮挡"一一对应。若某一轮一个元素都挪不动而仍有遮挡，记 Stalled，
// 这一轮不计入轮数。maxRounds<=0 时用 P0 作为上限，正是可证的上界。
func Solve(bs []Rect, v Viewport, maxRounds int) ([]Rect, Report) {
	out := append([]Rect(nil), bs...)
	p0 := Pairs(out)
	rep := Report{Initial: p0}
	if p0 == 0 {
		return out, rep
	}
	if maxRounds <= 0 || maxRounds > p0 {
		maxRounds = p0
	}
	for len(rep.Rounds) < maxRounds {
		before := Pairs(out)
		moved := Sweep(out, v)
		after := Pairs(out)
		if moved == 0 {
			rep.Stalled = after > 0
			rep.Residual = after
			return out, rep
		}
		rep.Rounds = append(rep.Rounds, Round{Before: before, After: after, Moves: moved})
		if after == 0 {
			return out, rep
		}
	}
	rep.Residual = Pairs(out)
	return out, rep
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
