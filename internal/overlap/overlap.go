// Package overlap 区分两种成因不同的元素重叠：
// A-冲突类：宽度约束单独可解（宽度和放得进容器），重叠来自位置约束互相冲突；
// B-超宽类：宽度约束单独就无解（宽度和超过容器），任何排法都必然重叠，改位置约束消不掉。
package overlap

import (
	"encoding/json"
	"math"
	"os"

	"golayout/api"
	"golayout/internal/model"
)

// 几何/残差容差，单位像素。
const eps = 1e-6

// Class 是重叠成因分类。
type Class string

const (
	NoOverlap Class = "无重叠"
	Conflict  Class = "A-冲突类" // 宽度放得下，位置约束冲突
	Overwidth Class = "B-超宽类" // 宽度和超过容器，必然重叠
)

// Case 是一套配表的紧凑描述，约束由 BuildConstraints 展开。
type Case struct {
	ID            string  `json:"id"`
	Title         string  `json:"title"`
	ContainerW    float64 `json:"container_w"`
	Gap           float64 `json:"gap"`
	Chain         bool    `json:"chain"`          // 相邻不重叠约束 x_{i+1} >= x_i + w_i + gap
	ChainPriority int     `json:"chain_priority"` // 链式/右边界/左边界约束优先级，默认 1
	RightBound    bool    `json:"right_bound"`    // 右边界 x_{n-1}+w_{n-1} <= 容器宽
	Boxes         []Box   `json:"boxes"`
	Extra         []RawC  `json:"extra"`
}

// Box 给出第 i 个元素的固定宽度与初始 x 锚点。
type Box struct {
	X float64 `json:"x"`
	W float64 `json:"w"`
}

// RawC 是用 box/field 书写的原始约束，field ∈ x|y|w|h。
type RawC struct {
	Name     string    `json:"name"`
	Kind     string    `json:"kind"` // eq|le|ge
	Priority int       `json:"priority"`
	Constant float64   `json:"constant"`
	Terms    []RawTerm `json:"terms"`
}

// RawTerm 是 RawC 中的一项。
type RawTerm struct {
	Box   int     `json:"box"`
	Field string  `json:"field"`
	Coef  float64 `json:"coef"`
}

