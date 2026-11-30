package quant

import (
	"math/big"
	"testing"
)

// TestBranchesShareFloor 证明两个分支在正数上只差在小数部分跨过 0.5：
// 同一 x 的整数部分（floor 结果）永远一致，Round 只多一个条件进位。
func TestBranchesShareFloor(t *testing.T) {
	for _, tc := range []struct {
		x       float64
		floor   int
		rounded int
	}{
		{0, 0, 0},
		{0.25, 0, 0},  // {x}=0.25 < 0.5，两分支相同
		{0.499, 0, 0}, // 临界前
		{0.5, 0, 1},   // 跨过 0.5，仅此处分歧
		{0.75, 0, 1},  // 分歧
		{1.0, 1, 1},   // 整数，相同
		{1.25, 1, 1},  // 1.25*1
		{1.5, 1, 2},   // 1.5*1，半进位
		{2.5, 2, 3},   // 半进位
		{3.0, 3, 3},   // 整数
		{7.499, 7, 7}, // 临界前
		{7.5, 7, 8},   // 临界
		{12.75, 12, 13},
	} {
		gotF := Quantize(Floor, tc.x)
		gotR := Quantize(Round, tc.x)
		if gotF != tc.floor || gotR != tc.rounded {
			t.Fatalf("x=%v floor=%d(want %d) round=%d(want %d)",
				tc.x, gotF, tc.floor, gotR, tc.rounded)
		}
		// 结构性不变量：差值只能是 0 或 1，且为 1 当且仅当小数部分 >= 0.5。
		d := gotR - gotF
		frac := tc.x - float64(gotF)
		if d != 0 && d != 1 {
			t.Fatalf("x=%v 偏差 %d 超出 {0,1}", tc.x, d)
		}
		if (frac >= 0.5) != (d == 1) {
			t.Fatalf("x=%v 小数部分 %v 与偏差 %d 不匹配", tc.x, frac, d)
		}
	}
}

// ratQuant 用 big.Rat 精确重放 Quantize，避开浮点表示带来的临界误差，
// 作为链计算的独立参照实现。
func ratQuant(m Mode, r *big.Rat) *big.Int {
	num, den := r.Num(), new(big.Int).Set(r.Denom())
	q, rem := new(big.Int), new(big.Int)
	q.QuoRem(num, den, rem) // r >= 0：QuoRem 即 floor 的商余数分解
	if m == Round {
		twice := new(big.Int).Mul(rem, big.NewInt(2)) // 2*rem >= den ⇔ {r} >= 1/2
		if twice.Cmp(den) >= 0 {
			q.Add(q, big.NewInt(1))
		}
	}
	return q
}

// TestChainMatchesExactRationals 用精确有理数核对 float 链，并验证：
//  1. 逐元素偏差 ∈ {0,1}；
//  2. 累积漂移 D_k 单调不减，且 D_k-D_{k-1} 就是该元素的逐元素偏差；
//  3. n 越大末端漂移不会变小（同缩放比下非递减）。
func TestChainMatchesExactRationals(t *testing.T) {
	cases := []struct {
		num, den int64
		n        int
	}{
		{5, 4, 12},
		{5, 4, 20},
		{3, 2, 12},
		{3, 2, 20},
	}
	driftByScale := map[string]int{}
	for _, tc := range cases {
		s := new(big.Rat).SetFrac64(tc.num, tc.den)
		c := NewChain(tc.n, float64(tc.num)/float64(tc.den))
		var prevCum int
		for k := 1; k <= tc.n; k++ {
			p := new(big.Rat).Mul(s, big.NewRat(int64(k), 1))
			wantF := ratQuant(Floor, p)
			wantR := ratQuant(Round, p)
			i := k - 1
			if int64(c.FloorPos[i]) != wantF.Int64() || int64(c.RoundPos[i]) != wantR.Int64() {
				t.Fatalf("s=%v k=%d float=(%d,%d) exact=(%d,%d)",
					s, k, c.FloorPos[i], c.RoundPos[i], wantF, wantR)
			}
			if c.PerElement[i] != c.RoundPos[i]-c.FloorPos[i] ||
				(c.PerElement[i] != 0 && c.PerElement[i] != 1) {
				t.Fatalf("逐元素偏差非法: k=%d d=%d", k, c.PerElement[i])
			}
			if c.Cumulative[i] != prevCum+c.PerElement[i] {
				t.Fatalf("累积漂移在 k=%d 不满足递推", k)
			}
			if c.Cumulative[i] < prevCum {
				t.Fatalf("累积漂移在 k=%d 出现下降", k)
			}
			prevCum = c.Cumulative[i]
		}
		if c.EndDrift != c.Cumulative[tc.n-1] {
			t.Fatalf("末端漂移字段与累积序列不一致")
		}
		// 同缩放比：更大的 n 末端漂移不得更小。
		key := s.RatString()
		if prev, ok := driftByScale[key]; ok && c.EndDrift < prev {
			t.Fatalf("缩放比 %s 的末端漂移随 n 增大而下降", key)
		}
		driftByScale[key] = c.EndDrift
	}
}

