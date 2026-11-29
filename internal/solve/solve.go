// Package solve 用投影迭代求解线性约束，按优先级分层。
package solve

import (
	"math"

	"golayout/internal/model"
)

// Residual 返回约束的残差，按类型取符号。
func Residual(c model.Constraint, vals []float64) float64 {
	s := c.Constant
	for _, t := range c.Terms {
		s += t.Coef * vals[t.Var]
	}
	switch c.Kind {
	case model.Eq:
		return s
	case model.Le:
		if s > 0 {
			return s
		}
		return 0
	default:
		if s < 0 {
			return s
		}
		return 0
	}
}

// Step 做一轮投影，返回本轮最大残差变化量。
func Step(cs []model.Constraint, l *model.Layout, priority int) float64 {
	maxDelta := 0.0
	for _, c := range cs {
		if c.Priority != priority {
			continue
		}
		r := Residual(c, l.Vals)
		if math.Abs(r) < 1e-12 {
			continue
		}
		norm := 0.0
		for _, t := range c.Terms {
			norm += t.Coef * t.Coef
		}
		if norm < 1e-12 {
			continue
		}
		lambda := -r / norm
		for _, t := range c.Terms {
			l.Vals[t.Var] += lambda * t.Coef
		}
		if math.Abs(lambda)*math.Sqrt(norm) > maxDelta {
			maxDelta = math.Abs(lambda) * math.Sqrt(norm)
		}
	}
	return maxDelta
}

// Priorities 返回约束里出现的优先级，从大到小。
func Priorities(cs []model.Constraint) []int {
	seen := map[int]bool{}
	out := make([]int, 0, 4)
	for _, c := range cs {
		if !seen[c.Priority] {
			seen[c.Priority] = true
			out = append(out, c.Priority)
		}
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j] > out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// MaxResidual 返回所有约束的最大残差绝对值。
func MaxResidual(cs []model.Constraint, l *model.Layout) float64 {
	m := 0.0
	for _, c := range cs {
		if v := math.Abs(Residual(c, l.Vals)); v > m {
			m = v
		}
	}
	return m
}
