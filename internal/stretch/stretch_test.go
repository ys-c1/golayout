package stretch

import (
	"fmt"
	"math"
	"os"
	"testing"

	"golayout/internal/model"
	"golayout/internal/solve"
)

func closeTo(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// solveOnce 用库里的投影迭代求解松手后的重排。
// 重排前没有隐藏锚点，各间距触发链式约束，64 次迭代收敛不到 1e-6
// （s=1.1 残差 0.016，s=1.6 残差 1.1），1000 次才降到 1e-12 量级。
func solveOnce(cs []model.Constraint, l *model.Layout) error {
	for k := 0; k < 1000; k++ {
		for _, p := range solve.Priorities(cs) {
			solve.Step(cs, l, p)
		}
	}
	if r := solve.MaxResidual(cs, l); r > 1e-6 {
		return fmt.Errorf("残差=%v", r)
	}
	return nil
}

// solveGaps 量解出来的相邻净距。
func solveGaps(l *model.Layout, n int) []float64 {
	gap := make([]float64, n-1)
	for i := 0; i+1 < n; i++ {
		x0, _, w0, _ := l.Box(i)
		x1, _, _, _ := l.Box(i + 1)
		gap[i] = x1 - (x0 + w0)
	}
	return gap
}

// minOf 返回切片最小值。
func minOf(v []float64) float64 {
	m := math.Inf(1)
	for _, x := range v {
		m = math.Min(m, x)
	}
	return m
}

// 第一步：拉伸中按旧约束缩放，间距按比例缩小。
// 每条间距都满足 gap(s) < gap(1)，且 gap(s)/gap(1) = 1 − (s−1)(w_i+w_j)/(2g_i) < 1；
// 间距缩小的速度与两侧宽度和成正比，与初始间距无关。
func TestScalingShrinksGapsProportionally(t *testing.T) {
	h := Example()
	for _, s := range []float64{1.0, 1.1, 1.3, 1.6} {
		g := h.SpectatorGaps(s)
		for i := range g {
			want := h.Gap[i] - (s-1)*(h.OldW[i]+h.OldW[i+1])/2
			if !closeTo(g[i], want) {
				t.Fatalf("s=%v i=%d gap=%v want=%v", s, i, g[i], want)
			}
			if s > 1 {
				ratio := g[i] / h.Gap[i]
				if !(ratio < 1) {
					t.Fatalf("s=%v 间距未缩小: %v", s, ratio)
				}
				wantRatio := 1 - (s-1)*(h.OldW[i]+h.OldW[i+1])/(2*h.Gap[i])
				if !closeTo(ratio, wantRatio) {
					t.Fatalf("s=%v i=%d 缩小比例=%v want=%v", s, i, ratio, wantRatio)
				}
			}
		}
	}
	// 结论：只要继续拉伸，至少有一对必然从正间距走到 0。
	if h.CrowdThreshold(1) <= 0 || math.IsInf(h.CrowdThreshold(1), 0) {
		t.Fatal("压住应可到达有限拉伸比")
	}
}

// 第二步之一：压住判据。阈值 s_c 是第 3 小的压住临界比。
func TestCrowdCriterion(t *testing.T) {
	h := Example()
	th := make([]float64, len(h.Gap))
	for i := range th {
		th[i] = h.CrowdThreshold(i)
	}
	// 逐对核对：在临界比处恰为 4，稍过一点就压住。
	for i := range th {
		g := h.SpectatorGaps(th[i])
		if math.Abs(g[i]-MinGap) > 1e-9 {
			t.Fatalf("i=%d 临界比 %v 处间距 %v 应为 %v", i, th[i], g[i], MinGap)
		}
		if cl := h.SpectatorGaps(th[i] + 1e-6); cl[i] >= MinGap {
			t.Fatalf("i=%d 过临界比后未压住: %v", i, cl[i])
		}
	}
	// 排序后的临界比：
	//   1.1388889 gap3(32,40)  1.15 gap1(36,44)  1.1842105 gap4(40,36)
	//   1.2105263 gap2(44,32)  1.2631579 gap0(40,36)
	// 到 1.1842105 时已有 3 对被压到 4 以下 → 压住对数首次超过 2。
	crowdAt := 1 + 14.0/76.0
	if !closeTo(h.CrowdThreshold(4), crowdAt) {
		t.Fatalf("gap4 临界比=%v want=%v", h.CrowdThreshold(4), crowdAt)
	}
	if got := h.CrowdAt(2); !closeTo(got, crowdAt) {
		t.Fatalf("CrowdAt(2)=%v want=%v", got, crowdAt)
	}
	if p := DefaultPolicy(); p.Crowded(h.SpectatorGaps(crowdAt-1e-6)) > p.MaxCrowd {
		t.Fatal("临界比下沿不应超限")
	}
	// 恰好达到阈值仍不算"超过"：边界取开区间，越过一点点才触发。
	if p := DefaultPolicy(); p.Crowded(h.SpectatorGaps(crowdAt)) != p.MaxCrowd {
		t.Fatal("临界比处压住对数应恰为阈值")
	}
	if p := DefaultPolicy(); p.Crowded(h.SpectatorGaps(crowdAt+1e-6)) <= p.MaxCrowd {
		t.Fatal("越过临界比应超限")
	}
}

// 第二步之二：位移判据。最大位移 = (s−1)·maxW/2，阈值 1+16/44。
func TestShiftCriterion(t *testing.T) {
	h := Example()
	for _, s := range []float64{1.0, 1.1, 1.3, 1.6} {
		want := (s - 1) * 44 / 2
		if !closeTo(h.MaxDisplacement(s), want) {
			t.Fatalf("s=%v 位移=%v want=%v", s, h.MaxDisplacement(s), want)
		}
	}
	shiftAt := 1 + 16.0/44.0
	if !closeTo(h.ShiftAt(8), shiftAt) {
		t.Fatalf("ShiftAt(8)=%v want=%v", h.ShiftAt(8), shiftAt)
	}
	if _, d := DefaultPolicy().Triggers(h, shiftAt-1e-6); d {
		t.Fatal("位移临界下沿不应触发")
	}
	// 位移判据取"超过"上限，恰好 8 像素仍不触发，越过才触发。
	if d := h.MaxDisplacement(shiftAt); !closeTo(d, 8) {
		t.Fatalf("临界比处位移=%v 应恰为 8", d)
	}
	if _, d := DefaultPolicy().Triggers(h, shiftAt+1e-6); !d {
		t.Fatal("越过临界比应触发")
	}
}

// 第三步：两条判据在 [1.1842105263, 1.3636363636) 里结论相反。
func TestConflictWindow(t *testing.T) {
	h := Example()
	p := DefaultPolicy()
	crowdAt, shiftAt := h.CrowdAt(p.MaxCrowd), h.ShiftAt(p.MaxShift)
	if !(crowdAt < shiftAt) {
		t.Fatalf("压住判据应早于位移判据: %v vs %v", crowdAt, shiftAt)
	}
	if !closeTo(crowdAt, 1+14.0/76.0) || !closeTo(shiftAt, 1+16.0/44.0) {
		t.Fatalf("区间端点=%v..%v", crowdAt, shiftAt)
	}
	for _, s := range []float64{(crowdAt + shiftAt) / 2, shiftAt - 1e-6} {
		crowd, shift := p.Triggers(h, s)
		if !crowd || shift {
			t.Fatalf("s=%v 应压住成立、位移未成立: crowd=%v shift=%v", s, crowd, shift)
		}
		if !p.Decide(h, s) {
			t.Fatalf("s=%v 压住判据优先，仲裁后应重排", s)
		}
		// 冲突的实质：已经压住，但位移仍在容忍内，早重排的代价就在这里。
		if d := h.MaxDisplacement(s); d >= p.MaxShift {
			t.Fatalf("s=%v 位移 %v 应仍在容忍内", s, d)
		}
	}
}

// 第四步：四组拉伸比例，压住对数与实测核对；超两对的写出比例、最小间距、位移差值。
func TestFourRatios(t *testing.T) {
	h := Example()
	p := DefaultPolicy()
	rows := []struct {
		s         float64
		wantCrowd int
		wantOver  int
	}{
		{1.0, 0, 0},
		{1.1, 0, 0},
		{1.3, 5, 3},
		{1.6, 5, 5},
	}
	for _, row := range rows {
		gap := h.SpectatorGaps(row.s)
		crowd, over := p.Crowded(gap), p.Overlaps(gap)

		// 实测：按中心与缩放尺寸重新摆框再量，逐对与推导值核对。
		cx, ws := h.Centers(), h.Widths(row.s)
		for i := range gap {
			rightI := cx[i] + ws[i]/2
			leftJ := cx[i+1] - ws[i+1]/2
			if got := leftJ - rightI; math.Abs(got-gap[i]) > 1e-9 {
				t.Fatalf("s=%v gap%d 实测=%v 推导=%v", row.s, i, got, gap[i])
			}
		}
		if crowd != row.wantCrowd || over != row.wantOver {
			t.Fatalf("s=%v 压住=%d 重叠=%d，期望 %d/%d", row.s, crowd, over, row.wantCrowd, row.wantOver)
		}

		mg := minOf(gap)
		shift := h.MaxDisplacement(row.s)
		if crowd > p.MaxCrowd {
			t.Logf("s=%.1f 压住对数=%d 超阈值 最小间距=%.4fpx 位移=%.4fpx 与位移上限差=%.4fpx",
				row.s, crowd, mg, shift, shift-p.MaxShift)
		} else {
			t.Logf("s=%.1f 压住对数=%d 未超阈值 最小间距=%.4fpx 位移=%.4fpx",
				row.s, crowd, mg, shift)
		}

		// 松手后重排一次：净距回到设计下限。
		cs, l := h.ReflowConstraintSet(row.s)
		if err := solveOnce(cs, l); err != nil {
			t.Fatalf("s=%v 重排求解失败: %v", row.s, err)
		}
		if got := minOf(solveGaps(l, len(h.OldW))); got < MinGapTarget-1e-6 {
			t.Fatalf("s=%v 重排后最小间距 %v", row.s, got)
		}
	}
}

// 冲突区间与仲裁规则的边界：区间外两条判据结论一致。
func TestArbitrationBoundary(t *testing.T) {
	h := Example()
	p := DefaultPolicy()
	crowdAt, shiftAt := h.CrowdAt(p.MaxCrowd), h.ShiftAt(p.MaxShift)
	// 下沿之前：都不触发。
	if c, d := p.Triggers(h, crowdAt-1e-6); c || d || p.Decide(h, crowdAt-1e-6) {
		t.Fatalf("下沿之前不应重排: crowd=%v shift=%v", c, d)
	}
	// 上沿之后：两条都触发，仲裁结果无争议。
	if c, d := p.Triggers(h, shiftAt); !c || !d || !p.Decide(h, shiftAt) {
		t.Fatalf("上沿之后应重排: crowd=%v shift=%v", c, d)
	}
	// 压住判据优先的代价：早重排在临界点放弃的位移余量。
	slack := p.MaxShift - h.MaxDisplacement(crowdAt)
	t.Logf("冲突区间=[%.10f, %.10f) 宽=%.10f 早重排放弃位移余量=%.4fpx",
		crowdAt, shiftAt, shiftAt-crowdAt, slack)
	if !(slack > 0) {
		t.Fatalf("临界点位移应仍有余量: %v", slack)
	}
}

func TestMain(m *testing.M) {
	fmt.Println("stretch: 示例 HUD 6 个元素，旧间距 9~14，最小间距 4px")
	os.Exit(m.Run())
}
