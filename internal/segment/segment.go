// Package segment 把断点增删实现为分段函数的重构。
//
// 合并规则只有一条：相邻两段的可容许带相交（闭区间有公共可行点）时，
// 之间的断点才可删除、两段才可合并；不相交时断点承重（load-bearing），
// 删除被拒绝，段数不会继续下降。非相邻段之间没有共享边界，永不直接合并。
package segment

import (
	"errors"
	"fmt"
	"math"
)

// eps 是浮点判等容差；端点相接视为相交。
const eps = 1e-9

var (
	// ErrBreakpoint 表示断点位置或可容许带非法。
	ErrBreakpoint = errors.New("断点非法")
	// ErrLoadBearing 表示断点两侧可容许带不相交，删除被拒绝。
	ErrLoadBearing = errors.New("断点承重：两侧可容许带不相交，拒绝删除")
)

// Band 是一段屏宽区间上布局属性的可容许带，闭区间 [Lo,Hi]，
// 即该段约束可行域在被驱动属性上的一维投影。
type Band struct {
	Lo float64
	Hi float64
}

// NewBand 校验并构造可容许带。
func NewBand(lo, hi float64) (Band, error) {
	if hi < lo-eps {
		return Band{}, fmt.Errorf("%w: 可容许带倒置 [%v,%v]", ErrBreakpoint, lo, hi)
	}
	return Band{Lo: lo, Hi: hi}, nil
}

// Overlap 判断两个闭可容许带是否有公共可行点，端点相接也算相交。
func (a Band) Overlap(b Band) bool {
	return a.Lo <= b.Hi+eps && b.Lo <= a.Hi+eps
}

// union 返回两带之并（外包闭区间）。
func (a Band) union(b Band) Band {
	return Band{Lo: math.Min(a.Lo, b.Lo), Hi: math.Max(a.Hi, b.Hi)}
}

// Gap 返回两带不相交时的空隙开区间 (lo,hi)；相交时 ok=false。
func (a Band) Gap(b Band) (lo, hi float64, ok bool) {
	if a.Overlap(b) {
		return 0, 0, false
	}
	if a.Hi < b.Lo {
		return a.Hi, b.Lo, true
	}
	return b.Hi, a.Lo, true
}

// Piece 是分段函数的一段：屏宽域 [Lo,Hi)（最后一段右端闭），
// 附带该段的可容许带与标签。
type Piece struct {
	Lo    float64
	Hi    float64
	Band  Band
	Label string
}

// Breakpoint 是相邻两段之间的断点。
//
// 两侧可容许带不相交时 LoadBearing=true：该断点是段数不能继续下降的
// 屏障。承重属性在断点创建时按两侧原始带确定，之后不因别的段合并而
// 改变——合并资格钉在这条边界边上，避免远端宽带"隔空搭桥"。
type Breakpoint struct {
	At          float64
	LoadBearing bool
	GapLo       float64 // 承重时两带空隙的下端
	GapHi       float64 // 承重时两带空隙的上端
}

// Function 是屏宽 [WMin,WMax] 上的分段函数。
// Breaks[i] 恒位于 Pieces[i] 与 Pieces[i+1] 之间，长度为 len(Pieces)-1。
type Function struct {
	WMin   float64
	WMax   float64
	Pieces []Piece
	Breaks []Breakpoint
}

// NewFunction 建只有一段的分段函数。
func NewFunction(wMin, wMax float64, band Band, label string) (*Function, error) {
	if wMax <= wMin+eps {
		return nil, fmt.Errorf("%w: 屏宽域倒置 [%v,%v]", ErrBreakpoint, wMin, wMax)
	}
	return &Function{
		WMin:   wMin,
		WMax:   wMax,
		Pieces: []Piece{{Lo: wMin, Hi: wMax, Band: band, Label: label}},
	}, nil
}

// Clone 返回深拷贝，编辑序列之间用来保留现场。
func (f *Function) Clone() *Function {
	cp := &Function{WMin: f.WMin, WMax: f.WMax}
	cp.Pieces = append(cp.Pieces, f.Pieces...)
	cp.Breaks = append(cp.Breaks, f.Breaks...)
	return cp
}

// K 返回断点数 |B|。
func (f *Function) K() int { return len(f.Breaks) }

// N 返回当前段数，恒为断点数加一。
func (f *Function) N() int { return len(f.Pieces) }

// classify 按两侧原始可容许带给断点分类。
func classify(at float64, left, right Band) Breakpoint {
	bp := Breakpoint{At: at}
	if lo, hi, ok := left.Gap(right); ok {
		bp.LoadBearing = true
		bp.GapLo, bp.GapHi = lo, hi
	}
	return bp
}

// Insert 在 at 处增断点：把包含 at 的一段裂成左右两段，段数加一。
// 增点只分裂、不合并；新断点按左右可容许带立即分类。
// 左右标签留空时自动生成。
func (f *Function) Insert(at float64, left, right Band, leftLabel, rightLabel string) error {
	if at <= f.WMin+eps || at >= f.WMax-eps {
		return fmt.Errorf("%w: 断点 %v 落在屏宽域 [%v,%v] 外", ErrBreakpoint, at, f.WMin, f.WMax)
	}
	for _, b := range f.Breaks {
		if math.Abs(b.At-at) <= eps {
			return fmt.Errorf("%w: 断点 %v 已存在", ErrBreakpoint, at)
		}
	}
	i := -1
	for j, p := range f.Pieces {
		if at > p.Lo+eps && at < p.Hi-eps {
			i = j
			break
		}
	}
	if i < 0 {
		return fmt.Errorf("%w: 断点 %v 不落在任何段内", ErrBreakpoint, at)
	}
	old := f.Pieces[i]
	if leftLabel == "" {
		leftLabel = old.Label + "L"
	}
	if rightLabel == "" {
		rightLabel = old.Label + "R"
	}
	lp := Piece{Lo: old.Lo, Hi: at, Band: left, Label: leftLabel}
	rp := Piece{Lo: at, Hi: old.Hi, Band: right, Label: rightLabel}
	f.Pieces = append(f.Pieces, Piece{})
	copy(f.Pieces[i+2:], f.Pieces[i+1:])
	f.Pieces[i], f.Pieces[i+1] = lp, rp
	bp := classify(at, left, right)
	f.Breaks = append(f.Breaks, Breakpoint{})
	copy(f.Breaks[i+1:], f.Breaks[i:])
	f.Breaks[i] = bp
	return nil
}

