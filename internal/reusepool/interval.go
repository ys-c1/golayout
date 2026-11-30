package reusepool

// 判定类别。
const (
	KindOK   = "ok"        // 在可用区间内
	KindTiny = "too_small" // 池过小：回收导致错乱
	KindBig  = "too_large" // 池过大：残留超允
)

// Window 是给定峰值 n 时池大小的可用区间。
//
// 下界 = n：池至少要有同屏可见峰值那么多对象，否则必有元素被回收复用。
// 上界 = n + ResidualTolerance：超过它，残留的不可见元素数超过允许值。
type Window struct {
	Peak int
	KMin int
	KMax int
}

// WindowFor 返回峰值 peak 对应的可用区间。
func WindowFor(peak int) Window {
	return Window{Peak: peak, KMin: peak, KMax: peak + ResidualTolerance}
}

// Contains 报告池大小 k 是否落在区间内。
func (w Window) Contains(k int) bool { return k >= w.KMin && k <= w.KMax }

// Verdict 是一组“峰值 n / 池大小 k”的核对结果。
type Verdict struct {
	Peak     int
	K        int
	KMin     int // 区间下界 = 峰值
	KMax     int // 区间上界 = 峰值 + 允许残留
	Kind     string
	InWindow bool

	Misplaced int // 错乱数
	Residue   int // 残留不可见数

	// OverResidue 仅在残留 > ResidualTolerance 时为真。
	OverResidue bool
}

// DeltaK 返回池大小与峰值的差 k − n。过大为正，过小为负。
func (v Verdict) DeltaK() int { return v.K - v.Peak }

// Check 对峰值 peak、池大小 k 求判定：统计错乱数与残留数，给出类别。
func Check(peak, k int) Verdict {
	w := WindowFor(peak)
	v := Verdict{Peak: peak, K: k, KMin: w.KMin, KMax: w.KMax}
	v.Misplaced = MisplacedCount(k, PeakLayouts(peak, 0, 1))
	v.Residue = ResidueCount(k, peak)
	v.OverResidue = v.Residue > ResidualTolerance
	switch {
	case k < w.KMin:
		v.Kind = KindTiny
	case v.OverResidue:
		v.Kind = KindBig
	default:
		v.Kind = KindOK
		v.InWindow = true
	}
	return v
}
