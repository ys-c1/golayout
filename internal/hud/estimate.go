package hud

import "math"

// Estimate 给出轮数的更紧估计。
//
// 可证的只有 R<=P0（见 Solve）：每轮至少消掉一对遮挡，最坏一对一轮。实测
// 这个上界极松——一轮顺次避让平均清掉约十四对，按元素摊约 1.4 对/元素/轮。
//
// 取
//
//	est = ceil(P0 / (3n))     n = 元素数
//
// 即在估计里按"每轮每元素清 3 对"计。这个常数不是推导出来的，是在 5000 个
// 随机场景（8/12 元素、三层优先级、十档疏密）上按 MAE 选的：它比中位清洁率
// 略乐观，因而估计更紧（平均绝对误差约 0.29 轮），代价是约 24% 的场景估少。
//
// 这是经验估计，不是定理。估少时调用方可用 Solve 的 maxRounds 停在 est 轮，
// 读 Report.Residual 得到剩余遮挡对数。
func Estimate(bs []Rect) int {
	p := Pairs(bs)
	if p == 0 {
		return 0
	}
	return int(math.Ceil(float64(p) / float64(3*len(bs))))
}
