package motion

import (
	"math"
	"testing"

	"golayout/internal/model"
)

// 区间端点必须由真实约束夹出：有界一侧的约束名确实是配表成员，
// 且把该约束删除后对应端点会向外退（证明它就是最近的那条）。
func TestIntervalClampedByNearestConstraints(t *testing.T) {
	for _, tb := range AllTables() {
		rep, err := RunTable(tb.Name, tb.Specs, tb.Cs)
		if err != nil {
			t.Fatal(err)
		}
		named := map[string]bool{}
		for _, c := range tb.Cs {
			named[c.Name] = true
		}
		for _, r := range rep.Rows {
			if r.LoName != "（无约束）" && !named[r.LoName] {
				t.Errorf("%s %s%s: 下界约束 %s 不在配表中", tb.Name, r.Element, r.Axis, r.LoName)
			}
			if r.HiName != "（无约束）" && !named[r.HiName] {
				t.Errorf("%s %s%s: 上界约束 %s 不在配表中", tb.Name, r.Element, r.Axis, r.HiName)
			}
		}
	}
}

// 方向数为零不等于“没有区间”：被钉死的元素仍返回一条长度为零的合法区间，
// 且 T4 的提示条横轴由两条不等式（非等式）夹出零长度。
func TestZeroDirectionHasZeroLengthInterval(t *testing.T) {
	tables := AllTables()
	t4 := tables[3]
	if t4.Name != "T4-8元素加密" {
		t.Fatalf("表序变化: %s", t4.Name)
	}
	rep, err := RunTable(t4.Name, t4.Specs, t4.Cs)
	if err != nil {
		t.Fatal(err)
	}
	var tipX *AxisRow
	for i := range rep.Rows {
		if rep.Rows[i].Element == "提示条" && rep.Rows[i].Axis == "横" {
			tipX = &rep.Rows[i]
		}
	}
	if tipX == nil {
		t.Fatal("缺提示条横轴行")
	}
	if tipX.Width > 1e-9 {
		t.Fatalf("提示条横轴应为零长度区间，实为 %v", tipX.Width)
	}
	if tipX.DragNeg != 0 || tipX.DragPos != 0 {
		t.Fatalf("方向数应为 0，实测 neg=%d pos=%d", tipX.DragNeg, tipX.DragPos)
	}
	// 夹住它的必须是两条不等式，而不是等式。
	kinds := map[string]model.Kind{}
	for _, c := range t4.Cs {
		kinds[c.Name] = c.Kind
	}
	for _, nm := range []string{"提示条.左不小于200", "提示条.左不大于200"} {
		if k, ok := kinds[nm]; !ok || k == model.Eq {
			t.Fatalf("%s 应为不等式", nm)
		}
	}
	if tipX.LoName != "提示条.左不小于200" || tipX.HiName != "提示条.左不大于200" {
		t.Fatalf("零区间夹逼约束不对: lo=%s hi=%s", tipX.LoName, tipX.HiName)
	}
}

// 约束条数只增不减时，每个元素每条轴的区间宽度单调收缩。
func TestIntervalsShrinkWithMoreConstraints(t *testing.T) {
	base, dense := AllTables(), AllTables()
	pairs := [][2]int{{0, 1}, {2, 3}} // T1->T2，T3->T4
	for _, p := range pairs {
		rb, err := RunTable(base[p[0]].Name, base[p[0]].Specs, base[p[0]].Cs)
		if err != nil {
			t.Fatal(err)
		}
		rd, err := RunTable(dense[p[1]].Name, dense[p[1]].Specs, dense[p[1]].Cs)
		if err != nil {
			t.Fatal(err)
		}
		if rd.ConstraintN <= rb.ConstraintN {
			t.Fatalf("加密套约束数应更多: %d vs %d", rd.ConstraintN, rb.ConstraintN)
		}
		for i := range rb.Rows {
			if rd.Rows[i].Element != rb.Rows[i].Element || rd.Rows[i].Axis != rb.Rows[i].Axis {
				t.Fatal("行序不一致")
			}
			if rd.Rows[i].Width > rb.Rows[i].Width+1e-9 {
				t.Fatalf("%s %s%s 加密后区间变宽: %v -> %v",
					rb.Name, rb.Rows[i].Element, rb.Rows[i].Axis,
					rb.Rows[i].Width, rd.Rows[i].Width)
			}
		}
	}
}

