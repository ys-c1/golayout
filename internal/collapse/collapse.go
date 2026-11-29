// Package collapse 按元素间最小间距判定布局崩解并定位崩解簇。
package collapse

import (
	"math"

	"golayout/internal/model"
)

// Threshold 是崩解判定的间距阈值，单位像素：间距小于该值即视为挤在一起。
const Threshold = 4.0

// Rect 是一个框的几何信息。
type Rect struct {
	Name       string
	X, Y, W, H float64
}

// FromLayout 按名称取出全部框。
func FromLayout(l *model.Layout, names []string) []Rect {
	rs := make([]Rect, l.Count)
	for i := 0; i < l.Count; i++ {
		x, y, w, h := l.Box(i)
		name := ""
		if i < len(names) {
			name = names[i]
		}
		rs[i] = Rect{Name: name, X: x, Y: y, W: w, H: h}
	}
	return rs
}

// Distance 返回两个轴对齐矩形的最近距离；相交或包含时为 0。
func Distance(a, b Rect) float64 {
	dx := 0.0
	if b.X > a.X+a.W {
		dx = b.X - (a.X + a.W)
	} else if a.X > b.X+b.W {
		dx = a.X - (b.X + b.W)
	}
	dy := 0.0
	if b.Y > a.Y+a.H {
		dy = b.Y - (a.Y + b.H)
	} else if a.Y > b.Y+b.H {
		dy = a.Y - (b.Y + b.H)
	}
	return math.Sqrt(dx*dx + dy*dy)
}

// PairStat 是一对框的间距统计。
type PairStat struct {
	I, J     int
	A, B     string
	Distance float64
	Collapse bool // 间距是否低于阈值
}

// PairStats 统计全部框对的最小间距，按间距从小到大排序。
func PairStats(rs []Rect) []PairStat {
	out := make([]PairStat, 0, len(rs)*(len(rs)-1)/2)
	for i := 0; i < len(rs); i++ {
		for j := i + 1; j < len(rs); j++ {
			d := Distance(rs[i], rs[j])
			out = append(out, PairStat{
				I: i, J: j, A: rs[i].Name, B: rs[j].Name,
				Distance: d, Collapse: d < Threshold,
			})
		}
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Distance < out[j-1].Distance; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// Cluster 是一个崩解簇：间距低于阈值的框通过并查集并到一起。
type Cluster struct {
	Names   []string
	Indices []int
	MinGap  float64 // 簇内最小间距
}

// Clusters 用并查集合并所有间距低于阈值的框对，只返回元素数 >=2 的簇。
func Clusters(rs []Rect) []Cluster {
	parent := make([]int, len(rs))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) { parent[find(a)] = find(b) }

	groups := map[int][]int{}
	minGap := map[int]float64{}
	for _, p := range PairStats(rs) {
		if !p.Collapse {
			continue
		}
		union(p.I, p.J)
	}
	for i := range rs {
		root := find(i)
		groups[root] = append(groups[root], i)
	}
	// 簇内最小间距。
	for _, p := range PairStats(rs) {
		if !p.Collapse {
			continue
		}
		root := find(p.I)
		if v, ok := minGap[root]; !ok || p.Distance < v {
			minGap[root] = p.Distance
		}
	}

	roots := make([]int, 0, len(groups))
	for root, members := range groups {
		if len(members) >= 2 {
			roots = append(roots, root)
		}
	}
	// 按簇内最小下标排序，保证输出稳定。
	for i := 1; i < len(roots); i++ {
		for j := i; j > 0 && groups[roots[j]][0] < groups[roots[j-1]][0]; j-- {
			roots[j], roots[j-1] = roots[j-1], roots[j]
		}
	}
	out := make([]Cluster, 0, len(roots))
	for _, root := range roots {
		members := groups[root]
		names := make([]string, len(members))
		for k, idx := range members {
			names[k] = rs[idx].Name
		}
		out = append(out, Cluster{
			Names: names, Indices: append([]int(nil), members...),
			MinGap: minGap[root],
		})
	}
	return out
}

// MinGap 返回全部框对中的最小间距。
func MinGap(rs []Rect) float64 {
	stats := PairStats(rs)
	if len(stats) == 0 {
		return math.Inf(1)
	}
	return stats[0].Distance
}
