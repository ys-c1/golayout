// snapsim 模拟分辨率切换时 HUD 元素的像素吸附抖动。
//
// 模型约定（与分析文档一致）：
//   - g：吸附网格边长，单位逻辑像素
//   - s：缩放系数（逻辑像素 -> 设备像素），设备网格边长为 s*g
//   - 求解器输出连续坐标，分辨率切换前后两帧各带独立回流扰动 ε~U(-0.5,+0.5)
//   - 吸附把坐标取整到最近的网格点：Q_g(x)=g*round(x/g)
//
// 输出每组 (g,s) 的：
//   - 观测最大抖动幅度（设备像素），对照理论上限 s*g/2
//   - 抖动次数（相邻帧吸附格点不同的样本数）与抖动率，对照理论 1/(3g)
//   - 跨分辨率落点偏差，以及 g=1 时条件跳变概率 p(t) 的分桶核对
package main

import (
	"fmt"
	"math"
	"math/rand"
	"os"
)

const (
	// N 是参与统计的元素样本数；每元素取切换前后两帧。
	N = 120000
	// Noise 是单帧回流扰动幅度，噪声均匀分布在 [-Noise, Noise]。
	Noise = 0.5
	// MaxAmp 是抖动幅度验收阈值（设备像素）。
	MaxAmp = 2.0
	// MaxRate 是抖动率验收阈值（相邻帧落格不同的比例）。
	MaxRate = 0.25
)

func snap(g, x float64) float64 {
	return g * math.Round(x/g)
}

type row struct {
	g, s           float64
	maxAmp         float64
	jitters        int
	rate           float64
	crossDiverge   int
	theoreticAmp   float64
	theoreticRate  float64
	ampOK          bool
	rateOK         bool
}

func simulate(g, s float64, base, n1, n2 []float64) row {
	r := row{g: g, s: s, theoreticAmp: s * g / 2, theoreticRate: 1.0 / (3.0 * g)}
	// 跨分辨率对照：另一缩放系数（1.25 与 2 互为新旧分辨率）。
	otherS := 1.25
	if math.Abs(s-1.25) < 1e-9 {
		otherS = 2.0
	}
	for i := 0; i < N; i++ {
		x1, x2 := base[i]+n1[i], base[i]+n2[i]
		q1, q2 := snap(g, x1), snap(g, x2)
		// 每帧的吸附误差在设备像素上的幅度。
		if a := math.Abs(x1-q1) * s; a > r.maxAmp {
			r.maxAmp = a
		}
		if a := math.Abs(x2-q2) * s; a > r.maxAmp {
			r.maxAmp = a
		}
		if q1 != q2 {
			r.jitters++
		}
		// 跨分辨率落点：切换到另一缩放后，吸附位置 s2*Q_g(x1) 与
		// 连续理想位置 s2*x1 的最近设备像素是否不同（半设备像素容差取整）。
		snappedDev := math.Round(otherS * snap(g, x1))
		idealDev := math.Round(otherS * x1)
		if snappedDev != idealDev {
			r.crossDiverge++
		}
	}
	r.rate = float64(r.jitters) / float64(N)
	r.ampOK = r.maxAmp <= MaxAmp
	r.rateOK = r.rate <= MaxRate
	return r
}

// bucketCheck 验证条件跳变概率 p(t)=0.5-2(g/2-t)^2（g=1 时分 10 桶）。
func bucketCheck(base, n1, n2 []float64) {
	const g = 1.0
	const bins = 10
	cnt := make([]int, bins)
	hit := make([]int, bins)
	for i := 0; i < N; i++ {
		x1, x2 := base[i]+n1[i], base[i]+n2[i]
		r := base[i] - snap(g, base[i])
		t := math.Abs(r)
		b := int(t / (g / 2) * bins)
		if b == bins {
			b = bins - 1
		}
		cnt[b]++
		if snap(g, x1) != snap(g, x2) {
			hit[b]++
		}
	}
	fmt.Println()
	fmt.Println("== 条件概率分桶核对（g=1，p(t)=0.5-2(0.5-t)^2）==")
	fmt.Println("t(桶中点)\t实测 p(t)\t理论 p(t)")
	for b := 0; b < bins; b++ {
		t := (float64(b) + 0.5) / float64(bins) * g / 2
		theory := 0.5 - 2*(g/2-t)*(g/2-t)
		fmt.Printf("%.3f\t\t%.4f\t\t%.4f\n", t, float64(hit[b])/float64(cnt[b]), theory)
	}
}

