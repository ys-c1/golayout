// Package api 是 golayout 的对外入口。
package api

import (
	"fmt"

	"golayout/internal/conflict"
	"golayout/internal/model"
	"golayout/internal/solve"
)

// 类型别名。
type (
	Layout     = model.Layout
	Constraint = model.Constraint
	Term       = model.Term
	Kind       = model.Kind
)

// 约束类型常量。
const (
	Eq = model.Eq
	Le = model.Le
	Ge = model.Ge
)

var (
	ErrBadOption  = model.ErrBadOption
	ErrConflict   = model.ErrConflict
	ErrNoProgress = model.ErrNoProgress
)

// Options 是所有可调参数的唯一入口。
type Options struct {
	Iterations int     // 每层迭代次数，默认 64
	Epsilon    float64 // 残差容差，默认 1e-6
	// StopFactor 是判停阈值相对上界 m·κλ·ln(D/ε) 的倍数，默认 2。
	// 走满阈值仍没到容差就提前停下，不再空转；0 表示按 1 处理。
	StopFactor float64
}

// DefaultOptions 返回默认参数。
func DefaultOptions() Options { return Options{Iterations: 64, Epsilon: 1e-6, StopFactor: 2} }

func (o Options) validate() error {
	if o.Iterations <= 0 || o.Iterations > 4096 {
		return fmt.Errorf("%w: Iterations=%d", ErrBadOption, o.Iterations)
	}
	if o.Epsilon <= 0 {
		return fmt.Errorf("%w: Epsilon=%v", ErrBadOption, o.Epsilon)
	}
	if o.StopFactor < 0 {
		return fmt.Errorf("%w: StopFactor=%v", ErrBadOption, o.StopFactor)
	}
	return nil
}

// NewLayout 建布局。
func NewLayout(n int) *Layout { return model.NewLayout(n) }

// LayerBound 是一层的上界与判停阈值。
type LayerBound struct {
	Priority int
	M        int     // 同层约束条数
	Kappa    float64 // 条件数 κλ = λmax/λmin
	D        float64 // 初值下该层最远残差
	Log      float64 // ln(D/ε)
	Rounds   float64 // 轮数上界 m·κλ·ln(D/ε)
	StopAt   int     // 实际采用的判停阈值，= min(Iterations, ⌈StopFactor·Rounds⌉)
}

// Report 是一次求解的诊断。
type Report struct {
	Residual float64
	Rounds   int
	Stopped  bool // 是否被判停阈值提前截断
	Bounds   []LayerBound
}

// stopAt 把上界换算成判停阈值，至少 1 轮，且不超过 Iterations。
func (o Options) stopAt(b solve.Bound) int {
	if !b.OK {
		return 0
	}
	f := o.StopFactor
	if f < 1 {
		f = 1
	}
	n := int(float64(b.Rounds)*f) + 1 // 向上取整并留一格浮点余量
	if n < 1 {
		n = 1
	}
	if n > o.Iterations {
		n = o.Iterations
	}
	return n
}

// LayerBoundOf 返回某一层在当前初值下的上界与判停阈值，不跑迭代。
func LayerBoundOf(cs []Constraint, l *Layout, priority int, opt Options) (LayerBound, bool) {
	if err := opt.validate(); err != nil {
		return LayerBound{}, false
	}
	D := solve.LayerResidual(cs, l, priority)
	b := solve.RoundBound(cs, priority, l.Count*4, D, opt.Epsilon)
	return LayerBound{
		Priority: priority, M: b.M, Kappa: b.Kappa, D: b.D, Log: b.Log,
		Rounds: b.Rounds, StopAt: opt.stopAt(b),
	}, b.OK
}

// Solve 求解，返回最大残差。
func Solve(cs []Constraint, l *Layout, opt Options) (float64, error) {
	rep, err := SolveReport(cs, l, opt)
	return rep.Residual, err
}

// SolveReport 求解并返回诊断。分层按优先级从高到低跑；某层到容差后就不再动它，
// 低优先级只在已收敛的高层之上投影。
//
// 注意：逐条投影的复合映射是非扩张的，迭代本身不会数值发散——位置始终留在
// 初值到任一可行解的连线附近。走到判停阈值仍不收敛，说明的是「没进展」：
// 要么系统不相容，要么条件数比上界估计的更坏，而不是发散。此时返回
// ErrNoProgress，交由 Conflicts 定位冲突；超 Iterations 的普通不收敛仍是 ErrConflict。
func SolveReport(cs []Constraint, l *Layout, opt Options) (Report, error) {
	var rep Report
	if err := opt.validate(); err != nil {
		return rep, err
	}
	ps := solve.Priorities(cs)
	type layer struct {
		p      int
		limit  int  // 该层最多跑多少轮
		budget bool // limit 是否来自判停阈值（而非 Iterations）
		bound  solve.Bound
	}
	layers := make([]layer, 0, len(ps))
	for _, p := range ps {
		D := solve.LayerResidual(cs, l, p)
		b := solve.RoundBound(cs, p, l.Count*4, D, opt.Epsilon)
		s := opt.stopAt(b)
		lim := opt.Iterations
		if s > 0 && s < lim {
			lim = s
		}
		layers = append(layers, layer{p: p, limit: lim, budget: lim < opt.Iterations, bound: b})
		rep.Bounds = append(rep.Bounds, LayerBound{
			Priority: p, M: b.M, Kappa: b.Kappa, D: b.D, Log: b.Log,
			Rounds: b.Rounds, StopAt: s,
		})
	}
	// 每轮从高到低投影所有尚未达标的层；高层被低层扰动的量在下一轮补回来。
	// 分层冻结会丢掉这个自纠，所以只按残差跳过，不永久标记完成。
	for k := 0; k < opt.Iterations; k++ {
		any := false
		for i := range layers {
			li := &layers[i]
			if k >= li.limit {
				continue
			}
			if solve.LayerResidual(cs, l, li.p) <= opt.Epsilon {
				continue
			}
			solve.Step(cs, l, li.p)
			any = true
		}
		if !any {
			break
		}
		rep.Rounds = k + 1
		if solve.MaxResidual(cs, l) <= opt.Epsilon {
			break
		}
	}
	rep.Residual = solve.MaxResidual(cs, l)
	for _, li := range layers {
		if li.bound.M == 0 {
			continue
		}
		r := solve.LayerResidual(cs, l, li.p)
		if r <= opt.Epsilon {
			continue
		}
		if li.budget {
			rep.Stopped = true
			return rep, fmt.Errorf("%w: 优先级=%d 上界=%.3g轮 阈值=%d轮 残差=%v",
				ErrNoProgress, li.p, li.bound.Rounds, li.limit, r)
		}
	}
	if rep.Residual > opt.Epsilon {
		return rep, fmt.Errorf("%w: 残差=%v", ErrConflict, rep.Residual)
	}
	return rep, nil
}

// Conflicts 返回与冲突相关的约束编号。
func Conflicts(cs []Constraint, l *Layout, opt Options) ([]int, error) {
	if err := opt.validate(); err != nil {
		return nil, err
	}
	return conflict.Minimal(cs, l, opt.Iterations), nil
}

// Residual 返回单条约束的残差，便于逐条核对。
func Residual(c Constraint, l *Layout) float64 { return solve.Residual(c, l.Vals) }
