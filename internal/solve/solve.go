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

// activeSet 控制不等式是否按活动集处理：true 时已满足的不等式跳过投影。
// 默认为 false，保持“每条约束每轮都投影”的原始行为；增量布局分析
// 从可行初值出发时置 true，避免已松弛的约束把变量推离正确位置。
var activeSet = false

// SetActiveSet 切换活动集模式。
func SetActiveSet(on bool) { activeSet = on }

// external 是外部输入变量集合（如安全区边界 L、R）：投影只在内部变量
// 上进行，外部变量永不被更新。否则含外部变量的不等式投影会把外部
// 变量一起挪动，随后的固定约束再把它拉回，形成与扫描顺序相关的
// 极限环，解停在偏离正确位置的不动点上。
var external = map[int]bool{}

// SetExternal 声明外部输入变量（调用即替换之前的声明）。
func SetExternal(vars ...int) {
	external = map[int]bool{}
	for _, v := range vars {
		external[v] = true
	}
}

// ResetExternal 清空外部变量声明。
func ResetExternal() { external = map[int]bool{} }

// Step 做一轮投影，返回本轮最大残差变化量。
func Step(cs []model.Constraint, l *model.Layout, priority int) float64 {
	maxDelta := 0.0
	for _, c := range cs {
		if c.Priority != priority {
			continue
		}
		r := Residual(c, l.Vals)
		if activeSet && c.Kind != model.Eq && r == 0 {
			continue // 不等式已满足，不在活动集内
		}
		if math.Abs(r) < 1e-12 {
			continue
		}
		// 投影范数只计内部变量；外部变量视为已知常数。
		norm := 0.0
		for _, t := range c.Terms {
			if !external[t.Var] {
				norm += t.Coef * t.Coef
			}
		}
		if norm < 1e-12 {
			continue
		}
		// Kaczmarz 投影：约束 a·x+c=0 的解是 x ← x − (a·x+c)/‖a‖² · a，
		// 即 λ=r/norm，内部变量 vals ← vals − λ·coef。
		lambda := r / norm
		for _, t := range c.Terms {
			if external[t.Var] {
				continue
			}
			l.Vals[t.Var] -= lambda * t.Coef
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
