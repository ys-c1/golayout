package main

import (
	"fmt"
	"os"

	"golayout/api"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: golayout solve | refactor")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "solve":
		runSolve()
	case "refactor":
		if err := runRefactor(); err != nil {
			fmt.Fprintln(os.Stderr, "refactor failed:", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintln(os.Stderr, "usage: golayout solve | refactor")
		os.Exit(2)
	}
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
