package main

import (
	"math"
	"testing"

	"golayout/api"
)

// TestGapSpreadAtMostOne 覆盖题目指定的四组参数：取整后缝隙只能取 q 与 q+1，
// 宽窄差恒为 1（整除时为 0），且缝隙合计恰好等于 R=W-ns。
func TestGapSpreadAtMostOne(t *testing.T) {
	cases := []struct{ W, n, s int }{
		{200, 5, 18},
		{200, 10, 18},
		{320, 5, 18},
		{320, 10, 18},
	}
	for _, c := range cases {
		W, n, s := c.W, c.n, c.s
		m := n - 1
		R := W - n*s
		q, r := R/m, R%m

		floorGaps, nearGaps := measure(t, W, n, s)
		for name, gaps := range map[string][]int{"floor": floorGaps, "round": nearGaps} {
			if got := sum(gaps); got != R {
				t.Fatalf("W=%d n=%d %s: 缝隙合计=%d，应等于 R=%d", W, n, name, got, R)
			}
			mn, mx := minMax(gaps)
			if r == 0 && (mn != q || mx != q) {
				t.Fatalf("W=%d n=%d %s: 整除时应全部为 %d，实得 %v", W, n, name, q, gaps)
			}
			if r != 0 && (mn != q || mx != q+1) {
				t.Fatalf("W=%d n=%d %s: 缝隙只应取 %d/%d，实得 %v", W, n, name, q, q+1, gaps)
			}
			if mx-mn > 1 {
				t.Fatalf("W=%d n=%d %s: 宽窄差=%d 超过 1", W, n, name, mx-mn)
			}
			if r != 0 && count(gaps, q+1) != r {
				t.Fatalf("W=%d n=%d %s: 宽缝数=%d，应为 r=%d", W, n, name, count(gaps, q+1), r)
			}
		}
	}
}

// TestEqualWidthEnumeration 核对等宽可行段数集合与最大段数。
func TestEqualWidthEnumeration(t *testing.T) {
	want := map[int][]int{
		200: {2, 3, 8},
		320: {2, 3},
	}
	for W, expect := range want {
		s := 18
		upper := (W + 1) / (s + 1)
		var got []int
		for n := 2; n <= upper; n++ {
			if R := W - n*s; R%(n-1) == 0 {
				got = append(got, n)
			}
		}
		if len(got) != len(expect) {
			t.Fatalf("W=%d 等宽段数=%v，期望 %v", W, got, expect)
		}
		for i := range got {
			if got[i] != expect[i] {
				t.Fatalf("W=%d 等宽段数=%v，期望 %v", W, got, expect)
			}
		}
	}
}

// measure 走与命令行相同的求解 + 栅格化路径，返回两种缝隙序列。
func measure(t *testing.T, W, n, s int) (floorGaps, nearGaps []int) {
	t.Helper()
	cs := buildConstraints(n, s, 0, W)
	l := api.NewLayout(n)
	if _, err := api.Solve(cs, l, api.Options{Iterations: 4096, Epsilon: 1e-7}); err != nil {
		t.Fatalf("W=%d n=%d 求解失败: %v", W, n, err)
	}
	res := 0.0
	for _, c := range cs {
		if v := math.Abs(api.Residual(c, l)); v > res {
			res = v
		}
	}
	tol := 1e-9
	if v := math.Sqrt(res) * 10; v > tol {
		tol = v
	}
	floorLeft := make([]int, n)
	nearLeft := make([]int, n)
	for k := 0; k < n; k++ {
		x, _, _, _ := l.Box(k)
		floorLeft[k], nearLeft[k] = raster(x, tol)
	}
	for k := 0; k < n-1; k++ {
		floorGaps = append(floorGaps, floorLeft[k+1]-floorLeft[k]-s)
		nearGaps = append(nearGaps, nearLeft[k+1]-nearLeft[k]-s)
	}
	return floorGaps, nearGaps
}
