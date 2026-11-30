package main

import (
	"fmt"
	"os"

	"golayout/api"
	"golayout/internal/damage"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "solve":
		runSolve()
	case "verify":
		runVerify(os.Args[2:])
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: golayout solve | verify <replay.json>...")
	os.Exit(2)
}

func runSolve() {
	l := api.NewLayout(2)
	// 变量 0..3 是 A 的 x,y,w,h，4..7 是 B 的。
	cs := []api.Constraint{
		{Name: "A.x", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: -10, Kind: api.Eq, Priority: 2},
		{Name: "A.w", Terms: []api.Term{{Var: 2, Coef: 1}}, Constant: -40, Kind: api.Eq, Priority: 2},
		{Name: "B.x", Terms: []api.Term{{Var: 4, Coef: 1}, {Var: 0, Coef: -1}}, Constant: -60, Kind: api.Eq, Priority: 1},
		{Name: "B.w", Terms: []api.Term{{Var: 6, Coef: 1}, {Var: 2, Coef: -1}}, Constant: 0, Kind: api.Eq, Priority: 1},
	}
	opt := api.DefaultOptions()
	r, err := api.Solve(cs, l, opt)
	if err != nil {
		fmt.Fprintln(os.Stderr, "solve failed:", err)
		os.Exit(1)
	}
	fmt.Printf("residual=%.9f\n", r)
	for i := 0; i < 2; i++ {
		x, y, w, h := l.Box(i)
		fmt.Printf("box=%d x=%.3f y=%.3f w=%.3f h=%.3f\n", i, x, y, w, h)
	}
}

// runVerify 对录像分组逐个事件核对，打印每组缺失数与每条缺失明细。
func runVerify(paths []string) {
	if len(paths) == 0 {
		usage()
	}
	sumEvents, sumMarkers, sumValues := 0, 0, 0
	for _, p := range paths {
		gs, err := damage.LoadReplay(p)
		if err != nil {
			fmt.Fprintf(os.Stderr, "load %s: %v\n", p, err)
			os.Exit(1)
		}
		for _, g := range gs {
			r := damage.VerifyGroup(g)
			fmt.Printf("== L%d %s 事件=%d 缺失事件=%d 缺失标记=%d 数值偏差=%d\n",
				r.Level, r.Name, r.Events, r.MissingEvents, r.MissingMarkers, r.ValueMismatches)
			for _, row := range r.Rows {
				fmt.Printf("   %s 等级=L%d 合并条数=%d 应有=%v 实显=%v 缺失=%v 偏差=%d 相对偏差=%.2f\n",
					row.EventID, row.Level, row.MergedCount,
					labels(row.Expected), labels(row.Observed), labels(row.Missing),
					row.Deviation, row.RelDeviation)
			}
			sumEvents += r.MissingEvents
			sumMarkers += r.MissingMarkers
			sumValues += r.ValueMismatches
		}
	}
	fmt.Printf("合计 缺失事件=%d 缺失标记=%d 数值偏差=%d\n", sumEvents, sumMarkers, sumValues)
}

func labels(ms []damage.Marker) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.Label())
	}
	if len(out) == 0 {
		return []string{"∅"}
	}
	return out
}
