package anchorcov

import (
	"math"
	"testing"
)

// loadAndAnalyze 是测试辅助：直接从仓库 testdata 读表并分析。
func loadAndAnalyze(t *testing.T, name string) TableReport {
	t.Helper()
	tab, err := LoadTable("../../testdata/anchor/" + name)
	if err != nil {
		t.Fatalf("读配表失败: %v", err)
	}
	rep, err := Analyze(tab)
	if err != nil {
		t.Fatalf("分析失败: %v", err)
	}
	return rep
}

func byName(cs []Cover) map[string]Cover {
	m := make(map[string]Cover, len(cs))
	for _, c := range cs {
		m[c.Name] = c
	}
	return m
}

// TestClassifyPerElement 逐元素断言 S/C、覆盖轴与理由。
// 判据必须逐元素可列，而不是只给一个总数。
func TestClassifyPerElement(t *testing.T) {
	want := map[string]map[string]struct {
		kind, d, reason string
		cx, cy          bool
	}{
		"t9a.json": {
			"hud_bg":   {"C", "xy", "", true, true},
			"portrait": {"C", "xy", "", true, true},
			"hp_bar":   {"S", "y", "relative", false, true},
			"minimap":  {"C", "xy", "", true, true},
			"score":    {"C", "xy", "", true, true},
			"ammo":     {"S", "x", "relative", true, false},
			"compass":  {"C", "xy", "", true, true},
			"skill_1":  {"S", "y", "relative", false, true},
			"skill_2":  {"S", "x", "ineq", true, false},
		},
		"t9b.json": {
			"hud_bg":   {"C", "xy", "", true, true},
			"portrait": {"S", "y", "relative", false, true},
			"hp_bar":   {"S", "y", "relative", false, true},
			"minimap":  {"C", "xy", "", true, true},
			"score":    {"C", "xy", "", true, true},
			"ammo":     {"S", "x", "relative", true, false},
			"compass":  {"C", "xy", "", true, true},
			"skill_1":  {"S", "y", "relative", false, true},
			"skill_2":  {"S", "x", "ineq", true, false},
		},
		"t13a.json": {
			"hud_bg":    {"C", "xy", "", true, true},
			"portrait":  {"C", "xy", "", true, true},
			"hp_bar":    {"S", "y", "relative", false, true},
			"hp_text":   {"S", "x", "relative", true, false},
			"minimap":   {"C", "xy", "", true, true},
			"score":     {"C", "xy", "", true, true},
			"ammo":      {"S", "x", "relative", true, false},
			"reload":    {"S", "y", "relative", false, true},
			"compass":   {"C", "xy", "", true, true},
			"ping":      {"S", "y", "relative", false, true},
			"crosshair": {"C", "xy", "", true, true},
			"skill_1":   {"S", "x", "ineq", true, false},
			"skill_2":   {"C", "xy", "", true, true},
		},
		"t13b.json": {
			"hud_bg":    {"C", "xy", "", true, true},
			"portrait":  {"C", "xy", "", true, true},
			"hp_bar":    {"S", "y", "relative", false, true},
			"hp_text":   {"S", "x", "relative", true, false},
			"minimap":   {"C", "xy", "", true, true},
			"score":     {"C", "xy", "", true, true},
			"ammo":      {"S", "x", "relative", true, false},
			"reload":    {"S", "y", "relative", false, true},
			"compass":   {"C", "xy", "", true, true},
			"ping":      {"S", "y", "relative", false, true},
			"crosshair": {"S", "x", "relative", true, false},
			"skill_1":   {"S", "x", "relative", true, false},
			"skill_2":   {"S", "none", "ineq+relative", false, false},
		},
	}

	for file, elems := range want {
		rep := loadAndAnalyze(t, file)
		got := byName(rep.Covers)
		if len(got) != len(elems) {
			t.Fatalf("%s: 元素数 got=%d want=%d", file, len(got), len(elems))
		}
		for name, w := range elems {
			c, ok := got[name]
			if !ok {
				t.Errorf("%s: 缺元素 %s", file, name)
				continue
			}
			if c.Kind != w.kind || c.D != w.d || c.Reason != w.reason ||
				c.CoveredX != w.cx || c.CoveredY != w.cy {
				t.Errorf("%s 元素 %s: got{kind=%s D=%s reason=%q cx=%t cy=%t} want{kind=%s D=%s reason=%q cx=%t cy=%t}",
					file, name, c.Kind, c.D, c.Reason, c.CoveredX, c.CoveredY,
					w.kind, w.d, w.reason, w.cx, w.cy)
			}
		}
	}
}

