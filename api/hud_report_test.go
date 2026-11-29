package api

import (
	"fmt"
	"math"
	"testing"
)

// 四元素 HUD（只看 x 与 w；y/h 在本示例中全部挂屏幕锚点，不参与钉死讨论）：
//   A 小地图（minimap）
//   B 任务追踪（quest）
//   C 技能栏（skillbar）
//   D 准星（reticle）
// 等式约束 6 条（编号即下标）：
//   c0 A.x = 16            固定像素
//   c1 A.w = 180           固定像素
//   c2 B.x = A.x + 200     固定像素间距
//   c3 B.w = A.w           等宽
//   c4 C.x + C.w/2 = W/2   屏幕水平居中（随分辨率）
//   c5 D.x = W - 40        右边距 40（随分辨率）
func hudConstraints(W float64) []Constraint {
	return []Constraint{
		{Name: "c0 A.x=16", Terms: []Term{{Var: 0, Coef: 1}}, Constant: -16, Kind: Eq, Priority: 2},
		{Name: "c1 A.w=180", Terms: []Term{{Var: 2, Coef: 1}}, Constant: -180, Kind: Eq, Priority: 2},
		{Name: "c2 B.x-A.x=200", Terms: []Term{{Var: 4, Coef: 1}, {Var: 0, Coef: -1}}, Constant: -200, Kind: Eq, Priority: 2},
		{Name: "c3 B.w-A.w=0", Terms: []Term{{Var: 6, Coef: 1}, {Var: 2, Coef: -1}}, Constant: 0, Kind: Eq, Priority: 2},
		{Name: "c4 C.x+C.w/2=W/2", Terms: []Term{{Var: 8, Coef: 1}, {Var: 10, Coef: 0.5}}, Constant: -W / 2, Kind: Eq, Priority: 2},
		{Name: "c5 D.x=W-40", Terms: []Term{{Var: 12, Coef: 1}}, Constant: -(W - 40), Kind: Eq, Priority: 2},
	}
}

// gaussRank 对约束矩阵 A（每行一条等式的系数）做高斯消元，返回秩，
// 以及每个变量是否被等式唯一确定（A^T 的行空间包含该变量的单位向量，
// 即消元后的非零行经回代能形成单位向量）。
func gaussRank(A [][]float64, nvar int) (int, []bool) {
	rows := make([][]float64, len(A))
	for i, r := range A {
		rows[i] = append([]float64(nil), r...)
	}
	rank := 0
	for col := 0; col < nvar && rank < len(rows); col++ {
		piv := -1
		for k := rank; k < len(rows); k++ {
			if math.Abs(rows[k][col]) > 1e-10 {
				piv = k
				break
			}
		}
		if piv < 0 {
			continue
		}
		rows[rank], rows[piv] = rows[piv], rows[rank]
		d := rows[rank][col]
		for j := range rows[rank] {
			rows[rank][j] /= d
		}
		for k := 0; k < len(rows); k++ {
			if k == rank || math.Abs(rows[k][col]) < 1e-10 {
				continue
			}
			f := rows[k][col]
			for j := range rows[k] {
				rows[k][j] -= f * rows[rank][j]
			}
		}
		rank++
	}
	// 变量 j 被唯一确定 ⟺ e_j ∈ row(A) ⟺ RREF 中存在一行仅有一个非零元（位于 j 列）。
	pinned := make([]bool, nvar)
	for k := 0; k < rank; k++ {
		col, nz := -1, 0
		for j := 0; j < nvar; j++ {
			if math.Abs(rows[k][j]) > 1e-9 {
				nz++
				col = j
			}
		}
		if nz == 1 {
			pinned[col] = true
		}
	}
	return rank, pinned
}

func TestHUDReport(t *testing.T) {
	names := []string{"A minimap", "B quest", "C skillbar", "D reticle"}
	type result struct {
		x, w float64
	}
	solveAt := func(W float64) (result, float64) {
		l := NewLayout(4)
		cs := hudConstraints(W)
		r, err := Solve(cs, l, DefaultOptions())
		if err != nil {
			t.Fatal(err)
		}
		res := result{}
		res.x, _, res.w, _ = l.Box(0)
		return res, r
	}
	res1280, r1 := solveAt(1280)
	res1920, r2 := solveAt(1920)

	fmt.Println("== 求解器实测（投影迭代，零初值，64 轮）==")
	for i, nm := range names {
		l1 := NewLayout(4)
		l2 := NewLayout(4)
		Solve(hudConstraints(1280), l1, DefaultOptions())
		Solve(hudConstraints(1920), l2, DefaultOptions())
		x1, _, w1, _ := l1.Box(i)
		x2, _, w2, _ := l2.Box(i)
		fmt.Printf("%-12s W=1280: x=%8.3f w=%8.3f | W=1920: x=%8.3f w=%8.3f | Δx=%8.3f Δw=%7.3f\n",
			nm, x1, w1, x2, w2, x2-x1, w2-w1)
	}
	fmt.Printf("max residual: W=1280 %.2e, W=1920 %.2e\n", r1, r2)

	// 结构分析：取等式矩阵，分别看全部 6 条与去掉随分辨率的 c4/c5 后的固定等式。
	nvar := 16
	full := make([][]float64, 6)
	for i, c := range hudConstraints(1280) {
		row := make([]float64, nvar)
		for _, tm := range c.Terms {
			row[tm.Var] = tm.Coef
		}
		full[i] = row
	}
	rankAll, pinAll := gaussRank(full, nvar)
	fixedRows := append(append([][]float64{}, full[:4]...))
	rankFixed, pinFixed := gaussRank(fixedRows, nvar)
	fmt.Printf("== 秩/唯一确定性 ==\n全部等式: rank=%d; 被唯一确定的变量: %v\n", rankAll, which(pinAll))
	fmt.Printf("固定像素等式(c0-c3): rank=%d; 被唯一确定的变量: %v\n", rankFixed, which(pinFixed))

	// 逐条删约束，验证最小条数：只保留 c0 时 A.x 是否仍唯一确定。
	oneRow := [][]float64{full[0]}
	if r, pin := gaussRank(oneRow, nvar); r != 1 || !pin[0] || pin[4] {
		t.Fatalf("单条等式应只钉死 A.x: rank=%d pin0=%v pin4=%v", r, pin[0], pin[4])
	}
	// 零条等式：秩 0，无变量被钉死。
	if r, pin := gaussRank(nil, nvar); r != 0 || anyTrue(pin) {
		t.Fatal("无等式时不应有钉死变量")
	}
	_ = res1280
	_ = res1920
}

func which(p []bool) []int {
	out := []int{}
	for i, v := range p {
		if v {
			out = append(out, i)
		}
	}
	return out
}

func anyTrue(p []bool) bool {
	for _, v := range p {
		if v {
			return true
		}
	}
	return false
}
