package hptext

import (
	"math"
	"reflect"
	"testing"
)

const eps = 1e-9

// TestWidthIsSumOfParts 验证“文本宽 = 整数位 + 小数位 + 小数点”。
func TestWidthIsSumOfParts(t *testing.T) {
	m := DefaultMetrics()
	cases := []struct {
		cap, places       int
		intW, fracW, dotW float64
	}{
		{1000, 0, 36, 0, 0},
		{1000, 1, 36, 9, 9},
		{1000, 2, 36, 18, 9},
		{1000, 3, 36, 27, 9},
		{10000, 0, 45, 0, 0},
		{10000, 1, 45, 9, 9},
		{10000, 2, 45, 18, 9},
		{10000, 3, 45, 27, 9},
	}
	for _, c := range cases {
		iw, fw, dw := Terms(c.cap, c.places, m)
		if iw != c.intW || fw != c.fracW || dw != c.dotW {
			t.Fatalf("cap=%d p=%d 分项 (%v,%v,%v)，期望 (%v,%v,%v)",
				c.cap, c.places, iw, fw, dw, c.intW, c.fracW, c.dotW)
		}
		if w := Width(c.cap, c.places, m); math.Abs(w-(c.intW+c.fracW+c.dotW)) > eps {
			t.Fatalf("cap=%d p=%d 宽 %v ≠ 三部分之和", c.cap, c.places, w)
		}
	}
}

// TestEachPlaceAddsOneCell 验证从小数点已存在起，每加一位就恰好多一份字格宽；
// 从 0 位到 1 位额外多一个小数点。
func TestEachPlaceAddsOneCell(t *testing.T) {
	m := DefaultMetrics()
	for _, cap := range []int{1000, 10000} {
		// 0→1 位：多一个小数点 + 一份字格。
		if d := Width(cap, 1, m) - Width(cap, 0, m); math.Abs(d-(m.CellW+m.DotW)) > eps {
			t.Fatalf("cap=%d：0→1 位增量 %v，期望 %v", cap, d, m.CellW+m.DotW)
		}
		// 1 位及以后：每位恰一份字格。
		for p := 1; p < 8; p++ {
			d := Width(cap, p+1, m) - Width(cap, p, m)
			if math.Abs(d-m.CellW) > eps {
				t.Fatalf("cap=%d：p=%d→%d 宽度增量 %v，期望 %v", cap, p, p+1, d, m.CellW)
			}
		}
	}
}

// TestWidthLinearInPlaces 验证 p≥1 时宽度对小数位严格线性：
// W(p) = W(0) + dotW + p·cellW。
func TestWidthLinearInPlaces(t *testing.T) {
	m := DefaultMetrics()
	for _, cap := range []int{1000, 10000} {
		w0 := Width(cap, 0, m)
		for p := 1; p <= 10; p++ {
			want := w0 + m.DotW + float64(p)*m.CellW
			if got := Width(cap, p, m); math.Abs(got-want) > eps {
				t.Fatalf("cap=%d p=%d 宽 %v，线性期望 %v", cap, p, got, want)
			}
		}
	}
}

// TestReadabilityDiminishing 验证可读性增量逐档按 1/10 递减，并在可辨极限处饱和。
func TestReadabilityDiminishing(t *testing.T) {
	const rho = 1e-5
	// cap=1000：R(0)=0，R(1)=0.9，R(2)=0.99，之后饱和。
	if r := Readability(1000, 0, rho); math.Abs(r) > eps {
		t.Fatalf("R(0) 应为 0，实为 %v", r)
	}
	if r := Readability(1000, 1, rho); math.Abs(r-0.9) > eps {
		t.Fatalf("R(1) 应为 0.9，实为 %v", r)
	}
	if r := Readability(1000, 2, rho); math.Abs(r-0.99) > eps {
		t.Fatalf("R(2) 应为 0.99，实为 %v", r)
	}
	if g := ReadabilityGain(1000, 2, rho); math.Abs(g) > eps {
		t.Fatalf("p≥2 应饱和，增益 %v", g)
	}

	// 增量比恒为 10（严格递减）。
	g0 := ReadabilityGain(1000, 0, rho) // 0.9
	g1 := ReadabilityGain(1000, 1, rho) // 0.09
	if math.Abs(g0/g1-10) > 1e-9 {
		t.Fatalf("增益比应为 10，实为 %v", g0/g1)
	}

	// 单调不减：增益非负。
	prev := -1.0
	for p := 0; p <= 6; p++ {
		g := ReadabilityGain(1000, p, rho)
		if g < -eps {
			t.Fatalf("增益为负：p=%d gain=%v", p, g)
		}
		if p > 0 && g > prev+eps {
			t.Fatalf("增益应递减：p=%d gain=%v > 上一档 %v", p, g, prev)
		}
		prev = g
	}
}