// TestCountsAndRho 断言四套的元素数、S 数、占比与依赖规则数。
func TestCountsAndRho(t *testing.T) {
	cases := []struct {
		file                    string
		n, s, rdep, rrel, rineq int
		rho                     float64
	}{
		{"t9a.json", 9, 4, 4, 3, 1, 4.0 / 9.0},
		{"t9b.json", 9, 5, 5, 4, 1, 5.0 / 9.0},
		{"t13a.json", 13, 6, 6, 5, 1, 6.0 / 13.0},
		{"t13b.json", 13, 8, 9, 8, 1, 8.0 / 13.0},
	}
	for _, c := range cases {
		rep := loadAndAnalyze(t, c.file)
		if rep.N != c.n || rep.SCount != c.s || rep.RDep != c.rdep ||
			rep.RRelative != c.rrel || rep.RIneq != c.rineq {
			t.Errorf("%s: 计数 got(n=%d s=%d rdep=%d rel=%d ineq=%d) want(n=%d s=%d rdep=%d rel=%d ineq=%d)",
				c.file, rep.N, rep.SCount, rep.RDep, rep.RRelative, rep.RIneq,
				c.n, c.s, c.rdep, c.rrel, c.rineq)
		}
		if math.Abs(rep.Rho-c.rho) > 1e-12 {
			t.Errorf("%s: ρ got=%.6f want=%.6f", c.file, rep.Rho, c.rho)
		}
	}
}

// TestCoverageIndependentOfGeometry 是“结构判定”的核心保证：
// 把容器宽高、边距、每个元素尺寸全部换成另一组极端数值，分类名单逐元素不变。
func TestCoverageIndependentOfGeometry(t *testing.T) {
	original, err := LoadTable("../../testdata/anchor/t13b.json")
	if err != nil {
		t.Fatal(err)
	}
	mutated := original
	mutated.ID = "T13B-MUT"
	mutated.Container = Container{W: 800, H: 600, Gx: 1, Gy: 1}
	for i := range mutated.Elements {
		mutated.Elements[i].Size = Size{W: 1, H: 1}
	}
	r1, err := Analyze(original)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := Analyze(mutated)
	if err != nil {
		t.Fatal(err)
	}
	if len(r1.Covers) != len(r2.Covers) {
		t.Fatalf("改动几何后元素数变化")
	}
	g1, g2 := byName(r1.Covers), byName(r2.Covers)
	for name, c1 := range g1 {
		c2 := g2[name]
		if c1.Kind != c2.Kind || c1.D != c2.D || c1.Reason != c2.Reason ||
			c1.CoveredX != c2.CoveredX || c1.CoveredY != c2.CoveredY {
			t.Errorf("元素 %s 的分类依赖几何数值: %+v vs %+v", name, c1, c2)
		}
	}
}

// TestAcceptanceWindow 验证整数窗口的取整：n=9 → S∈[4,6]，n=13 → S∈[6,8]。
func TestAcceptanceWindow(t *testing.T) {
	cases := []struct {
		n, sMin, sMax int
		rhoLo, rhoHi  float64
	}{
		{9, 4, 6, 4.0 / 9.0, 6.0 / 9.0},
		{13, 6, 8, 6.0 / 13.0, 8.0 / 13.0},
	}
	for _, c := range cases {
		sMin, sMax, rhoLo, rhoHi := AcceptanceWindow(c.n)
		if sMin != c.sMin || sMax != c.sMax ||
			math.Abs(rhoLo-c.rhoLo) > 1e-12 || math.Abs(rhoHi-c.rhoHi) > 1e-12 {
			t.Errorf("n=%d 窗口 got(%d,%d,%.4f,%.4f) want(%d,%d,%.4f,%.4f)",
				c.n, sMin, sMax, rhoLo, rhoHi, c.sMin, c.sMax, c.rhoLo, c.rhoHi)
		}
	}
}

// TestAllFourTablesInInterval 四套全部落在各自整数窗口内。
func TestAllFourTablesInInterval(t *testing.T) {
	for _, f := range []string{"t9a.json", "t9b.json", "t13a.json", "t13b.json"} {
		rep := loadAndAnalyze(t, f)
		if !rep.InInterval || rep.ErrCount != 0 || rep.ErrRho != 0 {
			t.Errorf("%s: 应在区间内，got in=%v errCount=%d errRho=%.4f",
				f, rep.InInterval, rep.ErrCount, rep.ErrRho)
		}
	}
}