// LoadCase 从 JSON 读一套配表。
func LoadCase(path string) (*Case, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Case
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func fieldIndex(f string) int {
	switch f {
	case "x":
		return 0
	case "y":
		return 1
	case "w":
		return 2
	case "h":
		return 3
	default:
		panic("未知字段: " + f)
	}
}

func kindOf(s string) model.Kind {
	switch s {
	case "eq":
		return model.Eq
	case "le":
		return model.Le
	case "ge":
		return model.Ge
	default:
		panic("未知约束类型: " + s)
	}
}

// BuildConstraints 把配表展开成求解器约束。
// 变量编号：第 i 个框的 x,y,w,h 依次为 4i..4i+3。
func BuildConstraints(c *Case) []api.Constraint {
	n := len(c.Boxes)
	chainP := c.ChainPriority
	if chainP == 0 {
		chainP = 1
	}
	cs := make([]api.Constraint, 0, n*3+len(c.Extra)+2)
	for i, b := range c.Boxes {
		wv := 4*i + 2
		xv := 4 * i
		// 固定宽度（宽度约束）。
		cs = append(cs, api.Constraint{
			Name:     c.ID + ".w" + itoa(i),
			Terms:    []api.Term{{Var: wv, Coef: 1}},
			Constant: -b.W,
			Kind:     api.Eq,
			Priority: 2,
		})
		// 左锚点（位置约束）。
		cs = append(cs, api.Constraint{
			Name:     c.ID + ".x" + itoa(i),
			Terms:    []api.Term{{Var: xv, Coef: 1}},
			Constant: -b.X,
			Kind:     api.Eq,
			Priority: 1,
		})
	}
	// 左容器边界 x0 >= 0。
	cs = append(cs, api.Constraint{
		Name:     c.ID + ".left",
		Terms:    []api.Term{{Var: 0, Coef: 1}},
		Kind:     api.Ge,
		Priority: chainP,
	})
	if c.Chain {
		for i := 0; i+1 < n; i++ {
			// x_{i+1} - x_i >= w_i + gap
			cs = append(cs, api.Constraint{
				Name: c.ID + ".chain" + itoa(i),
				Terms: []api.Term{
					{Var: 4*(i+1) + 0, Coef: 1},
					{Var: 4*i + 0, Coef: -1},
					{Var: 4*i + 2, Coef: -1},
				},
				Constant: -c.Gap,
				Kind:     api.Ge,
				Priority: chainP,
			})
		}
	}
	if c.RightBound {
		last := n - 1
		cs = append(cs, api.Constraint{
			Name: c.ID + ".right",
			Terms: []api.Term{
				{Var: 4*last + 0, Coef: 1},
				{Var: 4*last + 2, Coef: 1},
			},
			Constant: -c.ContainerW,
			Kind:     api.Le,
			Priority: chainP,
		})
	}
	for _, rc := range c.Extra {
		terms := make([]api.Term, 0, len(rc.Terms))
		for _, rt := range rc.Terms {
			terms = append(terms, api.Term{
				Var:  4*rt.Box + fieldIndex(rt.Field),
				Coef: rt.Coef,
			})
		}
		cs = append(cs, api.Constraint{
			Name:     rc.Name,
			Terms:    terms,
			Constant: rc.Constant,
			Kind:     kindOf(rc.Kind),
			Priority: rc.Priority,
		})
	}
	return cs
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b [8]byte
	k := len(b)
	for i > 0 {
		k--
		b[k] = byte('0' + i%10)
		i /= 10
	}
	return string(b[k:])
}

// isWidthVar 判断变量是否为某个框的宽度变量。
func isWidthVar(v, n int) bool {
	return v >= 0 && v < 4*n && v%4 == 2
}

// WidthSubsystem 只保留宽度约束：所有项都只引用宽度变量的约束。
func WidthSubsystem(cs []api.Constraint, n int) []api.Constraint {
	out := make([]api.Constraint, 0, len(cs))
	for _, c := range cs {
		ok := true
		for _, t := range c.Terms {
			if !isWidthVar(t.Var, n) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, c)
		}
	}
	return out
}

// WidthOnlySolve 把宽度约束单独拿出来解一次，并补上容器耦合
// sum(w_i) <= containerW。返回残差、求解后的宽度。
// 注意：子系统不可解时投影迭代会把宽度投影缩水，名义宽度和要从配表取，
// 不能用求解后的值——残差非零本身才是“无解”的信号。
func WidthOnlySolve(cs []api.Constraint, n int, containerW float64, opt api.Options) (resid float64, widths []float64) {
	sub := WidthSubsystem(cs, n)
	terms := make([]api.Term, 0, n)
	for i := 0; i < n; i++ {
		terms = append(terms, api.Term{Var: 4*i + 2, Coef: 1})
	}
	sub = append(sub, api.Constraint{
		Name:     "容器耦合:sum(w)<=W",
		Terms:    terms,
		Constant: -containerW,
		Kind:     api.Le,
		Priority: 2,
	})
	l := api.NewLayout(n)
	resid, _ = api.Solve(sub, l, opt)
	widths = make([]float64, n)
	for i := 0; i < n; i++ {
		_, _, w, _ := l.Box(i)
		widths[i] = w
	}
	return resid, widths
}

// NominalWidthSum 返回配表声明的名义宽度和（像素）。
func NominalWidthSum(c *Case) float64 {
	s := 0.0
	for _, b := range c.Boxes {
		s += b.W
	}
	return s
}

// PairOverlap 是一对实测重叠。
type PairOverlap struct {
	I  int     `json:"i"`
	J  int     `json:"j"`
	Px float64 `json:"overlap_px"`
}

// MeasureOverlap 在求解后的几何上实测重叠（同行一维，宽度以像素计）。
func MeasureOverlap(l *api.Layout) ([]PairOverlap, float64) {
	n := l.Count
	pairs := make([]PairOverlap, 0, n)
	total := 0.0
	for i := 0; i < n; i++ {
		xi, _, wi, _ := l.Box(i)
		for j := i + 1; j < n; j++ {
			xj, _, wj, _ := l.Box(j)
			ov := math.Min(xi+wi, xj+wj) - math.Max(xi, xj)
			if ov > eps {
				pairs = append(pairs, PairOverlap{I: i, J: j, Px: ov})
				total += ov
			}
		}
	}
	return pairs, total
}

