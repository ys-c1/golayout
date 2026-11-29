// hudcolumns 用仓库自带的约束求解器实测超宽屏 HUD 分栏：
//   - 总宽 W = n*cw + (n-1)*g 的整除 / 不整除两种铺法；
//   - 顺序切分与按高度均衡切分的最高栏高度；
//   - 枚举 (n, 切分位置) 求最高栏最小的方案，并核对“各栏尽量接近”的最优性判据。
package main

import (
	"fmt"
	"math"
	"os"

	"golayout/api"
)

// group 是一组屏宽搭配。
type group struct {
	name string
	W    float64 // 屏宽（HUD 容器总宽）
	n    int     // 栏数
	g    float64 // 栏间距上限（像素）
}

// 示例屏宽自 2560 到 3840，间距上限 16 像素；栏数搭配覆盖整除与不整除两类。
var groups = []group{
	{"G1", 2560, 4, 16}, // 可用 2512/4=628，整除
	{"G2", 2880, 5, 16}, // 可用 2816/5=563.2，不整除，余数 1
	{"G3", 3440, 4, 16}, // 可用 3392/4=848，整除
	{"G4", 3840, 6, 16}, // 可用 3760/6=626.666…，不整除，余数 4
}

// solveColumns 用 api.Solve 对 n 个栏框施加等宽、等间距约束，返回各栏 x,w。
func solveColumns(W, g float64, n int, flush bool) (xs, ws []float64, residual float64, err error) {
	l := api.NewLayout(n)
	cs := make([]api.Constraint, 0, 2*n)
	// 第 0 栏贴左；最后一栏贴右（flush=true）或按公共栏宽自然摆放（false）。
	cs = append(cs, api.Constraint{
		Name: "col0.x=0", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: 0, Kind: api.Eq, Priority: 3,
	})
	for i := 0; i < n; i++ {
		if i > 0 {
			// 间距：x_i = x_{i-1} + w_{i-1} + g
			cs = append(cs, api.Constraint{
				Name: fmt.Sprintf("gap%d", i),
				Terms: []api.Term{
					{Var: i * 4, Coef: 1},
					{Var: (i - 1) * 4, Coef: -1},
					{Var: (i-1)*4 + 2, Coef: -1},
				},
				Constant: -g, Kind: api.Eq, Priority: 2,
			})
			// 等宽：w_i = w_{i-1}
			cs = append(cs, api.Constraint{
				Name: fmt.Sprintf("equalw%d", i),
				Terms: []api.Term{
					{Var: i*4 + 2, Coef: 1},
					{Var: (i-1)*4 + 2, Coef: -1},
				},
				Constant: 0, Kind: api.Eq, Priority: 2,
			})
		}
	}
	if flush {
		// 末栏右边 = W：x_{n-1} + w_{n-1} = W
		cs = append(cs, api.Constraint{
			Name: "flush.right",
			Terms: []api.Term{
				{Var: (n - 1) * 4, Coef: 1},
				{Var: (n-1)*4 + 2, Coef: 1},
			},
			Constant: -W, Kind: api.Eq, Priority: 3,
		})
	} else {
		// 不强制贴右：固定首栏宽为 floor((W-(n-1)g)/n)，余数留在末栏右侧。
		cw := math.Floor((W - float64(n-1)*g) / float64(n))
		cs = append(cs, api.Constraint{
			Name: "col0.w", Terms: []api.Term{{Var: 2, Coef: 1}}, Constant: -cw, Kind: api.Eq, Priority: 3,
		})
	}
	opt := api.Options{Iterations: 4096, Epsilon: 1e-9}
	residual, err = api.Solve(cs, l, opt)
	if err != nil {
		return nil, nil, residual, err
	}
	xs, ws = make([]float64, n), make([]float64, n)
	for i := 0; i < n; i++ {
		x, _, w, _ := l.Box(i)
		xs[i], ws[i] = x, w
	}
	return xs, ws, residual, nil
}

// heights 是一组按顺序排列的 HUD 元素高度（像素），用于高度均衡算例。
var heights = []float64{120, 90, 200, 60, 150, 80, 110, 140, 70, 100, 130, 50}

// sequentialSplit 按顺序切分：元素依次入栏，栏内累计高度超过 target 就换栏，最多 n 栏。
func sequentialSplit(h []float64, n int) [][]int {
	cols := make([][]int, n)
	target := sum(h) / float64(n)
	c, acc := 0, 0.0
	for i, v := range h {
		if c < n-1 && acc+v > target && acc > 0 {
			c++
			acc = 0
		}
		cols[c] = append(cols[c], i)
		acc += v
	}
	return cols
}

