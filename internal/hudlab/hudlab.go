// Package hudlab 在 golayout 求解器之上做 HUD 单行布局实测：
// 矩形相交判重叠、逐条删约束的贪心放弃集、全枚举最少放弃集。
package hudlab

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"

	"golayout/api"
)

// BoxSpec 是配表里的一个元素。
type BoxSpec struct {
	Name string  `json:"name"`
	W    float64 `json:"w"`
	PinX float64 `json:"pinX"`
}

// Config 是一套 HUD 配表。
type Config struct {
	Table         string    `json:"table"`
	Desc          string    `json:"desc"`
	WallWidth     float64   `json:"wallWidth"`
	Iters         int       `json:"iters"`
	Boxes         []BoxSpec `json:"boxes"`
	Gap           float64   `json:"gap"`
	CandidatePins []string  `json:"candidatePins"`
}

// LoadConfig 读配表。
func LoadConfig(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// NewConfig 用内存参数构造配表，供调参与测试使用。
func NewConfig(table, desc string, wallWidth, gap float64, iters int, boxes []BoxSpec, candidates []string) *Config {
	return &Config{
		Table: table, Desc: desc, WallWidth: wallWidth, Iters: iters,
		Boxes: boxes, Gap: gap, CandidatePins: candidates,
	}
}

// Rect 是一个元素落位后的矩形。
type Rect struct {
	Name       string
	X, Y, W, H float64
}

// Intersects 按矩形相交（交积严格为正）判重叠。
// 边与边恰好贴合（间距为 0）不算相交。
func Intersects(a, b Rect, eps float64) bool {
	ox := math.Min(a.X+a.W, b.X+b.W) - math.Max(a.X, b.X)
	oy := math.Min(a.Y+a.H, b.Y+b.H) - math.Max(a.Y, b.Y)
	return ox > eps && oy > eps
}

// Overlap 是一对相交元素。
type Overlap struct {
	A string
	B string
}

// pinConstraints 只构造可放弃的 pin 约束（x_i = pinX_i），
// 宽度、墙面、相邻间距这些不可放弃约束单独构造。
func (c *Config) pinConstraints() []api.Constraint {
	cs := make([]api.Constraint, 0, len(c.Boxes))
	for i, b := range c.Boxes {
		cs = append(cs, api.Constraint{
			Name:     "pin(" + b.Name + ")",
			Terms:    []api.Term{{Var: i * 4, Coef: 1}},
			Constant: -b.PinX,
			Kind:     api.Eq,
			Priority: 2,
		})
	}
	return cs
}

// fixedConstraints 是任何情况下都不放弃的约束。
func (c *Config) fixedConstraints() []api.Constraint {
	cs := make([]api.Constraint, 0, len(c.Boxes)*2+1)
	for i, b := range c.Boxes {
		// 宽度固定：w_i = W_i
		cs = append(cs, api.Constraint{
			Name:     "width(" + b.Name + ")",
			Terms:    []api.Term{{Var: i*4 + 2, Coef: 1}},
			Constant: -b.W,
			Kind:     api.Eq,
			Priority: 3,
		})
		// 高度固定为 40，全部对齐同一行 y=0
		cs = append(cs, api.Constraint{
			Name:     "height(" + b.Name + ")",
			Terms:    []api.Term{{Var: i*4 + 3, Coef: 1}},
			Constant: -40,
			Kind:     api.Eq,
			Priority: 3,
		})
		cs = append(cs, api.Constraint{
			Name:     "row(" + b.Name + ")",
			Terms:    []api.Term{{Var: i*4 + 1, Coef: 1}},
			Constant: 0,
			Kind:     api.Eq,
			Priority: 3,
		})
	}
	// 左墙：x_0 >= 0
	cs = append(cs, api.Constraint{
		Name:     "wallLeft",
		Terms:    []api.Term{{Var: 0, Coef: 1}},
		Constant: 0,
		Kind:     api.Ge,
		Priority: 1,
	})
	// 右墙：x_{n-1} + w_{n-1} <= wallWidth
	last := len(c.Boxes) - 1
	cs = append(cs, api.Constraint{
		Name:     "wallRight",
		Terms:    []api.Term{{Var: last * 4, Coef: 1}, {Var: last*4 + 2, Coef: 1}},
		Constant: -c.WallWidth,
		Kind:     api.Le,
		Priority: 1,
	})
	// 相邻间距：x_{i+1} - x_i - w_i >= gap
	for i := 0; i+1 < len(c.Boxes); i++ {
		cs = append(cs, api.Constraint{
			Name:     "gap(" + c.Boxes[i].Name + "," + c.Boxes[i+1].Name + ")",
			Terms:    []api.Term{{Var: (i + 1) * 4, Coef: 1}, {Var: i * 4, Coef: -1}, {Var: i*4 + 2, Coef: -1}},
			Constant: -c.Gap,
			Kind:     api.Ge,
			Priority: 1,
		})
	}
	return cs
}

func (c *Config) candidateIndex() map[string]int {
	m := make(map[string]int, len(c.Boxes))
	for i, b := range c.Boxes {
		m[b.Name] = i
	}
	return m
}

// Measure 在删掉 dropped 这些 pin 约束后跑求解器，返回落位矩形、相交对、最大残差。
func (c *Config) Measure(dropped map[string]bool) ([]Rect, []Overlap, float64) {
	pins := c.pinConstraints()
	cs := make([]api.Constraint, 0, len(pins)+len(c.Boxes)*3+2)
	cs = append(cs, c.fixedConstraints()...)
	for i, p := range pins {
		if !dropped[c.Boxes[i].Name] {
			cs = append(cs, p)
		}
	}
	l := api.NewLayout(len(c.Boxes))
	opt := api.Options{Iterations: c.Iters, Epsilon: 1e-9}
	res, _ := api.Solve(cs, l, opt) // 冲突时 err 非空，但布局仍有落位，照样量几何重叠

	rects := make([]Rect, len(c.Boxes))
	for i := range c.Boxes {
		x, y, w, h := l.Box(i)
		rects[i] = Rect{Name: c.Boxes[i].Name, X: x, Y: y, W: w, H: h}
	}
	var ov []Overlap = []Overlap{}
	const eps = 1e-7
	for i := 0; i < len(rects); i++ {
		for j := i + 1; j < len(rects); j++ {
			if Intersects(rects[i], rects[j], eps) {
				ov = append(ov, Overlap{A: rects[i].Name, B: rects[j].Name})
			}
		}
	}
	return rects, ov, res
}

// Feasible 是放弃集判定：删掉之后元素不再重叠。
// 注意只看矩形相交，不看残差是否为零（残差非零只说明“位置放不下”）。
func (c *Config) Feasible(dropped map[string]bool) bool {
	_, ov, _ := c.Measure(dropped)
	return len(ov) == 0
}

func namesToSet(names []string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

// Greedy 复现逐条删的做法：基线若已不重叠则无需放弃；否则按候选顺序
// 逐条尝试删除。删掉后仍重叠，说明单看当前状态它“没解决问题”，但已删的
// 不会回退；一旦不再重叠就停。中途被删、却不是最终可行所必需的约束构成多删。
func (c *Config) Greedy() []string {
	dropped := map[string]bool{}
	accepted := []string{}
	if c.Feasible(dropped) {
		return accepted
	}
	for _, name := range c.CandidatePins {
		dropped[name] = true
		accepted = append(accepted, name)
		if c.Feasible(dropped) {
			return accepted
		}
	}
	return accepted
}

// Exhaustive 全枚举候选 pin 的所有子集，返回：
// mins  —— 全部最少（基数最小）放弃集；
// minimals —— 全部极小（任意真子集删掉后仍重叠）放弃集。
func (c *Config) Exhaustive() (mins, minimals [][]string) {
	n := len(c.CandidatePins)
	type res struct {
		set     map[string]bool
		names   []string
		minimal bool
	}
	var all []res
	for mask := 0; mask < (1 << n); mask++ {
		set := map[string]bool{}
		var names []string
		for i := 0; i < n; i++ {
			if mask&(1<<i) != 0 {
				set[c.CandidatePins[i]] = true
				names = append(names, c.CandidatePins[i])
			}
		}
		if !c.Feasible(set) {
			continue
		}
		// 极小性：任意真子集都不可行（删掉后仍重叠）
		minimal := true
		sub := mask
		for sub != 0 {
			sub = (sub - 1) & mask // 枚举真子集
			subSet := map[string]bool{}
			for i := 0; i < n; i++ {
				if sub&(1<<i) != 0 {
					subSet[c.CandidatePins[i]] = true
				}
			}
			if c.Feasible(subSet) {
				minimal = false
				break
			}
		}
		all = append(all, res{set: set, names: names, minimal: minimal})
	}
	if len(all) == 0 {
		return nil, nil
	}
	sort.Slice(all, func(i, j int) bool { return len(all[i].names) < len(all[j].names) })
	minSize := len(all[0].names)
	for _, r := range all {
		if len(r.names) == minSize {
			mins = append(mins, append([]string(nil), r.names...))
		}
		if r.minimal {
			minimals = append(minimals, append([]string(nil), r.names...))
		}
	}
	sort.Slice(mins, func(i, j int) bool {
		return lessNames(mins[i], mins[j])
	})
	sort.Slice(minimals, func(i, j int) bool {
		if len(minimals[i]) != len(minimals[j]) {
			return len(minimals[i]) < len(minimals[j])
		}
		return lessNames(minimals[i], minimals[j])
	})
	return mins, minimals
}

func lessNames(a, b []string) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return len(a) < len(b)
}

// VerifyMinimal 复核一个放弃集是否满足“任意真子集删掉后元素仍重叠”。
// 返回第一个反例（可行的真子集），没有则返回 nil。
func (c *Config) VerifyMinimal(dropped []string) []string {
	n := len(dropped)
	for mask := 0; mask < (1 << n); mask++ {
		if mask == (1<<n)-1 {
			continue // 跳过全集本身
		}
		sub := map[string]bool{}
		var names []string
		for i := 0; i < n; i++ {
			if mask&(1<<i) != 0 {
				sub[dropped[i]] = true
				names = append(names, dropped[i])
			}
		}
		if c.Feasible(sub) {
			return names
		}
	}
	return nil
}

// GapViolation 点名一条“被违例但相邻矩形不相交”的间距约束，
// 用来证明残差非零（位置放不下）与矩形重叠是两回事。没有则返回空串。
func (c *Config) GapViolation(rects []Rect) string {
	for i := 0; i+1 < len(rects); i++ {
		a, b := rects[i], rects[i+1]
		if Intersects(a, b, 1e-7) {
			continue
		}
		actual := b.X - (a.X + a.W)
		if actual < c.Gap-1e-6 {
			return fmt.Sprintf("gap(%s,%s): 要求>=%g，实际=%g，矩形不相交",
				a.Name, b.Name, c.Gap, actual)
		}
	}
	return ""
}

// GreedyRedundant 给出贪心解里相对最少集多删的元素名：
// 贪心解中存在某个元素，删掉它（即不放弃该 pin）后整体仍可行。
func (c *Config) GreedyRedundant(greedy []string) []string {
	redundant := []string{}
	for _, name := range greedy {
		sub := map[string]bool{}
		for _, g := range greedy {
			if g != name {
				sub[g] = true
			}
		}
		if c.Feasible(sub) {
			redundant = append(redundant, name)
		}
	}
	return redundant
}
