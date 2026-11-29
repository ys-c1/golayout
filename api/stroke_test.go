package api

import (
	"math"
	"testing"
)

// HUD 描边的核算测试：与被测求解器无关，把「包围盒 = 内容框 + 2s」「被挤元素数 = 2s」
// 「两档留白的浪费率」钉成可回归的数字。参数与 artifacts/hud_stroke_calc.py 一致：
// 内容框宽 40，最小包围盒净距 4，8 个元素，内容间距 4+i（i=1..7）。

const (
	hudW       = 40.0 // 内容框宽
	hudR       = 4.0  // 最小包围盒净距
	hudN       = 8    // 元素数
	hudBBoxAdd = 2.0  // 包围盒相对内容框的增量 = 2s（每边一份）
)

func hudGap(i int) float64 { return hudR + float64(i) } // i = 1..hudN-1

// hudSqueeze: 间距 i 的落差 δ=2s-i>0 时把两端各推开 δ/2，
// 被挤动的元素即这些间距的端点。返回被挤间距数、元素数、总回推像素。
func hudSqueeze(s float64) (bounds, elems int, push float64) {
	for i := 1; i < hudN; i++ {
		if d := 2*s - float64(i); d > 0 {
			bounds++
			push += d
		}
	}
	if bounds == 0 {
		return 0, 0, 0
	}
	return bounds, bounds + 1, push // 落差集中在最左侧，被推开的是一段前缀
}

// 包围盒 = 内容框 + 2s，且每边各占一份：净距 = 原间距 - 2s。
func TestHUDStrokeCountsTwicePerGap(t *testing.T) {
	if hudBBoxAdd != 2 {
		t.Fatalf("包围盒增量应为 2s，实为 %gs", hudBBoxAdd)
	}
	for s := 1.0; s <= 4; s++ {
		if got := hudW + hudBBoxAdd*s; got != hudW+2*s {
			t.Fatalf("s=%g 包围盒 %g != %g", s, got, hudW+2*s)
		}
		for i := 1; i < hudN; i++ {
			center := hudW + hudGap(i)
			if got := center - hudW - hudBBoxAdd*s; got != hudGap(i)-2*s {
				t.Fatalf("间距 %d s=%g 净距 %g != %g", i, s, got, hudGap(i)-2*s)
			}
		}
	}
}

// 被挤动集合是前缀 {0..2s-1}，大小恰为 2s（b=2s-1 条间距受挤，端点连成 2s 个元素）。
// 总回推 = 各间距落差之和 = s(2s-1)（未饱和段）。
func TestHUDSqueezeSetGrowsLinearly(t *testing.T) {
	want := []struct {
		s             float64
		bounds, elems int
		push          float64
	}{
		{1, 1, 2, 1}, {2, 3, 4, 6}, {3, 5, 6, 15}, {4, 7, 8, 28},
	}
	for _, w := range want {
		b, e, p := hudSqueeze(w.s)
		if b != w.bounds || e != w.elems {
			t.Fatalf("s=%g: 间距 %d 元素 %d，期望 %d/%d", w.s, b, e, w.bounds, w.elems)
		}
		if e != int(2*w.s) {
			t.Fatalf("s=%g: 元素数 %d 应为 2s", w.s, e)
		}
		if math.Abs(p-w.push) > 1e-9 || math.Abs(p-w.s*(2*w.s-1)) > 1e-9 {
			t.Fatalf("s=%g: 回推 %g != %g", w.s, p, w.push)
		}
	}
	// 正比段在 2s-1 追平元素总数 8 时饱和（s=4 起全部 8 个元素都被挤动）。
	if _, e, _ := hudSqueeze(5); e != hudN {
		t.Fatalf("s=5 应饱和在 %d 个元素，实为 %d", hudN, e)
	}
}

func hudTierR(dpi int) float64 {
	if dpi < 225 {
		return 2
	}
	return 4
}

// 每边预留 R，实际描边 s<=R；多余留白 = 2(R-s) 像素/元素，浪费率 = (R-s)/R。
func hudWastePx(r, s float64) (extra, ratio float64) {
	return 2 * (r - s), (r - s) / r
}

func TestHUDTwoTierReserve(t *testing.T) {
	groups := []struct {
		dpi int
		s   float64
	}{
		{150, 1}, {150, 2}, {300, 3}, {300, 4},
	}
	// 统一按最粗 s=4 预留：G1/G2/G3 浪费超两成，多余 6/4/2 px 每元素。
	uniformExtra := []float64{6, 4, 2, 0}
	uniformRatio := []float64{0.75, 0.5, 0.25, 0}
	// 两档（150->每边 2px，300->每边 4px）：剩余超两成的是 G1/G3，均多 2 px 每元素。
	tierExtra := []float64{2, 0, 2, 0}
	tierRatio := []float64{0.5, 0, 0.25, 0}

	sumU, sumT := 0.0, 0.0
	for i, g := range groups {
		r := hudTierR(g.dpi)
		if 2*r < 2*g.s {
			t.Fatalf("dpi=%d s=%g: 档位预留 %g 覆盖不住", g.dpi, g.s, r)
		}
		if x, w := hudWastePx(4, g.s); x != uniformExtra[i] || math.Abs(w-uniformRatio[i]) > 1e-9 {
			t.Fatalf("统一 s=%g: 多余 %g 浪费 %g", g.s, x, w)
		}
		if x, w := hudWastePx(r, g.s); x != tierExtra[i] || math.Abs(w-tierRatio[i]) > 1e-9 {
			t.Fatalf("两档 dpi=%d s=%g: 多余 %g 浪费 %g", g.dpi, g.s, x, w)
		}
		sumU += uniformRatio[i]
		sumT += tierRatio[i]
	}
	// 平均浪费减半：37.5% -> 18.75%。
	if math.Abs(sumU/4-0.375) > 1e-9 || math.Abs(sumT/4-0.1875) > 1e-9 {
		t.Fatalf("平均浪费 %.3f/%.3f", sumU/4, sumT/4)
	}
	// 低密度档在 s 恰好等于档内最粗时零浪费，s 越细浪费越大。
	for _, g := range groups[:2] {
		if g.s == 2 {
			if x, _ := hudWastePx(2, g.s); x != 0 {
				t.Fatalf("dpi=150 s=2 不应有浪费，实为 %g", x)
			}
		}
	}
}