// TestIntervalErrorAccounting 用“构造越界表”验证越界记账规则。
// 真实四套都在窗口内，这里在内存里改 S 数，演示元素名+占比误差怎么落账。
func TestIntervalErrorAccounting(t *testing.T) {
	// n=9 窗口 S∈[4,6]。
	lo := EvaluateInterval(9, 3) // 少 1 个 S
	if lo.InInterval || lo.ErrCount != 1 || math.Abs(lo.ErrRho-1.0/9.0) > 1e-12 {
		t.Errorf("下界越界记账错误: %+v", lo)
	}
	hi := EvaluateInterval(9, 7) // 多 1 个 S
	if hi.InInterval || hi.ErrCount != 1 || math.Abs(hi.ErrRho+1.0/9.0) > 1e-12 {
		t.Errorf("上界越界记账错误: %+v", hi)
	}
	// n=13 窗口 S∈[6,8]：缺 2 个 → 误差 2/13，超 1 个 → 误差 −1/13。
	lo13 := EvaluateInterval(13, 4)
	if lo13.ErrCount != 2 || math.Abs(lo13.ErrRho-2.0/13.0) > 1e-12 {
		t.Errorf("n=13 下界越界记账错误: %+v", lo13)
	}
	hi13 := EvaluateInterval(13, 9)
	if hi13.ErrCount != 1 || math.Abs(hi13.ErrRho+1.0/13.0) > 1e-12 {
		t.Errorf("n=13 上界越界记账错误: %+v", hi13)
	}
}

// TestPositiveCorrelationWithinFamily 正相关的精确表述：同一编制族（同 n 的
// 稀疏→标定，以及同族 n=9→n=13 扩展）下 ρ 单调不降；并验证“边际 S 率 ≥
// 现有 ρ”这个可计算判据。
func TestPositiveCorrelationWithinFamily(t *testing.T) {
	a9 := loadAndAnalyze(t, "t9a.json")
	b9 := loadAndAnalyze(t, "t9b.json")
	a13 := loadAndAnalyze(t, "t13a.json")
	b13 := loadAndAnalyze(t, "t13b.json")

	// 同 n：稀疏→标定，ρ 上升。
	if !(b9.Rho > a9.Rho) {
		t.Errorf("九元素族 ρ 未随标定上升: %.4f vs %.4f", b9.Rho, a9.Rho)
	}
	if !(b13.Rho > a13.Rho) {
		t.Errorf("十三元素族 ρ 未随标定上升: %.4f vs %.4f", b13.Rho, a13.Rho)
	}
	// 同族 n 扩展：新增元素的边际 S 率不低于扩展前 ρ（ρ 不降的等价判据）。
	marginA := float64(a13.SCount-a9.SCount) / float64(a13.N-a9.N) // (6-4)/(13-9)=0.5
	if marginA < a9.Rho {
		t.Errorf("A 族扩展边际率 %.4f < 原 ρ %.4f，ρ 会下降", marginA, a9.Rho)
	}
	if !(a13.Rho >= a9.Rho) {
		t.Errorf("A 族 n 扩展后 ρ 反而下降")
	}
	marginB := float64(b13.SCount-b9.SCount) / float64(b13.N-b9.N) // (8-5)/4=0.75
	if marginB < b9.Rho {
		t.Errorf("B 族扩展边际率 %.4f < 原 ρ %.4f，ρ 会下降", marginB, b9.Rho)
	}
	if !(b13.Rho >= b9.Rho) {
		t.Errorf("B 族 n 扩展后 ρ 反而下降")
	}

	// 交叉族不保证单调：低密度大表可以低于高密度小表（如实记录，不强证）。
	// T13-A(0.4615) < T9-B(0.5556)，说明“只看 n 越大 ρ 越大”不成立，
	// 正相关必须限定在同一编制规则（族）内表述。
	if a13.Rho >= b9.Rho {
		t.Logf("注：本数据恰好交叉族也单调；当前实测 a13=%.4f < b9=%.4f，存在秩反转",
			a13.Rho, b9.Rho)
	}
}

// TestInvalidRejected 配表结构性错误必须被拒，而不是悄悄分类。
func TestInvalidRejected(t *testing.T) {
	base := Table{
		ID: "X", Container: Container{W: 1, H: 1, Gx: 1, Gy: 1},
		Elements: []Element{
			{Name: "a", Anchor: "L", Rules: []Rule{
				{Axis: "x", Type: "container"}, {Axis: "y", Type: "container"},
			}},
			{Name: "b", Anchor: "L", Rules: []Rule{
				{Axis: "x", Type: "relative", Ref: "ghost"},
				{Axis: "y", Type: "container"},
			}},
		},
	}
	if _, err := Analyze(base); err == nil {
		t.Error("relative 引用不存在元素应当报错")
	}

	badAnchor := Table{ID: "Y", Elements: []Element{{
		Name: "a", Anchor: "Z", Rules: []Rule{
			{Axis: "x", Type: "container"}, {Axis: "y", Type: "container"},
		},
	}}}
	if _, err := Analyze(badAnchor); err == nil {
		t.Error("非法锚点组合应当报错")
	}
}
