// Command a11yreport 输出四组配表的全部实测数据，并可用 `json` 参数输出机器可读版。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"golayout/a11yorder"
)

type groupJSON struct {
	Group          string         `json:"group"`
	Elems          int            `json:"elems"`
	Residual       float64        `json:"residual"`
	Visual         []string       `json:"visual"`
	Create         []string       `json:"create"`
	CreatePairs    int            `json:"create_pairs"`
	CreatePairList []pairJ        `json:"create_pair_list,omitempty"`
	NoDeclPairs    int            `json:"no_decl_pairs"`
	BoundaryPairs  int            `json:"declare_boundary_ge2_pairs"`
	Gt2Pairs       int            `json:"declare_boundary_gt2_pairs"`
	SemanticPairs  int            `json:"declare_cross_rowcol_pairs"`
	MultiRowPairs  int            `json:"declare_multirow_pairs"`
	CrossRowCol    []string       `json:"cross_rowcol_set"`
	CrossBoundary  []string       `json:"cross_boundary_set"`
	MultiRow       []string       `json:"multirow_set"`
	Minimal        [][]string     `json:"minimal_declarations"`
	Necessity      map[string]int `json:"necessity"`
}

type pairJ struct {
	First        string `json:"read_first"`
	Second       string `json:"visual_first"`
	ReadPos      [2]int `json:"read_pos"`
	VisualPos    [2]int `json:"visual_pos"`
	RankDistance int    `json:"rank_distance"`
}

func names(g *a11yorder.Group, ids []int) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = g.Items[id].Name
	}
	return out
}

