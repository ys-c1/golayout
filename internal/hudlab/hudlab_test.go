package hudlab_test

import (
	"testing"

	"golayout/internal/hudlab"
)

const (
	testWall  = 600.0
	testGap   = 10.0
	testW     = 60.0
	testIters = 512
)

func box(n string, pin float64) hudlab.BoxSpec {
	return hudlab.BoxSpec{Name: n, W: testW, PinX: pin}
}

func configs(t *testing.T) map[string]*hudlab.Config {
	t.Helper()
	c5 := []string{"A", "B", "C", "D", "E"}
	c8 := []string{"A", "B", "C", "D", "E", "F", "G", "H"}
	return map[string]*hudlab.Config{
		"T1": hudlab.NewConfig("T1", "", testWall, testGap, testIters, []hudlab.BoxSpec{
			box("A", 20), box("B", 90), box("C", 160), box("D", 230), box("E", 295),
		}, c5),
		"T2": hudlab.NewConfig("T2", "", testWall, testGap, testIters, []hudlab.BoxSpec{
			box("A", 86), box("B", 295), box("C", 335), box("D", 272), box("E", 495),
		}, c5),
		"T3": hudlab.NewConfig("T3", "", testWall, testGap, testIters, []hudlab.BoxSpec{
			box("A", 381), box("B", 285), box("C", 97), box("D", 439),
			box("E", 18), box("F", 348), box("G", 329), box("H", 485),
		}, c8),
		"T4": hudlab.NewConfig("T4", "", testWall, testGap, testIters, []hudlab.BoxSpec{
			box("A", 240), box("B", 327), box("C", 342), box("D", 88),
			box("E", 147), box("F", 493), box("G", 377), box("H", 311),
		}, c8),
	}
}

func setOf(names ...string) map[string]bool {
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return m
}

// TestIntersectionDefinition 锁定重叠定义：交积严格为正；贴合不算。
func TestIntersectionDefinition(t *testing.T) {
	r := func(x, w float64) hudlab.Rect {
		return hudlab.Rect{X: x, Y: 0, W: w, H: 40}
	}
	if !hudlab.Intersects(r(0, 10), r(5, 10), 1e-7) {
		t.Fatal("x 区间交积为正，应判重叠")
	}
	if hudlab.Intersects(r(0, 10), r(10, 10), 1e-7) {
		t.Fatal("边贴合交积为 0，不应判重叠")
	}
	if hudlab.Intersects(r(0, 10), r(11, 10), 1e-7) {
		t.Fatal("区间分离，不应判重叠")
	}
	// 同 y 行、x 交但 y 不交，也不算重叠。
	top := hudlab.Rect{X: 0, Y: 50, W: 10, H: 10}
	if hudlab.Intersects(r(0, 10), top, 1e-7) {
		t.Fatal("y 区间不交，不应判重叠")
	}
}

// TestResidualIsNotOverlap T1：残差非零（位置放不下）但没有任何矩形重叠，
// 因而必须放弃的约束集为空。
func TestResidualIsNotOverlap(t *testing.T) {
	c := configs(t)["T1"]
	rects, ov, res := c.Measure(map[string]bool{})
	if len(ov) != 0 {
		t.Fatalf("T1 不应有重叠，实为 %v", ov)
	}
	if res <= 1e-6 {
		t.Fatalf("T1 应有残差（放不下），实为 %v", res)
	}
	if msg := c.GapViolation(rects); msg == "" {
		t.Fatal("应能点出一条违例但不相交的间距约束")
	} else {
		t.Log(msg)
	}
	if g := c.Greedy(); len(g) != 0 {
		t.Fatalf("无重叠时放弃集应为空，实为 %v", g)
	}
}

