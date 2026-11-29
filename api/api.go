// Package api 是 golayout 的对外入口。
package api

import (
	"fmt"

	"golayout/internal/check"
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
	ErrBadOption = model.ErrBadOption
	ErrConflict  = model.ErrConflict
)

// Options 是所有可调参数的唯一入口。
type Options struct {
	Iterations int     // 每层迭代次数，默认 64
	Epsilon    float64 // 残差容差，默认 1e-6
}

// DefaultOptions 返回默认参数。
func DefaultOptions() Options { return Options{Iterations: 64, Epsilon: 1e-6} }

func (o Options) validate() error {
	if o.Iterations <= 0 || o.Iterations > 4096 {
		return fmt.Errorf("%w: Iterations=%d", ErrBadOption, o.Iterations)
	}
	if o.Epsilon <= 0 {
		return fmt.Errorf("%w: Epsilon=%v", ErrBadOption, o.Epsilon)
	}
	return nil
}

// NewLayout 建布局。
func NewLayout(n int) *Layout { return model.NewLayout(n) }

// Solve 求解，返回最大残差。
func Solve(cs []Constraint, l *Layout, opt Options) (float64, error) {
	if err := opt.validate(); err != nil {
		return 0, err
	}
	ps := solve.Priorities(cs)
	for k := 0; k < opt.Iterations; k++ {
		for _, p := range ps {
			solve.Step(cs, l, p)
		}
	}
	r := solve.MaxResidual(cs, l)
	if r > opt.Epsilon {
		return r, fmt.Errorf("%w: 残差=%v", ErrConflict, r)
	}
	return r, nil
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

// Violation 是一条违反记录：违反对、残差、约束编号。
type Violation = check.Violation

// Check 检查布局，返回全部违反记录（未排序）。
// 判定与残差符号等价（docs/checker.md），每条约束只求一次残差。
func Check(cs []Constraint, l *Layout) []Violation { return check.Check(cs, l) }

// SortByUrgency 按"最该先修的排最前"排序：残差与优先级的乘积降序。
// normalized 为 true 时用归一权重（docs/checker.md 第 3 节）。
func SortByUrgency(vs []Violation, normalized bool) { check.SortByUrgency(vs, normalized) }
