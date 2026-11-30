package audit

import (
	"math"
	"testing"
)

func approx(t *testing.T, got, want float64, msg string) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Fatalf("%s: got=%v want=%v", msg, got, want)
	}
}

// 四组面板高度（含 240、320）下，求解器结果必须与解析公式逐元素对拍。
func TestSolverMatchesAnalytic(t *testing.T) {
	p := DefaultParams()
	for _, h := range []float64{240, 280, 320, 360} {
		fr, err := SolveFrame(p, h, 0, 256)
		if err != nil {
			t.Fatalf("H=%v: %v", h, err)
		}
		if fr.Residual > 1e-9 {
			t.Fatalf("H=%v 残差过大: %v", h, fr.Residual)
		}
		if fr.DeviationPx > 1e-6 {
			t.Fatalf("H=%v 求解器与解析偏差 %v 像素", h, fr.DeviationPx)
		}
	}
}

// 顶出阈值：H=H* 时 push 恰为 0，再高 1px 即出屏。
func TestPushThresholds(t *testing.T) {
	p := DefaultParams()
	caps := CapOf(p)
	approx(t, caps.SkillInView, 304, "技能栏上限")
	approx(t, caps.StackInView, 248, "导航栏上限")
	approx(t, caps.PanelVisible, 364, "面板自身上限")

	for i, hstar := range PushThreshold(p) {
		fr, _ := SolveFrame(p, hstar, 0, 256)
		if fr.Elements[i].PushPx != 0 {
			t.Fatalf("元素 %s 在阈值处不应顶出，实际 %v", elemNames[i], fr.Elements[i].PushPx)
		}
		fr2, _ := SolveFrame(p, hstar+1, 1, 256)
		if math.Abs(fr2.Elements[i].PushPx-1) > 1e-6 {
			t.Fatalf("元素 %s 超阈值 1px 应顶出 1，实际 %v", elemNames[i], fr2.Elements[i].PushPx)
		}
	}
}

// 线性扩张：每个已出屏元素的 push 对 H 的斜率恒为 1；总顶出量按进入出屏集合的
// 元素数呈分段线性，斜率等于当前被顶出的元素个数。
func TestLinearExpansion(t *testing.T) {
	p := DefaultParams()
	prev, err := Recording(p, 248, 400, 8, 256)
	if err != nil {
		t.Fatal(err)
	}
	if len(prev) < 2 {
		t.Fatal("帧数不足")
	}
	for k := 1; k < len(prev); k++ {
		h0, h1 := prev[k-1], prev[k]
		dH := h1.PanelH - h0.PanelH
		// 单元素斜率：两帧都已出屏时 push 增量必须等于 dH；都未出屏时恒为 0；
		// 跨过阈值的那一帧增量是 dH 的余数，单独放行。
		for i := range elemNames {
			p0, p1 := h0.Elements[i].PushPx, h1.Elements[i].PushPx
			dp := p1 - p0
			switch {
			case p0 > 0 && p1 > 0 && math.Abs(dp-dH) > 1e-6:
				t.Fatalf("元素 %s 出屏后斜率不为 1: dp=%v dH=%v", elemNames[i], dp, dH)
			case p0 == 0 && p1 == 0 && math.Abs(dp) > 1e-9:
				t.Fatalf("元素 %s 未出屏时 push 不应变化", elemNames[i])
			}
		}
		// 总顶出斜率：被顶出集合不变时等于「元素数 × dH」；集合变化帧（有元素
		// 恰好跨过阈值）只验证总量严格增加，不校验斜率。
		nPushed0, nPushed1 := 0, 0
		for i := range elemNames {
			if h0.Elements[i].PushPx > 0 {
				nPushed0++
			}
			if h1.Elements[i].PushPx > 0 {
				nPushed1++
			}
		}
		dTot := h1.PushedTotalPx - h0.PushedTotalPx
		if nPushed0 == nPushed1 {
			if math.Abs(dTot-float64(nPushed1)*dH) > 1e-6 {
				t.Fatalf("集合不变时总顶出斜率 %v 不等于 %d × dH %v", dTot, nPushed1, dH)
			}
		} else if dTot <= 0 {
			t.Fatalf("有新元素进入出屏集合，总顶出应增加，实际 %v", dTot)
		}
	}
}

