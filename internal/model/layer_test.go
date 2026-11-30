package model

import "testing"

func reusedStride(n int) []int {
	out := make([]int, 0, n)
	for i := 0; i < n; i++ {
		if i%3 != 0 {
			out = append(out, i)
		}
	}
	return out
}

func TestRebuildResetsReusedLayersToZero(t *testing.T) {
	for _, n := range []int{12, 20} {
		c := NewContainer(n, reusedStride(n))
		c.Rebuild()
		reused := len(c.ReusedIDs())
		if w := c.Wrong(); len(w) != reused {
			t.Fatalf("n=%d 归零元素数=%d 应为 %d", n, len(w), reused)
		}
		for _, e := range c.Elements {
			if e.Reused && e.Layer != 0 {
				t.Fatalf("复用元素 %d 层号=%d 应为 0", e.ID, e.Layer)
			}
		}
	}
}

func TestMustRebuildEqualsReused(t *testing.T) {
	for _, n := range []int{12, 20} {
		c := NewContainer(n, reusedStride(n))
		c.Rebuild()
		got := c.MustRebuild()
		want := c.ReusedIDs()
		if len(got) != len(want) {
			t.Fatalf("n=%d 必须重建=%d 复用=%d", n, len(got), len(want))
		}
		for j := range got {
			if got[j] != want[j] {
				t.Fatalf("n=%d 第 %d 项 %d≠%d", n, j, got[j], want[j])
			}
		}
	}
}

func TestReattachLeavesAllAtZeroButRebuildExists(t *testing.T) {
	// 只复用、一个可见重建都没有：仍然要重建层序。
	for _, n := range []int{12, 20} {
		c := NewContainer(n, reusedStride(n))
		c.Reattach()
		c.Reattach()
		if c.Rebuilds != 0 {
			t.Fatalf("n=%d 不应有可见重建", n)
		}
		if w := c.Wrong(); len(w) != len(c.ReusedIDs()) {
			t.Fatalf("n=%d 只复用后失效=%d 应为 %d", n, len(w), len(c.ReusedIDs()))
		}
		allZero := true
		for _, e := range c.Elements {
			if e.Reused && e.Layer != 0 {
				allZero = false
			}
		}
		if !allZero {
			t.Fatalf("n=%d 复用元素应全为同一序号 0", n)
		}
	}
}

func TestRebuildAndReattachAreSeparate(t *testing.T) {
	c := NewContainer(12, reusedStride(12))
	c.Rebuild()
	c.DeriveReused()
	if len(c.Wrong()) != 0 {
		t.Fatalf("重建后导出应恢复层序: %v", c.Wrong())
	}
	c.Reattach() // 只复用、不重建，又丢序
	if len(c.Wrong()) != len(c.ReusedIDs()) {
		t.Fatalf("只复用应再次丢序")
	}
	if c.Rebuilds != 1 {
		t.Fatalf("复用轮次不应增加重建计数: %d", c.Rebuilds)
	}
}
