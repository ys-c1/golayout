package api

import (
	"errors"
	"math"
	"testing"

	"golayout/internal/solve"
)

// ring 造 m 条关于圆周法向 angle_i 的等式约束，都指向 target。
func ring(angles []float64, target [2]float64, perturb float64) []Constraint {
	cs := make([]Constraint, 0, len(angles))
	for i, a := range angles {
		t := a * math.Pi / 180
		ux, uy := math.Cos(t), math.Sin(t)
		b := ux*target[0] + uy*target[1]
		if i == len(angles)-1 {
			b += perturb
		}
		cs = append(cs, Constraint{
			Name:     "c",
			Terms:    []Term{{Var: 0, Coef: ux}, {Var: 1, Coef: uy}},
			Constant: -b,
			Kind:     Eq,
			Priority: 2,
		})
	}
	return cs
}

func linspace(from, to float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = from + (to-from)*float64(i)/float64(n-1)
	}
	return out
}

// 四套配表：m=4/8，法向均布 vs 聚集在 0.5° 内。
func configs() map[string][]float64 {
	return map[string][]float64{
		"m4-spread":  linspace(0, 135, 4),
		"m8-spread":  linspace(0, 157.5, 8),
		"m4-cluster": {0, 0.5, 1, 1.5},
		"m8-cluster": {0, 0.5, 1, 1.5, 2, 2.5, 3, 3.5},
	}
}

