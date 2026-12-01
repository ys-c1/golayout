package latency

import (
	"math"
	"testing"
)

const eps = 1e-9

func TestDeviationAndResidual(t *testing.T) {
	m := DefaultModel()
	lp := 2 * m.FrameMS
	d := m.Deviation(lp)
	if !floatEquals(d, lp+m.RenderMS) {
		t.Fatalf("偏差 D 应为 Lp+Lr，得到 %v", d)
	}
	if !floatEquals(m.Residual(lp, d), 0) {
		t.Fatalf("补偿 C=D 后残余应为 0，得到 %v", m.Residual(lp, d))
	}
}

func TestCompensationWindowFeasible(t *testing.T) {
	m := DefaultModel()
	// 同步上界 D+Tol 尚未触到手感预算时，区间为 [D-Tol, D+Tol]。
	lp := 1.0 * m.FrameMS // D = 1.5 帧 = 25 ms，D+Tol = 41.67 < 50
	w := m.CompensationWindow(lp)
	d := m.Deviation(lp)
	if !w.Feasible {
		t.Fatalf("应可行: %+v", w)
	}
	if !floatEquals(w.Lo, d-m.SyncTol) || !floatEquals(w.Hi, d+m.SyncTol) {
		t.Fatalf("区间应为 [D-Tol, D+Tol]，得到 [%v, %v]", w.Lo, w.Hi)
	}
}

func TestCompensationWindowUpperBoundByFeel(t *testing.T) {
	m := DefaultModel()
	// D = 3 帧 = 50 ms：同步允许上界 66.67 ms，被手感预算 50 ms 截断。
	lp := 2.5 * m.FrameMS
	w := m.CompensationWindow(lp)
	if !w.Feasible {
		t.Fatalf("应可行: %+v", w)
	}
	if !floatEquals(w.Hi, m.FeelMS) {
		t.Fatalf("上界应由手感预算决定 = %v，得到 %v", m.FeelMS, w.Hi)
	}
	if !floatEquals(w.Lo, m.Deviation(lp)-m.SyncTol) {
		t.Fatalf("下界应为 D-Tol，得到 %v", w.Lo)
	}
}

func TestCompensationWindowEmpty(t *testing.T) {
	m := DefaultModel()
	lp := m.MaxProjectionLatency() + 1e-6
	w := m.CompensationWindow(lp)
	if w.Feasible {
		t.Fatalf("超过最大投屏延迟后区间应为空: %+v", w)
	}
	if math.Abs(m.Residual(lp, m.BestComp(lp))) <= m.SyncTol {
		t.Fatalf("空区间时不应能对齐")
	}
}

func TestMaxProjectionLatency(t *testing.T) {
	m := DefaultModel()
	max := m.MaxProjectionLatency()
	if !floatEquals(max, m.FeelMS+m.SyncTol-m.RenderMS) {
		t.Fatalf("最大投屏延迟公式不符: %v", max)
	}
	if !m.CompensationWindow(max).Feasible {
		t.Fatal("边界处区间应恰好非空")
	}
	if m.CompensationWindow(max + 1e-3).Feasible {
		t.Fatal("越界后区间应为空")
	}
}

func TestBestCompAlignsWithinWindow(t *testing.T) {
	m := DefaultModel()
	for _, f := range []float64{0.5, 1, 1.5, 2} {
		lp := f * m.FrameMS
		c := m.BestComp(lp)
		if !m.SyncOK(m.Residual(lp, c)) {
			t.Fatalf("Lp=%.2f 帧时补偿 %.3f 后残余 %.3f 未对齐", f, c, m.Residual(lp, c))
		}
		if c < 0 || c > m.FeelMS+eps {
			t.Fatalf("补偿 %.3f 超出手感预算", c)
		}
	}
}

func TestBestCompSaturatesAtFeel(t *testing.T) {
	m := DefaultModel()
	lp := 4.2 * m.FrameMS
	c := m.BestComp(lp)
	if !floatEquals(c, m.FeelMS) {
		t.Fatalf("超出对齐能力时补偿应用满手感预算 %v，得到 %v", m.FeelMS, c)
	}
	if m.SyncOK(m.Residual(lp, c)) {
		t.Fatal("该投屏延迟下不应对齐")
	}
}

func TestFeedbackGrowsWithCompensation(t *testing.T) {
	m := DefaultModel()
	if !floatEquals(m.Feedback(0), 0) {
		t.Fatal("未补偿时额外反馈延迟应为 0")
	}
	if !floatEquals(m.Feedback(30), 30) {
		t.Fatal("反馈延迟应等于补偿量")
	}
}

