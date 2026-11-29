// 四套布局的让步实测：规则参考解（精确有理数）对比现网投影引擎。
package main

import (
	"fmt"
	"math"

	"golayout/api"
	"golayout/internal/model"
	"golayout/report/rule"
)

type suite struct {
	name   string
	levels int
	boxes  []string
	cs     []api.Constraint
}

func main() {
	suites := []suite{
		navSuite(),
		cardSuite(),
		formSuite(),
		badgeSuite(),
	}
	for _, s := range suites {
		runOne(s)
	}
	orderDemo()
}

func runOne(s suite) {
	count := len(s.boxes)
	csModel := toModel(s.cs)

	// 规则参考解。
	entries, rx := rule.Solve(csModel, count)

	// 现网引擎实测（从零布局起）：默认 64 轮 + 加深到 2048 轮。
	l := api.NewLayout(count)
	opt := api.DefaultOptions()
	maxr, err := api.Solve(s.cs, l, opt)

	lDeep := api.NewLayout(count)
	optDeep := opt
	optDeep.Iterations = 2048
	maxrDeep, errDeep := api.Solve(s.cs, lDeep, optDeep)

	fmt.Printf("================ %s（%d 层优先级，%d 个元素）================\n", s.name, s.levels, count)
	fmt.Println("元素:", join(s.boxes))
	fmt.Printf("%-16s %-4s %-12s %-14s %-12s %-12s %s\n", "约束", "优先级", "规则残差px", "规则被谁压住", "实测残差px", "加深后残差px", "判定")
	errMax := 0.0
	for i, c := range s.cs {
		meas := api.Residual(c, l)
		measDeep := api.Residual(c, lDeep)
		pred, _ := entries[i].Residual.Float64()
		blocked := entries[i].Blocked
		if blocked == "" {
			blocked = "—"
		}
		// 分配对错看加深后的稳态，排除 64 轮未收敛的干扰。
		diff := math.Abs(measDeep - pred)
		if diff > errMax {
			errMax = diff
		}
		verdict := "一致"
		if diff > 1e-4 {
			verdict = "分配错"
		}
		fmt.Printf("%-16s %-4d %-12.3f %-14s %-12.3f %-12.3f %s\n",
			c.Name, c.Priority, pred, blocked, meas, measDeep, verdict)
	}
	fmt.Printf("误差（加深后逐行残差最大偏差，一个数）= %.3f px\n", errMax)
	if err != nil {
		fmt.Printf("引擎默认64轮返回: %v（自报最大残差 %.6f）\n", err, maxr)
	}
	if errDeep != nil {
		fmt.Printf("引擎2048轮返回: %v（自报最大残差 %.6f）\n", errDeep, maxrDeep)
	} else {
		fmt.Printf("引擎2048轮返回: 收敛，最大残差 %.2e\n", maxrDeep)
	}
	fmt.Print("规则下元素最终位置: ")
	for i, name := range s.boxes {
		x := rx[i*4]
		w := rx[i*4+2]
		fx, _ := x.Float64()
		fw, _ := w.Float64()
		fmt.Printf("%s[x=%.1f,w=%.1f] ", name, fx, fw)
	}
	fmt.Println()
	fmt.Print("实测元素最终位置:   ")
	for i, name := range s.boxes {
		x, _, w, _ := lDeep.Box(i)
		fmt.Printf("%s[x=%.1f,w=%.1f] ", name, x, w)
	}
	fmt.Println()
	fmt.Println()
}

// orderDemo 证明同级加入顺序必须固定：交换同级两条约束的加入顺序，规则让步随之交换。
func orderDemo() {
	c1 := api.Constraint{Name: "徽标距右=8", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: -100, Kind: api.Eq, Priority: 2}
	c2 := api.Constraint{Name: "徽标距右=32", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: -124, Kind: api.Eq, Priority: 2}

	fmt.Println("================ 同级加入顺序敏感性演示（单元素徽标，两条同级等式）================")
	for _, pair := range [][]api.Constraint{{c1, c2}, {c2, c1}} {
		entries, _ := rule.Solve(toModel(pair), 1)
		fmt.Printf("加入顺序 [%s -> %s]:\n", pair[0].Name, pair[1].Name)
		for i, e := range entries {
			v, _ := e.Residual.Float64()
			blocked := e.Blocked
			if blocked == "" {
				blocked = "—（满足）"
			}
			fmt.Printf("  %s 残差=%.1fpx 被谁压住=%s\n", pair[i].Name, v, blocked)
		}
	}
}

