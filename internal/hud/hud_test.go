package hud

import (
	"math"
	"math/rand"
	"testing"
)

// ---- 性质测试用的几何小工具 ----

func makeScene(n int, seed int64, region float64, v Viewport) []Rect {
	rnd := rand.New(rand.NewSource(seed))
	prio := make([]int, n)
	for i := range prio {
		prio[i] = i%3 + 1
	}
	rnd.Shuffle(n, func(a, b int) { prio[a], prio[b] = prio[b], prio[a] })
	out := make([]Rect, n)
	for i := range out {
		w := float64(40 + 10*rnd.Intn(12))
		h := float64(30 + 10*rnd.Intn(8))
		rx := math.Max(0, region-w)
		ry := math.Max(0, region-h)
		out[i] = Rect{
			X:        math.Round(rnd.Float64() * rx),
			Y:        math.Round(rnd.Float64() * ry),
			W:        w,
			H:        h,
			Priority: prio[i],
		}
	}
	return out
}

// TestSweepClearsAtLeastOnePair 证明"每轮至少解决一对遮挡"的落地版本：
// 只要一轮里发生过挪动，这一轮结束时的遮挡对数就严格小于开始时。
func TestSweepClearsAtLeastOnePair(t *testing.T) {
	v := Viewport{W: 960, H: 540}
	for _, n := range []int{8, 12} {
		for _, region := range []float64{160, 220, 320} {
			for seed := int64(0); seed < 300; seed++ {
				bs := makeScene(n, seed, region, v)
				before := Pairs(bs)
				if before == 0 {
					continue
				}
				moved := Sweep(bs, v)
				after := Pairs(bs)
				if moved > 0 && after >= before {
					t.Fatalf("n=%d region=%.0f seed=%d: 挪了 %d 个元素，遮挡对却 %d->%d",
						n, region, seed, moved, before, after)
				}
				if moved == 0 && after != before {
					t.Fatalf("n=%d region=%.0f seed=%d: 没挪却改了遮挡对 %d->%d",
						n, region, seed, before, after)
				}
			}
		}
	}
}

// TestPriorityIsRespected：只挪低优先级；高优先级原地不动。
func TestPriorityIsRespected(t *testing.T) {
	v := Viewport{W: 960, H: 540}
	// 两元素重叠：高层不动。
	bs := []Rect{
		{X: 100, Y: 100, W: 120, H: 80, Priority: 3},
		{X: 150, Y: 120, W: 120, H: 80, Priority: 1},
	}
	orig := append([]Rect(nil), bs...)
	if moved := Sweep(bs, v); moved == 0 {
		t.Fatal("低层应当让路")
	}
	if bs[0] != orig[0] {
		t.Fatalf("高优先级被挪动了: %+v -> %+v", orig[0], bs[0])
	}
	if Overlap(bs[0], bs[1]) {
		t.Fatalf("低层挪完仍与高层重叠: %+v vs %+v", bs[0], bs[1])
	}

	// 三层链：A(3) 压 B(2)，B(2) 压 C(1)。一轮后 A 不动。
	chain := []Rect{
		{X: 100, Y: 100, W: 120, H: 80, Priority: 3},
		{X: 140, Y: 110, W: 120, H: 80, Priority: 2},
		{X: 180, Y: 120, W: 120, H: 80, Priority: 1},
	}
	orig = append([]Rect(nil), chain...)
	Sweep(chain, v)
	if chain[0] != orig[0] {
		t.Fatalf("三层链中最高层被挪动: %+v -> %+v", orig[0], chain[0])
	}
}

// TestOrderIsDeterministic：同优先级按编号稳定排序，整体按优先级降序。
func TestOrderIsDeterministic(t *testing.T) {
	bs := []Rect{{Priority: 1}, {Priority: 3}, {Priority: 2}, {Priority: 3}}
	got := Order(bs)
	want := []int{1, 3, 2, 0}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Order=%v, want %v", got, want)
		}
	}
}