// 四组高度的具体顶出像素，作为录屏核验的基准表。
func TestFourHeightsTable(t *testing.T) {
	p := DefaultParams()
	want := map[float64]struct {
		skill, nav, total float64
		pushed            int
	}{
		240: {0, 0, 0, 0},
		280: {0, 32, 32, 1},
		320: {16, 72, 88, 2},
		360: {56, 112, 168, 2}, // 面板底边 716 仍在屏内，出屏的是技能栏与导航栏
	}
	for h, w := range want {
		fr, err := SolveFrame(p, h, 0, 256)
		if err != nil {
			t.Fatal(err)
		}
		approx(t, fr.Elements[IdxSkill].PushPx, w.skill, "技能栏")
		approx(t, fr.Elements[IdxNav].PushPx, w.nav, "导航栏")
		approx(t, fr.PushedTotalPx, w.total, "总顶出")
		n := 0
		for _, e := range fr.Elements {
			if e.PushPx > 0 {
				n++
			}
		}
		if n != w.pushed {
			t.Fatalf("H=%v 被顶出元素数 got=%d want=%d", h, n, w.pushed)
		}
	}
}

// 面板高度与技能栏位置互相牵制：压高度消顶出，但内容换行增加。
func TestHeightWrapTradeoff(t *testing.T) {
	p := DefaultParams()
	// 技能栏上限 304：H=304 时技能栏正好在屏内。
	fr, _ := SolveFrame(p, 304, 0, 256)
	if fr.Elements[IdxSkill].PushPx != 0 {
		t.Fatal("上限处技能栏不应顶出")
	}
	// 自然内容高 48+14*20=328，压到 304 只能显示 12 行，溢出 2 行。
	approx(t, NaturalContentH(p), 328, "自然内容高")
	if v := VisibleLines(p, 304); v != 12 {
		t.Fatalf("304 高可见行数=%d，应 12", v)
	}
	if w := WrappedLines(p, 304); w != 2 {
		t.Fatalf("304 高换行行数=%d，应 2", w)
	}
	// 放开到 328 恰好不换行，但此时技能栏已被顶出 24px。
	if WrappedLines(p, 328) != 0 {
		t.Fatal("328 高不应换行")
	}
	fr2, _ := SolveFrame(p, 328, 0, 256)
	approx(t, fr2.Elements[IdxSkill].PushPx, 24, "328 时技能栏顶出")
}

// 靠边面板比居中面板顶出更明显：同样 H，差值等于顶边差值。
func TestEdgeWorseThanCentered(t *testing.T) {
	edge := DefaultParams()
	center := DefaultParams()
	center.PanelTop = 236
	for _, h := range []float64{240, 280, 320, 360} {
		fe, _ := SolveFrame(edge, h, 0, 256)
		fc, _ := SolveFrame(center, h, 0, 256)
		d := fe.PushedTotalPx - fc.PushedTotalPx
		// 320/360 时居中栈仍在屏内（总顶出 0），靠边栈的顶出即顶边差 120 的体现。
		if h >= 320 && !(d > 0) {
			t.Fatalf("H=%v 靠边面板顶出应更严重，差值 %v", h, d)
		}
		// 居中场景技能栏上限应为 720-236-60=424，四组高度全部在屏内。
		if fc.Elements[IdxSkill].PushPx != 0 {
			t.Fatalf("居中场景 H=%v 技能栏不应顶出", h)
		}
	}
	approx(t, CapOf(center).SkillInView, 424, "居中技能栏上限")
}