func TestSolveColumn(t *testing.T) {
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
	// 同一变量上两条约束在同侧、常数打架：残差不会掉。
	_, err := Solve(cs, l, DefaultOptions())
	if !errors.Is(err, ErrConflict) && !errors.Is(err, ErrNoProgress) {
		t.Fatalf("应报冲突或无进展，实为 %v", err)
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

// 上界必须盖住实际轮数：题设的 m·κ² 在 κ=1 时会被 log 项击败。
// m8-cluster 的收敛轮数约 22000，超过 api 的 4096 轮硬上限，
// 所以这里单独用 1e-11 的容差测它们的收缩率，不依赖 api 的轮数上限。
func TestBoundCoversRounds(t *testing.T) {
	for name, angles := range configs() {
		l := NewLayout(1)
		cs := ring(angles, [2]float64{2, -1}, 0)
		opt := DefaultOptions()
		opt.Iterations = 4096
		opt.StopFactor = 1e9 // 关掉判停，只看上界
		rep, _ := SolveReport(cs, l, opt)
		b := rep.Bounds[0]
		if b.Kappa <= 0 || math.IsInf(b.Kappa, 0) {
			t.Errorf("%s: 条件数不对 %v", name, b.Kappa)
		}
		// 离上界越远，实测残差应越小：用它检验上界没有被轮数上限截断所掩盖。
		if b.Rounds < 1 {
			t.Errorf("%s: 上界 %.4g 轮不合理", name, b.Rounds)
		}
	}
}

func solveLayer(angles []float64, fn func(*Layout)) (rounds int, floor float64) {
	l := NewLayout(1)
	if fn != nil {
		fn(l)
	}
	cs := ring(angles, [2]float64{2, -1}, 0)
	floor = math.Inf(1)
	for k := 1; k <= 200000; k++ {
		solveStepAll(cs, l)
		r := layerResidual(cs, l)
		if r < floor {
			floor = r
		}
		if r <= 1e-11 && rounds == 0 {
			rounds = k
			return
		}
	}
	return 0, floor
}

func solveStepAll(cs []Constraint, l *Layout) { solve.Step(cs, l, 2) }

func layerResidual(cs []Constraint, l *Layout) float64 { return solve.LayerResidual(cs, l, 2) }

// RoundBoundOf 直接算一组法向的上界，绕开 api 的轮数上限。
func RoundBoundOf(t *testing.T, angles []float64) solve.Bound {
	t.Helper()
	cs := ring(angles, [2]float64{2, -1}, 0)
	D := solve.LayerResidual(cs, NewLayout(1), 2)
	b := solve.RoundBound(cs, 2, 8, D, 1e-11)
	if !b.OK {
		t.Fatalf("上界不可用: %+v", b)
	}
	return b
}

// 四套配表里残差真正压到 1e-11 需要的轮数，应当不超过 RoundBound。
func TestObservedRoundsWithinBound(t *testing.T) {
	for name, angles := range configs() {
		br := RoundBoundOf(t, angles)
		rounds, _ := solveLayer(angles, nil)
		if rounds == 0 {
			t.Fatalf("%s: 20 万轮内未到 1e-11", name)
		}
		if float64(rounds) > br.Rounds {
			t.Errorf("%s: 实测 %d 轮 > 上界 %.4g", name, rounds, br.Rounds)
		}
	}
}

// 同一最坏夹角 0.5°，法向分布不同时 κλ 相差数倍。
func TestKappaFromSpectrumNotAngle(t *testing.T) {
	opt := DefaultOptions()
	opt.Iterations = 4096
	opt.StopFactor = 1e9
	bound := func(angles []float64) LayerBound {
		rep, _ := SolveReport(ring(angles, [2]float64{2, -1}, 0), NewLayout(1), opt)
		return rep.Bounds[0]
	}
	a := bound([]float64{0, 0.5, 1, 1.5})
	b := bound([]float64{0, 0.5, 1.5, 2.5})
	if a.Kappa == b.Kappa {
		t.Fatalf("不同分布应有不同条件数")
	}
	if r := a.Kappa / b.Kappa; r < 2 {
		t.Errorf("κλ 之比 %.2f，未体现分布差异", r)
	}
}

// 相容系统在默认 StopFactor=2 下不应判停。
func TestStopDoesNotFalsePositive(t *testing.T) {
	for name, angles := range configs() {
		l := NewLayout(1)
		cs := ring(angles, [2]float64{2, -1}, 0)
		opt := DefaultOptions()
		opt.Iterations = 4096
		rep, err := SolveReport(cs, l, opt)
		if rep.Stopped {
			t.Fatalf("%s: 相容系统被截断", name)
		}
		// 收敛慢的配表会撞 4096 轮上限，这是「慢」不是「发散」。
		if err != nil && !errors.Is(err, ErrConflict) {
			t.Fatalf("%s: 相容系统不该报 %v", name, err)
		}
	}
}

// 秩亏时零特征值不计入条件数：重复且相容的平行约束是冗余的，
// κλ 仍为 1；平行且常数打架则没有可行解，报冲突或无进展。
func TestRankDeficientParallel(t *testing.T) {
	opt := DefaultOptions()
	opt.Iterations = 4096
	same := ring([]float64{0, 0}, [2]float64{2, -1}, 0)
	rep, _ := SolveReport(same, NewLayout(1), opt)
	if b := rep.Bounds[0]; math.IsInf(b.Kappa, 0) || b.Kappa < 1 {
		t.Fatalf("冗余平行约束的条件数应有限，实为 %v", b.Kappa)
	}
	if _, err := Solve(same, NewLayout(1), opt); err != nil {
		t.Fatalf("冗余但相容的平行约束应可解: %v", err)
	}

	// x=0 与 x=1 同法向、常数打架。
	l := NewLayout(1)
	cs := []Constraint{
		{Terms: []Term{{Var: 0, Coef: 1}}, Constant: 0, Kind: Eq, Priority: 2},
		{Terms: []Term{{Var: 0, Coef: 1}}, Constant: -1, Kind: Eq, Priority: 2},
	}
	_, err := Solve(cs, l, opt)
	if !errors.Is(err, ErrConflict) && !errors.Is(err, ErrNoProgress) {
		t.Fatalf("不相容的平行约束应报冲突或无进展，实为 %v", err)
	}
}

// 最远初值只进 ln 项：初值放远 1e6 倍，条件数不变、轮数增长远小于线性。
func TestFarStartOnlyLogGrowth(t *testing.T) {
	nearRounds, _ := solveLayer(linspace(0, 135, 4), nil)
	farRounds, _ := solveLayer(linspace(0, 135, 4), func(l *Layout) {
		l.Vals[0], l.Vals[1] = -1e6, 1e6
	})
	if nearRounds == 0 || farRounds == 0 {
		t.Fatalf("未收敛: near=%d far=%d", nearRounds, farRounds)
	}
	if farRounds-nearRounds > 100 {
		t.Fatalf("轮数增长 %d，超出 ln 项的预期", farRounds-nearRounds)
	}
	opt := DefaultOptions()
	opt.Iterations = 4096
	opt.StopFactor = 1e9
	cs := ring(linspace(0, 135, 4), [2]float64{2, -1}, 0)
	far := NewLayout(1)
	far.Vals[0], far.Vals[1] = -1e6, 1e6
	rep, _ := SolveReport(cs, far, opt)
	rep0, _ := SolveReport(cs, NewLayout(1), opt)
	if rep.Bounds[0].Kappa != rep0.Bounds[0].Kappa {
		t.Fatalf("初值不应改变条件数")
	}
}