// Merge 记录一次相邻段合并。
type Merge struct {
	At     float64 // 被删除的断点位置
	Left   Piece   // 合并前左段
	Right  Piece   // 合并前右段
	Merged Piece   // 合并后新段，可容许带为两侧之并
}

// Remove 删除 at 处断点。仅当两侧可容许带相交时合法：合并相邻两段，
// 段数减一，合并段可容许带取两侧之并。断点承重时原样返回错误且
// 分段函数不变，段数不变。
func (f *Function) Remove(at float64) (*Merge, error) {
	j := -1
	for i, b := range f.Breaks {
		if math.Abs(b.At-at) <= eps {
			j = i
			break
		}
	}
	if j < 0 {
		return nil, fmt.Errorf("%w: 断点 %v 不存在", ErrBreakpoint, at)
	}
	if f.Breaks[j].LoadBearing {
		b := f.Breaks[j]
		return nil, fmt.Errorf("%w: at=%v 空隙=(%v,%v)", ErrLoadBearing, b.At, b.GapLo, b.GapHi)
	}
	left, right := f.Pieces[j], f.Pieces[j+1]
	merged := Piece{
		Lo:    left.Lo,
		Hi:    right.Hi,
		Band:  left.Band.union(right.Band),
		Label: left.Label + "+" + right.Label,
	}
	m := &Merge{At: at, Left: left, Right: right, Merged: merged}
	f.Pieces = append(f.Pieces[:j], f.Pieces[j+1:]...)
	f.Pieces[j] = merged
	f.Breaks = append(f.Breaks[:j], f.Breaks[j+1:]...)
	return m, nil
}

// Coalesce 做全量合并：沿屏宽轴收缩所有非承重边界，直到不动点。
// 返回每次合并记录与留存的承重断点（即连通分支之间的屏障）。
// 不动点段数恰等于可容许带的连通分支数 Components()。
func (f *Function) Coalesce() (merges []Merge, barriers []Breakpoint) {
	out := make([]Piece, 0, len(f.Pieces))
	newBreaks := make([]Breakpoint, 0, len(f.Breaks))
	run := f.Pieces[0]
	for i, b := range f.Breaks {
		next := f.Pieces[i+1]
		if b.LoadBearing {
			out = append(out, run)
			newBreaks = append(newBreaks, b)
			barriers = append(barriers, b)
			run = next
			continue
		}
		merges = append(merges, Merge{
			At:     b.At,
			Left:   run,
			Right:  next,
			Merged: Piece{Lo: run.Lo, Hi: next.Hi, Band: run.Band.union(next.Band)},
		})
		run = Piece{Lo: run.Lo, Hi: next.Hi, Band: run.Band.union(next.Band), Label: run.Label + "+" + next.Label}
	}
	out = append(out, run)
	f.Pieces = out
	f.Breaks = newBreaks
	return merges, barriers
}

// Components 返回可容许带的连通分支数 c(G_B)：
// 顶点是段，仅在相邻且带相交时连边；c = 1 + 承重断点数。
func (f *Function) Components() int {
	c := 1
	for _, b := range f.Breaks {
		if b.LoadBearing {
			c++
		}
	}
	return c
}

// PairInfo 描述一对相邻段及其边界断点的状态。
type PairInfo struct {
	Index       int // 左段编号，从 1 起；对为 (Index, Index+1)
	At          float64
	Left        Piece
	Right       Piece
	LoadBearing bool
	GapLo       float64
	GapHi       float64
}

// Pairs 列出全部相邻段对。
func (f *Function) Pairs() []PairInfo {
	out := make([]PairInfo, 0, len(f.Breaks))
	for i, b := range f.Breaks {
		out = append(out, PairInfo{
			Index:       i + 1,
			At:          b.At,
			Left:        f.Pieces[i],
			Right:       f.Pieces[i+1],
			LoadBearing: b.LoadBearing,
			GapLo:       b.GapLo,
			GapHi:       b.GapHi,
		})
	}
	return out
}

// Snapshot 是一组断点集重构后的统计快照。
type Snapshot struct {
	Name             string
	K                int // 断点数 |B|
	N                int // 重构前段数 n = |B|+1
	C                int // 连通分支数（段数下界）
	MergesIfCoalesce int // 全量合并会发生的合并次数 n-c
	Low              int // 段数区间下界 c
	High             int // 段数区间上界 n
	Pairs            []PairInfo
}

// Snapshot 取当前分段函数的统计快照。
func (f *Function) Snapshot(name string) Snapshot {
	return Snapshot{
		Name:             name,
		K:                f.K(),
		N:                f.N(),
		C:                f.Components(),
		MergesIfCoalesce: f.N() - f.Components(),
		Low:              f.Components(),
		High:             f.N(),
		Pairs:            f.Pairs(),
	}
}
