// Package conflict 做冲突定位：逐条删约束看残差是否下降。
package conflict

import (
	"golayout/internal/model"
	"golayout/internal/solve"
)

// Minimal 返回一组删掉之后残差明显下降的约束编号。
func Minimal(cs []model.Constraint, l *model.Layout, iters int) []int {
	base := run(cs, l, iters)
	out := make([]int, 0, 4)
	for i := range cs {
		sub := make([]model.Constraint, 0, len(cs)-1)
		sub = append(sub, cs[:i]...)
		sub = append(sub, cs[i+1:]...)
		if run(sub, l, iters) < base-1e-9 {
			out = append(out, i)
		}
	}
	return out
}

func run(cs []model.Constraint, l *model.Layout, iters int) float64 {
	cp := model.NewLayout(l.Count)
	copy(cp.Vals, l.Vals)
	ps := solve.Priorities(cs)
	for k := 0; k < iters; k++ {
		for _, p := range ps {
			solve.Step(cs, cp, p)
		}
	}
	return solve.MaxResidual(cs, cp)
}