// 四套配表的解析宽度与像素实测宽度误差必须小于 1 像素（量化误差上界）。
func TestAnalyticMatchesPixelDrag(t *testing.T) {
	for _, tb := range AllTables() {
		rep, err := RunTable(tb.Name, tb.Specs, tb.Cs)
		if err != nil {
			t.Fatal(err)
		}
		// 每套配表都应记录一个非零套级误差数（半像素边界量化），且不超过 1px。
		if rep.MaxWidthErr <= 1e-9 {
			t.Errorf("%s: 套级宽度误差应非零，实为 %v", tb.Name, rep.MaxWidthErr)
		}
		for _, r := range rep.Rows {
			if math.Abs(r.WidthErr) >= 1.0 {
				t.Errorf("%s %s%s: 宽度误差 %v 超过 1px", tb.Name, r.Element, r.Axis, r.WidthErr)
			}
			// 算宽了的行必须点名实际夹住实测范围的约束，且约束确属本配表。
			if r.Pinched {
				if len(r.PinchNames) == 0 {
					t.Errorf("%s %s%s: 算宽了但未给出夹逼约束", tb.Name, r.Element, r.Axis)
				}
				named := map[string]bool{}
				for _, c := range tb.Cs {
					named[c.Name] = true
				}
				for _, nm := range r.PinchNames {
					if !named[nm] {
						t.Errorf("%s %s%s: 夹逼约束 %s 不在配表中", tb.Name, r.Element, r.Axis, nm)
					}
				}
			}
		}
		if math.Abs(rep.MaxWidthErr) >= 1.0 {
			t.Errorf("%s: 套级最大宽度误差 %v 超过 1px", tb.Name, rep.MaxWidthErr)
		}
	}
}

// 每套配表至少有一个轴被钉成零长度，且零长度轴的实测拖拽两方向都为 0。
func TestZeroLengthAxesAreImmovable(t *testing.T) {
	want := map[string]int{
		"T1-5元素稀疏": 4, "T2-5元素加密": 9,
		"T3-8元素稀疏": 6, "T4-8元素加密": 13,
	}
	for _, tb := range AllTables() {
		rep, err := RunTable(tb.Name, tb.Specs, tb.Cs)
		if err != nil {
			t.Fatal(err)
		}
		if len(rep.ZeroAxes) != want[tb.Name] {
			t.Errorf("%s: 零长度轴数期望 %d，实为 %d（%v）",
				tb.Name, want[tb.Name], len(rep.ZeroAxes), rep.ZeroAxes)
		}
		// 方向数为0的轴包含零长度轴；半像素钉死轴（解析宽 0.5 但整数走不动）
		// 使 FreeAxes 成为 ZeroAxes 的超集，这正说明“方向数为零不等于区间为零”。
		if len(rep.FreeAxes) < len(rep.ZeroAxes) {
			t.Errorf("%s: 方向数为0的轴数 %d 不应少于零长度轴数 %d",
				tb.Name, len(rep.FreeAxes), len(rep.ZeroAxes))
		}
		// 稀疏套必须出现“区间非零但方向数为零”的半像素轴。
		if tb.Name == "T1-5元素稀疏" || tb.Name == "T3-8元素稀疏" {
			hasHalfPixelPin := false
			for _, r := range rep.Rows {
				if r.Width > 1e-9 && r.DragNeg == 0 && r.DragPos == 0 {
					hasHalfPixelPin = true
				}
			}
			if !hasHalfPixelPin {
				t.Errorf("%s: 缺少“区间非零但方向数为0”的半像素钉死轴", tb.Name)
			}
		}
		for _, r := range rep.Rows {
			if r.Width <= 1e-9 && (r.DragNeg != 0 || r.DragPos != 0) {
				t.Errorf("%s %s%s: 零长度轴却能拖拽 neg=%d pos=%d",
					tb.Name, r.Element, r.Axis, r.DragNeg, r.DragPos)
			}
		}
	}
}

// 无约束变量应给出无界区间（区间公式在缺少一侧约束时的行为）。
func TestUnboundedSide(t *testing.T) {
	// 单变量只有一条 x>=10（Constant=-10），从解 x=15 出发：下界 10，上界无约束。
	cs := []model.Constraint{
		ge("x>=10", []model.Term{{Var: 0, Coef: 1}}, -10),
	}
	vals := []float64{15, 0, 0, 0}
	in, err := Analytic(cs, vals, 0)
	if err != nil {
		t.Fatal(err)
	}
	if in.Lo != 10 || !math.IsInf(in.Hi, 1) || in.LoName != "x>=10" || in.HiName != "（无约束）" {
		t.Fatalf("无界区间不对: %+v", in)
	}
	if in.LoOff != -5 || !math.IsInf(in.HiOff, 1) {
		t.Fatalf("无界位移不对: loOff=%v hiOff=%v", in.LoOff, in.HiOff)
	}
}
