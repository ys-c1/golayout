package impact

import (
	"sort"

	"golayout/api"
)

// VarName 返回变量的人类可读名称，用于报告误判元素与依赖路径。
func VarName(v int) string {
	if v == VarL {
		return "safe.L"
	}
	if v == VarR {
		return "safe.R"
	}
	i, k := v/varsPerBox, v%varsPerBox
	names := map[int]string{0: "x", 1: "y", 2: "w", 3: "h"}
	return Elements()[i].Name + "." + names[k]
}

// DepEdge 是约束变量图上的一条无向依赖边。
type DepEdge struct {
	A, B       int
	Constraint string
}

// Graph 是从约束系数构建的变量依赖图：同一约束里出现的任意两个变量
// 互相依赖。不等式约束同样建边——静态分析不看松弛量，因此这是
// 保守（过近似）的可达集。
func Graph(cs []api.Constraint) []DepEdge {
	edges := make([]DepEdge, 0, len(cs)*2)
	for _, c := range cs {
		for i := 0; i < len(c.Terms); i++ {
			for j := i + 1; j < len(c.Terms); j++ {
				if c.Terms[i].Coef == 0 || c.Terms[j].Coef == 0 {
					continue
				}
				edges = append(edges, DepEdge{A: c.Terms[i].Var, B: c.Terms[j].Var, Constraint: c.Name})
			}
		}
	}
	return edges
}

// ReachableVars 从安全区变量 L、R 出发做可达性分析，返回可达变量集合。
func ReachableVars(cs []api.Constraint) map[int]bool {
	adj := map[int][]int{}
	for _, e := range Graph(cs) {
		adj[e.A] = append(adj[e.A], e.B)
		adj[e.B] = append(adj[e.B], e.A)
	}
	seen := map[int]bool{VarL: true, VarR: true}
	stack := []int{VarL, VarR}
	for len(stack) > 0 {
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, u := range adj[v] {
			if !seen[u] {
				seen[u] = true
				stack = append(stack, u)
			}
		}
	}
	return seen
}

// PredictedAffected 返回静态分析判定的受影响元素编号集合：
// 元素任一变量可从 L/R 可达即纳入。
func PredictedAffected(cs []api.Constraint) map[int]bool {
	vars := ReachableVars(cs)
	out := map[int]bool{}
	for v := range vars {
		if v < N*varsPerBox {
			out[v/varsPerBox] = true
		}
	}
	return out
}

// Path 给出从某个变量回到安全区边界的一条依赖路径（约束名序列），
// 用于在报告里说明元素“为什么被判定受影响”。
func Path(cs []api.Constraint, target int) []string {
	adj := map[int][]DepEdge{}
	for _, e := range Graph(cs) {
		adj[e.A] = append(adj[e.A], e)
		adj[e.B] = append(adj[e.B], e)
	}
	prev := map[int]DepEdge{VarL: {A: -1}, VarR: {A: -1}}
	queue := []int{VarL, VarR}
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		if v == target {
			break
		}
		for _, e := range adj[v] {
			u := e.B
			if e.B == v {
				u = e.A
			}
			if _, ok := prev[u]; !ok {
				prev[u] = e
				queue = append(queue, u)
			}
		}
	}
	if _, ok := prev[target]; !ok {
		return nil
	}
	var names []string
	cur := target
	for cur != VarL && cur != VarR {
		e := prev[cur]
		names = append([]string{e.Constraint}, names...)
		if e.A == cur {
			cur = e.B
		} else {
			cur = e.A
		}
	}
	return names
}

func sortedIDs(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

// PredictedNames 返回静态判定受影响元素的名字，按编号排序。
func PredictedNames(cs []api.Constraint) []string {
	els := Elements()
	out := []string{}
	for _, id := range sortedIDs(PredictedAffected(cs)) {
		out = append(out, els[id].Name)
	}
	return out
}