func TestPhaseCDFMonotoneAndBounds(t *testing.T) {
	a, b := 25.0, 8.0
	prev := 0.0
	for s := -40.0; s <= 40.0; s += 0.25 {
		v := PhaseCDF(s, a, b)
		if v < prev-eps || v < -eps || v > 1+eps {
			t.Fatalf("CDF 非法: s=%v v=%v prev=%v", s, v, prev)
		}
		prev = v
	}
	if !floatEquals(PhaseCDF(-(a+b)-1, a, b), 0) {
		t.Fatal("下尾应为 0")
	}
	if !floatEquals(PhaseCDF(a+b+1, a, b), 1) {
		t.Fatal("上尾应为 1")
	}
}

func TestPhaseCDFMatchesDensityIntegral(t *testing.T) {
	// 数值积分核对：梯形分布密度在 [-a-b, a+b] 上积分为 1。
	a, b := 10.0, 4.0
	const h = 1e-4
	sum := 0.0
	for s := -(a + b); s < a+b; s += h {
		d := (PhaseCDF(s+h, a, b) - PhaseCDF(s, a, b)) / h
		sum += d * h
	}
	if math.Abs(sum-1) > 1e-6 {
		t.Fatalf("密度积分应为 1，得到 %v", sum)
	}
}

func TestPhaseStdGrowsAsRefreshDrops(t *testing.T) {
	hud := FrameMS
	lastStd := 0.0
	for _, hz := range []float64{60, 50, 30, 24} {
		std := PhaseStd(1000/hz, hud)
		if std < lastStd {
			t.Fatalf("刷新率降低时标准差不应减小: %.1fHz std=%v", hz, std)
		}
		lastStd = std
	}
}

func TestOverRatioAnalyticMatchesRecord(t *testing.T) {
	m := DefaultModel()
	for _, f := range []float64{0, 1, 2} {
		lp := f * m.FrameMS
		r := m.Residual(lp, m.BestComp(lp))
		want := m.OverRatio(r, m.FrameMS, m.FrameMS)
		got := m.Record(r, m.FrameMS, m.FrameMS, 400000, 42).Over
		if math.Abs(got-want) > 0.003 {
			t.Fatalf("Lp=%.2f 帧: 实测超标率 %.4f 与解析 %.4f 相差过大", f, got, want)
		}
	}
}

func TestRecordStdMatchesPhaseStd(t *testing.T) {
	m := DefaultModel()
	for _, hz := range []float64{60, 30} {
		tp := 1000 / hz
		st := m.Record(0, tp, m.FrameMS, 400000, 7)
		if math.Abs(st.Std-PhaseStd(tp, m.FrameMS)) > 0.15 {
			t.Fatalf("%.0fHz: 实测 std %.3f 与解析 %.3f 不符", hz, st.Std, PhaseStd(tp, m.FrameMS))
		}
	}
}

func TestMeanDrift(t *testing.T) {
	if !floatEquals(MeanDrift(1000.0/30, FrameMS), (1000.0/30-FrameMS)/2) {
		t.Fatal("均值漂移应为半个周期差")
	}
}

// TestRecalibratedOverRatioClosedForm 核对文档中的闭式：
// 重标定使均值残余为零后，Th <= Tp <= 3Th 时超标率为 (Tp-Th)^2/(4*Tp*Th)。
func TestRecalibratedOverRatioClosedForm(t *testing.T) {
	m := DefaultModel()
	th := m.FrameMS
	for _, hz := range []float64{60, 50, 30, 24} {
		tp := 1000 / hz
		want := (tp - th) * (tp - th) / (4 * tp * th)
		got := m.OverRatio(0, tp, th)
		if math.Abs(got-want) > 1e-6 {
			t.Fatalf("%.0fHz: 解析 %.6f 与闭式 %.6f 不符", hz, got, want)
		}
	}
}

// TestWindowWidthProfile 锁定区间宽度的分段形状：
// 1–2 帧内恒为 2Tol，超过 2 帧后线性收窄，4 帧处归零。
func TestWindowWidthProfile(t *testing.T) {
	m := DefaultModel()
	at := func(dFrames float64) float64 {
		// 反解 Lp 使 D = dFrames 帧。
		return m.CompensationWindow(dFrames*m.FrameMS - m.RenderMS).Width
	}
	for _, d := range []float64{1, 1.25, 1.5, 2} {
		if !floatEquals(at(d), 2*m.SyncTol) {
			t.Fatalf("D=%.2f 帧时宽度应为 2Tol，得到 %v", d, at(d))
		}
	}
	if w := at(3); !floatEquals(w, 2*m.SyncTol-m.FrameMS) {
		t.Fatalf("D=3 帧时宽度应为 1 帧，得到 %v", w)
	}
	if w := at(4); math.Abs(w) > 1e-6 {
		t.Fatalf("D=4 帧时宽度应为 0，得到 %v", w)
	}
}

func floatEquals(a, b float64) bool { return math.Abs(a-b) <= 1e-6 }
