// barscale 血条宽度两段缩放可行域验算
//
// 记号:
//
//	M    数值上限(满血)
//	W    血条可用宽, 像素
//	s=W/M 线性映射斜率(像素/单位)
//	D=M/W 动态范围(单位/像素), 即 1 像素对应多少数值单位
//
// 两段折线 f(v), 拐点 (x0,y0):
//
//	v<=x0: f(v)=k1*v
//	v> x0: f(v)=y0+k2*(v-x0), y0=k1*x0
//
// 边界条件 f(0)=0、f(M)=W、拐点连续 => k2=(W-y0)/(M-x0)
// 显示误差 e(v)=f(v)-s*v, 线性段上为 0, 最大绝对值在拐点:
//
//	e0 = x0*(k1-s) = (M-x0)*(s-k2)
//
// 三条锥边界(刻度 delta=1 个数值单位, 误差预算 eps 像素):
//
//	B1 低值可读: k1 >= 1/delta          (每跳一个单位至少动 1 像素)
//	B2 误差预算: |e0| <= eps
//	B3 上段非负: e0 <= s*(M-x0)         (等价 k2>=0, 即 y0<=W)
package main

import (
	"fmt"
	"math"
	"strings"
)

const (
	eps   = 10.0 // 允许的最大显示误差, 像素
	delta = 1.0  // 最小可读刻度, 数值单位
)

type group struct {
	name string
	W, M float64
}

type candidate struct {
	name string
	k1, x0 float64
}

type verdict struct {
	y0, k2, e0 float64
	b1, b2, b3 bool
	crossed    []string
}

func px(x float64) float64 { return math.Round(x) }

// 线性映射下, round(sv)==0 的最大整数 v (低值死区上界)
func linearDead(g group) int {
	s := g.W / g.M
	for v := 0; ; v++ {
		if px(s*float64(v)) >= 1 {
			return v - 1
		}
	}
}

// 线性映射下, round(sv)==W 的最小整数 v (顶格区下界)
func linearPin(g group) int {
	s := g.W / g.M
	for v := int(g.M); v >= 0; v-- {
		if px(s*float64(v)) <= g.W-1 {
			return v + 1
		}
	}
	return 0
}

// 任意映射 f 下的死区上界与顶格区下界
func measure(g group, f func(float64) float64) (dead, pin int) {
	for v := 0; v <= int(g.M); v++ {
		if px(f(float64(v))) >= 1 {
			dead = v - 1
			break
		}
	}
	for v := int(g.M); v >= 0; v-- {
		if px(f(float64(v))) <= g.W-1 {
			pin = v + 1
			break
		}
	}
	return dead, pin
}

func piecewise(k1, x0, y0, k2 float64) func(float64) float64 {
	return func(v float64) float64 {
		if v <= x0 {
			return k1 * v
		}
		return y0 + k2*(v-x0)
	}
}

func evaluate(g group, c candidate) verdict {
	s := g.W / g.M
	y0 := c.k1 * c.x0
	k2 := (g.W - y0) / (g.M - c.x0)
	e0 := c.x0 * (c.k1 - s)
	v := verdict{y0: y0, k2: k2, e0: e0}
	v.b1 = c.k1 >= 1/delta
	v.b2 = math.Abs(e0) <= eps
	v.b3 = e0 <= s*(g.M-c.x0) // 等价 k2>=0
	if !v.b1 {
		v.crossed = append(v.crossed, "B1")
	}
	if !v.b2 {
		v.crossed = append(v.crossed, "B2")
	}
	if !v.b3 {
		v.crossed = append(v.crossed, "B3")
	}
	return v
}

