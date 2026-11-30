package main

import (
	"math"
	"testing"
)

func TestBarGeometry(t *testing.T) {
	// 题给锚点：7 位文本 56px；W=180、7 位条宽 100px。
	if got := digitW * 7; got != 56 {
		t.Fatalf("7 位文本宽应为 56，实为 %v", got)
	}
	if got := barAt(180, 56); got != 100 {
		t.Fatalf("W=180、7 位条宽应为 100，实为 %v", got)
	}
	// 线性缩短：每多一位条宽减 8px，与容器宽无关。
	for _, W := range []float64{160, 180, 240, 300} {
		for n := 5; n <= 9; n++ {
			if got := barAt(W, digitW*float64(n-1)) - barAt(W, digitW*float64(n)); got != digitW {
				t.Fatalf("W=%v n=%d 相邻位数条宽差应为 8，实为 %v", W, n, got)
			}
		}
	}
	// 文档中缩短超两成的格子。
	check := func(W float64, baseN, n int, wantOver bool) {
		t.Helper()
		base := barAt(W, digitW*float64(baseN))
		d := (base - barAt(W, digitW*float64(n))) / base
		if (d > 0.20) != wantOver {
			t.Fatalf("W=%v %d→%d 位缩短 %.3f 与预期 %v 不符", W, baseN, n, d, wantOver)
		}
	}
	check(160, 6, 9, true)  // 27.3%
	check(180, 6, 9, true)  // 22.2%
	check(160, 4, 7, true)  // 23.1%
	check(180, 4, 7, false) // 19.4%，未破两成
	check(240, 6, 9, false) // 14.3%
}

func TestFeasibilityThresholdAndFallbacks(t *testing.T) {
	opt := defaultTestOpts()
	for _, W := range []float64{160, 180, 240, 300} {
		bMin := barAt(W, digitW*6)
		// n<=6 可解，n=7 冲突：阈值 n*=6。
		for n := 4; n <= 6; n++ {
			l := newLayout1()
			if _, err := solveForTest(build(W, digitW*float64(n), bMin), l, opt); err != nil {
				t.Fatalf("W=%v n=%d 应可解: %v", W, n, err)
			}
		}
		l7 := newLayout1()
		cs7 := build(W, digitW*7, bMin)
		if _, err := solveForTest(cs7, l7, opt); err == nil {
			t.Fatalf("W=%v n=7 应报冲突", W)
		}
		// 冲突定位必须同时点到容器宽、文本宽、分配等式、保条宽四条。
		idx, _ := conflictsForTest(cs7, l7, opt)
		if len(idx) != 4 {
			t.Fatalf("W=%v 冲突约束应为 4 条，实为 %d 条: %v", W, len(idx), idx)
		}
	}
	// W=180 的两条退路。
	const W, bMin = 180.0, 108.0
	lWrap := newLayout1()
	if _, err := solveForTest(build(W, 0, bMin), lWrap, opt); err != nil {
		t.Fatalf("换行退路应可解: %v", err)
	}
	if math.Abs(lWrap.Vals[vBar]-(W-padK)) > 1e-6 {
		t.Fatalf("换行后 B 应为 %v，实为 %v", W-padK, lWrap.Vals[vBar])
	}
	lAbbr := newLayout1()
	if _, err := solveForTest(build(W, 36, bMin), lAbbr, opt); err != nil {
		t.Fatalf("缩写退路应可解: %v", err)
	}
	if math.Abs(lAbbr.Vals[vBar]-120) > 1e-6 {
		t.Fatalf("缩写后 B 应为 120，实为 %v", lAbbr.Vals[vBar])
	}
}
