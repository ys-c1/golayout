package main

import (
	"fmt"

	"golayout/api"
	"golayout/hud"
)

const (
	wLo = 720.0
	wHi = 3840.0
)

func names(n int) []string {
	base := []string{"返回", "主页", "刷新", "扫码", "分享", "收藏", "消息", "购物车", "客服", "设置", "定位", "更多", "录音", "相册"}
	out := make([]string, n)
	for i := range out {
		out[i] = base[i]
	}
	return out
}

func main() {
	opt := api.DefaultOptions()
	opt.Iterations = 2048

	fmt.Println("== 全轴扫描 W∈[1,3840]：窄端 W-(边长<44) / 宽端 W+(间距>0.4W) ==")
	fmt.Printf("%3s | %-28s | %-28s\n", "n", "W-实测(公式44n)", "W+实测")
	for n := 2; n <= 14; n++ {
		nm := names(n)
		var wMinus, wPlus float64 = -1, -1
		var sv, gv float64
		var sw, gw string
		for W := 1.0; W <= wHi; W++ {
			g := hud.SolveRaw(nm, W, opt)
			side, sWho := g.MinSide()
			gap, gWho := g.MaxInternalGap()
			if side < hud.MinTouch-1e-6 {
				wMinus, sv, sw = W, side, sWho
			}
			if wPlus < 0 && gap > hud.Saccade*W+1e-6 {
				wPlus, gv, gw = W, gap, gWho
			}
		}
		fmt.Printf("%3d | W-=%7.1f (理论%.0f) w=%6.2f@%s | W+=%7.1f g=%7.2f@%s\n",
			n, wMinus, 44*float64(n), sv, sw, wPlus, gv, gw)
	}

	fmt.Println("\n== 四组在示例域 [720,3840] 的逐元素几何 ==")
	for _, n := range []int{4, 6, 8, 10} {
		for _, W := range []float64{720, 1080, 1920, 2560, 3840} {
			g := hud.SolveRaw(names(n), W, opt)
			side, _ := g.MinSide()
			gap, _ := g.MaxInternalGap()
			t, s := "OK", "OK"
			if side < hud.MinTouch-1e-6 {
				t = "窄端失效"
			}
			if gap > hud.Saccade*W {
				s = "宽端失效"
			}
			fmt.Printf("n=%2d W=%5.0f w=%8.3f 间距=%9.3f(扫视上限%.0f) [%s|%s] 残差=%.1e\n",
				n, W, side, gap, hud.Saccade*W, t, s, g.Resid)
		}
		fmt.Println()
	}
}