// PackedOverlap 在名义固定宽度下做最省空间的入容器排布，实测重叠量。
// 规则：x_0=0；x_i = min(自然左贴边位置, 容器右缘-w_i)，即不允许伸出右缘，
// 越界的部分折回与前一个元素重叠。这是任何入容器排布的重叠下限，
// 超宽时总量恰好等于 max(0, 名义宽度和-容器宽)，与求解器投影缩水无关。
func PackedOverlap(c *Case) ([]PairOverlap, float64) {
	type span struct{ l, r float64 }
	spans := make([]span, len(c.Boxes))
	cursor := 0.0
	for i, b := range c.Boxes {
		x := cursor
		if right := x + b.W; right > c.ContainerW {
			x = c.ContainerW - b.W // 不允许伸出右缘，折回
		}
		spans[i] = span{x, x + b.W}
		cursor = x + b.W
	}
	pairs := make([]PairOverlap, 0, len(c.Boxes))
	total := 0.0
	for i := range spans {
		for j := i + 1; j < len(spans); j++ {
			ov := math.Min(spans[i].r, spans[j].r) - math.Max(spans[i].l, spans[j].l)
			if ov > eps {
				pairs = append(pairs, PairOverlap{I: i, J: j, Px: ov})
				total += ov
			}
		}
	}
	return pairs, total
}

// Result 是一套配表的判定结果。
type Result struct {
	ID           string        `json:"id"`
	Class        Class         `json:"class"`
	ContainerW   float64       `json:"container_w_px"`
	NominalWidth float64       `json:"nominal_width_sum_px"` // 配表声明的名义宽度和（超宽量以此为准）
	SolvedWidth  float64       `json:"solved_width_sum_px"`  // 宽度子系统求解后的实际宽度和（不可解时会被投影缩水）
	Excess       float64       `json:"excess_px"`            // 超宽量 max(0, 名义宽度和-容器宽)，也是理论最小重叠量
	WidthResid   float64       `json:"width_subsystem_residual"`
	FullResid    float64       `json:"full_residual"`
	OverlapPairs int           `json:"overlap_pair_count"`
	OverlapPx    float64       `json:"solver_overlap_px"`
	PackedPx     float64       `json:"packed_overlap_lower_bound_px"` // 名义宽度入容器排布的重叠量（理论下限）
	Widths       []float64     `json:"solved_widths_px"`
	Pairs        []PairOverlap `json:"overlap_pairs"`
}

// Classify 执行两段判定：先解宽度子系统，再解全约束并实测几何。
func Classify(c *Case, opt api.Options) Result {
	n := len(c.Boxes)
	cs := BuildConstraints(c)

	wres, widths := WidthOnlySolve(cs, n, c.ContainerW, opt)
	solvedSum := 0.0
	for _, w := range widths {
		solvedSum += w
	}
	nominal := NominalWidthSum(c)

	l := api.NewLayout(n)
	fres, _ := api.Solve(cs, l, opt)
	pairs, overlapPx := MeasureOverlap(l)
	_, packedPx := PackedOverlap(c)

	r := Result{
		ID:           c.ID,
		ContainerW:   c.ContainerW,
		NominalWidth: nominal,
		SolvedWidth:  solvedSum,
		Excess:       math.Max(0, nominal-c.ContainerW),
		WidthResid:   wres,
		FullResid:    fres,
		OverlapPairs: len(pairs),
		OverlapPx:    overlapPx,
		PackedPx:     packedPx,
		Widths:       widths,
		Pairs:        pairs,
	}
	switch {
	case wres > opt.Epsilon:
		r.Class = Overwidth // 宽度单独就无解，位置约束怎么改都白搭
	case fres > opt.Epsilon || len(pairs) > 0:
		r.Class = Conflict // 宽度放得下，是位置约束在打架/缺位
	default:
		r.Class = NoOverlap
	}
	return r
}
