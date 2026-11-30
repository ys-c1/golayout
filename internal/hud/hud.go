// Package hud 建模 HUD 元素树、暂停冻结快照与恢复重算。
//
// 元素之间有两类关系：
//   - 布局约束依赖 Deps：v 依赖 u 表示 v 的几何值由 u 的几何值算出，
//     u 变脏则 v 必须重算，脏标记沿该方向传播。
//   - 包含关系 Parent/Children：只用于一次性容器的整棵子树标脏，
//     不参与帧函数求值（子元素并不读取父容器的几何值，除非显式写进 Deps）。
package hud

import (
	"fmt"
	"sort"
)

// Elem 是一个 HUD 元素。
type Elem struct {
	ID      string
	Parent  string // 父容器 ID，根元素为 ""
	OneShot bool   // 一次性容器：一旦自身被标脏，整棵子树一起重算
	TimeDep bool   // 几何值直接依赖时间量（时钟、动画驱动）
	Deps    []string
}

// Graph 是元素关系图。
type Graph struct {
	Elems    map[string]*Elem
	Children map[string][]string // 父 -> 直接子元素（插入序）
	order    []string            // 建图时的插入序，保证输出稳定
}

// NewGraph 建图并校验：父节点存在、无重复、Deps 指向存在且无环。
func NewGraph(elems []Elem) (*Graph, error) {
	g := &Graph{
		Elems:    make(map[string]*Elem, len(elems)),
		Children: make(map[string][]string),
		order:    make([]string, 0, len(elems)),
	}
	for i := range elems {
		e := elems[i]
		if e.ID == "" {
			return nil, fmt.Errorf("元素 %d 缺少 ID", i)
		}
		if _, dup := g.Elems[e.ID]; dup {
			return nil, fmt.Errorf("元素 ID 重复: %s", e.ID)
		}
		g.Elems[e.ID] = &e
		g.order = append(g.order, e.ID)
	}
	for _, e := range g.Elems {
		if e.Parent != "" {
			if _, ok := g.Elems[e.Parent]; !ok {
				return nil, fmt.Errorf("元素 %s 的父节点 %s 不存在", e.ID, e.Parent)
			}
			g.Children[e.Parent] = append(g.Children[e.Parent], e.ID)
		}
		for _, d := range e.Deps {
			if _, ok := g.Elems[d]; !ok {
				return nil, fmt.Errorf("元素 %s 的依赖 %s 不存在", e.ID, d)
			}
		}
	}
	if _, err := g.topoOrder(); err != nil {
		return nil, err
	}
	return g, nil
}

// OrderedIDs 返回建图插入序的全部元素 ID。
func (g *Graph) OrderedIDs() []string {
	out := make([]string, len(g.order))
	copy(out, g.order)
	return out
}

// TimeSeeds 返回直接依赖时间量的元素 S。
func (g *Graph) TimeSeeds() []string {
	out := make([]string, 0)
	for _, id := range g.order {
		if g.Elems[id].TimeDep {
			out = append(out, id)
		}
	}
	return out
}

// Subtree 返回某容器的整棵子树（含自身），按插入序。
func (g *Graph) Subtree(id string) []string {
	out := []string{id}
	for _, c := range g.Children[id] {
		out = append(out, g.Subtree(c)...)
	}
	return out
}

// affectedBy 返回 u 变脏后必须重算的直接下游：
// 所有把 u 写进 Deps 的元素。包含边不在此传播——
// 一次性容器的子树扩散由 NaiveSet 单独处理。
func (g *Graph) affectedBy(u string) []string {
	out := make([]string, 0)
	for _, id := range g.order {
		for _, d := range g.Elems[id].Deps {
			if d == u {
				out = append(out, id)
				break
			}
		}
	}
	return out
}

// Closure 计算种子集合的传递闭包 T：
// 种子本身，加上沿布局依赖反复传播能到达的全部元素。
// 这就是恢复后“必须重算”的最小元素集合。
func (g *Graph) Closure(seeds []string) []string {
	marked := map[string]bool{}
	stack := append([]string(nil), seeds...)
	for len(stack) > 0 {
		u := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if marked[u] {
			continue
		}
		marked[u] = true
		stack = append(stack, g.affectedBy(u)...)
	}
	return g.sortedMarked(marked)
}

// NaiveSet 模拟一次性父容器的朴素标脏：
// 先取传递闭包 T，再把其中每个一次性容器的整棵子树并入。
// 返回重算集合 R 与外溢元素 R\T。
func (g *Graph) NaiveSet(closure []string) (recompute []string, spill []string) {
	inClosure := map[string]bool{}
	for _, id := range closure {
		inClosure[id] = true
	}
	marked := map[string]bool{}
	for _, id := range closure {
		for _, x := range g.Subtree(id) {
			marked[x] = true
		}
	}
	for _, id := range g.order {
		if !marked[id] {
			continue
		}
		recompute = append(recompute, id)
		if !inClosure[id] {
			spill = append(spill, id)
		}
	}
	return recompute, spill
}

// OptimalOrder 返回闭包内部的逆拓扑重算顺序：
// 被依赖者先算、依赖者后算（叶子先于容器/消费者），
// 保证每个元素求值时它依赖的帧全部就绪。
func (g *Graph) OptimalOrder(closure []string) ([]string, error) {
	topo, err := g.topoOrder()
	if err != nil {
		return nil, err
	}
	in := map[string]bool{}
	for _, id := range closure {
		in[id] = true
	}
	out := make([]string, 0, len(closure))
	for _, id := range topo {
		if in[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

// topoOrder 求 Deps 图的拓扑序（Kahn），Deps 指向的元素排在前面。
func (g *Graph) topoOrder() ([]string, error) {
	indeg := make(map[string]int, len(g.order))
	adj := make(map[string][]string)
	for _, id := range g.order {
		indeg[id] = len(g.Elems[id].Deps)
		for _, d := range g.Elems[id].Deps {
			adj[d] = append(adj[d], id)
		}
	}
	queue := make([]string, 0)
	for _, id := range g.order {
		if indeg[id] == 0 {
			queue = append(queue, id)
		}
	}
	out := make([]string, 0, len(g.order))
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		out = append(out, u)
		for _, v := range adj[u] {
			indeg[v]--
			if indeg[v] == 0 {
				queue = append(queue, v)
			}
		}
	}
	if len(out) != len(g.order) {
		return nil, fmt.Errorf("依赖图存在环，无法拓扑排序")
	}
	return out, nil
}

func (g *Graph) sortedMarked(marked map[string]bool) []string {
	out := make([]string, 0, len(marked))
	for _, id := range g.order {
		if marked[id] {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}
