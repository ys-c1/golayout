package hit

// 层序失效的点选后果：遮挡翻转、必须重建集合、复用与重建分离。

import (
	"testing"

	"golayout/internal/model"
)

func reusedStride(n int) []int {
	out := make([]int, 0, n)
	for i := 0; i < n; i++ {
		if i%3 != 0 {
			out = append(out, i)
		}
	}
	return out
}

// TestOcclusionFlips: 层序丢失后，归零元素不再压住下方元素。
func TestOcclusionFlips(t *testing.T) {
	n := 12
	l := model.NewLayout(n)
	Chain(l, n)
	good := model.NewContainer(n, nil)
	bad := model.NewContainer(n, reusedStride(n))
	bad.Rebuild()

	// 探测点 4 同时覆盖元素 3（未复用，保留层号 3）与元素 4（复用，归零后层号 0）。
	if !Covers(l, good, 4, 3, ProbeX(4), 0.5) {
		t.Fatal("正常层序下元素 4 应压住元素 3")
	}
	if id, ok, _ := At(l, good, ProbeX(4), 0.5); !ok || id != 4 {
		t.Fatalf("正常层序探测点 4 应命中 4，得 %d ok=%v", id, ok)
	}
	if Covers(l, bad, 4, 3, ProbeX(4), 0.5) {
		t.Fatal("失效后元素 4 不应再压住元素 3")
	}
	if id, ok, _ := At(l, bad, ProbeX(4), 0.5); !ok || id != 3 {
		t.Fatalf("失效后探测点 4 应落到 3，得 %d ok=%v", id, ok)
	}
}