// balancedSplit 用二分答案 + 贪心可行性求连续切分下最高栏最小的方案。
func balancedSplit(h []float64, n int) (best float64, cuts [][]int) {
	lo, hi := maxF(h), sum(h)
	for hi-lo > 1e-9 {
		mid := (lo + hi) / 2
		if feasible(h, n, mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	best = hi
	// 按 best 贪心还原切分位置。
	cuts = make([][]int, 0, n)
	cur := []int{}
	acc := 0.0
	for i, v := range h {
		if acc+v > best+1e-9 && len(cuts) < n-1 {
			cuts = append(cuts, cur)
			cur = []int{}
			acc = 0
		}
		cur = append(cur, i)
		acc += v
	}
	cuts = append(cuts, cur)
	return best, cuts
}

func feasible(h []float64, n int, cap float64) bool {
	used, acc := 1, 0.0
	for _, v := range h {
		if v > cap {
			return false
		}
		if acc+v > cap {
			used++
			acc = v
		} else {
			acc += v
		}
	}
	return used <= n
}

func colHeight(h []float64, idxs []int) float64 {
	s := 0.0
	for _, i := range idxs {
		s += h[i]
	}
	return s
}

func sum(h []float64) float64 {
	s := 0.0
	for _, v := range h {
		s += v
	}
	return s
}

func maxF(h []float64) float64 {
	m := h[0]
	for _, v := range h[1:] {
		if v > m {
			m = v
		}
	}
	return m
}

func main() {
	fmt.Println("== 1. 总宽公式 W = n*cw + (n-1)*g 的两种铺法（求解器实测） ==")
	for _, gp := range groups {
		n := gp.n
		avail := gp.W - float64(n-1)*gp.g
		cwExact := avail / float64(n)
		cwFloor := math.Floor(cwExact)
		rem := gp.W - (float64(n)*cwFloor + float64(n-1)*gp.g)

		// 铺法 A：整除时无空隙——末栏贴右，栏宽取精确商。
		xsA, wsA, rA, errA := solveColumns(gp.W, gp.g, n, true)
		if errA != nil {
			fmt.Fprintln(os.Stderr, "flush solve failed:", errA)
			os.Exit(1)
		}
		rightA := xsA[n-1] + wsA[n-1]
		gapErrA := math.Abs(rightA-gp.W) // 右边与屏宽之差即“空隙宽度误差”

		// 铺法 B：不整除时余数堆在最后一栏右侧——栏宽取 floor 商，不强制贴右。
		xsB, wsB, rB, errB := solveColumns(gp.W, gp.g, n, false)
		if errB != nil {
			fmt.Fprintln(os.Stderr, "floor solve failed:", errB)
			os.Exit(1)
		}
		rightB := xsB[n-1] + wsB[n-1]
		gapB := gp.W - rightB // 末栏右侧空隙，理论上等于 rem

		fmt.Printf("%s W=%.0f n=%d g=%.0f | 可用宽=%.0f 精确栏宽=%.4f floor栏宽=%.0f 余数r=%.0f\n",
			gp.name, gp.W, n, gp.g, avail, cwExact, cwFloor, rem)
		fmt.Printf("    A 贴右: 实测栏宽=%.6f 右边=%.6f 空隙宽度误差=%.3e px 残差=%.3e\n",
			wsA[0], rightA, gapErrA, rA)
		fmt.Printf("    B 留余: 实测栏宽=%.6f 右边=%.6f 末栏右侧空隙=%.6f px（理论余数 %.0f，误差 %.3e）残差=%.3e\n",
			wsB[0], rightB, gapB, rem, math.Abs(gapB-rem), rB)
	}

	fmt.Println()
	fmt.Println("== 2. 顺序切分 vs 按高度均衡切分（同一组元素高度） ==")
	total := sum(heights)
	fmt.Printf("元素数=%d 总高=%.0f 平均栏高(n=4)=%.1f\n", len(heights), total, total/4)

	seq := sequentialSplit(heights, 4)
	seqHs := make([]float64, 4)
	for i, idxs := range seq {
		seqHs[i] = colHeight(heights, idxs)
	}
	seqMax := maxF(seqHs)

	best, bal := balancedSplit(heights, 4)
	balHs := make([]float64, len(bal))
	for i, idxs := range bal {
		balHs[i] = colHeight(heights, idxs)
	}

	fmt.Printf("顺序切分: 各栏高=%v 最高栏=%.0f 极差=%.0f\n", seqHs, seqMax, seqMax-minF(seqHs))
	fmt.Printf("均衡切分: 各栏高=%v 最高栏=%.4f 极差=%.4f 最高栏下降=%.0f (%.1f%%)\n",
		balHs, best, best-minF(balHs), seqMax-best, 100*(seqMax-best)/seqMax)

	fmt.Println()
	fmt.Println("== 3. 最高栏高度作为 n 与切分位置的函数，枚举求最优 ==")
	fmt.Printf("理论下界 max(单个最大元素, 总高/n)：maxElem=%.0f\n", maxF(heights))
	for n := 2; n <= 6; n++ {
		b, cuts := balancedSplit(heights, n)
		hs := make([]float64, len(cuts))
		for i, idxs := range cuts {
			hs[i] = colHeight(heights, idxs)
		}
		lb := math.Max(maxF(heights), total/float64(n))
		fmt.Printf("n=%d: 最优最高栏=%.4f 下界=%.4f 间隙(最优-下界)=%.4f 各栏高=%v\n",
			n, b, lb, b-lb, hs)
	}
}

func minF(h []float64) float64 {
	m := h[0]
	for _, v := range h[1:] {
		if v < m {
			m = v
		}
	}
	return m
}
