// 飘字布局实验：用真实投影迭代求解器，测量 (重算间隔 Δ, 迭代次数 K) 下的
// 单帧耗时与像素抖动。输出 CSV 供 Python 侧拟合前沿。
package main

import (
	"fmt"
	"math"
	"os"
	"time"

	"golayout/internal/model"
	"golayout/internal/solve"
)

const (
	nNum   = 10          // 飘字数量
	width  = 46.0        // 每个飘字宽
	height = 18.0        // 每个飘字高
	gap    = 6.0         // 相邻飘字水平间距
	barY0  = 400.0       // 血条初始 y
	vDrift = 0.9         // 血条每帧垂直漂移 px（镜头晃动）
	rise   = 0.6         // 飘字每帧上浮 px
	frames = 240         // 测量帧数
	warm   = 60          // 预热帧（不计入统计）
)

// buildScene 构造约束。动态约束（锚点）的常量每帧按目标位置更新。
// 变量布局：bar 占 0..3；飘字 i 占 4+4i .. 7+4i。
func buildScene() ([]model.Constraint, *model.Layout, []int) {
	nv := 4 + 4*nNum
	l := model.NewLayout(nv / 4)
	cs := make([]model.Constraint, 0, 64)
	// 血条位置（P3 最高优先）
	cs = append(cs, model.Constraint{Name: "bar.x", Terms: []model.Term{{Var: 0, Coef: 1}}, Constant: 0, Kind: model.Eq, Priority: 3})
	cs = append(cs, model.Constraint{Name: "bar.y", Terms: []model.Term{{Var: 1, Coef: 1}}, Constant: -barY0, Kind: model.Eq, Priority: 3})
	cs = append(cs, model.Constraint{Name: "bar.w", Terms: []model.Term{{Var: 2, Coef: 1}}, Constant: -220, Kind: model.Eq, Priority: 3})
	cs = append(cs, model.Constraint{Name: "bar.h", Terms: []model.Term{{Var: 3, Coef: 1}}, Constant: -14, Kind: model.Eq, Priority: 3})

	anchorIdx := make([]int, 0, 2*nNum)
	for i := 0; i < nNum; i++ {
		xv, yv, wv, hv := 4+4*i, 5+4*i, 6+4*i, 7+4*i
		// 尺寸固定 P3
		cs = append(cs, model.Constraint{Name: fmt.Sprintf("n%d.w", i), Terms: []model.Term{{Var: wv, Coef: 1}}, Constant: -width, Kind: model.Eq, Priority: 3})
		cs = append(cs, model.Constraint{Name: fmt.Sprintf("n%d.h", i), Terms: []model.Term{{Var: hv, Coef: 1}}, Constant: -height, Kind: model.Eq, Priority: 3})
		// 锚点：y_num - y_bar = -层叠偏移（P2）；相对上浮由理想轨迹的 rise 体现。x 锚血条上方（P2）
		cs = append(cs, model.Constraint{
			Name: fmt.Sprintf("n%d.y", i), Terms: []model.Term{{Var: yv, Coef: 1}, {Var: 1, Coef: -1}},
			Constant: float64(i) * -2.0, Kind: model.Eq, Priority: 2,
		})
		anchorIdx = append(anchorIdx, len(cs)-1)
		cs = append(cs, model.Constraint{
			Name: fmt.Sprintf("n%d.x", i), Terms: []model.Term{{Var: xv, Coef: 1}, {Var: 0, Coef: -1}},
			Constant: -(float64(i) * (width + gap)), Kind: model.Eq, Priority: 2,
		})
		// 相邻不重叠：x(i) - x(i-1) >= width+gap（P1 最低）
		if i > 0 {
			cs = append(cs, model.Constraint{
				Name: fmt.Sprintf("collide%d", i),
				Terms: []model.Term{
					{Var: 4 + 4*i, Coef: 1},
					{Var: 4 + 4*(i-1), Coef: -1},
				},
				Constant: -(width + gap), Kind: model.Ge, Priority: 1,
			})
		}
	}
	return cs, l, anchorIdx
}