// TestPerceptualMaxPlaces 验证末位可辨上界：最大 p 使 10^-p/cap ≥ rho。
func TestPerceptualMaxPlaces(t *testing.T) {
	// cap=1000：f_2=1e-5 恰为门限（可辨），f_3=1e-6 低于门限 → 2。
	if got := PerceptualMaxPlaces(1000, 1e-5); got != 2 {
		t.Fatalf("cap=1000 感知上界应为 2，实为 %d", got)
	}
	// cap=10000：f_1=1e-5 恰为门限，f_2=1e-6 低于门限 → 1。
	if got := PerceptualMaxPlaces(10000, 1e-5); got != 1 {
		t.Fatalf("cap=10000 感知上界应为 1，实为 %d", got)
	}
	// cap=1e6、rho=0.01：整数步长占比 1e-6 已低于门限 → -1。
	if got := PerceptualMaxPlaces(1_000_000, 0.01); got != -1 {
		t.Fatalf("cap=1e6 感知上界应为 -1，实为 %d", got)
	}
}

// TestUsableSetFromPerception 验证可用集合的上界由最小可辨占比单独决定（框宽放宽）。
func TestUsableSetFromPerception(t *testing.T) {
	m := DefaultMetrics()
	const box = 1e9
	if got, want := UsablePlaces(1000, 1e-5, box, m), []int{0, 1, 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cap=1000 可用集 %v，期望 %v", got, want)
	}
	if got, want := UsablePlaces(10000, 1e-5, box, m), []int{0, 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cap=10000 可用集 %v，期望 %v", got, want)
	}
	// 门限收紧：集合随 rho 单调收缩。
	// rho=1e-4：cap=1000 时 f_1=1e-4 仍可辨、f_2=1e-5 不可辨 → [0,1]；
	//            cap=10000 时 f_0=1e-4 仍可辨、f_1=1e-5 不可辨 → [0]。
	if got, want := UsablePlaces(1000, 1e-4, box, m), []int{0, 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("rho=1e-4 cap=1000 可用集 %v，期望 %v", got, want)
	}
	if got, want := UsablePlaces(10000, 1e-4, box, m), []int{0}; !reflect.DeepEqual(got, want) {
		t.Fatalf("rho=1e-4 cap=10000 可用集 %v，期望 %v", got, want)
	}
	// rho=1e-3：cap=10000 时连整数步长 1e-4 都低于门限 → 集合为空。
	if got := UsablePlaces(10000, 1e-3, box, m); got != nil {
		t.Fatalf("rho=1e-3 cap=10000 可用集应为空，实为 %v", got)
	}
}

