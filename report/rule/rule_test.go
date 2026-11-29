package rule

import (
	"math/big"
	"testing"

	"golayout/internal/model"
)

func eq(name string, varIdx int, c float64, p int) model.Constraint {
	return model.Constraint{
		Name:     name,
		Terms:    []model.Term{{Var: varIdx, Coef: 1}},
		Constant: c,
		Kind:     model.Eq,
		Priority: p,
	}
}

func ratFloat(r *big.Rat) float64 {
	f, _ := r.Float64()
	return f
}

// 三层冲突：高优先级应当满足，两条低优先级让步，且让步唯一。
func TestThreeTierConflictConcession(t *testing.T) {
	cs := []model.Constraint{
		eq("徽标.x=160", 0, -160, 3),
		eq("徽标.x=130", 0, -130, 2),
		eq("徽标.x=100", 0, -100, 1),
	}
	entries, x := Solve(cs, 1)

	want := []float64{0, 30, 60}
	for i, w := range want {
		if got := ratFloat(entries[i].Residual); got != w {
			t.Fatalf("%s 残差=%v, 期望 %v", entries[i].Name, got, w)
		}
	}
	if entries[1].Blocked != "徽标.x=160" || entries[2].Blocked != "徽标.x=160" {
		t.Fatalf("压住关系不对: %q, %q", entries[1].Blocked, entries[2].Blocked)
	}
	if got := ratFloat(x[0]); got != 160 {
		t.Fatalf("徽标应停在 x=160，实为 %v", got)
	}
}

// 同级约束交换加入顺序，让步方必须交换——证明顺序不固定则让步不唯一。
func TestSameTierOrderMatters(t *testing.T) {
	c1 := eq("距右=8", 0, -100, 2)
	c2 := eq("距右=32", 0, -124, 2)

	e1, _ := Solve([]model.Constraint{c1, c2}, 1)
	if ratFloat(e1[0].Residual) != 0 || ratFloat(e1[1].Residual) != -24 || e1[1].Blocked != "距右=8" {
		t.Fatalf("顺序1让步不对: %+v %+v", e1[0], e1[1])
	}

	e2, _ := Solve([]model.Constraint{c2, c1}, 1)
	if ratFloat(e2[0].Residual) != 0 || ratFloat(e2[1].Residual) != 24 || e2[1].Blocked != "距右=32" {
		t.Fatalf("顺序2让步不对: %+v %+v", e2[0], e2[1])
	}
}

// 可行布局：所有约束残差为 0，无压住关系。
func TestFeasibleChain(t *testing.T) {
	cs := []model.Constraint{
		eq("标签.x=24", 0, -24, 3),
		eq("标签.w=72", 2, -72, 3),
		{
			Name: "输入.x=标签右+16",
			Terms: []model.Term{
				{Var: 4, Coef: 1}, {Var: 2, Coef: -1}, {Var: 0, Coef: -1},
			},
			Constant: -112, Kind: model.Eq, Priority: 2,
		},
	}
	entries, x := Solve(cs, 2)
	for i, e := range entries {
		if e.Residual.Sign() != 0 || e.Blocked != "" {
			t.Fatalf("约束 %d 不应让步: %+v", i, e)
		}
	}
	if got := ratFloat(x[4]); got != 208 {
		t.Fatalf("输入框 x 应为 208（=24+72+112），实为 %v", got)
	}
}
