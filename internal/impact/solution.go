package impact

import (
	"math"

	"golayout/api"
	"golayout/internal/solve"
)

// 三个松弛元素的设计参数（与 model.go 中的约束一一对应）。
// gap0 是 p=5% 基线上不等式的实际间隙，gmin 是约束允许的最小间隙，
// 安全区每移动 1 个单位，间隙就被吃掉 1 个单位。
type slackSpec struct {
	elemID     int
	side       string // L / R，间隙被哪一侧边界吃掉
	gap0, gmin float64
}

// SlackSpecs 返回三个松弛元素的间隙参数与激活阈值。
func SlackSpecs() []slackSpec {
	return []slackSpec{
		{11, "L", 30, 15}, // SidePanel:  x-L >= 15
		{12, "R", 50, 25}, // BannerAd:   R-(x+w) >= 25
		{13, "R", 40, 10}, // QuestTracker: R-(x+w) >= 10
	}
}

// AnalyticSolution 给出给定安全区边界下的解析解。
// 严格依赖链是线性等式系统，直接按几何关系展开；松弛元素在间隙未耗尽
// 前保持基线位置，耗尽后随边界平移——与不等式投影的结果一致，
// 用来和数值求解器交叉验证。
func AnalyticSolution(l, r float64) []float64 {
	v := make([]float64, NumVars)
	l0, r0 := SafeBounds(0.05)

	v[VarL], v[VarR] = l, r

	set := func(i int, x, y, w, h float64) {
		o := i * varsPerBox
		v[o], v[o+1], v[o+2], v[o+3] = x, y, w, h
	}
	heights := map[int]float64{0: 40, 1: 90, 2: 18, 3: 24, 4: 16, 5: 70, 6: 28, 7: 14,
		8: 36, 9: 20, 10: 16, 11: 200, 12: 60, 13: 160}

	// 严格依赖链 0..7：全部是 L、R 的仿射函数。
	set(0, l, 0, r-l, heights[0])                   // TopBar
	set(1, l, 0, 0.3*(r-l), heights[1])             // MiniMap
	set(2, l+20, 0, 0.5*(r-l), heights[2])          // HealthBar
	set(3, r+120, 0, 120, heights[3])               // ScoreLabel: x=R+120
	set(4, l+20, 0, 0.5*(r-l), heights[4])          // DamageText
	set(5, r-0.25*(r-l), 0, 0.25*(r-l), heights[5]) // TargetFrame
	set(6, r-0.25*(r-l)-108, 0, 100, heights[6])    // BuffIcons: x6+108=x5
	set(7, l+0.5*(r-l), 0, 0.5*(r-l), heights[7])   // ResourceBar: x7=x1+w7=l+0.5(r-l)

	// 独立元素 8..10：屏幕物理坐标常量。
	set(8, 20, 0, 36, heights[8])
	set(9, Width-90, 0, 80, heights[9])
	set(10, Width/2-8, 0, 16, heights[10])

	// 松弛元素 11..13：间隙未耗尽保持基线，耗尽后随边界移动。
	base := map[int][2]float64{}
	base[11] = [2]float64{l0 + 30, 140}       // SidePanel 基线 x,w
	base[12] = [2]float64{r0 - 50 - 220, 220} // BannerAd 基线 x,w
	base[13] = [2]float64{r0 - 40 - 180, 180} // QuestTracker 基线 x,w
	for _, s := range SlackSpecs() {
		x, w := base[s.elemID][0], base[s.elemID][1]
		exhaust := s.gap0 - s.gmin // 可被吃掉的松弛量
		move := 0.0
		if s.side == "L" {
			if d := l - l0; d > exhaust {
				move = d - exhaust
			}
			set(s.elemID, x+move, 0, w, heights[s.elemID])
		} else {
			if d := r0 - r; d > exhaust {
				move = d - exhaust
			}
			set(s.elemID, x-move, 0, w, heights[s.elemID])
		}
	}
	return v
}

// SolveNumerically 用仓库自带的投影迭代求解器跑给定留白比例的布局。
// 启用活动集模式：从可行初值出发时，已满足的不等式不再参与投影，
// 这正是“松弛未耗尽的元素不重算”在求解器层面的对应机制。
func SolveNumerically(p float64, iterations int) (*api.Layout, float64, error) {
	solve.SetActiveSet(true)
	defer solve.SetActiveSet(false)
	solve.SetExternal(VarL, VarR)
	defer solve.ResetExternal()
	l, r := SafeBounds(p)
	cs := Build(l, r)
	layout := Initial()
	// 外部变量不参与投影，求解前必须直接设成目标安全区值
	// （Initial 里放的是 5% 基线值）。
	layout.Vals[VarL], layout.Vals[VarR] = l, r
	opt := api.Options{Iterations: iterations, Epsilon: 1e-9}
	res, err := api.Solve(cs, layout, opt)
	return layout, res, err
}

// Diff 返回两个布局之间发生变化的元素编号（任一变量变化超过 tol）。
func Diff(a, b []float64, tol float64) map[int]bool {
	out := map[int]bool{}
	for i := 0; i < N; i++ {
		for k := 0; k < varsPerBox; k++ {
			v := i*varsPerBox + k
			if math.Abs(a[v]-b[v]) > tol {
				out[i] = true
				break
			}
		}
	}
	return out
}

// ActivationDeltaP 返回松弛元素被激活所需的留白比例变化量（百分点）。
// 推导：间隙 gap(d)=gap0-d（d=W·Δp 为边界移动距离），
// 当 gap 降到 gmin 时元素开始移动，故 d*=gap0-gmin，Δp*=(gap0-gmin)/W。
func (s slackSpec) ActivationDeltaP() float64 {
	return (s.gap0 - s.gmin) / Width
}

// 访问器，供包外报告使用。
func (s slackSpec) ElemID() int   { return s.elemID }
func (s slackSpec) Gap0() float64 { return s.gap0 }
func (s slackSpec) Gmin() float64 { return s.gmin }

// MeasuredCount 返回留白比例从基线 baseP 变到 baseP+deltaP 时，
// 实测发生变化的元素数；同时返回变化元素编号。
func MeasuredCount(deltaP float64, tol float64) (int, map[int]bool) {
	base := AnalyticSolution(SafeBounds(0.05))
	l, r := SafeBounds(0.05 + deltaP)
	cur := AnalyticSolution(l, r)
	d := Diff(base, cur, tol)
	return len(d), d
}

// PredictedCount 是静态依赖分析给出的受影响元素数（与 Δp 无关的上界）。
func PredictedCount() int {
	return len(PredictedAffected(Build(SafeBounds(0.05))))
}

// CountCurve 在 [0,maxDeltaP] 上按步长 step 生成 N(Δp) 曲线采样点，
// 同时给出静态上界水平线，供绘图。
func CountCurve(maxDeltaP, step float64) (xs, measured, predicted []float64) {
	pc := float64(PredictedCount())
	for dp := 0.0; dp <= maxDeltaP+1e-12; dp += step {
		n, _ := MeasuredCount(dp, 1e-9)
		xs = append(xs, dp*100) // 换算成百分点
		measured = append(measured, float64(n))
		predicted = append(predicted, pc)
	}
	return xs, measured, predicted
}