// TestEveryAcceptedMoveRemovesAPair 直接验证核心引理，而不是只看一轮的净效果：
// 用生产代码的单步 Step 执行一轮，每次真有元素挪动时，全局遮挡对数都严格减少，
// 且减少量正好等于该元素遮挡数的减少量。
func TestEveryAcceptedMoveRemovesAPair(t *testing.T) {
	v := Viewport{W: 960, H: 540}
	checked := 0
	for _, n := range []int{8, 12} {
		for _, region := range []float64{100, 160, 220, 320} {
			for seed := int64(0); seed < 120; seed++ {
				bs := makeScene(n, seed, region, v)
				ord := Order(bs)
				for k, i := range ord {
					pBefore := Pairs(bs)
					dBefore := Degree(bs, i)
					posBefore := bs[i]
					if !Step(bs, ord[:k], i, v) {
						if bs[i] != posBefore {
							t.Fatalf("n=%d region=%.0f seed=%d i=%d: Step 报未挪动却改了位置", n, region, seed, i)
						}
						if Pairs(bs) != pBefore {
							t.Fatalf("n=%d region=%.0f seed=%d i=%d: 未挪动却改了遮挡对", n, region, seed, i)
						}
						continue
					}
					pAfter := Pairs(bs)
					dAfter := Degree(bs, i)
					if pAfter >= pBefore {
						t.Fatalf("n=%d region=%.0f seed=%d i=%d: 挪动后遮挡对未减少 %d->%d", n, region, seed, i, pBefore, pAfter)
					}
					if pBefore-pAfter != dBefore-dAfter {
						t.Fatalf("n=%d region=%.0f seed=%d i=%d: 遮挡对降幅 %d 与度数降幅 %d 不符",
							n, region, seed, i, pBefore-pAfter, dBefore-dAfter)
					}
					if dAfter >= dBefore {
						t.Fatalf("n=%d region=%.0f seed=%d i=%d: 度数未降 %d->%d", n, region, seed, i, dBefore, dAfter)
					}
					checked++
				}
			}
		}
	}
	if checked < 1000 {
		t.Fatalf("只检查了 %d 次挪动，样本不足", checked)
	}
	t.Logf("检查了 %d 次单步挪动，全部严格减少遮挡对", checked)
}

// TestRoundBoundHolds：轮数不超过初始遮挡对数。
func TestRoundBoundHolds(t *testing.T) {
	v := Viewport{W: 960, H: 540}
	for _, n := range []int{8, 12} {
		for _, region := range []float64{120, 180, 240, 360} {
			for seed := int64(0); seed < 150; seed++ {
				bs := makeScene(n, seed, region, v)
				_, rep := Solve(bs, v, 0)
				if rep.R() > rep.Initial {
					t.Fatalf("n=%d region=%.0f seed=%d: R=%d > P0=%d",
						n, region, seed, rep.R(), rep.Initial)
				}
				for k, rd := range rep.Rounds {
					if rd.After > rd.Before {
						t.Fatalf("n=%d region=%.0f seed=%d: 第 %d 轮遮挡对增加 %d->%d",
							n, region, seed, k+1, rd.Before, rd.After)
					}
					if rd.Moves > 0 && rd.After >= rd.Before {
						t.Fatalf("n=%d region=%.0f seed=%d: 第 %d 轮挪了 %d 个却没减少",
							n, region, seed, k+1, rd.Moves)
					}
				}
				if !rep.Stalled && rep.Residual != 0 {
					t.Fatalf("n=%d region=%.0f seed=%d: 非卡死却残留 %d 对",
						n, region, seed, rep.Residual)
				}
			}
		}
	}
}

// TestEstimateCoversObservedRounds：在本包的场景族上统计估计的偏差；
// 若哪一组估计偏少，就把它停在第 est 轮时剩余的遮挡对数打印出来
// （对应基准报告的"估少余遮挡"一栏）。
func TestEstimateCoversObservedRounds(t *testing.T) {
	v := Viewport{W: 960, H: 540}
	total, under := 0, 0
	var worstOver int
	for _, n := range []int{8, 12} {
		for _, region := range []float64{120, 180, 240, 360} {
			for seed := int64(0); seed < 150; seed++ {
				bs := makeScene(n, seed, region, v)
				_, rep := Solve(bs, v, 0)
				est := Estimate(bs)
				total++
				if est < rep.R() {
					under++
					_, capped := Solve(bs, v, est)
					t.Logf("估少: n=%d region=%.0f seed=%d P0=%d R=%d est=%d 停在第 est 轮余 %d 对",
						n, region, seed, rep.Initial, rep.R(), est, capped.Residual)
					if d := rep.R() - est; d > worstOver {
						worstOver = d
					}
				}
			}
		}
	}
	t.Logf("估少 %d/%d (%.1f%%)，最多多出 %d 轮", under, total, 100*float64(under)/float64(total), worstOver)
	if under == 0 {
		t.Log("本场景族没有估少；报告中的四组里应至少有一组估少，用 -seed 调参构造")
	}
}

// TestClosedFormOnKnownShapes 用几组手摆的形状固定行为，防止回归。
func TestClosedFormOnKnownShapes(t *testing.T) {
	v := Viewport{W: 400, H: 300}
	// 三个同层元素叠在一点：一轮即可散开（按序，后处理的避开先处理的）。
	bs := []Rect{
		{X: 100, Y: 100, W: 100, H: 80, Priority: 3},
		{X: 100, Y: 100, W: 100, H: 80, Priority: 3},
		{X: 100, Y: 100, W: 100, H: 80, Priority: 3},
	}
	_, rep := Solve(bs, v, 0)
	if rep.Initial != 3 {
		t.Fatalf("三个全重合应有 3 对，实为 %d", rep.Initial)
	}
	if rep.Residual != 0 {
		t.Fatalf("应能全散开，实剩 %d 对", rep.Residual)
	}
}
