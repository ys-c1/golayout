// collapse 的端到端核对：四组各 14 条约束、16 个变量的约束集，崩解簇数与人工观察一致。
package collapse_test

import (
	"testing"

	"golayout/internal/collapse"
	"golayout/internal/model"
	"golayout/internal/solve"
)

var boxNames = []string{"A", "B", "C", "D"}

const (
	ax, ay, aw, ah = 0, 1, 2, 3
	bx, by, bw, bh = 4, 5, 6, 7
	cx, cy, cw, ch = 8, 9, 10, 11
	dx, dy, dw, dh = 12, 13, 14, 15
)

func pin(v int, val float64) model.Term { return model.Term{Var: v, Coef: 1} }

func pinC(v int, val float64) model.Constraint {
	return model.Constraint{Terms: []model.Term{pin(v, val)}, Constant: -val, Kind: model.Eq, Priority: 2}
}

func hgap(xi, xj int, s float64) model.Constraint {
	return model.Constraint{Terms: []model.Term{{Var: xj, Coef: 1}, {Var: xi, Coef: -1}},
		Constant: -s, Kind: model.Ge, Priority: 1}
}

func vgap(yi, yj int, s float64) model.Constraint {
	return model.Constraint{Terms: []model.Term{{Var: yj, Coef: 1}, {Var: yi, Coef: -1}},
		Constant: -s, Kind: model.Ge, Priority: 1}
}

func eq(vi, vj int) model.Constraint {
	return model.Constraint{Terms: []model.Term{{Var: vi, Coef: 1}, {Var: vj, Coef: -1}},
		Kind: model.Eq, Priority: 1}
}

func pins() []model.Constraint {
	return []model.Constraint{
		pinC(aw, 120), pinC(bw, 120), pinC(cw, 120), pinC(dw, 120),
		pinC(ah, 40), pinC(bh, 40), pinC(ch, 40), pinC(dh, 40),
		pinC(ax, 0), pinC(ay, 0),
	}
}

func grid() *model.Layout {
	l := model.NewLayout(4)
	l.Set(0, 0, 0, 120, 40)
	l.Set(1, 128, 0, 120, 40)
	l.Set(2, 0, 48, 120, 40)
	l.Set(3, 128, 48, 120, 40)
	return l
}

func solve64(cs []model.Constraint, l *model.Layout) float64 {
	ps := solve.Priorities(cs)
	for k := 0; k < 64; k++ {
		for _, p := range ps {
			solve.Step(cs, l, p)
		}
	}
	return solve.MaxResidual(cs, l)
}

func TestFourSetReconciliation(t *testing.T) {
	cases := []struct {
		name         string
		low          []model.Constraint
		wantClusters int
		wantMembers  [][]string // 多判组也必须给出簇内元素名
		infeasible   bool
	}{
		{"S1-可行健康", []model.Constraint{hgap(ax, bx, 128), vgap(ay, cy, 48), hgap(cx, dx, 128), vgap(by, dy, 48)},
			0, nil, false},
		{"S2-单簇崩解", []model.Constraint{hgap(ax, bx, 128), vgap(ay, cy, 48), vgap(by, dy, 48), eq(by, dy)},
			1, [][]string{{"B", "D"}}, true},
		{"S3-双簇崩解", []model.Constraint{hgap(ax, bx, 128), eq(ax, bx), hgap(cx, dx, 128), eq(cx, dx)},
			2, [][]string{{"A", "B"}, {"C", "D"}}, true},
		{"S4-可行紧贴", []model.Constraint{hgap(ax, bx, 128), vgap(ay, cy, 48), hgap(cx, dx, 128),
			{Terms: []model.Term{{Var: dy, Coef: 1}}, Constant: -42, Kind: model.Eq, Priority: 1}},
			1, [][]string{{"B", "D"}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cs := append(pins(), tc.low...)
			if len(cs) != 14 || len(grid().Vals) != 16 {
				t.Fatalf("前提不成立: %d 条约束、%d 个变量", len(cs), len(grid().Vals))
			}
			l := grid()
			r := solve64(cs, l)
			if (r > 1e-6) != tc.infeasible {
				t.Fatalf("可行性判断不符: 残差=%v 预期无解=%v", r, tc.infeasible)
			}
			cl := collapse.Clusters(collapse.FromLayout(l, boxNames))
			if len(cl) != tc.wantClusters {
				t.Fatalf("簇数=%d want %d: %+v", len(cl), tc.wantClusters, cl)
			}
			for i, want := range tc.wantMembers {
				if len(cl[i].Names) != len(want) {
					t.Fatalf("簇%d 成员=%v want %v", i+1, cl[i].Names, want)
				}
				for j := range want {
					if cl[i].Names[j] != want[j] {
						t.Fatalf("簇%d 成员=%v want %v", i+1, cl[i].Names, want)
					}
				}
			}
		})
	}
}

func TestThresholdBoundary(t *testing.T) {
	// 间距恰好 4px 不判崩解（严格小于才算），3.99px 判崩解。
	mk := func(gap float64) []collapse.Rect {
		return []collapse.Rect{
			{Name: "A", X: 0, Y: 0, W: 10, H: 10},
			{Name: "B", X: 0, Y: 10 + gap, W: 10, H: 10},
		}
	}
	if cl := collapse.Clusters(mk(4.0)); len(cl) != 0 {
		t.Fatalf("4px 恰在阈值上，不应判崩解: %+v", cl)
	}
	if cl := collapse.Clusters(mk(3.99)); len(cl) != 1 {
		t.Fatalf("3.99px 低于阈值，应判 1 簇: %+v", cl)
	}
}