// TestFourCases 锁定四组示例的末端漂移与逐元素序列，供报告直接引用。
func TestFourCases(t *testing.T) {
	want := []struct {
		scaleNum, scaleDen int64
		n                  int
		endDrift           int
		lastPerElement     int
	}{
		{5, 4, 12, 6, 0},  // 1.25 × 12：触发 k=2,4,6,8,10,12
		{5, 4, 20, 10, 0}, // 1.25 × 20
		{3, 2, 12, 6, 0},  // 1.5 × 12：触发奇数 k=1,3,...,11
		{3, 2, 20, 10, 0}, // 1.5 × 20：奇数 k 共 10 个
	}
	for _, w := range want {
		c := NewChain(w.n, float64(w.scaleNum)/float64(w.scaleDen))
		if c.EndDrift != w.endDrift {
			t.Fatalf("s=%d/%d n=%d 末端漂移=%d want %d",
				w.scaleNum, w.scaleDen, w.n, c.EndDrift, w.endDrift)
		}
		if c.PerElement[w.n-1] != w.lastPerElement {
			t.Fatalf("s=%d/%d n=%d 末元素逐元素偏差=%d want %d",
				w.scaleNum, w.scaleDen, w.n, c.PerElement[w.n-1], w.lastPerElement)
		}
	}
}

// TestZeroDriftRationals 用精确枚举验证有限 n 下零漂移集合的结构：
// 在 [1,2) 内它恰为闭开区间 [1, 1+1/(2n))——整数左端点加上一个有理数
// 右端点；右端点处 k=n 的小数部分恰为 1/2，必漂移。1.25、1.5 都在集合外。
func TestZeroDriftRationals(t *testing.T) {
	for _, n := range []int{12, 20} {
		// 结论给出的右端点 1+1/(2n)。
		hi := new(big.Rat).Add(big.NewRat(1, 1),
			new(big.Rat).Inv(big.NewRat(int64(2*n), 1)))
		// 左端点 1（整数）零漂移。
		if driftAt(n, big.NewRat(1, 1)) != 0 {
			t.Fatalf("n=%d 整数缩放比出现漂移", n)
		}
		// 区间内部取中点 (1+hi)/2，必须零漂移。
		mid := new(big.Rat).Quo(
			new(big.Rat).Add(big.NewRat(1, 1), hi), big.NewRat(2, 1))
		if d := driftAt(n, mid); d != 0 {
			t.Fatalf("n=%d 区间内部 %v 出现漂移 %d", n, mid, d)
		}
		// 右端点本身必然漂移（k=n 时小数部分恰为 1/2）。
		if driftAt(n, hi) == 0 {
			t.Fatalf("n=%d 右端点 %v 应漂移", n, hi)
		}
		// 1.25 与 1.5 均在零漂移集合之外。
		for _, s := range []*big.Rat{big.NewRat(5, 4), big.NewRat(3, 2)} {
			if driftAt(n, s) == 0 {
				t.Fatalf("n=%d 缩放比 %v 不应零漂移", n, s)
			}
		}
	}
}

// driftAt 在精确有理数下重放整条链，返回末端累积漂移。
func driftAt(n int, s *big.Rat) int {
	d := 0
	for k := 1; k <= n; k++ {
		p := new(big.Rat).Mul(s, big.NewRat(int64(k), 1))
		if ratQuant(Round, p).Cmp(ratQuant(Floor, p)) != 0 {
			d++
		}
	}
	return d
}