func toModel(cs []api.Constraint) []model.Constraint {
	out := make([]model.Constraint, len(cs))
	for i, c := range cs {
		out[i] = model.Constraint{Name: c.Name, Terms: c.Terms, Constant: c.Constant, Kind: c.Kind, Priority: c.Priority}
	}
	return out
}

func join(ss []string) string {
	out := ""
	for i, s := range ss {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

// ---- 四套布局 ----

// L1 两层，可行：导航栏两元素的定位与宽度链。
func navSuite() suite {
	return suite{
		name:   "L1 导航栏（两层·可行）",
		levels: 2,
		boxes:  []string{"菜单按钮", "搜索框"},
		cs: []api.Constraint{
			{Name: "菜单.x=0", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: 0, Kind: api.Eq, Priority: 2},
			{Name: "菜单.w=48", Terms: []api.Term{{Var: 2, Coef: 1}}, Constant: -48, Kind: api.Eq, Priority: 2},
			{Name: "搜索.x=菜单+8", Terms: []api.Term{{Var: 4, Coef: 1}, {Var: 0, Coef: -1}}, Constant: -56, Kind: api.Eq, Priority: 1},
			{Name: "搜索.w=200", Terms: []api.Term{{Var: 6, Coef: 1}}, Constant: -200, Kind: api.Eq, Priority: 1},
		},
	}
}

// L2 两层，可行：卡片图文，含不等式间距约束。
func cardSuite() suite {
	return suite{
		name:   "L2 卡片图文（两层·可行）",
		levels: 2,
		boxes:  []string{"封面图", "标题文字"},
		cs: []api.Constraint{
			{Name: "封面.x=16", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: -16, Kind: api.Eq, Priority: 2},
			{Name: "封面.w=120", Terms: []api.Term{{Var: 2, Coef: 1}}, Constant: -120, Kind: api.Eq, Priority: 2},
			{Name: "标题.x≥封面右+12", Terms: []api.Term{{Var: 4, Coef: 1}, {Var: 2, Coef: -1}, {Var: 0, Coef: -1}}, Constant: -148, Kind: api.Ge, Priority: 1},
			{Name: "标题.w=180", Terms: []api.Term{{Var: 6, Coef: 1}}, Constant: -180, Kind: api.Eq, Priority: 1},
		},
	}
}

// L3 三层，可行：表单三段定位链。
func formSuite() suite {
	return suite{
		name:   "L3 表单三段（三层·可行）",
		levels: 3,
		boxes:  []string{"标签", "输入框", "帮助文字"},
		cs: []api.Constraint{
			{Name: "标签.x=24", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: -24, Kind: api.Eq, Priority: 3},
			{Name: "标签.w=72", Terms: []api.Term{{Var: 2, Coef: 1}}, Constant: -72, Kind: api.Eq, Priority: 3},
			{Name: "输入.x=标签右+16", Terms: []api.Term{{Var: 4, Coef: 1}, {Var: 2, Coef: -1}, {Var: 0, Coef: -1}}, Constant: -112, Kind: api.Eq, Priority: 2},
			{Name: "输入.w=240", Terms: []api.Term{{Var: 6, Coef: 1}}, Constant: -240, Kind: api.Eq, Priority: 2},
			{Name: "帮助.x=输入右+12", Terms: []api.Term{{Var: 8, Coef: 1}, {Var: 6, Coef: -1}, {Var: 4, Coef: -1}}, Constant: -364, Kind: api.Eq, Priority: 1},
			{Name: "帮助.w=96", Terms: []api.Term{{Var: 10, Coef: 1}}, Constant: -96, Kind: api.Eq, Priority: 1},
		},
	}
}

// L4 三层，冲突：徽标 x 被三层各要一个位置，只有最高优先级能满足。
func badgeSuite() suite {
	return suite{
		name:   "L4 徽标定位（三层·冲突）",
		levels: 3,
		boxes:  []string{"徽标"},
		cs: []api.Constraint{
			{Name: "徽标.x=160", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: -160, Kind: api.Eq, Priority: 3},
			{Name: "徽标.x=130", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: -130, Kind: api.Eq, Priority: 2},
			{Name: "徽标.x=100", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: -100, Kind: api.Eq, Priority: 1},
		},
	}
}
