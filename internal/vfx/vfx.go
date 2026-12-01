// Package vfx 建模暴击特效对伤害数字的遮挡可见性。
//
// 可见性写成两个因子的乘积：
//
//	V = rho * (1 - a)
//
// rho 是数字所在层级的透过率（最高层 1.0，次高层隔着不透明底板、取 0.6），
// a 是特效的不透明度。特效亮度包络为 sin(pi t/T)，峰值 A_Peak=0.92，
// 透出区 h 把峰值降到 A(1-h)。因此
//
//	a(t) = A(1-h) sin(pi t/T)，  0 <= t <= T
//	V(t) = rho (1 - A(1-h) sin(pi t/T))
//
// 可读门限 Theta=0.5：V >= Theta 记该帧可见。证明与录像核对见
// docs/crit-vfx-visibility.md。
package vfx

import "math"

const (
	// FPS 是录像与游戏的帧率。
	FPS = 60.0
	// Theta 是可读门限：字形与背景的对比度至少保留一半。
	Theta = 0.5
	// APeak 是特效的峰值不透明度（未留透出区时）。
	APeak = 0.92
	// AMin 是特效至少要保留的峰值不透明度，低于它特效失去可辨性，
	// 据此得到透出区上限 HCap。
	AMin = 0.32
	// BMax 是单次连续不可见帧数上限：12 帧 = 0.2 s。
	BMax = 12
)

// Layer 是数字的显示层级。
type Layer struct {
	Name string
	Rho  float64 // 透过率
}

var (
	// Highest 是最高层：直接画在画面最上层，透过率 1。
	Highest = Layer{Name: "最高", Rho: 1.0}
	// Second 是次高层：位于一层不透明底板之后，透过率 0.6。
	Second = Layer{Name: "次高", Rho: 0.6}
)

// Layers 返回两个示例层级。
func Layers() []Layer { return []Layer{Highest, Second} }

// Frames 返回时长 T 对应的整帧数。
func Frames(T float64) int { return int(math.Round(T * FPS)) }

// Envelope 是特效的亮度包络，峰值 1，两端归零。
func Envelope(t, T float64) float64 {
	if T <= 0 || t <= 0 || t >= T {
		return 0
	}
	return math.Sin(math.Pi * t / T)
}

// Opacity 返回 t 时刻的特效不透明度。
func Opacity(h, T, t float64) float64 {
	return APeak * (1 - h) * Envelope(t, T)
}

// Visibility 返回 t 时刻的可见性 V = rho (1 - a)。
func Visibility(l Layer, h, T, t float64) float64 {
	return l.Rho * (1 - Opacity(h, T, t))
}

// Sequence 返回 [0,T) 内逐帧的可见判定，第 k 帧取帧中心 (k+0.5)/f。
func Sequence(l Layer, h, T float64) []bool {
	n := Frames(T)
	out := make([]bool, n)
	for k := 0; k < n; k++ {
		out[k] = Visibility(l, h, T, (float64(k)+0.5)/FPS) >= Theta
	}
	return out
}

// VisibleCount 返回时长 T 的可见帧数。
func VisibleCount(l Layer, h, T float64) int {
	n := 0
	for _, v := range Sequence(l, h, T) {
		if v {
			n++
		}
	}
	return n
}

// BlindRuns 返回不可见帧的连续区间 [start, end]（闭区间，按帧号）。
func BlindRuns(l Layer, h, T float64) [][2]int {
	seq := Sequence(l, h, T)
	var out [][2]int
	start := -1
	for i, v := range seq {
		if !v && start < 0 {
			start = i
		}
		if v && start >= 0 {
			out = append(out, [2]int{start, i - 1})
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, [2]int{start, len(seq) - 1})
	}
	return out
}

// MaxBlind 返回最长连续不可见帧数。
//
// 帧数只是为了便于与录像逐帧对照：一段恰好 0.2 s 的盲区可以覆盖 12 或 13 个
// 帧中心（13 帧时首末两帧相距恰为 0.2 s），取决于盲区边界与帧中心的对齐。
// 硬判据是盲区时长 BMax/f，不是帧数本身。
func MaxBlind(l Layer, h, T float64) int {
	best := 0
	for _, r := range BlindRuns(l, h, T) {
		if r[1]-r[0]+1 > best {
			best = r[1] - r[0] + 1
		}
	}
	return best
}

// AMax 返回该层级仍可见时特效不透明度的上限：rho(1-a) >= Theta。
func AMax(l Layer) float64 { return 1 - Theta/l.Rho }

// HFull 返回峰值处刚好可见所需的透出区。比它小的 h 在峰值附近必然盲。
func HFull(l Layer) float64 { return math.Max(0, 1-AMax(l)/APeak) }

// HCap 返回透出区上限：峰值不透明度不得低于 AMin。
func HCap() float64 { return 1 - AMin/APeak }

// BlindFraction 返回连续包络下时长 T 中不可见部分所占比例。
func BlindFraction(l Layer, h float64) float64 {
	w := AMax(l) / (APeak * (1 - h))
	if w <= 0 {
		return 1
	}
	if w >= 1 {
		return 0
	}
	return 1 - 2/math.Pi*math.Asin(w)
}

// HMin 返回透出区下限：使单次盲区时长不超过 BMax/f（0.2 s）的最小 h。
//
// 连续包络下盲区占比为 BlindFraction；要求占比 <= BMax/(f·T) 即得闭式解。
// 逐帧采样时盲区可能数到 12 或 13 帧（见 MaxBlind 注释），但时长始终 <= 0.2 s。
func HMin(l Layer, T float64) float64 {
	n := Frames(T)
	if n <= BMax {
		return 0
	}
	cosTerm := math.Cos(math.Pi * BMax / (2 * float64(n)))
	return math.Max(0, 1-AMax(l)/(APeak*cosTerm))
}

// Feasible 返回该 (层级, 时长) 下透出区的可用区间 [lo,hi] 及是否非空。
// 区间为空表示仅调层级与透出区无法同时满足：必须缩短时长或降级呈现。
func Feasible(l Layer, T float64) (lo, hi float64, ok bool) {
	lo, hi = HMin(l, T), HCap()
	return lo, hi, lo <= hi+1e-12
}

// FirstInfeasibleFrames 返回可行区间首次变空的帧数；始终可行返回 0。
func FirstInfeasibleFrames(l Layer) int {
	for n := 1; n <= 600; n++ {
		if HMin(l, float64(n)/FPS) > HCap()+1e-12 {
			return n
		}
	}
	return 0
}

// PromoteGain 返回把次高层提升到最高层能挽回的时长占比（层级带宽度）。
// 它与特效时长无关，只由两层的透过率决定。
func PromoteGain() float64 {
	return BlindFraction(Second, 0) - BlindFraction(Highest, 0)
}

// TCrit 返回连续包络下可行区间变空的临界时长；区间永不空时返回 +Inf。
// 帧量化后真正的首个不可行帧数见 FirstInfeasibleFrames。
func TCrit(l Layer) float64 {
	if HFull(l) <= HCap() {
		return math.Inf(1)
	}
	phi := BlindFraction(l, HCap())
	if phi <= 0 {
		return math.Inf(1)
	}
	return BMax / (FPS * phi)
}
