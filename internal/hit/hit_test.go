package hit

import (
	"math"
	"testing"
)

// TestClickableIsFunctionOfAlpha 验证修复后可点击性只取决于透明度：
// alpha=0 永不命中，达到门限才可点。
func TestClickableIsFunctionOfAlpha(t *testing.T) {
	if Clickable(0, 0.10) {
		t.Fatal("alpha=0 必须不可点")
	}
	if Clickable(0.09, 0.10) {
		t.Fatal("低于门限不可点")
	}
	if !Clickable(0.10, 0.10) {
		t.Fatal("达到门限应可点")
	}
}

// TestStaleFlagHitsAtZeroAlpha 复现技术债：标志未清时，
// 可见透明度降到零仍然命中，且结果与 alpha 无关。
func TestStaleFlagHitsAtZeroAlpha(t *testing.T) {
	if !StaleClickable(true, 0) {
		t.Fatal("技术债复现失败：flag=true 时 alpha=0 仍应命中")
	}
	if StaleClickable(false, 1) {
		t.Fatal("flag=false 时不应命中")
	}
}

// TestMisfireProbAlphaIndependent 证明误触概率只由不可见可点面积决定：
// 同一面积、不同透明度下概率相同，即与透明度数值无关。
func TestMisfireProbAlphaIndependent(t *testing.T) {
	p1 := MisfireProb(InvisibleClickableFrac(0.05, 0.15, 0.10))
	p2 := MisfireProb(InvisibleClickableFrac(0.05, 0.25, 0.10))
	if p1 != p2 || p1 != 0.05 {
		t.Fatalf("误触概率应只取决于面积: %v %v", p1, p2)
	}
	if InvisibleClickableFrac(0.05, 0.30, 0.10) != 0 {
		t.Fatal("达到可见门限后不存在不可见可点区域")
	}
}

// TestGhostWindowAndExpectation 核对鬼影窗口与期望误触次数。
func TestGhostWindowAndExpectation(t *testing.T) {
	if w := GhostWindow(0.10); math.Abs(w-0.20) > 1e-12 {
		t.Fatalf("tau=0.10 的鬼影窗口应为 0.20，实为 %v", w)
	}
	if w := GhostWindow(VisibleAlpha); w != 0 {
		t.Fatalf("门限取可见门限时不应有鬼影窗口，实为 %v", w)
	}
	if e := ExpectedMisfires(1000, 0.02, 0.10); math.Abs(e-4.0) > 1e-9 {
		t.Fatalf("2%% 面积、tau=0.10 期望应为 4，实为 %v", e)
	}
	if e := ExpectedMisfires(1000, 0.05, 0.10); math.Abs(e-10.0) > 1e-9 {
		t.Fatalf("5%% 面积、tau=0.10 期望应为 10，实为 %v", e)
	}
}

// TestSimulateMatchesTheory 四组（面积 2%/5% × 门限 10%/30%）的
// 蒙特卡洛实测与理论期望核对，容差取 ±3 个标准差。
func TestSimulateMatchesTheory(t *testing.T) {
	type row struct {
		name     string
		areaFrac float64
		tau      float64
	}
	groups := []row{
		{"2%/门限10%", 0.02, 0.10},
		{"5%/门限10%", 0.05, 0.10},
		{"2%/门限30%", 0.02, 0.30},
		{"5%/门限30%", 0.05, 0.30},
	}
	const seed = 14
	const n = 1000
	for _, g := range groups {
		want := ExpectedMisfires(n, g.areaFrac, g.tau)
		got := Simulate(seed, n, g.areaFrac, g.tau)
		d := math.Abs(float64(got) - want)
		tol := 3 * math.Sqrt(want) // 期望为 0 时容差为 0，实测必须也是 0
		if d > tol {
			t.Fatalf("%s: 实测 %d 偏离期望 %.1f 过远（±%.2f）", g.name, got, want, tol)
		}
		t.Logf("%s 期望=%.1f 实测=%d 鬼影窗口=%.2f 时间平均不可见可点面积占屏幕=%.4f",
			g.name, want, got, GhostWindow(g.tau), g.areaFrac*GhostWindow(g.tau))
	}
}
