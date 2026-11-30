// Package quant 把布局求解器输出的浮点坐标量化为整数像素。
//
// 术语争议的两方在本包里是同一个函数 [Quantize] 的两个分支：
//   - [Floor]：HUD 渲染常用的向下截断 floor(x)；
//   - [Round]：口语中的“四舍五入”。对非负 x，它与 floor 的唯一区别是
//     小数部分 {x} 跨过 0.5 时多进位 1。
package quant

import "math"

// Mode 选择取整分支。
type Mode int

const (
	// Floor 是向下截断分支：Quantize(Floor, x) = floor(x)。
	Floor Mode = iota
	// Round 是四舍五入（半进位）分支：
	// Quantize(Round, x) = floor(x) + 1 当且仅当 {x} >= 0.5。
	Round
)

// Quantize 把非负坐标 x 量化为整数像素。
//
// 两个分支共用 f = floor(x) 这一步，Round 仅在小数部分 x-f >= 0.5 时
// 多走一次 +1 进位。因此对任意 x >= 0：
//
//	Quantize(Round, x) - Quantize(Floor, x) ∈ {0, 1}
//
// 且差值为 1 当且仅当小数部分 {x} >= 0.5。这正是两种“取整”在正数上的
// 全部差别：整数部分永远相同，分歧只发生在小数部分跨过 0.5 的一刻。
func Quantize(m Mode, x float64) int {
	f := math.Floor(x)
	if m == Round && x-f >= 0.5 {
		return int(f) + 1
	}
	return int(f)
}

// Chain 是一条 n 个元素的 HUD 序列的量化结果。
//
// 设第 k 个元素的理想（缩放后、未取整）位置为 p_k = scale*k，k=1..n，
// 例如一排等宽图标在缩放比 scale 下的锚点。两条量化轨迹分别由
// Quantize 的两个分支产生。
type Chain struct {
	N     int
	Scale float64
	// Ideal 是理想位置 p_k。
	Ideal []float64
	// FloorPos 与 RoundPos 是两个分支量化后的像素位置。
	FloorPos []int
	RoundPos []int
	// PerElement[k-1] 是第 k 个元素上的逐元素偏差，取值只能是 0 或 1。
	PerElement []int
	// Cumulative[k-1] 是前 k 个元素的累积偏差 D_k = Σ_{j<=k} PerElement[j]，
	// 即末端漂移沿序列的逐元素累计值。
	Cumulative []int
	// EndDrift 是整条链末端（第 n 个元素）的累积漂移 D_n，单位像素。
	EndDrift int
}

// NewChain 对 n 个元素、缩放比 scale 跑两个分支并统计漂移。
func NewChain(n int, scale float64) *Chain {
	c := &Chain{
		N:          n,
		Scale:      scale,
		Ideal:      make([]float64, n),
		FloorPos:   make([]int, n),
		RoundPos:   make([]int, n),
		PerElement: make([]int, n),
		Cumulative: make([]int, n),
	}
	for k := 1; k <= n; k++ {
		p := scale * float64(k)
		i := k - 1
		c.Ideal[i] = p
		c.FloorPos[i] = Quantize(Floor, p)
		c.RoundPos[i] = Quantize(Round, p)
		c.PerElement[i] = c.RoundPos[i] - c.FloorPos[i]
		c.Cumulative[i] = c.PerElement[i]
		if i > 0 {
			c.Cumulative[i] += c.Cumulative[i-1]
		}
	}
	c.EndDrift = c.Cumulative[n-1]
	return c
}