func main() {
	rng := rand.New(rand.NewSource(20261201))
	base := make([]float64, N)
	n1 := make([]float64, N)
	n2 := make([]float64, N)
	for i := range base {
		// 静态基线在 1000 逻辑像素的 HUD 跨度内连续分布。
		base[i] = rng.Float64() * 1000.0
		n1[i] = (rng.Float64()*2 - 1) * Noise
		n2[i] = (rng.Float64()*2 - 1) * Noise
	}

	scales := []float64{1.25, 2.0}
	grids := []float64{1, 2, 3, 4, 5, 6}

	fmt.Println("== 全网格扫描（用于划定可接受区间）==")
	fmt.Printf("g\ts\t实测最大幅度\t理论上限 sg/2\t抖动次数\t抖动率\t\t理论 1/(3g)\t跨分辨率落点偏差\t幅度<=%.0fpx\t率<=%.0f%%\n", MaxAmp, MaxRate*100)
	var rows []row
	for _, s := range scales {
		for _, g := range grids {
			r := simulate(g, s, base, n1, n2)
			rows = append(rows, r)
			fmt.Printf("%.0f\t%.2f\t%.4f\t\t%.4f\t\t%d\t\t%.4f\t\t%.4f\t\t%d\t\t%v\t\t%v\n",
				g, s, r.maxAmp, r.theoreticAmp, r.jitters, r.rate, r.theoreticRate, r.crossDiverge, r.ampOK, r.rateOK)
		}
	}

	bucketCheck(base, n1, n2)

	fmt.Println()
	fmt.Println("== 四组指定参数核对（g∈{1,4}, s∈{1.25,2}）==")
	bad := 0
	for _, r := range rows {
		if (r.g == 1 || r.g == 4) && (math.Abs(r.s-1.25) < 1e-9 || math.Abs(r.s-2.0) < 1e-9) {
			fmt.Printf("g=%.0f s=%.2f: 幅度实测=%.4fpx(上限%.4f) 抖动率实测=%.4f(阈值%.2f) 抖动次数=%d/%d 跨分辨率落点偏差=%d\n",
				r.g, r.s, r.maxAmp, r.theoreticAmp, r.rate, MaxRate, r.jitters, N, r.crossDiverge)
			if !r.ampOK {
				bad++
				fmt.Printf("  [超标] 幅度：g=%.0f s=%.2f，实测 %.4fpx 超阈值 %.0fpx，超标量差 %.4fpx（理论上限 sg/2=%.4fpx，超 %.4fpx）\n",
					r.g, r.s, r.maxAmp, MaxAmp, r.maxAmp-MaxAmp, r.theoreticAmp, r.theoreticAmp-MaxAmp)
			}
			if !r.rateOK {
				bad++
				fmt.Printf("  [超标] 抖动次数：g=%.0f s=%.2f，实测 %d 次、率 %.4f 超阈值 %.2f，超标量差 %d 次（率差 %.4f）\n",
					r.g, r.s, r.jitters, r.rate, MaxRate, r.jitters-int(math.Round(MaxRate*N)), r.rate-MaxRate)
			}
		}
	}
	if bad == 0 {
		fmt.Println("四组均在阈值内。")
	} else {
		fmt.Printf("共 %d 项超标。\n", bad)
		os.Exit(1)
	}
}
