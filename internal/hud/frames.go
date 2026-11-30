package hud

import (
	"fmt"
	"math"
)

// Frame 是一个元素在某一时刻的几何值（像素）。
type Frame struct {
	X float64
	Y float64
	W float64
	H float64
}

// Snapshot 是暂停瞬间的冻结布局：值按元素 ID 深拷贝，
// 与引擎后续状态完全脱钩，恢复前只读取、不回写。
type Snapshot struct {
	Time   float64
	Frames map[string]Frame
}

// Freeze 冻结当前布局，返回独立拷贝。
func Freeze(t float64, frames map[string]Frame) *Snapshot {
	cp := make(map[string]Frame, len(frames))
	for k, v := range frames {
		cp[k] = v
	}
	return &Snapshot{Time: t, Frames: cp}
}

// Equal 判断两个快照在容差内逐元素一致。
func (s *Snapshot) Equal(other map[string]Frame, eps float64) error {
	if len(s.Frames) != len(other) {
		return fmt.Errorf("元素数不一致: %d != %d", len(s.Frames), len(other))
	}
	for id, a := range s.Frames {
		b, ok := other[id]
		if !ok {
			return fmt.Errorf("元素 %s 在另一布局中缺失", id)
		}
		for k, va := range [4]float64{a.X, a.Y, a.W, a.H} {
			vb := [4]float64{b.X, b.Y, b.W, b.H}[k]
			if math.Abs(va-vb) > eps {
				return fmt.Errorf("元素 %s 的第 %d 维在暂停期间漂移: %.6f -> %.6f", id, k, va, vb)
			}
		}
	}
	return nil
}

// Engine 按拓扑序对元素求值。时间量只通过 EvalAt 的 t 参数进入，
// 暂停时不推进 t，引擎就不会产生任何新值——这正是冻结的语义。
type Engine struct {
	g       *Graph
	topo    []string
	work    int
	frames  map[string]Frame
	last    float64
	indexOf map[string]int
}

// NewEngine 预计算拓扑序。
func NewEngine(g *Graph) (*Engine, error) {
	topo, err := g.topoOrder()
	if err != nil {
		return nil, err
	}
	idx := make(map[string]int, len(topo))
	for i, id := range topo {
		idx[id] = i
	}
	return &Engine{g: g, topo: topo, frames: map[string]Frame{}, indexOf: idx}, nil
}

// FullRelayout 从头计算全部元素，返回完整布局，工作量记为元素总数。
func (e *Engine) FullRelayout(t float64) map[string]Frame {
	out := make(map[string]Frame, len(e.topo))
	e.work = len(e.topo)
	for _, id := range e.topo {
		out[id] = e.eval(id, t, out)
	}
	e.frames, e.last = out, t
	return cloneFrames(out)
}

// Recompute 只重算 plan 中的元素，其余元素直接保留入参布局。
// plan 必须是合法重算顺序（依赖先于消费者）；每个元素计一次工作量。
// 未列入 plan 的元素不触碰，因此能如实统计外溢。
func (e *Engine) Recompute(base map[string]Frame, plan []string, t float64) (map[string]Frame, int) {
	out := cloneFrames(base)
	e.work = len(plan)
	for _, id := range plan {
		out[id] = e.eval(id, t, out)
	}
	e.frames, e.last = out, t
	return out, e.work
}

// Work 返回最近一次求值的元素计数。
func (e *Engine) Work() int { return e.work }

// eval 是确定性的帧函数。同一 (id, t) 与同一输入帧永远得到同一输出，
// 所以可以把局部重算结果与整树重算逐元素比对。
func (e *Engine) eval(id string, t float64, cur map[string]Frame) Frame {
	el := e.g.Elems[id]
	idx := e.indexOf[id]
	base := Frame{
		X: float64(8 * (idx % 4)),
		Y: float64(8 * (idx / 4)),
		W: 120,
		H: 32,
	}
	switch {
	case el.OneShot && el.TimeDep:
		// 动画驱动的一次性面板：自身随时间缩放、位移。
		base.W = 160 + 10*math.Sin(t)
		base.H = 90 + 6*math.Cos(t*0.7)
		base.X += 4 * math.Sin(t*1.3)
	case el.TimeDep:
		// 时间量叶子（计时器、脉冲、读秒数字）。
		base.W = 60 + 6*math.Sin(t+float64(idx))
		base.H = 24 + 3*math.Cos(t*0.9+float64(idx))
		base.X += 3 * math.Sin(t*0.5)
	default:
		// 静态叶子与静态一次性容器：帧与 t 无关。
	}
	for _, d := range el.Deps {
		f := cur[d]
		base.X += 0.25 * f.W
		base.W += 0.1 * f.H
	}
	return base
}

// Diff 统计两布局间发生变化的元素数。
func Diff(a, b map[string]Frame) int {
	n := 0
	for id, fa := range a {
		fb := b[id]
		if fa != fb {
			n++
		}
	}
	return n
}

func cloneFrames(in map[string]Frame) map[string]Frame {
	out := make(map[string]Frame, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
