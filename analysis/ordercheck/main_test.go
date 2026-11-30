package main

import (
	"math"
	"testing"

	"golayout/api"
)

// 事实一：相容、满秩的等式约束集，任何遍历顺序在足够迭代后收敛到同一点。
// 四层与六层图在 4096 轮后逐元素差 < 1e-9，且两种顺序都无冲突。
func TestConvergedLimitsAgree(t *testing.T) {
	cases := []*graph{graph4(1), graph4(1e6), graph6(1), graph6(1000)}
	for _, g := range cases {
		r := runGraph(g)
		last := r.Iterations[len(r.Iterations)-1]
		if last.ErrRow || last.ErrDepth {
			t.Fatalf("%s: 4096 轮仍报冲突 (row=%v depth=%v)", r.Graph, last.ErrRow, last.ErrDepth)
		}
		// 容差随坐标量级走：放大 10^6 后 ULP 本身约 1e-10 px，用相对判据。
		tol := 1e-9 * math.Max(1, r.Scale)
		if last.MaxDelta > tol {
			t.Fatalf("%s: 收敛后仍有 %.3g px 差异 (tol %g)", r.Graph, last.MaxDelta, tol)
		}
	}
}

// 事实二：固定轮数下的差异是单纯未收敛，不是顺序改变了解。
// 把坐标整体放大，同样轮数下的差异同步放大同样的倍数。
func TestDefaultIterationGapScalesWithCoordinates(t *testing.T) {
	a := runGraph(graph4(1e5))
	b := runGraph(graph4(1e6))
	ga := pickIter(a, 64)
	gb := pickIter(b, 64)
	if math.Abs(gb.MaxDelta/ga.MaxDelta-10) > 0.01 {
		t.Fatalf("放大 10 倍坐标后差异应放大 10 倍：%g -> %g", ga.MaxDelta, gb.MaxDelta)
	}
	if gb.MaxDelta < 1 {
		t.Fatalf("200 万像素量级下 64 轮应留下像素级差异，实测 %g", gb.MaxDelta)
	}
}

// 事实三：即使行优先顺序中没有任何边被提前求解（零逆序），64 轮下两种顺序仍有差异，
// 因为后访问元素的投影会推翻先前已满足的前向边，需要下一轮修正。
func TestZeroEarlyEdgesStillDiffers(t *testing.T) {
	g := graph4fwd2(1)
	if early := runGraph(g).EarlyEdges; len(early) != 0 {
		t.Fatalf("构造图应无提前求解的边，实际 %v", early)
	}
	it := pickIter(runGraph(g), 16)
	if it.MaxDelta < 1e-3 {
		t.Fatalf("零逆序图在 64 轮下仍应有差异，实测 %g", it.MaxDelta)
	}
	if l := pickIter(runGraph(g), 4096); l.MaxDelta > 1e-9 {
		t.Fatalf("零逆序图收敛后应无差异，实测 %g", l.MaxDelta)
	}
}

// 事实四：固定迭代轮数下「同层内无差异」不成立——未收敛的误差是全局的，
// 第 0 层没有任何层外输入，照样有像素级差异。
func TestSameLayerDiffersBeforeConvergence(t *testing.T) {
	it := pickIter(runGraph(graph4(1)), 16)
	if it.LayerMax[0] < 0.5 {
		t.Fatalf("未收敛时第 0 层应有像素级差异，实测 %g", it.LayerMax[0])
	}
}

// 事实五：真正的 2 px 顺序差异需要「同层矛盾」或「秩亏不等式」，与跨层依赖无关。
func TestConflictAExactTwoPixels(t *testing.T) {
	rep := runConflictA()
	if math.Abs(rep.SpreadX-2) > 1e-9 {
		t.Fatalf("同一变量上两条矛盾等式应相差 2，实测 %g", rep.SpreadX)
	}
}

func TestConflictBFeasibleButOrderDependent(t *testing.T) {
	rep := runConflictB()
	if rep.MaxResidual > 1e-9 {
		t.Fatalf("所有极限都应可行，最大残差 %g", rep.MaxResidual)
	}
	if math.Abs(rep.SpreadX-2) > 1e-9 {
		t.Fatalf("秩亏积极集应给出 2 px 顺序差异，实测 %g", rep.SpreadX)
	}
}

func pickIter(r result, iters int) iterRow {
	for _, it := range r.Iterations {
		if it.Iters == iters {
			return it
		}
	}
	panic("iteration not found")
}

var _ = api.Eq
