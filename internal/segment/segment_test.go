package segment

import (
	"errors"
	"math"
	"math/rand"
	"testing"
)

func band(t *testing.T, lo, hi float64) Band {
	t.Helper()
	b, err := NewBand(lo, hi)
	if err != nil {
		t.Fatalf("band(%v,%v): %v", lo, hi, err)
	}
	return b
}

func approx(a, b float64) bool { return math.Abs(a-b) <= 1e-9 }

func TestInsertSplitsOnly(t *testing.T) {
	f, err := NewFunction(720, 2560, band(t, 60, 480), "P1")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Insert(1080, band(t, 60, 320), band(t, 200, 480), "P1", "P2"); err != nil {
		t.Fatal(err)
	}
	if f.K() != 1 || f.N() != 2 {
		t.Fatalf("增点后应 1 断点 2 段，实得 K=%d N=%d", f.K(), f.N())
	}
	if f.Pieces[0].Hi != 1080 || f.Pieces[1].Lo != 1080 {
		t.Fatalf("分裂位置不对: %+v %+v", f.Pieces[0], f.Pieces[1])
	}
	if f.Breaks[0].LoadBearing {
		t.Fatal("带 [60,320] 与 [200,480] 相交，不应承重")
	}
	// 重复增点拒绝。
	if err := f.Insert(1080, band(t, 0, 1), band(t, 2, 3), "", ""); !errors.Is(err, ErrBreakpoint) {
		t.Fatalf("重复增点应报 ErrBreakpoint，得 %v", err)
	}
	// 域外增点拒绝。
	if err := f.Insert(3000, band(t, 0, 1), band(t, 2, 3), "", ""); !errors.Is(err, ErrBreakpoint) {
		t.Fatalf("域外增点应报 ErrBreakpoint，得 %v", err)
	}
}

func TestRemoveMergesAdjacentOverlap(t *testing.T) {
	f, _ := NewFunction(720, 2560, band(t, 60, 480), "P1")
	if err := f.Insert(1080, band(t, 60, 320), band(t, 200, 480), "P1", "P2"); err != nil {
		t.Fatal(err)
	}
	m, err := f.Remove(1080)
	if err != nil {
		t.Fatalf("带相交应允许删除: %v", err)
	}
	if f.N() != 1 || f.K() != 0 {
		t.Fatalf("合并后应 1 段 0 断点，得 N=%d K=%d", f.N(), f.K())
	}
	if m.Merged.Band.Lo != 60 || m.Merged.Band.Hi != 480 {
		t.Fatalf("合并带应为之并 [60,480]，得 [%v,%v]", m.Merged.Band.Lo, m.Merged.Band.Hi)
	}
}

func TestLoadBearingRejectionKeepsCount(t *testing.T) {
	f, _ := NewFunction(720, 2560, band(t, 60, 480), "P1")
	// [60,200] 与 [320,480] 之间空隙 (200,320)。
	if err := f.Insert(1080, band(t, 60, 200), band(t, 320, 480), "P1", "P2"); err != nil {
		t.Fatal(err)
	}
	bp := f.Breaks[0]
	if !bp.LoadBearing || !approx(bp.GapLo, 200) || !approx(bp.GapHi, 320) {
		t.Fatalf("断点应承重且空隙 (200,320)，得 %+v", bp)
	}
	before := f.N()
	_, err := f.Remove(1080)
	if !errors.Is(err, ErrLoadBearing) {
		t.Fatalf("承重断点应拒绝，得 %v", err)
	}
	if f.N() != before {
		t.Fatalf("拒绝删除后段数必须不变，得 %d -> %d", before, f.N())
	}
	// 全量合并也不得越过屏障，段数停在连通分支数 2。
	merges, barriers := f.Coalesce()
	if len(merges) != 0 || len(barriers) != 1 || f.N() != 2 || f.Components() != 2 {
		t.Fatalf("屏障不可越过: merges=%d barriers=%d N=%d c=%d", len(merges), len(barriers), f.N(), f.Components())
	}
}

func TestCoalesceFixpointEqualsComponents(t *testing.T) {
	// 4 段 3 边界：边 1 可并、边 2 屏障、边 3 可并 => 连通分支 2。
	f, _ := NewFunction(720, 2560, band(t, 60, 180), "P1")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(f.Insert(1080, band(t, 60, 180), band(t, 120, 260), "P1", "P2"))
	must(f.Insert(1440, band(t, 120, 260), band(t, 300, 360), "P2", "P3")) // 空隙 (260,300)
	must(f.Insert(1920, band(t, 300, 360), band(t, 340, 480), "P3", "P4"))
	if f.K() != 3 || f.N() != 4 || f.Components() != 2 {
		t.Fatalf("初态应为 K=3 N=4 c=2，得 K=%d N=%d c=%d", f.K(), f.N(), f.Components())
	}
	merges, barriers := f.Coalesce()
	if len(merges) != 2 || len(barriers) != 1 {
		t.Fatalf("应发生 2 次合并、留 1 屏障，得 merges=%d barriers=%d", len(merges), len(barriers))
	}
	if f.N() != f.Components() || f.N() != 2 {
		t.Fatalf("不动点段数应等于连通分支数 2，得 N=%d c=%d", f.N(), f.Components())
	}
	// 再收缩一次幂等。
	again, _ := f.Coalesce()
	if len(again) != 0 || f.N() != 2 {
		t.Fatal("全量合并必须幂等")
	}
	// 合并带为各连通分支的并：分支一 [60,260]，分支二 [300,480]。
	if !approx(f.Pieces[0].Band.Lo, 60) || !approx(f.Pieces[0].Band.Hi, 260) {
		t.Fatalf("分支一带不对: %+v", f.Pieces[0].Band)
	}
	if !approx(f.Pieces[1].Band.Lo, 300) || !approx(f.Pieces[1].Band.Hi, 480) {
		t.Fatalf("分支二带不对: %+v", f.Pieces[1].Band)
	}
}

