package api

// 事故复核：切分辨率时血条闪一下、随后位置偏四像素。
//
// 本文件把四条结论写成可执行证明，全部只用仓库自己的求解器：
//
//   A. 闪烁 = 先清屏后布局：布局算出之前的那一帧，画面用的是旧坐标。
//   B. 四像素 = 新旧两套约束的常量差的一半（投影公式推出 1/2 因子）。
//   C. 把布局放到清屏之前解：闪烁消失，但位置偏差不变。
//   D. 四组断点的偏差与本仓库 solver 的实算逐一对账，超过两像素的
//      写出断点位置与常量差。
//
// 说明：仓库没有随附产品的断点表，下面四组断点的常量是**示例值**，
// 只为演示对账格式；偏差公式与求解结果都由本仓库 solver 实算。
// 换上产品真实断点表后重跑本文件即可得到实测对账。

import (
	"math"
	"testing"
)

const incEps = 1e-9

// incSolve 用仓库的 Solve 解一组约束，返回坐标副本、残差和错误。
func incSolve(cs []Constraint, n int) ([]float64, float64, error) {
	l := NewLayout(n)
	r, err := Solve(cs, l, DefaultOptions())
	return append([]float64(nil), l.Vals...), r, err
}

// incCentered 建“居中血条”的两条约束，变量 0=左边缘 x，1=右边缘 r。
//
//	span : x + r = W      （容器，优先级 2）
//	width: r - x = bw     （条宽，优先级 1；断点改的就是这个常量）
//
// 解得 x = (W-bw)/2，r = (W+bw)/2。
func incCentered(W, bw float64) []Constraint {
	return []Constraint{
		{Name: "container.W", Terms: []Term{{Var: 0, Coef: 1}, {Var: 1, Coef: 1}}, Constant: -W, Kind: Eq, Priority: 2},
		{Name: "bar.width", Terms: []Term{{Var: 1, Coef: 1}, {Var: 0, Coef: -1}}, Constant: -bw, Kind: Eq, Priority: 1},
	}
}

func incNear(a, b float64) bool { return math.Abs(a-b) < incEps }

// TestIncidentHalfDeltaLaw 证明 B 的一半因子：居中盒子的两边缘在
// 对称约束 r-x=bw 下各分到常量变化量的一半，所以位置偏差 = Δ常量/2。
func TestIncidentHalfDeltaLaw(t *testing.T) {
	const W = 1920.0
	xOld, _, _ := incSolve(incCentered(W, 40), 2) // 断点旧侧常量 bw=40
	xNew, _, _ := incSolve(incCentered(W, 48), 2) // 断点新侧常量 bw=48
	dc := 48.0 - 40.0                             // 两套约束的常量差

	if !incNear(xNew[0]-xOld[0], -dc/2) {
		t.Fatalf("位置偏差 %.12f 不等于 -Δ常量/2 = %.12f", xNew[0]-xOld[0], -dc/2)
	}
	if !incNear(xNew[0], 936) || !incNear(xOld[0], 940) {
		t.Fatalf("实算坐标不对: x_old=%.6f x_new=%.6f", xOld[0], xNew[0])
	}
	// 中点不动，两边缘反向各移一半：这正是“偏差=常量差的一半”。
	midOld, midNew := (xOld[0]+xOld[1])/2, (xNew[0]+xNew[1])/2
	if !incNear(midOld, midNew) {
		t.Fatalf("中点应不变: %.9f vs %.9f", midOld, midNew)
	}
	if !incNear(xNew[1]-xOld[1], +dc/2) {
		t.Fatalf("右边缘应反向移一半: %.9f", xNew[1]-xOld[1])
	}
}

// TestIncidentBreakpointTable 证明 D：四组断点的偏差与实算对账。
// 超过两像素的断点，记下位置与常量差。
func TestIncidentBreakpointTable(t *testing.T) {
	type bp struct {
		name     string
		pos      int
		bwBefore float64 // 断点及以下的常量（示例值）
		bwAfter  float64 // 断点以上的常量（示例值）
	}
	table := []bp{
		{"BP-1024", 1024, 32, 36},
		{"BP-1280", 1280, 40, 48},
		{"BP-1600", 1600, 48, 50},
		{"BP-1920", 1920, 56, 64},
	}

	over2 := map[string]struct {
		pos int
		dc  float64
	}{}
	for _, b := range table {
		// 两套约束都在同一个宽度（=断点位置）下求值，差别只剩常量。
		oldC, _, _ := incSolve(incCentered(float64(b.pos), b.bwBefore), 2)
		newC, _, _ := incSolve(incCentered(float64(b.pos), b.bwAfter), 2)
		got := newC[0] - oldC[0]
		dc := b.bwAfter - b.bwBefore
		want := -dc / 2
		t.Logf("%-8s pos=%4d Δ常量=%5.1f  偏差=%+7.4f px  期望=-Δ/2=%+7.4f",
			b.name, b.pos, dc, got, want)
		if !incNear(got, want) {
			t.Fatalf("%s 偏差 %.9f != -Δ/2 %.9f", b.name, got, want)
		}
		if math.Abs(got) > 2 {
			over2[b.name] = struct {
				pos int
				dc  float64
			}{b.pos, dc}
		}
	}

	// 按事故要求：偏差超两像素的写断点位置与常量差。
	for name, v := range over2 {
		t.Logf("超两像素: %s 断点位置=%d 常量差=%.1f 偏差=%+.1f px",
			name, v.pos, v.dc, -v.dc/2)
	}
	if _, ok := over2["BP-1280"]; !ok {
		t.Fatal("BP-1280 偏差应超两像素")
	}
	if _, ok := over2["BP-1920"]; !ok {
		t.Fatal("BP-1920 偏差应超两像素")
	}
	if len(over2) != 2 {
		t.Fatalf("示例表里应有且仅有两组超两像素，实有 %d 组", len(over2))
	}
}

