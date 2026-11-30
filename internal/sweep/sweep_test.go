// Package sweep 做层序失效的四组实测，输出可直接核对的失效个数。
package sweep

import (
	"fmt"
	"testing"

	"golayout/internal/hit"
	"golayout/internal/model"
)

// Group 是一组组合：是否复用、是否做可见重建、是否导出层序。
// 次数偏差只对有复用的组定义：要求重建次数 − 实际重建次数。
type Group struct {
	Name    string
	Reuse   bool // 是否复用（重建时会复用被标记的元素）
	Rebuild bool // 是否做可见重建
	Derive  bool // 重建/复用后是否导出层序
}

var groups = []Group{
	{"不复用不重建", false, false, false},
	{"复用+重建+导出", true, true, true},
	{"复用+重建+不导出", true, true, false},
	{"复用+不重建+不导出", true, false, false},
}

// reused 返回 n 个元素里第 i%3≠0 的那些编号。
func reused(n int) []int {
	out := make([]int, 0, n)
	for i := 0; i < n; i++ {
		if i%3 != 0 {
			out = append(out, i)
		}
	}
	return out
}

// Run 跑一组：n 个元素的链式重叠布局，要求重建 rounds 次（每轮一次），
// 每轮后点选探测，返回每轮漏点数和实际重建数。
func Run(g Group, n, rounds int) (misses []int, rebuilds int) {
	l := model.NewLayout(n)
	hit.Chain(l, n)
	rid := []int(nil)
	if g.Reuse {
		rid = reused(n)
	}
	c := model.NewContainer(n, rid)
	for k := 0; k < rounds; k++ {
		if g.Reuse {
			c.Reattach()
		}
		if g.Rebuild {
			c.Rebuild()
		}
		if g.Derive {
			c.DeriveReused()
		}
		m := 0
		for i := 1; i < n; i++ {
			if id, ok, _ := hit.At(l, c, hit.ProbeX(i), 0.5); !ok || id != i {
				m++
			}
		}
		misses = append(misses, m)
	}
	return misses, c.Rebuilds
}

func TestSweep(t *testing.T) {
	for _, n := range []int{12, 20} {
		if got := Count(n); got != len(reused(n)) {
			t.Fatalf("n=%d 一次重建归零元素=%d 复用集合=%d", n, got, len(reused(n)))
		}
		for _, g := range groups {
			for _, rounds := range []int{1, 3} {
				misses, rebuilds := Run(g, n, rounds)
				dev := "不适用"
				if g.Reuse {
					dev = fmt.Sprint(rounds - rebuilds)
				}
				t.Logf("n=%d 组=%s 要求重建=%d 实际重建=%d 每轮失效=%v 累计=%d 次数偏差=%s",
					n, g.Name, rounds, rebuilds, misses, sum(misses), dev)
			}
		}
	}
}

// TestGoldTable 把四组 × 元素数 {12,20} × 要求重建 {1,3} 的实测钉死。
// 每轮失效个数 = 该元素数下的复用集合大小；累计 = 每轮 × 轮数。
// 实际重建 = 该组是否重建的轮数之和；次数偏差 = 要求重建 − 实际重建。
func TestGoldTable(t *testing.T) {
	for _, n := range []int{12, 20} {
		reusedN := len(reused(n))
		for gi, g := range groups {
			for _, rounds := range []int{1, 3} {
				misses, rebuilds := Run(g, n, rounds)
				wantPer := 0
				if gi == 2 || gi == 3 { // 不导出层序的两组
					wantPer = reusedN
				}
				wantReb := 0
				if g.Rebuild {
					wantReb = rounds
				}
				for k, m := range misses {
					if m != wantPer {
						t.Fatalf("n=%d %s 第 %d 轮失效=%d 应为 %d", n, g.Name, k, m, wantPer)
					}
				}
				if rebuilds != wantReb {
					t.Fatalf("n=%d %s 实际重建=%d 应为 %d", n, g.Name, rebuilds, wantReb)
				}
			}
		}
	}
}

// Count 返回一次可见重建中被归零的元素个数。
func Count(n int) int {
	c := model.NewContainer(n, reused(n))
	before := c.ZeroingEvents
	c.Rebuild()
	return c.ZeroingEvents - before
}

func sum(v []int) int {
	s := 0
	for _, x := range v {
		s += x
	}
	return s
}
