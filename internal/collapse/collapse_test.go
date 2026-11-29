package collapse

import (
	"math"
	"testing"
)

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestDistance(t *testing.T) {
	a := Rect{Name: "A", X: 0, Y: 0, W: 10, H: 10}
	cases := []struct {
		b    Rect
		want float64
	}{
		{Rect{Name: "right", X: 18, Y: 0, W: 10, H: 10}, 8},  // 水平间隔 8
		{Rect{Name: "below", X: 0, Y: 20, W: 10, H: 10}, 10}, // 垂直间隔 10
		{Rect{Name: "diag", X: 13, Y: 14, W: 10, H: 10}, 5},  // 3-4-5
		{Rect{Name: "overlap", X: 5, Y: 5, W: 10, H: 10}, 0}, // 相交
		{Rect{Name: "inside", X: 2, Y: 2, W: 4, H: 4}, 0},    // 包含
		{Rect{Name: "touch", X: 10, Y: 0, W: 10, H: 10}, 0},  // 边贴合
	}
	for _, c := range cases {
		if got := Distance(a, c.b); !approx(got, c.want) {
			t.Errorf("%s: Distance=%v want %v", c.b.Name, got, c.want)
		}
	}
}

func TestClusters(t *testing.T) {
	// A、B 重叠成簇；C、D 间隔 2px 成簇；两簇相隔 100px。
	rs := []Rect{
		{Name: "A", X: 0, Y: 0, W: 10, H: 10},
		{Name: "B", X: 9, Y: 1, W: 10, H: 10},
		{Name: "C", X: 0, Y: 120, W: 10, H: 10},
		{Name: "D", X: 0, Y: 132, W: 10, H: 10}, // 与 C 间隔 2
	}
	cs := Clusters(rs)
	if len(cs) != 2 {
		t.Fatalf("簇数=%d want 2: %+v", len(cs), cs)
	}
	if len(cs[0].Names) != 2 || cs[0].Names[0] != "A" || cs[0].Names[1] != "B" {
		t.Fatalf("第一簇不对: %v", cs[0].Names)
	}
	if len(cs[1].Names) != 2 || cs[1].Names[0] != "C" || cs[1].Names[1] != "D" {
		t.Fatalf("第二簇不对: %v", cs[1].Names)
	}
	if !approx(cs[1].MinGap, 2) {
		t.Fatalf("第二簇最小间距=%v want 2", cs[1].MinGap)
	}
}

func TestHealthyLayoutNoCluster(t *testing.T) {
	// 间隔全部 >=8，不应有簇。
	rs := []Rect{
		{Name: "A", X: 0, Y: 0, W: 10, H: 10},
		{Name: "B", X: 0, Y: 18, W: 10, H: 10},
		{Name: "C", X: 0, Y: 36, W: 10, H: 10},
	}
	if cs := Clusters(rs); len(cs) != 0 {
		t.Fatalf("健康布局不应有簇: %+v", cs)
	}
	if g := MinGap(rs); !approx(g, 8) {
		t.Fatalf("最小间距=%v want 8", g)
	}
}