// TestMinimumCriterion 最小集判定：任意真子集删掉后元素仍重叠。
func TestMinimumCriterion(t *testing.T) {
	for name, c := range configs(t) {
		mins, _ := c.Exhaustive()
		if len(mins) == 0 {
			t.Fatalf("%s 应至少有一个可行放弃集", name)
		}
		for _, m := range mins {
			if witness := c.VerifyMinimal(m); witness != nil {
				t.Fatalf("%s 最小集 %v 的真子集 %v 删后竟不重叠，判定失败", name, m, witness)
			}
			if !c.Feasible(setOf(m...)) {
				t.Fatalf("%s 最小集 %v 自身应可行", name, m)
			}
		}
	}
}

// TestGreedyOverdrops T2：逐条删给出 {A,B}，但真子集 {B} 已可行，
// 多删的元素是 A；最小集只 1 条。这是“逐条删未必条数最少”的实测反例。
func TestGreedyOverdrops(t *testing.T) {
	c := configs(t)["T2"]
	_, baseOv, _ := c.Measure(map[string]bool{})
	if len(baseOv) == 0 {
		t.Fatal("T2 基线应有重叠")
	}
	g := c.Greedy()
	if len(g) != 2 || g[0] != "A" || g[1] != "B" {
		t.Fatalf("贪心应为 [A B]，实为 %v", g)
	}
	if !c.Feasible(setOf("B")) {
		t.Fatal("真子集 {B} 删后应已不重叠")
	}
	red := c.GreedyRedundant(g)
	if len(red) != 1 || red[0] != "A" {
		t.Fatalf("多删元素应为 [A]，实为 %v", red)
	}
	mins, minimals := c.Exhaustive()
	if len(mins[0]) != 1 {
		t.Fatalf("最小集条数应为 1，实为 %d", len(mins[0]))
	}
	want := map[string]bool{"[B]": true, "[D]": true}
	for _, m := range minimals {
		if !want[fmtSlice(m)] {
			t.Fatalf("T2 极小集异常：%v", m)
		}
	}
}

// TestTableCounts 四套配表放弃集条数与实测逐套对照。
func TestTableCounts(t *testing.T) {
	want := map[string]struct {
		elements   int
		baseOv     int
		greedyN    int
		minimumN   int
		countError int
		overdrop   []string
	}{
		"T1": {5, 0, 0, 0, 0, nil},
		"T2": {5, 2, 2, 1, 1, []string{"A"}},
		"T3": {8, 2, 2, 2, 0, nil},
		"T4": {8, 1, 1, 1, 0, nil},
	}
	for name, w := range want {
		c := configs(t)[name]
		_, ov, _ := c.Measure(map[string]bool{})
		g := c.Greedy()
		mins, _ := c.Exhaustive()
		red := c.GreedyRedundant(g)
		if len(c.Boxes) != w.elements {
			t.Errorf("%s 元素数=%d 期望 %d", name, len(c.Boxes), w.elements)
		}
		if len(ov) != w.baseOv {
			t.Errorf("%s 基线相交对数=%d 期望 %d", name, len(ov), w.baseOv)
		}
		if len(g) != w.greedyN {
			t.Errorf("%s 贪心条数=%d 期望 %d", name, len(g), w.greedyN)
		}
		if len(mins[0]) != w.minimumN {
			t.Errorf("%s 最小条数=%d 期望 %d", name, len(mins[0]), w.minimumN)
		}
		err := len(g) - len(mins[0])
		if err < 0 {
			err = 0
		}
		if err != w.countError {
			t.Errorf("%s 条数误差=%d 期望 %d", name, err, w.countError)
		}
		if !sameSet(red, w.overdrop) {
			t.Errorf("%s 多删元素=%v 期望 %v", name, red, w.overdrop)
		}
	}
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]int{}
	for _, s := range a {
		m[s]++
	}
	for _, s := range b {
		m[s]--
	}
	for _, v := range m {
		if v != 0 {
			return false
		}
	}
	return true
}

func fmtSlice(s []string) string {
	out := "["
	for i, v := range s {
		if i > 0 {
			out += " "
		}
		out += v
	}
	return out + "]"
}