// TestUsableSetFormula 用具体数值核对 U = [0, min(P_percept, P_width)]。
func TestUsableSetFormula(t *testing.T) {
	m := DefaultMetrics()
	type tc struct {
		cap        int
		rho, box   float64
		want       []int
		wantPercep int
		wantWidth  int
	}
	cases := []tc{
		// 上限一千、默认门限：感知上界 2，框宽 63 → 宽度上界也是 2。
		{1000, 1e-5, 63, []int{0, 1, 2}, 2, 2},
		// 上限一万、默认门限：感知上界 1，框宽 63 → 宽度上界 1。
		{10000, 1e-5, 63, []int{0, 1}, 1, 1},
		// 上限一万、门限放宽到 0.01：连整数步长（1/10000=1e-4）都低于门限，集合为空。
		{10000, 1e-2, 63, nil, -1, 1},
		// 上限一千、门限极宽：感知上界 6，框宽 63 截到 2。
		{1000, 1e-9, 63, []int{0, 1, 2}, 6, 2},
		// 上限一万、门限 1e-5：感知上界 1，框宽放开 → 上界 1。
		{10000, 1e-5, 1e9, []int{0, 1}, 1, 64},
	}
	for _, c := range cases {
		if got := PerceptualMaxPlaces(c.cap, c.rho); got != c.wantPercep {
			t.Fatalf("cap=%d rho=%v P_percept=%d，期望 %d", c.cap, c.rho, got, c.wantPercep)
		}
		if got := MaxPlaces(c.cap, c.box, m); got != c.wantWidth {
			t.Fatalf("cap=%d box=%v P_width=%d，期望 %d", c.cap, c.box, got, c.wantWidth)
		}
		if got := UsablePlaces(c.cap, c.rho, c.box, m); !reflect.DeepEqual(got, c.want) {
			t.Fatalf("cap=%d rho=%v box=%v 可用集 %v，期望 %v", c.cap, c.rho, c.box, got, c.want)
		}
	}
}

// TestUsableSetEmpty 验证整数位都放不下时可用集合为空。
func TestUsableSetEmpty(t *testing.T) {
	m := DefaultMetrics()
	if got := UsablePlaces(10000, 1e-5, 40, m); got != nil {
		t.Fatalf("40px 框放不下 5 位整数，可用集应为空，实为 %v", got)
	}
	if got := MaxPlaces(10000, 40, m); got != -1 {
		t.Fatalf("40px 框宽度上界应为 -1，实为 %d", got)
	}
}

// TestFourGroups 核对示例四组（上限 1000/10000 × 小数位 1/2）在 63px 框下的宽度与超框。
func TestFourGroups(t *testing.T) {
	m := DefaultMetrics()
	gs := Groups([]int{1000, 10000}, []int{1, 2}, DefaultRho, DefaultBoxW, m)
	if len(gs) != 4 {
		t.Fatalf("应生成四组，实为 %d", len(gs))
	}
	want := []struct {
		width float64
		fits  bool
	}{
		{54, true},  // 1000.0
		{63, true},  // 1000.00
		{63, true},  // 10000.0
		{72, false}, // 10000.00 → 超 9px
	}
	for i, g := range gs {
		if math.Abs(g.Width-want[i].width) > eps {
			t.Fatalf("第 %d 组宽 %v，期望 %v", i+1, g.Width, want[i].width)
		}
		if g.Fits != want[i].fits {
			t.Fatalf("第 %d 组 fits=%v，期望 %v", i+1, g.Fits, want[i].fits)
		}
	}
	over := OverFrame(gs)
	if len(over) != 1 {
		t.Fatalf("四组中应恰有一组超框，实为 %d", len(over))
	}
	if over[0].Cap != 10000 || over[0].Places != 2 {
		t.Fatalf("超框组应为上限一万、两位小数，实为 %s", over[0].Text)
	}
	if math.Abs(over[0].OverBy-9) > eps {
		t.Fatalf("超框偏差应为 9px，实为 %v", over[0].OverBy)
	}
}

// TestCharCounts 验证字符计数（含小数点）。
func TestCharCounts(t *testing.T) {
	for _, c := range []struct {
		cap, places, want int
	}{
		{1000, 0, 4}, {1000, 1, 6}, {1000, 2, 7},
		{10000, 0, 5}, {10000, 1, 7}, {10000, 2, 8},
	} {
		if got := Chars(c.cap, c.places); got != c.want {
			t.Fatalf("Chars(%d,%d)=%d，期望 %d", c.cap, c.places, got, c.want)
		}
	}
}

// TestFormat 验证满血文本。
func TestFormat(t *testing.T) {
	for _, c := range []struct {
		cap, places int
		want        string
	}{
		{1000, 0, "1000"}, {1000, 1, "1000.0"}, {1000, 2, "1000.00"},
		{10000, 0, "10000"}, {10000, 1, "10000.0"}, {10000, 2, "10000.00"},
	} {
		if got := Format(c.cap, c.places); got != c.want {
			t.Fatalf("Format(%d,%d)=%q，期望 %q", c.cap, c.places, got, c.want)
		}
	}
}
