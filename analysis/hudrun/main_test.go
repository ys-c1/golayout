package main

import (
	"math"
	"testing"

	"golayout/internal/model"
)

// TestTwoPinLimitCycle 证明两约束抢一个变量时进入极限环：
// 每一轮高层把低层打成 10px，低层再把高层打成 10px，永不收敛。
func TestTwoPinLimitCycle(t *testing.T) {
	trace := twoPinDemo()
	for k, row := range trace {
		if math.Abs(row.AfterHighV) > 1e-12 || math.Abs(row.AfterLowV-10) > 1e-12 {
			t.Fatalf("第 %d 轮变量未在 0/10 间来回跳: %+v", k, row)
		}
		if math.Abs(row.LowResHigh-10) > 1e-12 {
			t.Fatalf("高层投影后低层残差应为 10px: %+v", row)
		}
		if math.Abs(row.HighResLow-10) > 1e-12 {
			t.Fatalf("低层投影后高层残差应为 10px: %+v", row)
		}
	}
}

// TestConsistentTableFlatEqualsLayered 层间无冲突时，分层与一次求解给出同一个点。
func TestConsistentTableFlatEqualsLayered(t *testing.T) {
	for _, tb := range tables() {
		for _, L := range []int{2, 3, 4} {
			rc := rebin(tb.Cons, L)
			vals, _, _ := layeredRun(rc, tb.Vars, L)
			flatVals, flatMax := flatRun(rc, tb.Vars)
			if d := maxPointDiff(vals, flatVals); d > 1e-9 {
				t.Errorf("%s L=%d 分层与一次求解的点不一致，差 %v", tb.Name, L, d)
			}
			if tb.Name == "T1_hud_anchor" && flatMax > 1e-9 {
				t.Errorf("%s 应完全满足，一次求解残差 %v", tb.Name, flatMax)
			}
		}
	}
}

// TestCrossCheckAPI 测量 harness 与 api.Solve 的最终最大残差必须一致。
func TestCrossCheckAPI(t *testing.T) {
	for _, tb := range tables() {
		for _, L := range []int{2, 3, 4} {
			rc := rebin(tb.Cons, L)
			if d := crossCheck(rc, tb.Vars); d > 1e-12 {
				t.Errorf("%s L=%d 与 api.Solve 对拍差 %v", tb.Name, L, d)
			}
		}
	}
}

// TestOverruleDirected 冲突表必须测到高层推翻低层的事件，且事件数随层数线性放大。
func TestOverruleDirected(t *testing.T) {
	conflictTables := map[string]int{
		"T2_hud_combat":   2, // 30px 冲突在两约束间分摊，稳态每轮 1 fresh + 1 worsen
		"T3_hud_skillbar": 3, // L=2 时三条边合并后仍有 3 个定向事件/轮
		"T4_hud_minimap":  2,
	}
	for _, tb := range tables() {
		base, ok := conflictTables[tb.Name]
		if !ok {
			continue
		}
		prev := -1
		for _, L := range []int{2, 3, 4} {
			rc := rebin(tb.Cons, L)
			_, _, events := layeredRun(rc, tb.Vars, L)
			n, stable := steadyStats(events, true)
			if !stable {
				t.Fatalf("%s L=%d 稳态事件数不稳定", tb.Name, L)
			}
			if n == 0 {
				t.Errorf("%s L=%d 应测到定向推翻事件", tb.Name, L)
			}
			if L == 2 && n != base {
				t.Errorf("%s L=2 稳态定向事件应为 %d，实为 %d", tb.Name, base, n)
			}
			// 抬高量 = L*n，层数增加而 n 不变时随 L 线性增长
			if prev >= 0 && n < prev {
				t.Errorf("%s 事件数不应随层数下降: %d -> %d", tb.Name, prev, n)
			}
			prev = n
		}
	}
}

// TestBudgetInterval 亚像素预算下：无冲突表全部可用，冲突表全部出局。
func TestBudgetInterval(t *testing.T) {
	for _, tb := range tables() {
		for _, L := range []int{2, 3, 4} {
			rc := rebin(tb.Cons, L)
			_, perLayer, _ := layeredRun(rc, tb.Vars, L)
			maxR := 0.0
			for _, v := range perLayer {
				if v > maxR {
					maxR = v
				}
			}
			want := tb.Name == "T1_hud_anchor"
			if got := maxR <= budgetPx; got != want {
				t.Errorf("%s L=%d 预算判定 want=%v got=%v (残差 %v)", tb.Name, L, want, got, maxR)
			}
		}
	}
}

// TestRebinKeepsTopEdge 验证向上取整映射保持最高/最低层的层间边。
func TestRebinKeepsTopEdge(t *testing.T) {
	cs := []model.Constraint{{Priority: 3}, {Priority: 0}}
	for _, L := range []int{2, 3, 4} {
		rb := rebin(cs, L)
		if rb[0].Priority <= rb[1].Priority {
			t.Fatalf("L=%d 最高层边被压平: %+v", L, rb)
		}
		if rb[0].Priority >= L || rb[1].Priority < 0 {
			t.Fatalf("L=%d 层级映射越界: %+v", L, rb)
		}
	}
}