func main() {
	groups := []group{
		{"G1 W=200 M=1000", 200, 1000},
		{"G2 W=200 M=10000", 200, 10000},
		{"G3 W=320 M=10000", 320, 10000},
		{"G4 W=320 M=1000", 320, 1000},
	}

	fmt.Printf("误差预算 eps=%gpx, 最小刻度 delta=%g 单位\n\n", eps, delta)

	for _, g := range groups {
		s := g.W / g.M
		D := g.M / g.W
		fmt.Println(strings.Repeat("=", 72))
		fmt.Println(g.name)
		fmt.Println(strings.Repeat("=", 72))
		fmt.Printf("s=W/M=%.6f px/单位, D=M/W=%.4f 单位/像素\n", s, D)

		// 1. 线性映射实测
		dead, pin := linearDead(g), linearPin(g)
		fmt.Printf("[线性] 死区 v=0..%d (共 %d 个单位显示为 0px), 顶格区 v=%d..%d (共 %d 个单位恒显 %gpx)\n",
			dead, dead+1, pin, int(g.M), int(g.M)-pin+1, g.W)

		// 2. 误差正下界: k1=1, x0=D (整段死区被放大段覆盖), e*=D-1
		k1s, x0s := 1.0, D
		y0s := k1s * x0s
		k2s := (g.W - y0s) / (g.M - x0s)
		eStar := D - 1
		b3opt := eStar <= s*(g.M-x0s)
		fmt.Printf("[下界] 最优拐点 k1=1 x0=%.4f y0=%.4f k2=%.6f, e*=D-1=%.4fpx; B3 在该点: %v (需 D<=W: %.4f<=%.0f)\n",
			x0s, y0s, k2s, eStar, b3opt, D, g.W)
		fmt.Printf("[判定] eps>=e* ? %g>=%.4f => %v; 所需最小预留宽 W>=M/(eps+1)=%.2fpx\n",
			eps, eStar, eStar <= eps, g.M/(eps+1))
		f := piecewise(k1s, x0s, y0s, k2s)
		d2, p2 := measure(g, f)
		fmt.Printf("[最优两段实测] 死区 v=0..%d, 顶格区 v=%d..%d (共 %d 个单位)\n",
			d2, p2, int(g.M), int(g.M)-p2+1)

		// 3. 两套统一实现规则的实测 + 三条边界核对
		cands := []candidate{
			{"规则R_lo 固定 k1=0.1, x0=10", 0.1, 10},
			{"规则R_hi 拐点取 10%M/50%W", 0.5 * g.W / (0.1 * g.M), 0.1 * g.M},
		}
		for _, c := range cands {
			vr := evaluate(g, c)
			tag := "锥内"
			if len(vr.crossed) > 0 {
				tag = "锥外, 越界: " + strings.Join(vr.crossed, "+")
			}
			fmt.Printf("[%-26s] k1=%.5f x0=%.1f y0=%.3f k2=%.6f |e0|=%.3f  B1=%v B2=%v B3=%v => %s\n",
				c.name, c.k1, c.x0, vr.y0, vr.k2, math.Abs(vr.e0), vr.b1, vr.b2, vr.b3, tag)
			ff := piecewise(c.k1, c.x0, vr.y0, vr.k2)
			d3, p3 := measure(g, ff)
			fmt.Printf("%-30s 实测死区 v=0..%d, 顶格区 v=%d..%d\n", "", d3, p3, int(g.M))
		}
		fmt.Println()
	}

	// 4. B3 边界专项: 放宽预算到 eps=W 时 B3 才可能单独被越
	fmt.Println(strings.Repeat("=", 72))
	fmt.Println("B3 专项(G1, 放宽 eps=W=200): k1=1, x0=W+10=210")
	fmt.Println(strings.Repeat("=", 72))
	g := groups[0]
	c := candidate{"B3demo", 1, 210}
	vr := evaluateRelaxed(g, c, g.W)
	fmt.Printf("y0=%.1f k2=%.4f e0=%.2f  B1=%v B2(eps=W)=%v B3=%v => 越界: %v\n",
		vr.y0, vr.k2, vr.e0, vr.b1, vr.b2, vr.b3, strings.Join(vr.crossed, "+"))
	fmt.Println("几何含义: B3 面只在 e0 接近 W 处可达, eps=10 时 B2 先于 B3 生效,")
	fmt.Println("故紧预算下不会出现单独的 B3 越界。")
}

func evaluateRelaxed(g group, c candidate, epsBudget float64) verdict {
	s := g.W / g.M
	y0 := c.k1 * c.x0
	k2 := (g.W - y0) / (g.M - c.x0)
	e0 := c.x0 * (c.k1 - s)
	v := verdict{y0: y0, k2: k2, e0: e0}
	v.b1 = c.k1 >= 1/delta
	v.b2 = math.Abs(e0) <= epsBudget
	v.b3 = e0 <= s*(g.M-c.x0)
	if !v.b1 {
		v.crossed = append(v.crossed, "B1")
	}
	if !v.b2 {
		v.crossed = append(v.crossed, "B2")
	}
	if !v.b3 {
		v.crossed = append(v.crossed, "B3")
	}
	return v
}
