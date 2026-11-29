package solve

import (
	"math"
	"testing"

	"golayout/internal/model"
)

// TestShieldHealthCoupling 用护盾条/血条两条等式约束验证二元耦合回路：
//
//	C1（护盾跟随血量）: alpha*H + S = c1
//	C2（叠放让位）    : H + S = W
//
// 两步 Kaczmarz 投影复合矩阵 M=P2*P1 的行列式为 0（两个秩 1 投影之积），
// 其非零特征值（即谱半径）为
//
//	rho(alpha) = (1+alpha)^2 / (2*(1+alpha^2))
//
// 在业务区间 0<=alpha<1 内 rho<1，且 alpha→1⁻ 时 rho→1（收敛任意慢）；
// alpha=1 时两约束线平行、rho=1，系统退化，迭代到不了目标不动点。
// 轮数满足 e_n <= e0*rho^n，反解 n* = ceil(ln(eps/e0)/ln(rho))。
func TestShieldHealthCoupling(t *testing.T) {
	const (
		W   = 120.0
		eps = 1e-6 // 与 api.Options.Epsilon 对齐（残差口径，像素）
		N   = 4096
	)
	hs, ss := 88.423, 31.577 // 选定的目标不动点
	for _, alpha := range []float64{0.99, 0.95, 0.90, 0.80, 0.50, 1.0} {
		c1 := ss + alpha*hs
		cs := []model.Constraint{
			{Name: "C1_shield", Terms: []model.Term{{Var: 0, Coef: alpha}, {Var: 1, Coef: 1}}, Constant: -c1, Kind: model.Eq, Priority: 1},
			{Name: "C2_stack", Terms: []model.Term{{Var: 0, Coef: 1}, {Var: 1, Coef: 1}}, Constant: -W, Kind: model.Eq, Priority: 1},
		}
		l := model.NewLayout(1)
		l.Vals[0], l.Vals[1] = W, 30.0 // 初值：满血 + 最小护盾
		rho := (1 + alpha) * (1 + alpha) / (2 * (1 + alpha*alpha))
		e0 := math.Abs(alpha*W + 30.0 - c1) // 初始残差
		nPred := math.Ceil(math.Log(eps/e0) / math.Log(rho))

		rounds := 0
		var prev float64
		deltas := make([]float64, 0, 8)
		for n := 1; n <= N; n++ {
			d := Step(cs, l, 1)
			if n > 2 && prev > 0 {
				deltas = append(deltas, d/prev)
			}
			prev = d
			rounds = n
			if MaxResidual(cs, l) < eps {
				break
			}
		}
		ratio := math.NaN()
		if len(deltas) >= 3 {
			tail := deltas[len(deltas)-3:]
			ratio = (tail[0] + tail[1] + tail[2]) / 3
		}
		res := MaxResidual(cs, l)
		dist := math.Hypot(l.Vals[0]-hs, l.Vals[1]-ss)

		if alpha < 1 {
			// 核心断言 1：谱半径公式与实测渐近收缩率一致，且严格小于 1
			if rho >= 1 {
				t.Fatalf("alpha=%v: rho=%v 应小于 1", alpha, rho)
			}
			if math.Abs(ratio-rho) > 0.02 {
				t.Errorf("alpha=%v: 实测渐近收缩率 %.5f 与谱半径 %.5f 不符", alpha, ratio, rho)
			}
			if rounds < N {
				// 预算内收敛：必须到达不动点，实际轮数与反解预测同量级
				if dist > 1e-3 {
					t.Errorf("alpha=%v: 应收敛到目标不动点，距离=%v", alpha, dist)
				}
				if float64(rounds) > nPred*1.25 || float64(rounds) < nPred*0.5 {
					t.Errorf("alpha=%v: 实际 %d 轮偏离反解预测 %.0f 轮过多", alpha, rounds, nPred)
				}
			} else {
				// 预算内未收敛：预测轮数必须确实超出预算，且残差仍在按 rho 衰减
				if nPred <= N {
					t.Errorf("alpha=%v: 预测 %.0f 轮应收敛，实际 %d 轮未收敛", alpha, nPred, N)
				}
				if res >= e0 {
					t.Errorf("alpha=%v: 残差未衰减，e0=%v res=%v", alpha, e0, res)
				}
			}
			t.Logf("alpha=%.2f rho=%.5f 预测轮数=%7.0f 实际轮数=%4d 残差=%.2e 渐近收缩率=%.5f",
				alpha, rho, nPred, rounds, res, ratio)
		} else {
			// alpha=1：两线平行，残差可能被投影清零，但点停在错误位置
			if dist < 1.0 {
				t.Errorf("alpha=1: 退化系统不应到达目标不动点，距离=%v", dist)
			}
			t.Logf("alpha=%.2f rho=%.5f 临界退化：%d 轮后距不动点=%.4fpx 残差=%.2e",
				alpha, rho, rounds, dist, res)
		}
	}
}

// TestSpectralRadiusThreshold 核对谱半径公式：rho 在 alpha=1 处达到唯一峰值 1，
// 业务区间 0<=alpha<1 内严格小于 1，且 alpha→1⁻ 时单调趋于 1。
func TestSpectralRadiusThreshold(t *testing.T) {
	prev := 0.0
	for _, alpha := range []float64{0.0, 0.1, 0.5, 0.9, 0.99, 0.999} {
		rho := (1 + alpha) * (1 + alpha) / (2 * (1 + alpha*alpha))
		if rho >= 1 {
			t.Fatalf("alpha=%v 应给出 rho<1，实际 %v", alpha, rho)
		}
		if rho < prev {
			t.Fatalf("alpha∈[0,1) 时 rho 应单调上升，alpha=%v 处反转", alpha)
		}
		prev = rho
	}
	if got := (1 + 1.0) * (1 + 1.0) / (2 * (1 + 1)); math.Abs(got-1) > 1e-12 {
		t.Fatalf("alpha=1 时 rho 应为 1，实际 %v", got)
	}
	// alpha>1 时 rho 重新回落（两超平面仍相交），但业务耦合系数不会超过 1
	if got := (1 + 2.0) * (1 + 2.0) / (2 * (1 + 4)); got >= 1 {
		t.Fatalf("alpha=2 时 rho 应重新 <1，实际 %v", got)
	}
}
