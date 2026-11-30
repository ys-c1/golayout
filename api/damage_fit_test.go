package api

import (
	"testing"

	"golayout/internal/damage"
)

// TestOverflowFallbackViaSolver 用现有约束求解器判断内联宽是否超框：
// 把“数字框宽 ≥ 合并数字内联宽”建成 Ge 约束，与框宽固定约束冲突即触发角标降级。
func TestOverflowFallbackViaSolver(t *testing.T) {
	const boxW = 90.0
	mt := damage.Metrics{DigitW: 10, MarkW: 12, GapW: 3, BoxW: boxW, BadgeW: 8, BadgeCap: 2}
	hits := []damage.Hit{
		{Value: 500, Marker: 1},
		{Value: 200, Marker: 2},
		{Value: 200, Marker: 3},
		{Value: 100, Marker: 4},
	}
	m := damage.Merge(hits)
	w := damage.InlineWidth(m, mt) // 40 + 4*15 = 100

	l := NewLayout(1)
	// 变量 2 是框宽：固定为 boxW，同时要求它至少容纳合并宽 w（var2 - w ≥ 0）。
	// w > boxW 时 Eq 与 Ge 不可同时满足，求解器报 ErrConflict（投影停在 w，残差 w-boxW）。
	cs := []Constraint{
		{Name: "boxW=90", Terms: []Term{{Var: 2, Coef: 1}}, Constant: -boxW, Kind: Eq, Priority: 2},
		{Name: "boxFitsMergedWidth", Terms: []Term{{Var: 2, Coef: 1}}, Constant: -w, Kind: Ge, Priority: 2},
	}
	_, err := Solve(cs, l, DefaultOptions())

	fit := damage.LayoutFit(m, mt)
	if err == nil {
		// 100 ≤ 90 不可满足，求解器必须报冲突。
		t.Fatal("内联宽 100 > 框宽 90，求解器应报冲突")
	}
	if fit.Mode != damage.Badge || !fit.FellBack {
		t.Fatalf("超框冲突后应降级角标，实为 %+v", fit)
	}
	if len(fit.Badges) != mt.BadgeCap || fit.OverflowN != 2 {
		t.Fatalf("角标并列 %d、折叠 %d 不符合 cap", len(fit.Badges), fit.OverflowN)
	}

	// 放得下时同一约束可满足，保持内联。
	small := damage.Merge([]damage.Hit{{Value: 500, Marker: 1}, {Value: 500, Marker: 2}})
	sw := damage.InlineWidth(small, mt) // 70
	l2 := NewLayout(1)
	cs2 := []Constraint{
		{Name: "boxW=90", Terms: []Term{{Var: 2, Coef: 1}}, Constant: -boxW, Kind: Eq, Priority: 2},
		{Name: "boxFitsMergedWidth", Terms: []Term{{Var: 2, Coef: 1}}, Constant: -sw, Kind: Ge, Priority: 2},
	}
	if _, err := Solve(cs2, l2, DefaultOptions()); err != nil {
		t.Fatalf("内联宽 70 ≤ 90 不应报冲突: %v", err)
	}
	if f := damage.LayoutFit(small, mt); f.Mode != damage.Inline {
		t.Fatalf("未超框应保持内联，实为 %+v", f)
	}
}