func main() {
	asJSON := len(os.Args) > 1 && os.Args[1] == "json"
	var all []groupJSON

	for _, g := range a11yorder.FourGroups() {
		rects, resid := g.SolveRects()
		st := g.Measure(rects)
		if asJSON {
			gj := groupJSON{
				Group: st.Group, Elems: st.Elems, Residual: resid,
				Visual: names(g, st.Visual), Create: names(g, st.Create),
				CreatePairs: st.PairCreate, NoDeclPairs: st.PairNoDecl,
				BoundaryPairs: st.PairBoundary, Gt2Pairs: st.PairGt2,
				SemanticPairs: st.PairSemantic, MultiRowPairs: st.PairMultiRow,
			}
			_, pairs := a11yorder.Inversions(st.Visual, st.Create)
			rd := rankDist(st.Visual)
			for _, p := range pairs {
				gj.CreatePairList = append(gj.CreatePairList, pairJ{
					First: g.Items[p.A].Name, Second: g.Items[p.B].Name,
					ReadPos:      [2]int{indexOf(st.Create, p.A) + 1, indexOf(st.Create, p.B) + 1},
					VisualPos:    [2]int{rd[p.A] + 1, rd[p.B] + 1},
					RankDistance: abs(rd[p.A] - rd[p.B]),
				})
			}
			cross, _ := g.CrossSemanticSet()
			bnd, _ := g.CrossBoundarySet()
			mr, _ := g.MultiRowSet()
			gj.CrossRowCol = names(g, cross)
			gj.CrossBoundary = names(g, bnd)
			gj.MultiRow = names(g, mr)
			for _, m := range st.Minimal {
				gj.Minimal = append(gj.Minimal, names(g, m))
			}
			gj.Necessity = map[string]int{}
			for i, n := range st.Necessary {
				gj.Necessity[g.Items[i].Name] = n
			}
			all = append(all, gj)
			continue
		}

		fmt.Printf("== %s：%d 元素，求解残差 %.1e ==\n", st.Group, st.Elems, resid)
		fmt.Printf("视觉顺序（读坐标）        %s\n", a11yorder.Names(g.Items, st.Visual))
		fmt.Printf("朗读顺序（读插入次序）    %s\n", a11yorder.Names(g.Items, st.Create))
		fmt.Printf("错读对数（创建序）        %d\n", st.PairCreate)
		if st.PairCreate > 2 {
			fmt.Printf("错读元素对（超 2 对，逐对列出）：\n%s\n", indent(a11yorder.FormatPairs(g.Items, st.Visual, st.Create)))
		}
		fmt.Printf("名次偏移：偏离元素 %d 个，最大偏移 %d\n", st.CreateDisplaced, st.CreateMaxDisp)
		fmt.Printf("跨行跨列集合（行、列都跨≥1格）：%s\n", strings.Join(names(g, mustIDs(g.CrossSemanticSet())), " "))
		fmt.Printf("跨越≥2条边界集合：%s\n", strings.Join(names(g, mustIDs(g.CrossBoundarySet())), " "))
		fmt.Printf("跨行(Rows≥2)集合：%s\n", strings.Join(names(g, mustIDs(g.MultiRowSet())), " "))
		fmt.Println("不同声明口径下的错读对数：")
		fmt.Printf("  不声明（仅按行分组）     %d\n", st.PairNoDecl)
		fmt.Printf("  声明跨边界数≥2           %d\n", st.PairBoundary)
		fmt.Printf("  声明跨边界数>2           %d\n", st.PairGt2)
		fmt.Printf("  声明跨行跨列（行列都跨） %d\n", st.PairSemantic)
		fmt.Printf("  声明所有跨行（Rows≥2）   %d\n", st.PairMultiRow)
		fmt.Print("极小声明集：")
		if len(st.Minimal) == 0 {
			fmt.Print("空集")
		}
		for _, m := range st.Minimal {
			fmt.Printf("{%s} ", strings.Join(names(g, m), ","))
		}
		fmt.Println()
		fmt.Print("单个跨行元素漏声明的代价：")
		for i, it := range g.Items {
			if it.MultiRow() {
				fmt.Printf("%s=%d ", it.Name, st.Necessary[i])
			}
		}
		fmt.Println()
	}

	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(all)
		return
	}

	fmt.Println("== 两序独立性：n! 种视觉排列 × n! 种插入排列，相等只占 1/n! ==")
	for _, n := range []int{2, 3, 4, 5} {
		eq := a11yorder.CountEqualPermutations(n)
		total := a11yorder.Factorial(n) * a11yorder.Factorial(n)
		fmt.Printf("n=%d：相等 %d / 共 %d 对 = 1/%d\n", n, eq, total, a11yorder.Factorial(n))
	}

	fmt.Println("\n== 判据探针：跨边界数 vs 跨行跨列 ==")
	for _, g := range a11yorder.ProbeGroups() {
		rects, _ := g.SolveRects()
		st := g.Measure(rects)
		it := g.Items[0]
		fmt.Printf("%s：%s %dx%d｜边界数=%d，跨行跨列=%v，跨行=%v｜仅行分组错读=%d，按边界≥2声明=%d，按跨行跨列声明=%d，按跨行声明=%d，极小声明集=%v\n",
			st.Group, it.Name, it.Rows, it.Cols, it.Boundaries(),
			it.CrossSemantic(), it.MultiRow(),
			st.PairNoDecl, st.PairBoundary, st.PairSemantic, st.PairMultiRow, nameSets(g, st.Minimal))
	}
}

func mustIDs(ids []int, _ map[int]int) []int { return ids }

func nameSets(g *a11yorder.Group, sets [][]int) []string {
	out := make([]string, len(sets))
	for k, s := range sets {
		nm := make([]string, len(s))
		for i, id := range s {
			nm[i] = g.Items[id].Name
		}
		out[k] = "{" + strings.Join(nm, ",") + "}"
	}
	return out
}

func rankDist(visual []int) []int {
	pos := make([]int, len(visual))
	for p, i := range visual {
		pos[i] = p
	}
	return pos
}

func indexOf(seq []int, v int) int {
	for i, x := range seq {
		if x == v {
			return i
		}
	}
	return -1
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func indent(s string) string {
	parts := strings.Split(s, "\n")
	for i := range parts {
		parts[i] = "  " + parts[i]
	}
	return strings.Join(parts, "\n")
}
