// Package hit 在布局上做点选，验证层序如何决定谁收到事件。
package hit

import "golayout/internal/model"

// Chain 把 n 个元素排成重叠链：第 i 个元素占 [10i, 10i+15)，宽 15、间距 10。
func Chain(l *model.Layout, n int) {
	for i := 0; i < n; i++ {
		l.Set(i, 10*float64(i), 0, 15, 1)
	}
}

// ProbeX 返回第 i 个元素的探测点横坐标，落在 [10i, 10i+5)，
// 那里恰好只有元素 i-1 与元素 i 重叠。
func ProbeX(i int) float64 { return 10*float64(i) + 2.5 }

// At 做一次点选：落点覆盖到的元素中取层号最大者。
// 若最大层号并列，元素之间没有确定的先后，视为无人接收（tie=true）。
func At(l *model.Layout, c *model.Container, x, y float64) (id int, ok bool, tie bool) {
	best := model.Layer(0)
	found := false
	for i, e := range c.Elements {
		bx, by, w, h := l.Box(i)
		if x < bx || x >= bx+w || y < by || y >= by+h {
			continue
		}
		switch {
		case !found || e.Layer > best:
			best, id, found, tie = e.Layer, e.ID, true, false
		case e.Layer == best:
			tie = true
		}
	}
	if !found || tie {
		return -1, false, tie
	}
	return id, true, false
}

// Covers 报告在 (x,y) 处元素 a 是否严格压在元素 b 上（都覆盖该点且 a 层号更大）。
func Covers(l *model.Layout, c *model.Container, a, b int, x, y float64) bool {
	if !inBox(l, a, x, y) || !inBox(l, b, x, y) {
		return false
	}
	return c.Elements[a].Layer > c.Elements[b].Layer
}

func inBox(l *model.Layout, i int, x, y float64) bool {
	bx, by, w, h := l.Box(i)
	return x >= bx && x < bx+w && y >= by && y < by+h
}
