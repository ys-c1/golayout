// bench 用真实的 api.Solve 标定"单次补算（一次完整布局重算）"的耗时。
//
// 场景：HUD 面板里有 bars 个血条，每个血条含背景框、填充框、数值文字框，
// 外加面板级对齐/间距/等宽约束。约束规模随血条数线性增长。
// 迭代次数单独扫，模拟不同求解精度预算下的补算成本。
package main

import (
	"fmt"
	"time"

	"golayout/api"
)

// build 构造 HUD 布局约束。每个血条占 3 个框（背景、填充、文字），每框 4 个变量。
func build(bars int) ([]api.Constraint, *api.Layout) {
	boxes := bars*3 + 1
	l := api.NewLayout(boxes)
	cs := make([]api.Constraint, 0, bars*8+4)

	cs = append(cs,
		api.Constraint{Name: "panel.x", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: -8, Kind: api.Eq, Priority: 2},
		api.Constraint{Name: "panel.w", Terms: []api.Term{{Var: 2, Coef: 1}}, Constant: -220, Kind: api.Le, Priority: 2},
	)

	for b := 0; b < bars; b++ {
		bg := 1 + b*3
		fill := bg + 1
		txt := bg + 2
		cs = append(cs,
			api.Constraint{Name: fmt.Sprintf("bg%d.x", b), Terms: []api.Term{{Var: bg * 4, Coef: 1}}, Constant: -12, Kind: api.Eq, Priority: 2},
			api.Constraint{Name: fmt.Sprintf("bg%d.h", b), Terms: []api.Term{{Var: bg*4 + 3, Coef: 1}}, Constant: -14, Kind: api.Eq, Priority: 2},
			api.Constraint{Name: fmt.Sprintf("bg%d.w", b), Terms: []api.Term{{Var: bg*4 + 2, Coef: 1}}, Constant: -200, Kind: api.Eq, Priority: 1},
			api.Constraint{Name: fmt.Sprintf("fill%d.x", b), Terms: []api.Term{{Var: fill * 4, Coef: 1}, {Var: bg * 4, Coef: -1}}, Constant: -2, Kind: api.Ge, Priority: 1},
			api.Constraint{Name: fmt.Sprintf("fill%d.w<=bg", b), Terms: []api.Term{{Var: fill*4 + 2, Coef: 1}, {Var: bg*4 + 2, Coef: -1}}, Constant: 0, Kind: api.Le, Priority: 1},
			api.Constraint{Name: fmt.Sprintf("txt%d.right", b), Terms: []api.Term{{Var: txt*4 + 0, Coef: 1}, {Var: txt*4 + 2, Coef: 1}, {Var: bg*4 + 0, Coef: -1}, {Var: bg*4 + 2, Coef: -1}}, Constant: 0, Kind: api.Eq, Priority: 1},
		)
		if b > 0 {
			prev := 1 + (b-1)*3
			cs = append(cs, api.Constraint{
				Name:     fmt.Sprintf("stack%d", b),
				Terms:    []api.Term{{Var: bg * 4, Coef: 1}, {Var: prev * 4, Coef: -1}, {Var: prev*4 + 3, Coef: -1}},
				Constant: -6,
				Kind:     api.Eq,
				Priority: 1,
			})
		}
	}
	return cs, l
}

func main() {
	fmt.Println("bars constraints iterations perSolve(ms) frames@60fps")
	for _, bars := range []int{16, 32, 64, 96} {
		cs, l0 := build(bars)
		for _, iters := range []int{64, 256, 1024} {
			opt := api.Options{Iterations: iters, Epsilon: 1e-6}
			_, _ = api.Solve(cs, api.NewLayout(l0.Count), opt) // 预热
			reps := 300
			if iters >= 1024 {
				reps = 100
			}
			start := time.Now()
			for k := 0; k < reps; k++ {
				_, _ = api.Solve(cs, api.NewLayout(l0.Count), opt)
			}
			per := time.Since(start) / time.Duration(reps)
			frames := float64(per) / float64(time.Second/60)
			fmt.Printf("%d %d %d %.4f %.3f\n", bars, len(cs), iters, float64(per.Microseconds())/1000.0, frames)
		}
	}
}
