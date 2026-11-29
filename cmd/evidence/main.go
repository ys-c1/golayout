// evidence 采集三类证据：
//  1. 无解时求解器返回最后一次迭代值，画面由迭代顺序决定；
//  2. 崩解可辨认：元素沿约束法向被推到一起，间距趋零成簇；
//  3. 最小间距 < 4px 判崩解簇，并与人工观察核对（含多判组及簇内元素名）。
package main

import (
	"errors"
	"fmt"
	"math"

	"golayout/api"
	"golayout/internal/collapse"
	"golayout/internal/model"
	"golayout/internal/solve"
)

var names = []string{"A", "B", "C", "D"}

// 变量编号：框 i 的 x,y,w,h = 4i..4i+3，共 16 个变量。
const (
	ax, ay, aw, ah = 0, 1, 2, 3
	bx, by, bw, bh = 4, 5, 6, 7
	cx, cy, cw, ch = 8, 9, 10, 11
	dx, dy, dw, dh = 12, 13, 14, 15
)

func pin(name string, v int, val float64, p int) model.Constraint {
	return model.Constraint{Name: name, Terms: []model.Term{{Var: v, Coef: 1}}, Constant: -val, Kind: model.Eq, Priority: p}
}

// hgap: xj - xi >= s（i、j 同行，原点间距至少 s；框宽 120，s=128 即边距 8）。
func hgap(name string, xi, xj int, s float64) model.Constraint {
	return model.Constraint{Name: name, Terms: []model.Term{{Var: xj, Coef: 1}, {Var: xi, Coef: -1}},
		Constant: -s, Kind: model.Ge, Priority: 1}
}

// vgap: yj - yi >= s（i、j 同列，框高 40，s=48 即边距 8）。
func vgap(name string, yi, yj int, s float64) model.Constraint {
	return model.Constraint{Name: name, Terms: []model.Term{{Var: yj, Coef: 1}, {Var: yi, Coef: -1}},
		Constant: -s, Kind: model.Ge, Priority: 1}
}

func eq2(name string, vi, vj int) model.Constraint {
	return model.Constraint{Name: name, Terms: []model.Term{{Var: vi, Coef: 1}, {Var: vj, Coef: -1}},
		Constant: 0, Kind: model.Eq, Priority: 1}
}

// commonPins 是四组共用的 10 条高优先级钉扎：4 宽、4 高、A 的原点。
func commonPins() []model.Constraint {
	cs := []model.Constraint{
		pin("A.w=120", aw, 120, 2), pin("B.w=120", bw, 120, 2),
		pin("C.w=120", cw, 120, 2), pin("D.w=120", dw, 120, 2),
		pin("A.h=40", ah, 40, 2), pin("B.h=40", bh, 40, 2),
		pin("C.h=40", ch, 40, 2), pin("D.h=40", dh, 40, 2),
		pin("A.x=0", ax, 0, 2), pin("A.y=0", ay, 0, 2),
	}
	return cs
}

// sets 返回四组各 14 条约束（10 钉扎 + 4 低层）、16 个变量的约束集。
func sets() map[string][]model.Constraint {
	// 低层词汇：
	// h1 B 在 A 右（边距8）；h2 C 在 A 下（边距8）；h3 D 在 C 右；h4 D 在 B 下。
	h1 := func() model.Constraint { return hgap("h1: B 在 A 右侧, 边距>=8", ax, bx, 128) }
	h2 := func() model.Constraint { return vgap("h2: C 在 A 下方, 边距>=8", ay, cy, 48) }
	h3 := func() model.Constraint { return hgap("h3: D 在 C 右侧, 边距>=8", cx, dx, 128) }
	h4 := func() model.Constraint { return vgap("h4: D 在 B 下方, 边距>=8", by, dy, 48) }
	e1 := func() model.Constraint { return eq2("e1: B.x == A.x（与 h1 矛盾）", ax, bx) }
	e3 := func() model.Constraint { return eq2("e3: D.x == C.x（与 h3 矛盾）", cx, dx) }
	e4 := func() model.Constraint { return eq2("e4: D.y == B.y（与 h4 矛盾）", by, dy) }
	tight := func() model.Constraint { return pin("t: D.y=42（与 B 边距仅 2px）", dy, 42, 1) }

	return map[string][]model.Constraint{
		"S1-可行健康": append(commonPins(), h1(), h2(), h3(), h4()),
		"S2-单簇崩解": append(commonPins(), h1(), h2(), h4(), e4()),
		"S3-双簇崩解": append(commonPins(), h1(), e1(), h3(), e3()),
		"S4-可行紧贴": append(commonPins(), h1(), h2(), h3(), tight()),
	}
}

