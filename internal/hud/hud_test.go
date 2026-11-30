package hud

import (
	"math"
	"testing"
)

func setOf(xs []string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	return m
}

func TestScenarioCounts(t *testing.T) {
	scs, err := Scenarios()
	if err != nil {
		t.Fatal(err)
	}
	wantN := []int{8, 16, 24, 32}
	wantSeeds := []int{3, 5, 8, 10}
	wantSpill := []int{1, 4, 6, 8}
	for i, sc := range scs {
		if sc.N != wantN[i] {
			t.Fatalf("%s: 元素数=%d 期望 %d", sc.Name, sc.N, wantN[i])
		}
		seeds := sc.Graph.TimeSeeds()
		if len(seeds) != wantSeeds[i] {
			t.Fatalf("%s: 时间量种子=%d 期望 %d", sc.Name, len(seeds), wantSeeds[i])
		}
		T := sc.Graph.Closure(seeds)
		R, spill := sc.Graph.NaiveSet(T)
		if len(spill) != wantSpill[i] {
			t.Fatalf("%s: 外溢=%d 期望 %d (%v)", sc.Name, len(spill), wantSpill[i], spill)
		}
		// 朴素集合必须覆盖闭包，否则会漏算。
		tSet, rSet := setOf(T), setOf(R)
		for id := range tSet {
			if !rSet[id] {
				t.Fatalf("%s: 朴素重算漏掉闭包元素 %s", sc.Name, id)
			}
		}
		// 最优顺序长度恰为闭包大小，且是合法拓扑序。
		order, err := sc.Graph.OptimalOrder(T)
		if err != nil {
			t.Fatal(err)
		}
		if len(order) != len(T) {
			t.Fatalf("%s: 最优顺序长度 %d != 闭包大小 %d", sc.Name, len(order), len(T))
		}
		pos := map[string]int{}
		for k, id := range order {
			pos[id] = k
		}
		for _, id := range order {
			for _, d := range sc.Graph.Elems[id].Deps {
				if p, ok := pos[d]; ok && p > pos[id] {
					t.Fatalf("%s: 顺序非法，依赖 %s 排在 %s 之后", sc.Name, d, id)
				}
			}
		}
	}
}

func TestSixteenElementClosure(t *testing.T) {
	scs, _ := Scenarios()
	sc := scs[1]
	if sc.N != 16 {
		t.Fatalf("第二组应为 16 元素，实为 %d", sc.N)
	}
	g := sc.Graph
	T := g.Closure(g.TimeSeeds())
	want := setOf([]string{
		"TimerText", "ScoreText", "BuffPanel", "BuffIcon1",
		"MinimapPanel", "Crosshair",
	})
	if len(T) != len(want) {
		t.Fatalf("闭包大小=%d 期望 6: %v", len(T), T)
	}
	for id := range want {
		if !setOf(T)[id] {
			t.Fatalf("闭包缺少 %s", id)
		}
	}
	R, spill := g.NaiveSet(T)
	wantSpill := setOf([]string{"BuffIcon2", "BuffLabel", "MapCanvas", "MapLabel"})
	if len(spill) != len(wantSpill) {
		t.Fatalf("外溢集合=%v 期望 4 个", spill)
	}
	for id := range wantSpill {
		if !setOf(spill)[id] {
			t.Fatalf("外溢缺少 %s", id)
		}
	}
	if len(R) != 10 {
		t.Fatalf("朴素重算量=%d 期望 10", len(R))
	}
}

func TestFreezeSnapshotStaysFrozen(t *testing.T) {
	scs, _ := Scenarios()
	g := scs[1].Graph
	eng, err := NewEngine(g)
	if err != nil {
		t.Fatal(err)
	}
	t0, t1 := 10.0, 13.5
	f0 := eng.FullRelayout(t0)
	snap := Freeze(t0, f0)

	// 暂停期间外部时钟继续走、引擎继续被别人驱动，快照必须原样不动。
	eng.FullRelayout(t1)
	if err := snap.Equal(f0, 1e-12); err != nil {
		t.Fatalf("冻结快照发生漂移: %v", err)
	}
	if math.Abs(snap.Time-t0) > 1e-12 {
		t.Fatalf("快照时间被改写: %v", snap.Time)
	}
}

func TestRecomputeMatchesFullRelayout(t *testing.T) {
	scs, _ := Scenarios()
	t0, t1 := 10.0, 13.5
	for _, sc := range scs {
		eng, err := NewEngine(sc.Graph)
		if err != nil {
			t.Fatal(err)
		}
		f0 := eng.FullRelayout(t0)
		T := sc.Graph.Closure(sc.Graph.TimeSeeds())

		// 最优：仅重算闭包，按逆拓扑序。
		order, _ := sc.Graph.OptimalOrder(T)
		gotOpt, workOpt := eng.Recompute(f0, order, t1)

		// 朴素：闭包 + 一次性子树外溢，同样按拓扑序求值。
		R, _ := sc.Graph.NaiveSet(T)
		rOrder, _ := sc.Graph.OptimalOrder(R)
		gotNaive, workNaive := eng.Recompute(f0, rOrder, t1)

		full := eng.FullRelayout(t1)
		if err := framesEqual(gotOpt, full, 1e-9); err != nil {
			t.Fatalf("%s: 最优重算与整树重算不一致: %v", sc.Name, err)
		}
		if err := framesEqual(gotNaive, full, 1e-9); err != nil {
			t.Fatalf("%s: 朴素重算与整树重算不一致: %v", sc.Name, err)
		}
		if workOpt != len(T) {
			t.Fatalf("%s: 最优实测工作量 %d != 闭包 %d", sc.Name, workOpt, len(T))
		}
		if workNaive != len(R) {
			t.Fatalf("%s: 朴素实测工作量 %d != 预测 %d", sc.Name, workNaive, len(R))
		}

		// 闭包外的元素在 t1 相对 t0 必须确实没变（它们与时间量无关）。
		inT := setOf(T)
		for id, a := range f0 {
			if inT[id] {
				continue
			}
			if a != full[id] {
				t.Fatalf("%s: 非闭包元素 %s 不应变化却发生了变化", sc.Name, id)
			}
		}
	}
}

func TestBadGraphRejected(t *testing.T) {
	if _, err := NewGraph([]Elem{{ID: "a"}, {ID: "b", Parent: "x"}}); err == nil {
		t.Fatal("父节点不存在应报错")
	}
	if _, err := NewGraph([]Elem{
		{ID: "a", Deps: []string{"b"}},
		{ID: "b", Deps: []string{"a"}},
	}); err == nil {
		t.Fatal("依赖环应报错")
	}
}

func framesEqual(a, b map[string]Frame, eps float64) error {
	if len(a) != len(b) {
		return errFrame("长度不一致")
	}
	for id, fa := range a {
		fb, ok := b[id]
		if !ok {
			return errFrame("缺少 " + id)
		}
		for k, va := range [4]float64{fa.X, fa.Y, fa.W, fa.H} {
			vb := [4]float64{fb.X, fb.Y, fb.W, fb.H}[k]
			if math.Abs(va-vb) > eps {
				return errFrame(id + " 数值不一致")
			}
		}
	}
	return nil
}

type errFrame string

func (e errFrame) Error() string { return string(e) }
