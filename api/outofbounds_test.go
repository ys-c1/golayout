package api

import (
	"math"
	"testing"
)

func TestOutOfBounds(t *testing.T) {
	l := NewLayout(3)
	l.Set(0, 10, 20, 100, 50)     // 界内
	l.Set(1, 1200, 0, 100, 50)    // 右边界 1300 > 1280，越界 20
	l.Set(2, 0, 700, 40, 30)      // 下边界 730 > 720，越界 10
	got := OutOfBounds(l, 1280, 720)
	if len(got) != 2 {
		t.Fatalf("越界元素应为 2 个，实为 %d", len(got))
	}
	if got[0].Index != 1 || math.Abs(got[0].Right-20) > 1e-9 || got[0].Bottom != 0 {
		t.Fatalf("元素 1 越界量不对: %+v", got[0])
	}
	if got[1].Index != 2 || got[1].Right != 0 || math.Abs(got[1].Bottom-10) > 1e-9 {
		t.Fatalf("元素 2 越界量不对: %+v", got[1])
	}
}

// 越界集合必须等于屏幕尺寸约束的违规集：把屏幕约束混进完整约束系统
// 一起求解后，逐条核对残差，违规的屏幕约束对应的元素集合应与
// OutOfBounds 一致。
func TestOutOfBoundsEqualsViolationSet(t *testing.T) {
	l := NewLayout(3)
	cs := []Constraint{
		{Name: "A.x", Terms: []Term{{Var: 0, Coef: 1}}, Constant: -1200, Kind: Eq, Priority: 2},
		{Name: "A.w", Terms: []Term{{Var: 2, Coef: 1}}, Constant: -100, Kind: Eq, Priority: 2},
		{Name: "B.y", Terms: []Term{{Var: 5, Coef: 1}}, Constant: -700, Kind: Eq, Priority: 2},
		{Name: "B.h", Terms: []Term{{Var: 7, Coef: 1}}, Constant: -50, Kind: Eq, Priority: 2},
		{Name: "C.x", Terms: []Term{{Var: 8, Coef: 1}}, Constant: -10, Kind: Eq, Priority: 2},
		{Name: "C.w", Terms: []Term{{Var: 10, Coef: 1}}, Constant: -40, Kind: Eq, Priority: 2},
	}
	if _, err := Solve(cs, l, DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	sc := ScreenConstraints(l.Count, 1280, 720)
	want := map[int]bool{}
	for i := 0; i < l.Count; i++ {
		if Residual(sc[i*2], l) > 0 || Residual(sc[i*2+1], l) > 0 {
			want[i] = true
		}
	}
	got := map[int]bool{}
	for _, o := range OutOfBounds(l, 1280, 720) {
		got[o.Index] = true
	}
	if len(got) != len(want) {
		t.Fatalf("越界集合 %v 与违规集 %v 不一致", got, want)
	}
	for i := range want {
		if !got[i] {
			t.Fatalf("越界集合 %v 与违规集 %v 不一致", got, want)
		}
	}
}