func TestTouchingEndpointsOverlap(t *testing.T) {
	f, _ := NewFunction(720, 2560, band(t, 60, 240), "P1")
	// 闭带端点相接于 240：存在公共可行点，允许合并。
	if err := f.Insert(1080, band(t, 60, 240), band(t, 240, 480), "P1", "P2"); err != nil {
		t.Fatal(err)
	}
	if f.Breaks[0].LoadBearing {
		t.Fatal("端点相接于 240，闭区间相交，不应承重")
	}
	if _, err := f.Remove(1080); err != nil {
		t.Fatalf("端点相接应允许合并: %v", err)
	}
	if f.N() != 1 {
		t.Fatalf("合并后应剩 1 段，得 %d", f.N())
	}
}

func TestNoBridgeAcrossBarrier(t *testing.T) {
	// 三段：带1 与带3 相交，但二者不相邻；中间被带2 隔开，
	// 且带1/带2、带2/带3 都不相交。若错误地按全图相交关系合并，
	// 会把屏障吞掉，段数跌破连通分支数。
	f, _ := NewFunction(720, 2560, band(t, 100, 400), "P1")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(f.Insert(1080, band(t, 100, 400), band(t, 40, 60), "P1", "P2")) // 空隙 (60,100)
	must(f.Insert(1440, band(t, 40, 60), band(t, 200, 500), "P2", "P3")) // 空隙 (60,200)
	if f.Components() != 3 {
		t.Fatalf("三条带两两相邻不交，c 应为 3，得 %d", f.Components())
	}
	_, barriers := f.Coalesce()
	if len(barriers) != 2 || f.N() != 3 {
		t.Fatalf("远端带1/带3 相交也不得搭桥: barriers=%d N=%d", len(barriers), f.N())
	}
	// 两条承重边各自拒绝局部删除。
	for _, at := range []float64{1080, 1440} {
		if _, err := f.Remove(at); !errors.Is(err, ErrLoadBearing) {
			t.Fatalf("断点 %v 应承重拒绝，得 %v", at, err)
		}
	}
}

// TestRandomInvariant 随机编辑序列下始终维持两个不变量：
//  1. N = K+1，分段连续覆盖 [WMin,WMax]；
//  2. c <= N，且 Coalesce 后 N 恰为 c（段数不会跌破连通分支数）。
func TestRandomInvariant(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	const trials = 200
	for trial := 0; trial < trials; trial++ {
		f, err := NewFunction(720, 2560, band(t, rng.Float64()*200+50, rng.Float64()*200+300), "P1")
		if err != nil {
			t.Fatal(err)
		}
		used := map[float64]bool{}
		adds := rng.Intn(7)
		for i := 0; i < adds; i++ {
			at := 800 + rng.Float64()*1600
			if used[at] {
				continue
			}
			used[at] = true
			lo1 := rng.Float64() * 400
			hi1 := lo1 + rng.Float64()*200
			lo2 := rng.Float64() * 400
			hi2 := lo2 + rng.Float64()*200
			if err := f.Insert(at, band(t, lo1, hi1), band(t, lo2, hi2), "", ""); err != nil {
				t.Fatalf("trial %d insert: %v", trial, err)
			}
			checkCoverage(t, f)
		}
		c := f.Components()
		if c > f.N() {
			t.Fatalf("下界 c=%d 超过段数 N=%d", c, f.N())
		}
		clone := f.Clone()
		clone.Coalesce()
		if clone.N() != c {
			t.Fatalf("全量合并后 N=%d 应等于 c=%d", clone.N(), c)
		}
		checkCoverage(t, clone)
	}
}

func checkCoverage(t *testing.T, f *Function) {
	t.Helper()
	if f.N() != f.K()+1 {
		t.Fatalf("N=%d 与 K+1=%d 不符", f.N(), f.K()+1)
	}
	if !approx(f.Pieces[0].Lo, f.WMin) || !approx(f.Pieces[len(f.Pieces)-1].Hi, f.WMax) {
		t.Fatal("分段未覆盖整个屏宽域")
	}
	for i := 1; i < len(f.Pieces); i++ {
		if !approx(f.Pieces[i-1].Hi, f.Pieces[i].Lo) {
			t.Fatalf("段 %d 与段 %d 不连续", i, i+1)
		}
		if !approx(f.Breaks[i-1].At, f.Pieces[i].Lo) {
			t.Fatalf("断点 %v 与段边界 %v 不一致", f.Breaks[i-1].At, f.Pieces[i].Lo)
		}
	}
}
