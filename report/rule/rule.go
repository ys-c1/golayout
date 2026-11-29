// Package rule 按既定牺牲规则给出唯一让步分配，全程用精确有理数。
//
// 规则：按优先级降序满足；同一优先级按加入顺序逐条处理。
// 处理一条约束时，在"此前已精确满足的约束张成的仿射子空间"内做最小欧氏投影：
//   - 投影后残差恰为 0：约束加入子空间；
//   - 投影后残差仍非 0：约束与已满足的高优先级（或同级先加入）约束冲突，
//     它就是让步方，残差被固定，且不能把子空间改松。
package rule

import (
	"math/big"

	"golayout/internal/model"
)

// Entry 是一条约束按规则得到的让步结果。
type Entry struct {
	Name     string
	Priority int
	Residual *big.Rat // 最终残差（带符号）
	Blocked  string   // 直接压住它的约束名；空串表示精确满足
}

type basisRow struct {
	q       []*big.Rat // 归一化正交基向量
	source  int        // 对应约束在 cs 中的下标
}

// Solve 按规则求解，返回每条约束（按 cs 原下标）的让步条目与最终布局。
func Solve(cs []model.Constraint, count int) ([]Entry, []*big.Rat) {
	n := count * 4
	x := make([]*big.Rat, n) // 当前点，初始为原点
	for i := range x {
		x[i] = new(big.Rat)
	}
	basis := make([]basisRow, 0, len(cs))
	entries := make([]Entry, len(cs))

	for _, idx := range sortedIndices(cs) {
		c := cs[idx]
		a := ratVec(n)
		for _, t := range c.Terms {
			a[t.Var].SetFloat64(t.Coef)
		}

		r := residual(c, x)
		e := Entry{Name: c.Name, Priority: c.Priority, Residual: new(big.Rat)}

		if c.Kind != model.Eq && !violated(c.Kind, r) {
			// 不等式当前已满足，不消耗子空间自由度。
			e.Residual.Set(r)
			entries[idx] = e
			continue
		}

		// Gram–Schmidt：orth = a - Σ(qk·a)qk，同时记录分解系数。
		orth := cloneRatVec(a)
		coef := map[int]*big.Rat{}
		for _, br := range basis {
			f := dotRat(br.q, orth)
			if f.Sign() != 0 {
				coef[br.source] = f
			}
			for i := range orth {
				orth[i].Sub(orth[i], new(big.Rat).Mul(f, br.q[i]))
			}
		}
		norm := dotRat(orth, orth)

		if norm.Sign() == 0 {
			// 法向完全落在已有约束空间内：冲突，残差无法消除，本约束让步。
			// 直接压住它的是分解系数绝对值最大的那条已满足约束。
			e.Residual.Set(r)
			e.Blocked = strongestBlocker(coef, cs)
			entries[idx] = e
			continue
		}

		// 可独立满足：把 x 沿 orth 推到该约束超平面上，再归一化入基。
		delta := new(big.Rat).Quo(new(big.Rat).Neg(r), norm)
		for i := range x {
			x[i].Add(x[i], new(big.Rat).Mul(delta, orth[i]))
		}
		inv := new(big.Rat).Quo(big.NewRat(1, 1), norm)
		for i := range orth {
			orth[i].Mul(orth[i], inv)
		}
		basis = append(basis, basisRow{q: orth, source: idx})
		e.Residual.Set(residual(c, x))
		entries[idx] = e
	}
	return entries, x
}

func strongestBlocker(coef map[int]*big.Rat, cs []model.Constraint) string {
	best := -1
	bestAbs := big.NewRat(-1, 1)
	for src, f := range coef {
		if ad := new(big.Rat).Abs(f); ad.Cmp(bestAbs) > 0 {
			bestAbs = ad
			best = src
		}
	}
	if best < 0 {
		return ""
	}
	return cs[best].Name
}

func sortedIndices(cs []model.Constraint) []int {
	idx := make([]int, len(cs))
	for i := range idx {
		idx[i] = i
	}
	// 稳定插入排序：优先级降序，同级保持原下标（即加入顺序）。
	for i := 1; i < len(idx); i++ {
		for j := i; j > 0; j-- {
			if cs[idx[j]].Priority > cs[idx[j-1]].Priority {
				idx[j], idx[j-1] = idx[j-1], idx[j]
			} else {
				break
			}
		}
	}
	return idx
}

func residual(c model.Constraint, x []*big.Rat) *big.Rat {
	s := new(big.Rat).SetFloat64(c.Constant)
	for _, t := range c.Terms {
		s.Add(s, new(big.Rat).Mul(new(big.Rat).SetFloat64(t.Coef), x[t.Var]))
	}
	return s
}

func violated(k model.Kind, r *big.Rat) bool {
	if k == model.Le {
		return r.Sign() > 0
	}
	return r.Sign() < 0 // Ge
}

func ratVec(n int) []*big.Rat {
	v := make([]*big.Rat, n)
	for i := range v {
		v[i] = new(big.Rat)
	}
	return v
}

func dotRat(u, v []*big.Rat) *big.Rat {
	s := new(big.Rat)
	for i := range u {
		s.Add(s, new(big.Rat).Mul(u[i], v[i]))
	}
	return s
}

func cloneRatVec(v []*big.Rat) []*big.Rat {
	out := make([]*big.Rat, len(v))
	for i := range v {
		out[i] = new(big.Rat).Set(v[i])
	}
	return out
}
