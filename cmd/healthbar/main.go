// healthbar 用约束求解器摆 n 个等宽段，再按像素栅格化并量取整缝隙。
//
// 总宽 W = 段数 n × 段宽 s + 各缝隙之和。理想（浮点）位置是等差数列，
// 渲染到整数像素网格后量到的缝隙宽度只能取两个相邻整数值，差值恒为 1。
// 本程序既用 api.Solve 做投影迭代“实测”，也同步打印闭式数列以便核对。
package main

import (
	"flag"
	"fmt"
	"math"
	"os"

	"golayout/api"
)

func main() {
	W := flag.Int("W", 200, "血条总宽（像素）")
	n := flag.Int("n", 5, "段数（至少 2）")
	s := flag.Int("s", 18, "单段宽度（像素，设计常量）")
	x0 := flag.Int("x0", 0, "血条左边界（像素）")
	iters := flag.Int("iters", 4096, "投影迭代次数")
	enumerate := flag.Bool("enumerate", false, "枚举使缝隙等宽的全部可行段数")
	buggy := flag.Bool("buggy", false, "复现错误做法：对每条缝隙独立四舍五入（不重分配余数）")
	flag.Parse()

	if *n < 2 || *s <= 0 || *W <= *n*(*s) {
		fmt.Fprintln(os.Stderr, "usage: 需要 n>=2、s>0，且 W>n*s 才能留出缝隙")
		os.Exit(2)
	}

	if *enumerate {
		runEnumerate(*W, *s)
		return
	}
	if *buggy {
		runBuggy(*W, *n, *s)
		return
	}
	runCase(*W, *n, *s, *x0, *iters)
}

// runBuggy 复现两类常见错误实现，它们都会产生宽窄差 >1 的缝隙：
//  1. 每条缝隙独立四舍五入，余数不重分配——各缝相等但末端整体错位；
//  2. 朴素做法把全部余数 r 塞进最后一条缝——单缝宽度与其余缝差 r。
func runBuggy(W, n, s int) {
	m := n - 1
	R := W - n*s
	q, r := R/m, R%m
	fmt.Printf("[错误做法对照] W=%d n=%d s=%d R=%d q=%d r=%d\n", W, n, s, R, q, r)

	// 缺陷 1：独立 round(g)。
	g := float64(R) / float64(m)
	gi := int(math.Round(g))
	x := 0
	for k := 0; k < m; k++ {
		x += s + gi
	}
	fmt.Printf("缺陷1 独立round(g)=%d：各缝相等，但末端右边=%d，与 W=%d 错位 %d 像素\n",
		gi, x+s, W, x+s-W)

	// 缺陷 2：前 m-1 条缝给 q，余数 r 全部塞进最后一条缝。
	gaps := make([]int, m)
	for k := 0; k < m-1; k++ {
		gaps[k] = q
	}
	gaps[m-1] = q + r
	mn, mx := minMax(gaps)
	fmt.Printf("缺陷2 余数集中：缝隙=%v，最窄=%d 最宽=%d 宽窄差=%d（r=%d）\n",
		gaps, mn, mx, mx-mn, r)
	if mx-mn > 1 {
		fmt.Printf("  -> 宽窄差>1 的反例：段数 n=%d，总宽 W=%d\n", n, W)
	}
}

// buildConstraints 构造血条约束：
// 左边界固定、每段等宽、最右段贴到 W、相邻段之间缝隙相等（等距分布）。
func buildConstraints(n, s, x0, W int) []api.Constraint {
	cs := make([]api.Constraint, 0, 2*n+1+(n-2))
	for i := 0; i < n; i++ {
		// 每段宽度固定为 s。
		cs = append(cs, api.Constraint{
			Name:     fmt.Sprintf("w%d", i),
			Terms:    []api.Term{{Var: i*4 + 2, Coef: 1}},
			Constant: -float64(s),
			Kind:     api.Eq,
			Priority: 2,
		})
	}
	// 第一段左边界固定。
	cs = append(cs, api.Constraint{
		Name:     "x_left",
		Terms:    []api.Term{{Var: 0, Coef: 1}},
		Constant: -float64(x0),
		Kind:     api.Eq,
		Priority: 2,
	})
	// 最右段右边 = x_{n-1} + s = W（贴满总宽）。
	cs = append(cs, api.Constraint{
		Name:     "x_right",
		Terms: []api.Term{
			{Var: (n-1)*4 + 0, Coef: 1},
		},
		Constant: float64(s) - float64(W-x0),
		Kind:     api.Eq,
		Priority: 2,
	})
	// 相邻缝隙相等：(x_{k+1}-x_k) = (x_k - x_{k-1})，k=1..n-2。
	for k := 1; k <= n-2; k++ {
		cs = append(cs, api.Constraint{
			Name: fmt.Sprintf("eqgap_%d", k),
			Terms: []api.Term{
				{Var: (k+1)*4 + 0, Coef: 1},
				{Var: k*4 + 0, Coef: -2},
				{Var: (k-1)*4 + 0, Coef: 1},
			},
			Kind:     api.Eq,
			Priority: 1,
		})
	}
	return cs
}

