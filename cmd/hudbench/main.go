// hudbench：四组 HUD 场景的顺次避让轮数，与上界 P0、估计 ceil(P0/2n) 对照。
//
// 组别由元素数（8 或 12）与疏密交叉得到，优先级一律三层。每组是一个固定
// 种子的随机布局，可复现。对每组同时给出：
//   - P0：初始遮挡对数（可证的上界）
//   - R：实际轮数
//   - est：估计 ceil(P0/(2n))
//   - R-est：超出估计的轮数（估少为正，估多为负）
//   - (R-est)/P0：按遮挡对数归一后的超出量
//   - 若 est<R（估少），只跑 est 轮后还剩多少对遮挡
package main

import (
	"flag"
	"fmt"
	"math"
	"math/rand"

	"golayout/internal/hud"
)

var view = hud.Viewport{W: 960, H: 540}

type group struct {
	name   string
	n      int
	region float64 // 元素丢弃在 region×region 的方块内，越小越挤
	seed   int64
}

// scene 生成确定性的场景：尺寸、初始位置、优先级只由 seed 与 region 决定。
func scene(n int, seed int64, region float64) []hud.Rect {
	rnd := rand.New(rand.NewSource(seed))
	prio := make([]int, n)
	for i := range prio {
		prio[i] = i%3 + 1
	}
	rnd.Shuffle(n, func(a, b int) { prio[a], prio[b] = prio[b], prio[a] })
	out := make([]hud.Rect, n)
	for i := range out {
		w := float64(50 + 10*rnd.Intn(11)) // 50..150
		h := float64(30 + 10*rnd.Intn(8))  // 30..100
		rx := math.Max(0, region-w)
		ry := math.Max(0, region-h)
		out[i] = hud.Rect{
			X:        math.Round(rnd.Float64() * rx),
			Y:        math.Round(rnd.Float64() * ry),
			W:        w,
			H:        h,
			Priority: prio[i],
		}
	}
	return out
}

type result struct {
	g                         group
	p0, r, est, residAfterEst int
	rounds                    []hud.Round
}

func run(g group) result {
	bs := scene(g.n, g.seed, g.region)
	_, rep := hud.Solve(bs, view, 0)
	est := hud.Estimate(bs)
	// 只给 est 轮，看还剩多少对遮挡（估少时这才是"估算停下时的残留"）。
	_, capped := hud.Solve(bs, view, est)
	return result{
		g:             g,
		p0:            rep.Initial,
		r:             rep.R(),
		est:           est,
		residAfterEst: capped.Residual,
		rounds:        rep.Rounds,
	}
}

func main() {
	flag.Parse()
	groups := []group{
		{"8/sparse", 8, 620, 101},   // 估计恰好
		{"8/dense", 8, 110, 50},     // 估多
		{"12/sparse", 12, 620, 106}, // 估少
		{"12/dense", 12, 110, 3},    // 估少
	}

	fmt.Printf("viewport=%.0fx%.0f, 优先级 %d 层\n\n", view.W, view.H, 3)
	fmt.Printf("%-10s %3s %4s %4s %7s %5s %8s %8s %10s\n",
		"组", "n", "P0", "R", "上界P0", "估计", "R-est", "(R-est)/P0", "估少余遮挡")
	for _, g := range groups {
		x := run(g)
		over := x.r - x.est
		norm := 0.0
		if x.p0 > 0 {
			norm = float64(over) / float64(x.p0)
		}
		under := "—"
		if x.est < x.r {
			under = fmt.Sprintf("%d 对", x.residAfterEst)
		}
		fmt.Printf("%-10s %3d %4d %4d %7d %5d %8d %8.3f %10s\n",
			g.name, g.n, x.p0, x.r, x.p0, x.est, over, norm, under)
		// 每轮遮挡对数的变化，便于核对"每轮至少少一对"。
		seq := fmt.Sprintf("%d", x.p0)
		for _, rd := range x.rounds {
			seq += fmt.Sprintf("→%d", rd.After)
		}
		if x.r > 0 {
			fmt.Printf("    轮内遮挡对: %s\n", seq)
		}
	}

	if *ensembleN > 0 {
		ensemble(*ensembleN)
	}
}

var ensembleN = flag.Int("ensemble", 0, "额外跑多少个种子做估计校验，0 表示不跑")

// ensemble 在一个固定种子区间上统计估计的偏差，避免单场景的偶然性。
func ensemble(count int) {
	fmt.Printf("\n多种子校验（每组 %d 个种子）\n", count)
	groups := []group{
		{"8/sparse", 8, 620, 0},
		{"8/dense", 8, 110, 0},
		{"12/sparse", 12, 620, 0},
		{"12/dense", 12, 110, 0},
	}
	fmt.Printf("%-10s %7s %6s %7s %9s %8s %10s\n",
		"组", "P0均", "R均", "估计均", "均R-est", "估少组数", "均余遮挡")
	for _, base := range groups {
		var p0, rr, ee, res, under int
		for s := 0; s < count; s++ {
			g := base
			g.seed = int64(70000 + s*4 + len(base.name))
			x := run(g)
			p0 += x.p0
			rr += x.r
			ee += x.est
			if x.est < x.r {
				under++
				res += x.residAfterEst
			}
		}
		avgRes := 0.0
		if under > 0 {
			avgRes = float64(res) / float64(under)
		}
		fmt.Printf("%-10s %7.2f %6.2f %7.2f %9.2f %8d %10.2f\n",
			base.name, float64(p0)/float64(count), float64(rr)/float64(count),
			float64(ee)/float64(count), float64(rr-ee)/float64(count), under, avgRes)
	}
}
