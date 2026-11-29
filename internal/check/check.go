// Package check 读布局与约束，输出违反对、残差与涉及的约束编号。
//
// 判定等价性（证明见 docs/checker.md）：约束被违反当且仅当
// solve.Residual 非零，因此本包对每条约束只求一次残差，
// 违反对集合直接由残差判零得到，不重复计算。
package check

import (
	"math"
	"sort"

	"golayout/internal/model"
	"golayout/internal/solve"
)

// Eps 是残差判零的容差。
const Eps = 1e-9

// Violation 是一条违反记录：违反对（涉及的两个框）、残差、约束编号。
type Violation struct {
	ConstraintID int     // 涉及的约束编号
	Name         string  // 约束名
	BoxA         int     // 违反对的一端；约束只涉一个框时 BoxA == BoxB
	BoxB         int     // 违反对的另一端
	Residual     float64 // 残差，符号即违反方向（docs/checker.md 推论 2）
	Priority     int     // 约束优先级
	Score        float64 // 排序分数，由 SortByUrgency 填写
}

// Violated 是违反的直接判定，不经过残差。
// 由 docs/checker.md 的命题，它等价于 solve.Residual(c, vals) != 0；
// 本函数仅供测试逐条核对这一等价性，检查器自身不用它。
func Violated(c model.Constraint, vals []float64) bool {
	s := c.Constant
	for _, t := range c.Terms {
		s += t.Coef * vals[t.Var]
	}
	switch c.Kind {
	case model.Eq:
		return s != 0
	case model.Le:
		return s > 0
	default:
		return s < 0
	}
}

// Check 对每条约束求一次残差，残差非零即违反，返回全部违反记录（未排序）。
func Check(cs []model.Constraint, l *model.Layout) []Violation {
	var out []Violation
	for i, c := range cs {
		r := solve.Residual(c, l.Vals)
		if math.Abs(r) <= Eps {
			continue
		}
		a, b := boxPair(c)
		out = append(out, Violation{
			ConstraintID: i,
			Name:         c.Name,
			BoxA:         a,
			BoxB:         b,
			Residual:     r,
			Priority:     c.Priority,
		})
	}
	return out
}

// boxPair 取约束项涉及的最小与最大框编号，构成违反对。
func boxPair(c model.Constraint) (int, int) {
	a, b := -1, -1
	for _, t := range c.Terms {
		box := t.Var / 4
		if a < 0 || box < a {
			a = box
		}
		if box > b {
			b = box
		}
	}
	return a, b
}

// SortByUrgency 按"最该先修的排最前"原地排序：分数是残差绝对值与优先级的
// 乘积，降序；同分按约束编号升序，保证输出确定。
//
// normalized 为 true 时用归一权重 score = |r|^α · p^β，
// α、β 把残差与优先级的数量级范围各自压到一位数（docs/checker.md 第 3 节）。
func SortByUrgency(vs []Violation, normalized bool) {
	rmax, pmax := 0.0, 0
	for _, v := range vs {
		if a := math.Abs(v.Residual); a > rmax {
			rmax = a
		}
		if v.Priority > pmax {
			pmax = v.Priority
		}
	}
	alpha, beta := 1.0, 1.0
	if normalized {
		alpha = logWeight(rmax)
		beta = logWeight(float64(pmax))
	}
	for i := range vs {
		vs[i].Score = math.Pow(math.Abs(vs[i].Residual), alpha) *
			math.Pow(float64(vs[i].Priority), beta)
	}
	sort.SliceStable(vs, func(i, j int) bool {
		if vs[i].Score != vs[j].Score {
			return vs[i].Score > vs[j].Score
		}
		return vs[i].ConstraintID < vs[j].ConstraintID
	})
}

// logWeight 把 [1, max] 的数量级范围归一到 10^1 以内。
func logWeight(max float64) float64 {
	if max <= 1 {
		return 1
	}
	return 1 / math.Log10(max)
}

// Misordered 逐条核对排序结果与人工标注：位置 i 上的约束编号不等于标注的
// 第 i 名即算错排，返回错排条数。
func Misordered(got []Violation, want []int) int {
	n := 0
	for i, id := range want {
		if i >= len(got) || got[i].ConstraintID != id {
			n++
		}
	}
	return n
}

// Order 返回排序后的约束编号序列，便于与人工标注对照。
func Order(vs []Violation) []int {
	out := make([]int, len(vs))
	for i, v := range vs {
		out[i] = v.ConstraintID
	}
	return out
}