// ideal 是闭式解：等距等差数列的第 k 段左边界。
// x_k = x0 + k*s + k*g，其中 g=(W-ns)/(n-1)。
func ideal(k, n, s, x0, W int) float64 {
	g := float64(W-n*s) / float64(n-1)
	return float64(x0) + float64(k)*float64(s) + float64(k)*g
}

// snap 把距整数小于 tol 的浮点值吸附到该整数。
// 投影迭代在精确解附近留下亚像素残差（n 大时约 1e-8~1e-7），真实渲染器
// 同样会把这种量级的抖动视为落在像素边界上；不吸附则 floor(0^-)=-1
// 会凭空多算一像素，并使整条缝隙序列相位错位。
func snap(x float64, tol float64) float64 {
	r := math.Round(x)
	if math.Abs(x-r) < tol {
		return r
	}
	return x
}

// raster 给出两种像素栅格化下的整数左边界。
func raster(x float64, tol float64) (floorX, nearX int) {
	x = snap(x, tol)
	floorX = int(math.Floor(x))
	nearX = int(math.Round(x))
	return
}

func runCase(W, n, s, x0, iters int) {
	cs := buildConstraints(n, s, x0, W)
	l := api.NewLayout(n)
	// 二阶差分等距链的最小特征值约随 1/n^2 缩小，n=10 需约 4096 轮才收到 1e-7 内。
	opt := api.Options{Iterations: iters, Epsilon: 1e-7}
	res, err := api.Solve(cs, l, opt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "求解失败: %v\n", err)
		os.Exit(1)
	}

	m := n - 1
	R := W - n*s // 缝隙总量（整数）
	g := float64(R) / float64(m)
	q := R / m
	r := R % m

	fmt.Printf("W=%d n=%d s=%d m=n-1=%d R=W-ns=%d g=R/m=%.6f q=floor(g)=%d r=R mod m=%d\n",
		W, n, s, m, R, g, q, r)
	fmt.Printf("solver residual=%.3e\n", res)

	// 浮点实测位置与闭式解的最大偏差，验证投影迭代确实收敛到等差数列。
	maxDev := 0.0
	solvedX := make([]float64, n)
	for k := 0; k < n; k++ {
		x, _, _, _ := l.Box(k)
		solvedX[k] = x
		if d := math.Abs(x - ideal(k, n, s, x0, W)); d > maxDev {
			maxDev = d
		}
	}
	fmt.Printf("solver 与闭式解最大偏差=%.3e\n", maxDev)

	floorLeft := make([]int, n)
	nearLeft := make([]int, n)
	idealFloorLeft := make([]int, n)
	idealNearLeft := make([]int, n)
	// 吸附容差按求解器残差量级放宽，保证亚像素抖动不改变像素归属。
	tol := 1e-9
	if t := math.Sqrt(res) * 10; t > tol {
		tol = t
	}
	for k := 0; k < n; k++ {
		f, nr := raster(solvedX[k], tol)
		floorLeft[k], nearLeft[k] = f, nr
		fi, ni := raster(ideal(k, n, s, x0, W), 1e-9)
		idealFloorLeft[k], idealNearLeft[k] = fi, ni
	}

	// 两种栅格化下量到的缝隙：G_k = 左边界_{k+1} - 左边界_k - s。
	floorGaps := make([]int, m)
	nearGaps := make([]int, m)
	idealFloorGaps := make([]int, m)
	idealNearGaps := make([]int, m)
	for k := 0; k < m; k++ {
		floorGaps[k] = floorLeft[k+1] - floorLeft[k] - s
		nearGaps[k] = nearLeft[k+1] - nearLeft[k] - s
		idealFloorGaps[k] = idealFloorLeft[k+1] - idealFloorLeft[k] - s
		idealNearGaps[k] = idealNearLeft[k+1] - idealNearLeft[k] - s
	}

	fmt.Println("求解器整数左边界 floor =", floorLeft)
	fmt.Println("求解器缝隙 floor       =", floorGaps, " 合计=", sum(floorGaps))
	fmt.Println("求解器整数左边界 round =", nearLeft)
	fmt.Println("求解器缝隙 round       =", nearGaps, " 合计=", sum(nearGaps))
	fmt.Println("闭式解整数左边界 floor =", idealFloorLeft)
	fmt.Println("闭式解缝隙 floor       =", idealFloorGaps, " 合计=", sum(idealFloorGaps))
	fmt.Println("闭式解缝隙 round       =", idealNearGaps, " 合计=", sum(idealNearGaps))
	// floor 与 round 在 g 为半整数等情形只交换宽缝位置，多重集必然相同；
	// 因此这里按“宽度多重集 + 合计”核对，而不是要求逐位相等。
	if !sameMultiset(idealFloorGaps, floorGaps) || !sameMultiset(idealNearGaps, nearGaps) {
		fmt.Println("注意：求解器栅格化缝隙与闭式解的宽度多重集不一致！")
	}

	floMin, floMax := minMax(floorGaps)
	neaMin, neaMax := minMax(nearGaps)
	fmt.Printf("floor: 最窄=%d 最宽=%d 宽窄差=%d（宽缝数应为 r=%d，实测=%d）\n",
		floMin, floMax, floMax-floMin, r, count(floorGaps, q+1))
	fmt.Printf("round: 最窄=%d 最宽=%d 宽窄差=%d（宽缝数 r=%d，实测=%d）\n",
		neaMin, neaMax, neaMax-neaMin, r, count(nearGaps, q+1))

	// 闭式数列核对：floor 模式下 G_k = q + [ {kg} >= 1-frac(g) ]。
	closed := make([]int, m)
	frac := g - float64(q)
	threshold := 1.0 - frac
	for k := 0; k < m; k++ {
		closed[k] = q
		fr := math.Mod(float64(k)*g, 1.0)
		if fr >= threshold-1e-12 {
			closed[k]++
		}
	}
	fmt.Println("Beatty floor 数列     =", closed, " 合计=", sum(closed))
	if !equal(closed, idealFloorGaps) {
		fmt.Println("注意：Beatty 数列与闭式 floor 缝隙不一致！")
	}
	if floMax-floMin > 1 || neaMax-neaMin > 1 {
		fmt.Printf("异常：W=%d n=%d 出现宽窄差>1 的缝隙（floor=%d, round=%d）\n",
			W, n, floMax-floMin, neaMax-neaMin)
	}
}

