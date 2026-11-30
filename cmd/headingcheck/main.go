// Command headingcheck 打印旋转小地图朝向箭头的偏差表，供四组旋转角与
// 四个出屏目标逐格核对。
//
// 输出三部分：
//  1. 恒差表：四个旋转角 × 四个目标，偏差全部等于 theta-arrowSub 的主值；
//  2. 超 5° 清单：写明旋转角、偏差角、周期号；
//  3. 正确集合：每个 360° 周期内恰有一个正确旋转角，扫一遍 0..360 验证。
package main

import (
	"fmt"
	"math"

	"golayout/internal/heading"
)

// 四个出屏目标：视口半径 1，世界距离 3，四个象限各一个。
// 小地图视口半径。
const viewR = 1.0

// 目标出屏距离。
const targetDist = 3.0

// fourTargets 返回四个出屏目标的方位角（度）。
func fourTargets() []struct {
	Name    string
	Bearing float64
} {
	return []struct {
		Name    string
		Bearing float64
	}{
		{"东北", 45},
		{"东南", 135},
		{"西南", 225},
		{"西北", 315},
	}
}

// fourGroups 返回四组旋转角（度）。
func fourGroups() []float64 { return []float64{0, 90, 180, 270} }

// arrowSub 是当前箭头的减去角。问题场景中箭头完全不减，取 0；
// 改成 -1 可模拟其他实现，用于核对“恒差=theta-arrowSub”。
const arrowSub = 0.0

func main() {
	targets := fourTargets()
	groups := fourGroups()

	fmt.Printf("约定：方位角正北为 0、顺时针为正；屏幕朝向 = 方位角 - 减去角。\n")
	fmt.Printf("箭头减去角 arrowSub=%.1f°，容差 %.1f°。目标距离 %.1f，视口半径 %.1f（出屏）。\n\n",
		arrowSub, heading.ToleranceDeg, targetDist, viewR)

	for range targets {
		if !heading.Offscreen(targetDist, viewR) {
			panic("目标应出屏")
		}
	}

	fmt.Println("=== 恒差表：箭头朝向 - 目标朝向（度） ===")
	fmt.Print("theta  k  ")
	for _, t := range targets {
		fmt.Printf("| %s(%.0f) ", t.Name, t.Bearing)
	}
	fmt.Println("| 极差 | 判定")
	for _, th := range groups {
		k := heading.PeriodIndex(th)
		ds := make([]float64, len(targets))
		lo, hi := math.Inf(1), math.Inf(-1)
		bad := false
		for i, t := range targets {
			ds[i] = heading.MeasureDeviation(th, t.Bearing, arrowSub)
			lo = math.Min(lo, ds[i])
			hi = math.Max(hi, ds[i])
			if math.Abs(ds[i]) > heading.ToleranceDeg {
				bad = true
			}
		}
		fmt.Printf("%5.0f  %d  ", th, k)
		for _, d := range ds {
			fmt.Printf("| %+9.4f ", d)
		}
		verdict := "正常"
		if bad {
			verdict = "超 5°"
		}
		fmt.Printf("| %4.1f | %s\n", hi-lo, verdict)
	}

	fmt.Println("\n=== 理论核对：恒差 = theta - arrowSub（主值） ===")
	maxErr := 0.0
	for _, th := range groups {
		for _, t := range targets {
			got := heading.MeasureDeviation(th, t.Bearing, arrowSub)
			want := heading.ConstantDeviation(th, arrowSub)
			if e := math.Abs(heading.Wrap180(got - want)); e > maxErr {
				maxErr = e
			}
		}
	}
	fmt.Printf("恒差与化简式最大差 %.3e°（应为 0）\n", maxErr)

	fmt.Println("\n=== 超 5° 清单：旋转角、偏差角、周期数 ===")
	fmt.Println("基础示例取 0..360°；周期数 k 为 theta 中的整周期个数（theta = theta0 + 360k）。")
	fmt.Println("theta   k   偏差角(度)  方向")
	listed := 0
	for _, base := range groups {
		d := heading.ConstantDeviation(base, arrowSub)
		if math.Abs(d) <= heading.ToleranceDeg {
			continue
		}
		for k := 0; k < 4; k++ {
			theta := base + float64(k)*heading.Period
			dk := heading.ConstantDeviation(theta, arrowSub)
			if !sameAngle(dk, d) {
				panic("同余角偏差不应随周期改变")
			}
			fmt.Printf("%5.0f   %d   %+8.2f   %s\n", theta, heading.PeriodIndex(theta), dk, side(dk))
		}
		listed++
	}
	if listed == 0 {
		fmt.Println("（无）")
	}

	fmt.Println("\n=== 正确集合：theta 满足 theta = arrowSub + 360k ===")
	// 每个周期内的正确值。
	for k := 0; k < 4; k++ {
		theta := arrowSub + float64(k)*heading.Period
		if !heading.CorrectRotation(theta, arrowSub) {
			panic("正确集合成员被判错")
		}
		fmt.Printf("k=%d  theta=%.1f°  (余角 %.1f°)\n", k, theta, heading.Residue(theta))
	}
	// 0..360 逐 0.25° 扫一遍，统计每个周期内命中的次数。
	hits := map[int]int{}
	for th := 0.0; th < 4*heading.Period; th += 0.25 {
		if heading.CorrectRotation(th, arrowSub) {
			hits[heading.PeriodIndex(th)]++
		}
	}
	fmt.Printf("0..%g° 扫描（步长 0.25°），每周期命中次数：%v\n", 4*heading.Period, hits)
	if len(hits) != 4 {
		panic("应恰有 4 个周期命中")
	}
	for k, n := range hits {
		if n != 1 {
			panic(fmt.Sprintf("周期 %d 命中 %d 次", k, n))
		}
	}

	fmt.Println("\n=== 容差内集合：|theta - arrowSub| 的主值 <= 5° ===")
	for th := 0.0; th <= heading.Period; th += 45 {
		fmt.Printf("theta=%5.0f°  |偏差|=%5.1f°  容差内=%v\n",
			th, math.Abs(heading.ConstantDeviation(th, arrowSub)),
			heading.WithinTolerance(th, arrowSub, heading.ToleranceDeg))
	}
	fmt.Printf("容差内集合是两个半开区间 [arrowSub-5, arrowSub+5] 的周期平移，长度 %.0f°：每个周期 %.0f°。\n",
		2*heading.ToleranceDeg, 2*heading.ToleranceDeg)
}

func side(d float64) string {
	if d == 0 {
		return "无偏"
	}
	if d > 0 {
		return "顺时针偏（右侧）"
	}
	return "逆时针偏（左侧）"
}

// sameAngle 判断两个角度是否同一方向（差值取主值为 0）。
func sameAngle(a, b float64) bool { return heading.Wrap180(a-b) == 0 }