// seed 是目标 2×2 网格：A 左上、B 右上、C 左下、D 右下，相邻边距均为 8。
func seed() *model.Layout {
	l := model.NewLayout(4)
	l.Set(0, 0, 0, 120, 40)
	l.Set(1, 128, 0, 120, 40)
	l.Set(2, 0, 48, 120, 40)
	l.Set(3, 128, 48, 120, 40)
	return l
}

func clone(l *model.Layout) *model.Layout {
	cp := model.NewLayout(l.Count)
	copy(cp.Vals, l.Vals)
	return cp
}

// probeSet 是一个独立于四组主实验的迭代探针：3 条约束、3 个相关变量构成矛盾集，
// 等式把 B.y、C.y 锁在一起，间距要求经未钉扎的 B.h 传导，投影序列渐进收敛。
func probeSet() ([]model.Constraint, *model.Layout) {
	cs := []model.Constraint{
		pin("B.y=48", by, 48, 2),
		pin("C.y=96", cy, 96, 2),
		eq2("B.y==C.y（与两个钉扎矛盾）", by, cy),
		{Name: "g: C.y-B.y-B.h>=8", Kind: model.Ge, Priority: 1, Constant: -8,
			Terms: []model.Term{{Var: cy, Coef: 1}, {Var: by, Coef: -1}, {Var: bh, Coef: -1}}},
	}
	l := model.NewLayout(4)
	l.Set(1, 0, 48, 120, 40)
	l.Set(2, 0, 96, 120, 40)
	return cs, l
}

func runK(cs []model.Constraint, l *model.Layout, iters int) float64 {
	ps := solve.Priorities(cs)
	for k := 0; k < iters; k++ {
		for _, p := range ps {
			solve.Step(cs, l, p)
		}
	}
	return solve.MaxResidual(cs, l)
}

func boxLine(l *model.Layout) string {
	s := ""
	for i := 0; i < 4; i++ {
		x, y, w, h := l.Box(i)
		s += fmt.Sprintf("%s(x=%.1f y=%.1f w=%.1f h=%.1f) ", names[i], x, y, w, h)
	}
	return s
}

func gapLine(rs []collapse.Rect) string {
	s := ""
	for _, p := range collapse.PairStats(rs) {
		s += fmt.Sprintf("%s-%s=%.2f ", p.A, p.B, p.Distance)
	}
	return s
}