func runEnumerate(W, s int) {
	// n 段至少要占 n*s，且 g>=1 要求 W-ns >= n-1，即 n <= (W+1)/(s+1)。
	upper := (W + 1) / (s + 1)
	fmt.Printf("W=%d s=%d：枚举 2<=n<=%d 内缝隙等宽的段数（g>=1）\n", W, s, upper)
	var feasible []int
	for n := 2; n <= upper; n++ {
		m := n - 1
		R := W - n*s
		if R%m == 0 {
			feasible = append(feasible, n)
			fmt.Printf("  n=%2d: m=%2d R=%3d R/m=%d 整除，等宽缝隙 g=%d\n", n, m, R, R/m, R/m)
		}
	}
	fmt.Print("等宽可行段数集合: ")
	for i, n := range feasible {
		if i > 0 {
			fmt.Print(",")
		}
		fmt.Printf("n=%d", n)
	}
	fmt.Println()
	if len(feasible) > 0 {
		fmt.Printf("最大等宽段数 n*=%d\n", feasible[len(feasible)-1])
	}
}

func sum(a []int) int {
	t := 0
	for _, v := range a {
		t += v
	}
	return t
}

func count(a []int, v int) int {
	c := 0
	for _, x := range a {
		if x == v {
			c++
		}
	}
	return c
}

func minMax(a []int) (int, int) {
	mn, mx := a[0], a[0]
	for _, v := range a {
		if v < mn {
			mn = v
		}
		if v > mx {
			mx = v
		}
	}
	return mn, mx
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// sameMultiset 判断两个等长整数列是否含相同的值与次数（忽略排列位置）。
func sameMultiset(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	counts := map[int]int{}
	for _, v := range a {
		counts[v]++
	}
	for _, v := range b {
		counts[v]--
		if counts[v] < 0 {
			return false
		}
	}
	return true
}