// idealY 返回 t 帧时飘字 0 的理想 y（无离散化、完全收敛）。
// 约束 y_num - y_bar + c = 0，c = -rise·t ⇒ y_num = y_bar + rise·t。
// 血条 y_bar = barY0 + vDrift·t，故 idealY = barY0 + (vDrift+rise)·t。
func idealY(t int) float64 { return barY0 + float64(t)*(vDrift+rise) }

// warmLayout 把布局初始化为 t=0 的理想位置（热启动，消除冷启动瞬态）。
func warmLayout(cs []model.Constraint, l *model.Layout, anchorIdx []int) {
	l.Vals[0], l.Vals[1], l.Vals[2], l.Vals[3] = 0, barY0, 220, 14
	for i := 0; i < nNum; i++ {
		xv, yv, wv, hv := 4+4*i, 5+4*i, 6+4*i, 7+4*i
		l.Vals[xv] = float64(i) * (width + gap)
		l.Vals[yv] = barY0 - float64(i)*2.0
		l.Vals[wv], l.Vals[hv] = width, height
	}
	_ = cs
	_ = anchorIdx
}

func main() {
	Ks := []int{1, 2, 4, 8, 16, 32, 64, 128, 256}
	Ds := []int{1, 2, 3, 4, 6, 8, 12, 16}

	f, _ := os.Create("analysis/results.csv")
	defer f.Close()
	fmt.Fprintln(f, "delta,K,us_per_frame,max_err_px,max_jump_px,ss_resid_px,solve_us")

	for _, K := range Ks {
		// 单次重算耗时：稳态布局上高重复取均摊，令 reps*K 恒定，避免小 K 计时噪声。
		cs0, l0, _ := buildScene()
		ps0 := solve.Priorities(cs0)
		for w := 0; w < 200; w++ {
			for _, p := range ps0 {
				solve.Step(cs0, l0, p)
			}
		}
		reps := 20000 / K
		if reps < 30 {
			reps = 30
		}
		start := time.Now()
		for r := 0; r < reps; r++ {
			for k := 0; k < K; k++ {
				for _, p := range ps0 {
					solve.Step(cs0, l0, p)
				}
			}
		}
		usSolve := float64(time.Since(start).Nanoseconds()) / float64(reps) / 1000.0

		for _, D := range Ds {
			cs, l, anchorIdx := buildScene()
			ps := solve.Priorities(cs)
			warmLayout(cs, l, anchorIdx)

			rendered := make([]float64, 0, frames)
			ssResidSum, ssCount := 0.0, 0.0

			for t := 0; t < frames; t++ {
				// 动态目标：血条每帧漂移 vDrift；锚点约束 y_num - y_bar = -rise·t - 层叠偏移。
				// idealY(t) = barY0 + vDrift·t - rise·t，与约束严格对应。
				cs[1].Constant = -(barY0 + float64(t)*vDrift) // bar.y
				for i := 0; i < nNum; i++ {
					cs[anchorIdx[i]].Constant = -(float64(t)*rise + float64(i)*2.0)
				}

				if t%D == 0 {
					for k := 0; k < K; k++ {
						for _, p := range ps {
							solve.Step(cs, l, p)
						}
					}
					if t >= warm {
						ssResidSum += solve.MaxResidual(cs, l)
						ssCount++
					}
				}
				// 每帧渲染：未重算帧沿用上次求解的布局
				rendered = append(rendered, l.Vals[5]) // 飘字 0 的 y
			}

			maxErr, maxJump := 0.0, 0.0
			for t := warm; t < frames; t++ {
				if e := math.Abs(rendered[t] - idealY(t)); e > maxErr {
					maxErr = e
				}
				if t > warm {
					if j := math.Abs(rendered[t] - rendered[t-1]); j > maxJump {
						maxJump = j
					}
				}
			}
			ssResid := ssResidSum / ssCount
			// 摊销到每帧的布局耗时 = 单次重算 / Δ
			usFrame := usSolve / float64(D)
			fmt.Fprintf(f, "%d,%d,%.4f,%.4f,%.4f,%.6f,%.4f\n",
				D, K, usFrame, maxErr, maxJump, ssResid, usSolve)
		}
	}
	fmt.Println("done -> analysis/results.csv")
}