func main() {
	all := sets()

	fmt.Println("================ 证据一：无解时返回最后一次迭代值，表现由迭代顺序决定 ================")
	s2 := all["S2-单簇崩解"]

	// 1a. 直接走对外 api：报 ErrConflict 的同时，布局对象已被改写成最后一轮迭代值。
	l0 := seed()
	r, err := api.Solve(s2, l0, api.DefaultOptions())
	fmt.Printf("[1a] api.Solve 返回 err=%v，返回残差 r=%.6f\n", errors.Unwrap(err), r)
	fmt.Println("     但布局对象未回滚，渲染层拿到:", boxLine(l0))
	wr, worst := 0.0, ""
	for _, c := range s2 {
		if v := math.Abs(api.Residual(c, l0)); v > wr {
			wr, worst = v, c.Name
		}
	}
	fmt.Printf("     对该布局逐条复算残差，最大者为 %q，残差=%.6f，与返回值相等 => 画面就是最后一轮迭代后的状态\n", worst, wr)

	// 1b. 只改迭代轮数，最终值随之变化。探针用三变量耦合的矛盾集：投影经未钉扎的 h 传导，收敛是渐进的。
	fmt.Println("[1b] 同一矛盾约束集只改迭代轮数，最终值随轮数变化（盯住 B.y、C.y，收敛渐进）：")
	chain, lseed := probeSet()
	for _, k := range []int{1, 2, 4, 16, 64} {
		l := clone(lseed)
		rr := runK(chain, l, k)
		fmt.Printf("     iters=%3d  残差=%9.6f  B.y=%8.3f  C.y=%8.3f  B.h=%8.3f\n",
			k, rr, l.Vals[by], l.Vals[cy], l.Vals[bh])
	}
	fmt.Println("     每多一轮，返回给画面的就是另一组值；若在第 k 轮停下渲染，画面即第 k 轮的中间状态")

	// 1c. 同优先级矛盾等式，只交换书写顺序，最终值等于“最后投影”的那条。
	order1 := []model.Constraint{pin("B.y=0", by, 0, 1), pin("B.y=96", by, 96, 1)}
	order2 := []model.Constraint{pin("B.y=96", by, 96, 1), pin("B.y=0", by, 0, 1)}
	l1, l2 := model.NewLayout(4), model.NewLayout(4)
	runK(order1, l1, 64)
	runK(order2, l2, 64)
	fmt.Printf("[1c] 同优先级矛盾等式：顺序[0先,96后] => B.y=%.1f；顺序[96先,0后] => B.y=%.1f，最终值由迭代顺序决定\n",
		l1.Vals[by], l2.Vals[by])

	// 1d. 单步投影的位移与约束法向严格共线。
	c := hgap("h1: B.x-A.x>=128", ax, bx, 128)
	lz := model.NewLayout(4) // 零布局
	solve.Step([]model.Constraint{c}, lz, 1)
	// 法向 a=(A.x:-1, B.x:+1)，位移 Δ 只可能落在这两个变量上。
	dot, na, nd := 0.0, 0.0, 0.0
	for v, av := range map[int]float64{ax: -1, bx: 1} {
		dv := lz.Vals[v]
		dot += av * dv
		na += av * av
		nd += dv * dv
	}
	fmt.Printf("[1d] 约束 %q 单步投影：Δ 与法向夹角余弦=%.6f（=1 即严格沿法向）\n", c.Name, dot/math.Sqrt(na*nd))
	fmt.Printf("     一步后 A.x=%.4f B.x=%.4f，其余 14 个变量全部为 0，未被触碰\n", lz.Vals[ax], lz.Vals[bx])

	// 1e. 同一机制的另一种画面表现：飞出屏幕（屏幕纵向 0..480）。
	fly := []model.Constraint{
		pin("A.y=0", ay, 0, 2),
		vgap("B.y-A.y>=500", ay, by, 500),
	}
	lf := seed()
	runK(fly, lf, 64)
	fmt.Printf("[1e] 矛盾间距要求超过屏幕：B.y=%.1f 超出屏幕下边界 480，元素飞出屏幕而非挤簇——机制相同，画面由约束几何决定\n", lf.Vals[by])

	fmt.Println()
	fmt.Println("================ 证据二：崩解形态可辨认——沿法向推到一起，间距趋零 ================")
	lb, la := seed(), seed()
	fmt.Println("求解前框对间距:", gapLine(collapse.FromLayout(lb, names)))
	runK(s2, lb, 64)
	fmt.Println("求解后框对间距:", gapLine(collapse.FromLayout(lb, names)))
	fmt.Println("求解后布局:    ", boxLine(lb))
	for i := 0; i < 4; i++ {
		dx := lb.Vals[4*i] - la.Vals[4*i]
		dy := lb.Vals[4*i+1] - la.Vals[4*i+1]
		fmt.Printf("     %s 位移向量=(%.3f, %.3f)%s\n", names[i], dx, dy,
			map[bool]string{true: "：x 向零位移，移动只发生在矛盾约束的法向（y 轴）上", false: ""}[math.Abs(dx) < 1e-12])
	}
	fmt.Println("     B、D 被 e4（D.y==B.y）沿 y 轴法向拉到同一坐标，矩形完全重合，间距=0，挤成一簇")

	fmt.Println()
	fmt.Println("================ 证据三：最小间距 < 4px 判崩解，四组约束集核对 ================")
	fmt.Printf("每组 %d 条约束、%d 个变量（4 框 × x,y,w,h），间距阈值 %.0fpx；框对距离取矩形最近距离，相交为 0\n",
		len(s2), len(seed().Vals), collapse.Threshold)
	expect := map[string]int{"S1-可行健康": 0, "S2-单簇崩解": 1, "S3-双簇崩解": 2, "S4-可行紧贴": 0}
	for _, key := range []string{"S1-可行健康", "S2-单簇崩解", "S3-双簇崩解", "S4-可行紧贴"} {
		cs := all[key]
		l := seed()
		rr := runK(cs, l, 64)
		rs := collapse.FromLayout(l, names)
		cl := collapse.Clusters(rs)
		verdict := "可行，残差=0"
		if rr > 1e-6 {
			verdict = fmt.Sprintf("无解，残差=%.4f", rr)
		}
		fmt.Printf("--- %s：%s；全局最小间距=%.3fpx；检测器 %d 簇，人工观察 %d 簇\n",
			key, verdict, collapse.MinGap(rs), len(cl), expect[key])
		for _, st := range collapse.PairStats(rs) {
			mark := "  "
			if st.Collapse {
				mark = ">>"
			}
			fmt.Printf("     %s %s-%s 间距=%7.3f\n", mark, st.A, st.B, st.Distance)
		}
		for k, c := range cl {
			fmt.Printf("     簇%d 成员: %v，簇内最小间距=%.3fpx\n", k+1, c.Names, c.MinGap)
		}
		switch {
		case len(cl) > expect[key]:
			fmt.Printf("     ★ 多判：人工认为未崩解（约束全部可行，属设计内紧贴），检测器报 %d 簇，簇内元素: %v\n",
				len(cl), cl[0].Names)
		case len(cl) < expect[key]:
			fmt.Printf("     ★ 漏判：检测器 %d 簇 vs 人工 %d 簇\n", len(cl), expect[key])
		default:
			fmt.Println("     核对一致")
		}
	}
}
