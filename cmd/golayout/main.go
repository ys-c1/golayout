package main

import (
	"fmt"
	"os"

	"golayout/api"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: golayout solve|check")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "solve":
		solveCmd()
	case "check":
		checkCmd()
	default:
		fmt.Fprintln(os.Stderr, "usage: golayout solve|check")
		os.Exit(2)
	}
}

func solveCmd() {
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

// checkCmd 用二十条约束、五个框的示例演示检查器：
// 输出违反对、残差、涉及的约束编号，按"最该先修的排最前"排序。
func checkCmd() {
	l := api.NewLayout(5)
	l.Set(0, 10, 10, 100, 50)
	l.Set(1, 130, 10, 60, 40)  // w 应为 80
	l.Set(2, 10, 72, 60, 40)   //
	l.Set(3, 230, 10, 30, 50)  // x 应随 b1 实际宽为 210，w 应 >= 40
	l.Set(4, 0, 120, 250, 30)  // x 应 >= 10，w 应 <= 200

	// 框 i 的变量是 4i..4i+3（x,y,w,h）。
	cs := []api.Constraint{
		{Name: "b0.x=10", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: -10, Kind: api.Eq, Priority: 3},
		{Name: "b0.y=10", Terms: []api.Term{{Var: 1, Coef: 1}}, Constant: -10, Kind: api.Eq, Priority: 3},
		{Name: "b0.w=100", Terms: []api.Term{{Var: 2, Coef: 1}}, Constant: -100, Kind: api.Eq, Priority: 3},
		{Name: "b0.h=50", Terms: []api.Term{{Var: 3, Coef: 1}}, Constant: -50, Kind: api.Eq, Priority: 2},
		{Name: "b1 在 b0 右 20", Terms: []api.Term{{Var: 4, Coef: 1}, {Var: 0, Coef: -1}, {Var: 2, Coef: -1}}, Constant: -20, Kind: api.Eq, Priority: 2},
		{Name: "b1.w=80", Terms: []api.Term{{Var: 6, Coef: 1}}, Constant: -80, Kind: api.Eq, Priority: 2},
		{Name: "b1.y=b0.y", Terms: []api.Term{{Var: 5, Coef: 1}, {Var: 1, Coef: -1}}, Kind: api.Eq, Priority: 2},
		{Name: "b2.x=b0.x", Terms: []api.Term{{Var: 8, Coef: 1}, {Var: 0, Coef: -1}}, Kind: api.Eq, Priority: 2},
		{Name: "b2 在 b0 下 12", Terms: []api.Term{{Var: 9, Coef: 1}, {Var: 1, Coef: -1}, {Var: 3, Coef: -1}}, Constant: -12, Kind: api.Eq, Priority: 1},
		{Name: "b2.w=60", Terms: []api.Term{{Var: 10, Coef: 1}}, Constant: -60, Kind: api.Eq, Priority: 1},
		{Name: "b3 在 b1 右 20", Terms: []api.Term{{Var: 12, Coef: 1}, {Var: 4, Coef: -1}, {Var: 6, Coef: -1}}, Constant: -20, Kind: api.Eq, Priority: 1},
		{Name: "b3.y=b1.y", Terms: []api.Term{{Var: 13, Coef: 1}, {Var: 5, Coef: -1}}, Kind: api.Eq, Priority: 1},
		{Name: "b3.w>=40", Terms: []api.Term{{Var: 14, Coef: 1}}, Constant: -40, Kind: api.Ge, Priority: 2},
		{Name: "b3.w<=120", Terms: []api.Term{{Var: 14, Coef: 1}}, Constant: -120, Kind: api.Le, Priority: 2},
		{Name: "b4.x>=b0.x", Terms: []api.Term{{Var: 16, Coef: 1}, {Var: 0, Coef: -1}}, Kind: api.Ge, Priority: 1},
		{Name: "b4 在 b2 下", Terms: []api.Term{{Var: 17, Coef: 1}, {Var: 9, Coef: -1}, {Var: 11, Coef: -1}}, Kind: api.Ge, Priority: 1},
		{Name: "b4.w<=200", Terms: []api.Term{{Var: 18, Coef: 1}}, Constant: -200, Kind: api.Le, Priority: 3},
		{Name: "b1.h>=30", Terms: []api.Term{{Var: 7, Coef: 1}}, Constant: -30, Kind: api.Ge, Priority: 2},
		{Name: "b2.h<=80", Terms: []api.Term{{Var: 11, Coef: 1}}, Constant: -80, Kind: api.Le, Priority: 1},
		{Name: "b3.h=b0.h", Terms: []api.Term{{Var: 15, Coef: 1}, {Var: 3, Coef: -1}}, Kind: api.Eq, Priority: 1},
	}

	vs := api.Check(cs, l)
	api.SortByUrgency(vs, false)
	fmt.Printf("约束 %d 条，违反对 %d 组（按修复 urgency 降序）\n", len(cs), len(vs))
	fmt.Printf("%-4s %-8s %-12s %-24s %10s %4s %10s\n", "排名", "约束编号", "违反对", "约束名", "残差", "优先级", "分数")
	for i, v := range vs {
		pair := fmt.Sprintf("框%d~框%d", v.BoxA, v.BoxB)
		fmt.Printf("%-4d #%-7d %-12s %-24s %+10.4f %4d %10.4f\n",
			i+1, v.ConstraintID, pair, v.Name, v.Residual, v.Priority, v.Score)
	}
}