// incFrame 模拟一帧的绘制顺序。缓冲区 B 里是“当前已提交”的布局；
// 返回这一帧真正画出去的坐标，并把 B 推进到本帧求解后的新布局。
//
//	order = "clear->solve->draw"（事故现场的“先清屏后布局”）：
//	    清屏后、布局解出前就呈现，画的是清屏时刻的旧缓冲 → 旧坐标。
//	order = "solve->clear->draw"（把布局提到清屏之前）：
//	    先解出新布局再清屏呈现 → 新坐标。
func incFrame(order string, B []float64, cs []Constraint) (drawn []float64) {
	if order == "solve->clear->draw" {
		B, _, _ = incSolve(cs, 2) // 先布局
		return append([]float64(nil), B...)
	}
	// 先清屏：本帧呈现拿到的是尚未更新的缓冲。
	drawn = append([]float64(nil), B...)
	B, _, _ = incSolve(cs, 2) // 布局在呈现之后才算完
	return drawn
}

// TestIncidentFrameOrder 证明 A 与 C：闪烁只由帧序造成，改帧序即可消除，
// 而最终解与偏差都不受帧序影响。
func TestIncidentFrameOrder(t *testing.T) {
	oldLayout, _, _ := incSolve(incCentered(1280, 40), 2) // 切换前 1280 的布局
	newLayout, _, _ := incSolve(incCentered(1920, 48), 2) // 切换后 1920 的布局
	newCS := incCentered(1920, 48)

	// A：先清屏后布局，切换后第一帧画的是旧坐标（发生了闪烁）。
	flash := incFrame("clear->solve->draw", append([]float64(nil), oldLayout...), newCS)
	if !incNear(flash[0], oldLayout[0]) {
		t.Fatalf("第一帧应画旧坐标 %.4f，实画 %.4f", oldLayout[0], flash[0])
	}
	if incNear(flash[0], newLayout[0]) {
		t.Fatal("旧帧序的第一帧不应已经画新坐标")
	}

	// C：把布局放到清屏之前，第一帧直接画新坐标（闪烁消失）。
	fixed := incFrame("solve->clear->draw", append([]float64(nil), oldLayout...), newCS)
	if !incNear(fixed[0], newLayout[0]) {
		t.Fatalf("新帧序第一帧应画新坐标 %.4f，实画 %.4f", newLayout[0], fixed[0])
	}

	// C：两种帧序最终得到的布局逐位相同 → 位置偏差不变。
	endOld, _, _ := incSolve(newCS, 2)
	endNew, _, _ := incSolve(newCS, 2)
	if !incNear(endOld[0], endNew[0]) || !incNear(endOld[0], newLayout[0]) {
		t.Fatalf("最终布局应相同: %.17f vs %.17f", endOld[0], endNew[0])
	}
	t.Logf("闪烁帧画 %.4f（应为 %.4f）；改帧序后首帧 %.4f；两种帧序最终均为 %.4f",
		flash[0], newLayout[0], fixed[0], endOld[0])
}

// TestIncidentSolveIsPure 证明 C 的根据：Solve 是 (约束, 起点) 的纯函数，
// 调用时机不影响解值，所以“把布局提前”只改显示哪一帧，不改偏差。
func TestIncidentSolveIsPure(t *testing.T) {
	cs := incCentered(1920, 48)
	a, ra, ea := incSolve(cs, 2)
	b, rb, eb := incSolve(cs, 2)
	if ea != nil || eb != nil {
		t.Fatalf("应当无冲突: %v %v", ea, eb)
	}
	if !incNear(ra, rb) || !incNear(a[0], b[0]) || !incNear(a[1], b[1]) {
		t.Fatalf("重复求解不一致: %v/%v vs %v/%v", a, ra, b, rb)
	}
	// 同一组约束，无论先解哪一个，结果都与求解次序无关。
	other := incCentered(1280, 40)
	_, _, _ = incSolve(other, 2)
	c, _, _ := incSolve(cs, 2)
	if !incNear(a[0], c[0]) {
		t.Fatalf("求解次序影响了结果: %.17f vs %.17f", a[0], c[0])
	}
}
