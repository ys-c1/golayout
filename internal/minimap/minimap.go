// Package minimap 处理小地图的缩放与分块显示。
//
// 把两条显示要求写成缩放比 s（像素/格）的下界与上界：
//
//	覆盖整张地图：  n*s <= P   =>   s <= P/n
//	每格至少一像素：          =>   s >= 1
//
// 两者相容当且仅当 1 <= P/n，即 n <= P：地图每边的格数不超过控件
// 每边可用的像素数。不相容时只能放大控件，或把地图分块后逐块
// 以原尺寸显示，使每块都不超过控件。
package minimap

import "math"

const (
	// MinCellPx 是每格至少占的像素数。
	MinCellPx = 1.0
	// DefaultSide 是小地图控件初值（正方形，单位像素）。
	DefaultSide = 120.0
)

// ScaleBounds 返回缩放比 s 的可行下界 lo 与上界 hi（含端点）。
// 可行区间为 [lo, hi]；lo > hi 表示两条要求打架。
func ScaleBounds(cells int, side float64) (lo, hi float64) {
	if cells <= 0 || side <= 0 {
		return 0, 0
	}
	return MinCellPx, side / float64(cells)
}

// Compatible 报告覆盖与精度两条要求是否相容。
func Compatible(cells int, side float64) bool {
	lo, hi := ScaleBounds(cells, side)
	return lo <= hi
}

// ControlBounds 返回控件边长的可行区间 [lo, hi]。
// lo 由“每格至少一像素”给出（整图铺满至少需要 cells 像素），
// hi 是可用的像素预算 maxSide。区间长度 maxSide-cells 随格数线性收缩。
func ControlBounds(cells int, maxSide float64) (lo, hi float64, ok bool) {
	if cells <= 0 || maxSide <= 0 {
		return 0, 0, false
	}
	lo, hi = float64(cells)*MinCellPx, maxSide
	return lo, hi, lo <= hi
}

// ControlShortfallPx 返回控件边长还差多少像素才能满足精度要求；已满足为 0。
func ControlShortfallPx(cells int, side float64) float64 {
	if cells <= 0 || side <= 0 {
		return 0
	}
	if d := float64(cells)*MinCellPx - side; d > 0 {
		return d
	}
	return 0
}

// CellPx 返回整图一次显示时每格占的像素数 P/n。
func CellPx(cells int, side float64) float64 {
	if cells <= 0 || side <= 0 {
		return 0
	}
	return side / float64(cells)
}

// CellShortfallPx 返回每格离一像素还差的像素数；已满足为 0。
func CellShortfallPx(cells int, side float64) float64 {
	if d := MinCellPx - CellPx(cells, side); d > 0 {
		return d
	}
	return 0
}

// Tiling 是一套分块方案：每边 Blocks 块，每块最多 CellsPerBlock 格，
// 每块画成 BlockPx 见方，块内每格 CellPx 像素。
type Tiling struct {
	Blocks        int
	CellsPerBlock int
	BlockPx       float64
	CellPx        float64
	Exact         bool // 每格恰好一像素
	Fits          bool // 每块能放进控件
}

func ceilDiv(a, b int) int { return (a + b - 1) / b }

func clampBlocks(cells, blocks int) int {
	if blocks < 1 {
		return 1
	}
	if blocks > cells {
		return cells
	}
	return blocks
}

// BlocksRange 返回每边块数的可行区间 [lo, hi]。
// lo = ceil(cells/side)：每块格数不超过控件像素数，块才放得下；
// hi = cells：每块至少一格。放大倍数越高块数越多，块数只能增加精度，
// 所以精度只给出块数下限。
func BlocksRange(cells int, side float64) (lo, hi int, ok bool) {
	if cells <= 0 || side < MinCellPx {
		return 0, 0, false
	}
	lo = int(math.Ceil(float64(cells) / side))
	if lo < 1 {
		lo = 1
	}
	if lo > cells {
		return 0, 0, false
	}
	return lo, cells, true
}

// BlockPxBounds 返回在固定块数 blocks 下，每块像素边长的可行区间 [lo, hi]：
// lo 是按一格一像素原样显示所需的格数 ceil(cells/blocks)，
// hi 是控件边长 side。区间内任取 b，块内每格 b/m 像素，都不小于 1。
func BlockPxBounds(cells int, side float64, blocks int) (lo, hi float64, ok bool) {
	if cells <= 0 || side <= 0 || blocks < 1 {
		return 0, 0, false
	}
	lo = float64(ceilDiv(cells, clampBlocks(cells, blocks)))
	hi = side
	return lo, hi, lo <= hi+1e-9
}

// NativeTile 让每块按一格一像素原样显示：块像素边长等于块内格数，
// 因此每格恰好一像素。块放不放得下由 Fits 给出。
func NativeTile(cells int, side float64, blocks int) Tiling {
	if cells <= 0 || side <= 0 {
		return Tiling{}
	}
	blocks = clampBlocks(cells, blocks)
	m := ceilDiv(cells, blocks)
	px := float64(m)
	return Tiling{
		Blocks:        blocks,
		CellsPerBlock: m,
		BlockPx:       px,
		CellPx:        px / float64(m),
		Exact:         math.Abs(px/float64(m)-MinCellPx) < 1e-9,
		Fits:          px <= side+1e-9,
	}
}

// FillTile 把每块放大到控件边长 side。此时每格 side/m 像素，
// 只有 m 恰等于 side 时才刚好一像素。
func FillTile(cells int, side float64, blocks int) Tiling {
	if cells <= 0 || side <= 0 {
		return Tiling{}
	}
	blocks = clampBlocks(cells, blocks)
	m := ceilDiv(cells, blocks)
	cellPx := side / float64(m)
	return Tiling{
		Blocks:        blocks,
		CellsPerBlock: m,
		BlockPx:       side,
		CellPx:        cellPx,
		Exact:         math.Abs(cellPx-MinCellPx) < 1e-9,
		Fits:          cellPx >= MinCellPx-1e-9,
	}
}
