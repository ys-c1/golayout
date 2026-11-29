// Command minimap 打印小地图缩放比与分块方案的实测结果。
package main

import (
	"fmt"
	"os"

	"golayout/internal/minimap"
)

func main() {
	side := minimap.DefaultSide
	cells := []int{64, 64 * 2, 64 * 3, 64 * 4} // 64、128、192、256
	if len(os.Args) > 1 && os.Args[1] != "" {
		fmt.Fprintln(os.Stderr, "usage: minimap")
		os.Exit(2)
	}
	fmt.Printf("小地图控件初值 %.0f×%.0f 像素\n\n", side, side)
	for _, n := range cells {
		report(n, side)
	}
}

func report(n int, side float64) {
	lo, hi := minimap.ScaleBounds(n, side)
	fmt.Printf("=== %d×%d 格，控件 %.0f 像素 ===\n", n, n, side)
	status := "相容"
	if lo > hi {
		status = "不相容"
	}
	fmt.Printf("  缩放比 s         [%.4f, %.4f]  %s\n", lo, hi, status)

	whole := minimap.CellPx(n, side)
	fmt.Printf("  整图每格像素      %.4f  每格缺口 %.4f px\n", whole, minimap.CellShortfallPx(n, side))

	clo, chi, cok := minimap.ControlBounds(n, side)
	fmt.Printf("  控件边长区间      [%.0f, %.0f]", clo, chi)
	if cok {
		fmt.Printf("  宽 %.0f px\n", chi-clo)
	} else {
		fmt.Printf("  空，还差 %.0f px\n", minimap.ControlShortfallPx(n, side))
	}

	b0, b1, _ := minimap.BlocksRange(n, side)
	fmt.Printf("  分块块数 B        [%d, %d]\n", b0, b1)

	for _, bs := range []int{b0, min(b0+1, b1)} {
		blo, bhi, _ := minimap.BlockPxBounds(n, side, bs)
		fmt.Printf("    B=%d 每块像素   [%.0f, %.0f]，每块 ≤%.0f 格\n",
			bs, blo, bhi, float64((n+bs-1)/bs))
	}

	native := minimap.NativeTile(n, side, b0)
	fmt.Printf("  原尺寸最小块数    B=%d，每块 %.0f px、%.0f 格，每格 %.4f px，%s\n",
		native.Blocks, native.BlockPx, float64(native.CellsPerBlock), native.CellPx, verdict(native))
	fill := minimap.FillTile(n, side, b0)
	fmt.Printf("  铺满最小块数      B=%d，每块 %.0f px、%.0f 格，每格 %.4f px，%s\n",
		fill.Blocks, fill.BlockPx, float64(fill.CellsPerBlock), fill.CellPx, verdict(fill))

	exact := minimap.NativeTile(n, side, b1)
	fmt.Printf("  块数上限          B=%d，每块 %.0f px、%.0f 格，每格 %.4f px，%s\n",
		exact.Blocks, exact.BlockPx, float64(exact.CellsPerBlock), exact.CellPx, verdict(exact))
	fmt.Println()
}

func verdict(t minimap.Tiling) string {
	switch {
	case !t.Fits:
		return fmt.Sprintf("放不下，每格还差 %.4f px", 1-t.CellPx)
	case t.Exact:
		return "精度刚好达标"
	default:
		return "精度达标"
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
