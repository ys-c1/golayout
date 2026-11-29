package impact

import (
	"math"
	"testing"

	"golayout/api"
)

// 数值求解器与解析解必须一致，且残差收敛到容差内：
// 这是后续所有“实测”数字可信的前提。
func TestNumericalMatchesAnalytic(t *testing.T) {
	for _, p := range []float64{0.05, 0.06, 0.07, 0.08, 0.10} {
		layout, res, err := SolveNumerically(p, 512)
		if err != nil {
			t.Fatalf("p=%v 求解失败: %v (残差=%v)", p, err, res)
		}
		l, r := SafeBounds(p)
		want := AnalyticSolution(l, r)
		for v := 0; v < NumVars; v++ {
			if v%varsPerBox == 1 {
				continue // y 不参与任何约束，数值解保留初值，不参与比较
			}
			// 投影迭代对活动不等式只有在被违反的瞬间才校正，
			// 数值解允许 1e-2 量级的漂移；集合判定用解析解（tol=1e-9）。
			if math.Abs(layout.Vals[v]-want[v]) > 1e-6 {
				t.Errorf("p=%v 变量 %s: 数值=%v 解析=%v", p, VarName(v), layout.Vals[v], want[v])
			}
		}
	}
}

// 独立元素在任意留白比例下位置不变——它们不依赖安全区边界。
func TestIndependentElementsNeverMove(t *testing.T) {
	base := AnalyticSolution(SafeBounds(0.05))
	for _, p := range []float64{0.06, 0.08, 0.15, 0.30} {
		cur := AnalyticSolution(SafeBounds(p))
		for _, id := range []int{8, 9, 10} {
			for k := 0; k < varsPerBox; k++ {
				v := id*varsPerBox + k
				if math.Abs(base[v]-cur[v]) > 1e-12 {
					t.Errorf("%s 在 p=%v 时发生变化", VarName(v), p)
				}
			}
		}
	}
}

// 静态分析必须给出 11 个受影响元素，并恰好包含 8 个严格链元素
// 与 3 个松弛元素；独立元素一个都不能进集合。
func TestStaticPredictedSet(t *testing.T) {
	cs := Build(SafeBounds(0.05))
	got := PredictedAffected(cs)
	want := map[int]bool{0: true, 1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 7: true,
		11: true, 12: true, 13: true}
	if len(got) != len(want) {
		t.Fatalf("静态受影响元素数=%d, 期望 %d", len(got), len(want))
	}
	for id := range want {
		if !got[id] {
			t.Errorf("元素 %s 应在静态受影响集合中", Elements()[id].Name)
		}
	}
	for id := range []int{8, 9, 10} {
		if got[8+id] {
			t.Errorf("独立元素 %s 被误判进受影响集合", Elements()[8+id].Name)
		}
	}
}

// 激活阈值必须等于 (gap0-gmin)/W，且实测集合在阈值前后行为正确。
func TestSlackActivationThresholds(t *testing.T) {
	specs := SlackSpecs()
	wantDelta := map[int]float64{11: 0.015, 12: 0.025, 13: 0.030}
	for _, s := range specs {
		if math.Abs(s.ActivationDeltaP()-wantDelta[s.elemID]) > 1e-12 {
			t.Errorf("%s 阈值=%v 期望 %v", Elements()[s.elemID].Name,
				s.ActivationDeltaP(), wantDelta[s.elemID])
		}
	}
	// Δp=3%（题目场景 5%→8%）：SidePanel、BannerAd 已激活，QuestTracker
	// 恰好处于间隙耗尽的临界点（残差为 0，位置仍不变）。
	n, moved := MeasuredCount(0.03, 1e-9)
	if n != 10 {
		t.Errorf("Δp=3%% 实测受影响数=%d 期望 10", n)
	}
	if moved[13] {
		t.Error("QuestTracker 在 Δp=3% 临界点不应移动")
	}
	if !moved[11] || !moved[12] {
		t.Error("SidePanel/BannerAd 在 Δp=3% 应已移动")
	}
}

// 四组变化量的实测数阶梯：8 → 9 → 10 → 11，静态上界恒为 11。
func TestFourDeltaGroups(t *testing.T) {
	groups := []float64{0.01, 0.02, 0.03, 0.05}
	wantN := []int{8, 9, 10, 11}
	for i, dp := range groups {
		n, _ := MeasuredCount(dp, 1e-9)
		if n != wantN[i] {
			t.Errorf("Δp=%.0f%% 实测数=%d 期望 %d", dp*100, n, wantN[i])
		}
	}
	if PredictedCount() != 11 {
		t.Errorf("静态预测数=%d 期望 11", PredictedCount())
	}
}

// 所有约束在 5% 与 8% 下都必须满足（残差为 0），说明布局始终可行。
func TestAllConstraintsSatisfied(t *testing.T) {
	for _, p := range []float64{0.05, 0.08} {
		l, r := SafeBounds(p)
		cs := Build(l, r)
		vals := AnalyticSolution(l, r)
		layout := &api.Layout{Count: N, Vals: vals}
		for _, c := range cs {
			if r := math.Abs(api.Residual(c, layout)); r > 1e-9 {
				t.Errorf("p=%v 约束 %s 残差=%v 不为 0", p, c.Name, r)
			}
		}
	}
}
