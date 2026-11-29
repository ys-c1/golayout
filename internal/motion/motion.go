// Package motion 在投影求解器之上计算 HUD 元素的可动区间，并做像素级拖拽实测。
//
// 区间定义：固定其余变量，仅沿某条轴移动一个变量，所有已满足约束仍然满足的
// 位移集合。每条线性约束在该轴上切出一条半直线（不等式）或一个点（等式），
// 可行区间就是这些切痕的交：下界取所有下界的最大值（最近的那条），
// 上界取所有上界的最小值。
package motion

import (
	"fmt"
	"math"

	"golayout/internal/model"
)

// FeasTol 是判定约束是否满足的残差容差。
const FeasTol = 1e-8

// Interval 是单个变量在当前解处的可动区间，坐标与位移均以像素计。
type Interval struct {
	Var int
	// Lo、Hi 是绝对坐标端点；LoOff、HiOff 是相对当前解的位移（LoOff<=0<=HiOff）。
	Lo, Hi         float64
	LoOff, HiOff   float64
	LoName, HiName string // 夹住两端的约束名；无约束一侧记“（无约束）”
}

// Width 返回区间宽度。
func (in Interval) Width() float64 { return in.Hi - in.Lo }

// raw 求约束表达式 s = Constant + Σ coef·var 的原值（不按 Kind 截零）。
func raw(c model.Constraint, vals []float64) float64 {
	s := c.Constant
	for _, t := range c.Terms {
		s += t.Coef * vals[t.Var]
	}
	return s
}

// feasible 按约束类型判断原值 s 是否可行。
func feasible(c model.Constraint, s float64) bool {
	switch c.Kind {
	case model.Eq:
		return math.Abs(s) <= FeasTol
	case model.Le:
		return s <= FeasTol
	default: // Ge
		return s >= -FeasTol
	}
}

// Analytic 用解析法求变量 k 的可动区间。
//
// 对每条含 k 的约束，设其在当前解处原值为 s0、k 的系数合计为 a，
// 则沿位移 d 后原值为 s0+a·d，恰好满足处 d0=-s0/a：
//   - Eq：d 必须等于 d0，同时压住上下两端；
//   - Le（s0+a·d<=0）：a>0 时 d<=d0 给上界，a<0 时 d>=d0 给下界；
//   - Ge（s0+a·d>=0）：a>0 时 d>=d0 给下界，a<0 时 d<=d0 给上界。
//
// 不含 k 的约束在移动中残差不变，只需确认当前解满足它。
func Analytic(cs []model.Constraint, vals []float64, k int) (Interval, error) {
	v0 := vals[k]
	in := Interval{
		Var:    k,
		Lo:     math.Inf(-1),
		Hi:     math.Inf(1),
		LoOff:  math.Inf(-1),
		HiOff:  math.Inf(1),
		LoName: "（无约束）",
		HiName: "（无约束）",
	}
	for _, c := range cs {
		a := 0.0
		for _, t := range c.Terms {
			if t.Var == k {
				a += t.Coef
			}
		}
		s0 := raw(c, vals)
		if a == 0 {
			// 与该变量无关：移动不会改变它，当前不满足则基点不可行。
			if !feasible(c, s0) {
				return Interval{}, fmt.Errorf("基点违反约束 %s: 残差=%v", c.Name, s0)
			}
			continue
		}
		if !feasible(c, s0) {
			return Interval{}, fmt.Errorf("基点违反约束 %s: 残差=%v", c.Name, s0)
		}
		d0 := -s0 / a // 沿该约束恰好满足时的位移
		switch c.Kind {
		case model.Eq:
			// 等式把变量钉在唯一点，上下界同点同名。
			if d0 > in.LoOff {
				in.LoOff, in.LoName = d0, c.Name
			}
			if d0 < in.HiOff {
				in.HiOff, in.HiName = d0, c.Name
			}
		case model.Le:
			if a > 0 { // d <= d0，上界
				if d0 < in.HiOff {
					in.HiOff, in.HiName = d0, c.Name
				}
			} else { // a<0，d >= d0，下界
				if d0 > in.LoOff {
					in.LoOff, in.LoName = d0, c.Name
				}
			}
		default: // Ge
			if a > 0 { // d >= d0，下界
				if d0 > in.LoOff {
					in.LoOff, in.LoName = d0, c.Name
				}
			} else { // a<0，d <= d0，上界
				if d0 < in.HiOff {
					in.HiOff, in.HiName = d0, c.Name
				}
			}
		}
	}
	// 区间必须夹住当前解：LoOff<=0<=HiOff。
	if in.LoOff > FeasTol || in.HiOff < -FeasTol {
		return Interval{}, fmt.Errorf("区间未夹住当前解: loOff=%v hiOff=%v", in.LoOff, in.HiOff)
	}
	in.Lo, in.Hi = v0+in.LoOff, v0+in.HiOff
	return in, nil
}

// Drag 模拟实测拖拽：其余变量冻结在解上，以 1 像素为步长向两侧行走，
// 返回负向、正向最多能走到的整数像素数（首个违反约束的位置之前）。
func Drag(cs []model.Constraint, vals []float64, k int) (neg, pos int) {
	v0 := vals[k]
	work := make([]float64, len(vals))
	accept := func(d int) bool {
		copy(work, vals)
		work[k] = v0 + float64(d)
		for _, c := range cs {
			if !feasible(c, raw(c, work)) {
				return false
			}
		}
		return true
	}
	const cap = 10000 // 无界保护：本仓配表所有轴两侧都有约束，正常不会触顶
	for pos < cap && accept(pos+1) {
		pos++
	}
	for neg < cap && accept(-(neg + 1)) {
		neg++
	}
	return neg, pos
}
