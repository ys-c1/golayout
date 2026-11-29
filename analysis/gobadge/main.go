// 用仓库自带的优先级分层投影求解器核对角标侵占模型。
// 运行: go run ./analysis/gobadge
package main

import (
	"fmt"
	"math"

	"golayout/api"
)

const (
	w10 = 6.953
	w14 = 9.734
)

// 模型1：纯几何等式（高优先级）+ 红线（低优先级）。
// 红线不可满足时，残差即“超出红线的侵占比幅度”，与解析 rw-0.2 对照。
func rideOnSolve(s, w, p float64) {
	fmt.Printf("\n--- 模型1 骑角式 字号 s=%.0f w=%.3f p=%.1f 图标 W=32 ---\n", s, w, p)
	for n := 1; n <= 4; n++ {
		B := float64(n)*w + p
		l := api.NewLayout(1)
		cs := []api.Constraint{
			{Name: "B=nw+p", Terms: []api.Term{{Var: 0, Coef: 1}},
				Constant: -B, Kind: api.Eq, Priority: 3},
			{Name: "a=B", Terms: []api.Term{{Var: 2, Coef: 1}, {Var: 0, Coef: -1}},
				Constant: 0, Kind: api.Eq, Priority: 2},
			{Name: "rw=a/32", Terms: []api.Term{
				{Var: 3, Coef: 1}, {Var: 2, Coef: -1.0 / 32.0}},
				Constant: 0, Kind: api.Eq, Priority: 2},
			{Name: "cap", Terms: []api.Term{{Var: 3, Coef: 1}},
				Constant: -0.20, Kind: api.Le, Priority: 1},
		}
		r, err := api.Solve(cs, l, api.DefaultOptions())
		rwAna := B / 32.0
		gap := math.Max(0, rwAna-0.20)
		verdict := "满足"
		if err != nil {
			verdict = "超红线"
		}
		fmt.Printf(" n=%d B=%6.2f 解析rw=%.4f 求解器不可约残差=%.4f 解析超幅=%.4f %s\n",
			n, B, rwAna, r, gap, verdict)
	}
}

// 模型2：固定 B，扫描 W，逐点让求解器判定 a<=0.2W 是否可满足，
// 并对解析边界 W_hi=(32-B)/0.8 做邻域两点核对。
func slotSolve(s, w, p float64) {
	fmt.Printf("\n--- 模型2 槽位锚定 字号 s=%.0f 路径一红线边界核对 ---\n", s)
	for n := 1; n <= 2; n++ {
		B := float64(n)*w + p
		WHi := (32.0 - B) / 0.8
		fmt.Printf(" n=%d B=%.2f 解析 W_hi=%.2f\n", n, B, WHi)
		for _, W := range []float64{math.Floor(WHi*100) / 100, math.Ceil(WHi*100) / 100, 24.0} {
			if W > 32 || W < 1 {
				continue
			}
			l := api.NewLayout(1)
			l.Vals[0] = W
			l.Vals[1] = B
			cs := []api.Constraint{
				{Name: "W固定", Terms: []api.Term{{Var: 0, Coef: 1}}, Constant: -W,
					Kind: api.Eq, Priority: 3},
				{Name: "B固定", Terms: []api.Term{{Var: 1, Coef: 1}}, Constant: -B,
					Kind: api.Eq, Priority: 3},
				{Name: "a=W+B-32", Terms: []api.Term{
					{Var: 2, Coef: 1}, {Var: 0, Coef: -1}, {Var: 1, Coef: -1}},
					Constant: 32, Kind: api.Eq, Priority: 2},
				{Name: "a<=0.2W", Terms: []api.Term{
					{Var: 2, Coef: 1}, {Var: 0, Coef: -0.2}},
					Constant: 0, Kind: api.Le, Priority: 1},
			}
			r, err := api.Solve(cs, l, api.DefaultOptions())
			a := W + B - 32
			tag := "满足"
			if err != nil {
				tag = fmt.Sprintf("违反(残差%.3f)", r)
			}
			fmt.Printf("   W=%6.2f  a=%5.2f r=%.4f  %s\n", W, a, a/W, tag)
		}
		// 与收缩下限 24 的交集
		lo := math.Max(24.0, 32.0-B)
		if lo <= WHi && WHi <= 32.0 {
			fmt.Printf("   路径一可行区间 W∈[%.2f, %.2f]，与 W>=24 相交 => 可行\n", lo, WHi)
		} else {
			fmt.Printf("   解析区间上界 %.2f < 下限 24 => 路径一不可行，必须改排布\n", WHi)
		}
	}
}

func main() {
	rideOnSolve(10, w10, 4.0)
	rideOnSolve(14, w14, 5.6)
	slotSolve(10, w10, 4.0)
	slotSolve(14, w14, 5.6)
}
