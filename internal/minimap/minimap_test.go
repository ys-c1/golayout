package minimap

import (
	"math"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestScaleBounds(t *testing.T) {
	cases := []struct {
		n    int
		want float64
		ok   bool
	}{
		{64, 1.875, true},
		{120, 1, true},
		{121, 120.0 / 121, false},
		{256, 0.46875, false},
	}
	for _, c := range cases {
		lo, hi := ScaleBounds(c.n, DefaultSide)
		if !near(lo, 1) || !near(hi, c.want) {
			t.Errorf("n=%d bounds=[%v,%v]，想要 [1,%v]", c.n, lo, hi, c.want)
		}
		if got := Compatible(c.n, DefaultSide); got != c.ok {
			t.Errorf("n=%d Compatible=%v，想要 %v", c.n, got, c.ok)
		}
	}
}

func TestScaleBoundsCompatibilityIsPGeN(t *testing.T) {
	for n := 1; n <= 300; n++ {
		for _, side := range []float64{64, 120, 256} {
			if got, want := Compatible(n, side), side >= float64(n); got != want {
				t.Fatalf("n=%d side=%v: Compatible=%v，想要 %v", n, side, got, want)
			}
		}
	}
}

func TestControlBounds(t *testing.T) {
	lo, hi, ok := ControlBounds(64, DefaultSide)
	if !ok || !near(lo, 64) || !near(hi, 120) {
		t.Fatalf("n=64: [%v,%v] ok=%v", lo, hi, ok)
	}
	lo, hi, ok = ControlBounds(120, DefaultSide)
	if !ok || !near(lo, 120) || !near(hi, 120) {
		t.Fatalf("n=120 应恰好相容: [%v,%v] ok=%v", lo, hi, ok)
	}
	lo, hi, ok = ControlBounds(256, DefaultSide)
	if ok || !(lo > hi) {
		t.Fatalf("n=256 应不相容: [%v,%v] ok=%v", lo, hi, ok)
	}
}

func TestControlIntervalShrinksWithCells(t *testing.T) {
	prev := math.Inf(1)
	for n := 64; n <= 256; n++ {
		lo, hi, _ := ControlBounds(n, DefaultSide)
		width := hi - lo
		if width >= prev && n > 64 {
			t.Fatalf("n=%d 区间宽 %v 未随格数收缩（上一档 %v）", n, width, prev)
		}
		if !near(width, DefaultSide-float64(n)) {
			t.Fatalf("n=%d 区间宽 %v，应为 %v", n, width, DefaultSide-float64(n))
		}
		prev = width
	}
}

func TestShortfalls(t *testing.T) {
	if d := ControlShortfallPx(64, DefaultSide); d != 0 {
		t.Fatalf("n=64 不应缺口，差 %v", d)
	}
	if d := ControlShortfallPx(256, DefaultSide); !near(d, 136) {
		t.Fatalf("n=256 控件差 136 像素，实为 %v", d)
	}
	if d := CellShortfallPx(64, DefaultSide); d != 0 {
		t.Fatalf("n=64 单元格不应缺口，差 %v", d)
	}
	if d := CellShortfallPx(256, DefaultSide); !near(d, 17.0/32) {
		t.Fatalf("n=256 每格差 17/32 像素，实为 %v", d)
	}
}

func TestBlocksRange(t *testing.T) {
	cases := []struct {
		n, lo, hi int
	}{
		{64, 1, 64},
		{120, 1, 120},
		{121, 2, 121},
		{256, 3, 256},
	}
	for _, c := range cases {
		lo, hi, ok := BlocksRange(c.n, DefaultSide)
		if !ok || lo != c.lo || hi != c.hi {
			t.Errorf("n=%d: [%d,%d] ok=%v，想要 [%d,%d]", c.n, lo, hi, ok, c.lo, c.hi)
		}
	}
}

func TestBlockPxBounds(t *testing.T) {
	cases := []struct {
		n, blocks int
		lo, hi    float64
		ok        bool
	}{
		{64, 1, 64, 120, true},
		{120, 1, 120, 120, true},
		{120, 2, 60, 120, true},
		{121, 2, 61, 120, true},
		{256, 3, 86, 120, true},
		{256, 2, 128, 120, false},
		{256, 256, 1, 120, true},
	}
	for _, c := range cases {
		lo, hi, ok := BlockPxBounds(c.n, DefaultSide, c.blocks)
		if ok != c.ok || !near(lo, c.lo) || !near(hi, c.hi) {
			t.Errorf("n=%d B=%d: [%v,%v] ok=%v，想要 [%v,%v] ok=%v",
				c.n, c.blocks, lo, hi, ok, c.lo, c.hi, c.ok)
		}
	}
}

func TestUpperBlocksExact(t *testing.T) {
	for _, n := range []int{64, 121, 256} {
		_, hi, _ := BlocksRange(n, DefaultSide)
		tl := NativeTile(n, DefaultSide, hi)
		if !tl.Exact || !tl.Fits || !near(tl.CellPx, 1) {
			t.Errorf("n=%d 块数取上限应刚好一像素: %+v", n, tl)
		}
		if tl.CellsPerBlock != 1 || tl.Blocks != n {
			t.Errorf("n=%d 上限方案应一块一格: %+v", n, tl)
		}
	}
}

func TestNativeTileAtMinimumBlocks(t *testing.T) {
	cases := []struct {
		n       int
		blocks  int
		m       int
		blockPx float64
		fits    bool
	}{
		{256, 3, 86, 86, true},
		{256, 2, 128, 128, false},
		{256, 4, 64, 64, true},
		{64, 1, 64, 64, true},
	}
	for _, c := range cases {
		tl := NativeTile(c.n, DefaultSide, c.blocks)
		if tl.CellsPerBlock != c.m || !near(tl.BlockPx, c.blockPx) || tl.Fits != c.fits || !tl.Exact {
			t.Errorf("n=%d B=%d: %+v，想要 m=%d px=%v fits=%v",
				c.n, c.blocks, tl, c.m, c.blockPx, c.fits)
		}
	}
}

func TestFillTile(t *testing.T) {
	tl := FillTile(256, DefaultSide, 3)
	if tl.CellsPerBlock != 86 || !near(tl.CellPx, 120.0/86) || tl.Exact || !tl.Fits {
		t.Fatalf("n=256 B=3 铺满: %+v", tl)
	}
	tl = FillTile(120, DefaultSide, 1)
	if !tl.Exact || !tl.Fits || !near(tl.CellPx, 1) {
		t.Fatalf("n=120 B=1 铺满应恰好一像素: %+v", tl)
	}
	tl = FillTile(121, DefaultSide, 1)
	if tl.CellPx >= 1 || tl.Fits {
		t.Fatalf("n=121 B=1 不够一像素: %+v", tl)
	}
}
