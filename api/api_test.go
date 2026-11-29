package api

import (
	"math"
	"testing"
)

func TestSolveFixedWidth(t *testing.T) {
	l := NewLayout(1)
	cs := []Constraint{
		{Name: "w", Terms: []Term{{Var: 2, Coef: 1}}, Constant: -40, Kind: Eq, Priority: 2},
		{Name: "x", Terms: []Term{{Var: 0, Coef: 1}}, Constant: -5, Kind: Eq, Priority: 2},
	}
	if _, err := Solve(cs, l, DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	x, _, w, _ := l.Box(0)
	if math.Abs(x-5) > 1e-4 || math.Abs(w-40) > 1e-4 {
		t.Fatalf("解不对: x=%v w=%v", x, w)
	}
}

func TestConflictDetected(t *testing.T) {
	l := NewLayout(1)
	cs := []Constraint{
		{Name: "w=40", Terms: []Term{{Var: 2, Coef: 1}}, Constant: -40, Kind: Eq, Priority: 2},
		{Name: "w>=60", Terms: []Term{{Var: 2, Coef: 1}}, Constant: -60, Kind: Ge, Priority: 2},
	}
	if _, err := Solve(cs, l, DefaultOptions()); err == nil {
		t.Fatal("应当报冲突")
	}
}

func TestPriorityOrder(t *testing.T) {
	l := NewLayout(1)
	cs := []Constraint{
		{Name: "w>=40", Terms: []Term{{Var: 2, Coef: 1}}, Constant: -40, Kind: Ge, Priority: 2},
		{Name: "w<=40", Terms: []Term{{Var: 2, Coef: 1}}, Constant: -40, Kind: Le, Priority: 1},
	}
	if _, err := Solve(cs, l, DefaultOptions()); err != nil {
		t.Fatalf("高优先级应满足: %v", err)
	}
	if w := l.Vals[2]; math.Abs(w-40) > 1e-4 {
		t.Fatalf("宽应为 40，实为 %v", w)
	}
}
