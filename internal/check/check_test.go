package check

import (
	"math/rand"
	"testing"

	"golayout/internal/model"
	"golayout/internal/solve"
)

// 等价性核对：直接判定 Violated 必须与残差符号（Residual != 0）逐条一致，
// 符号方向也要一致（docs/checker.md 的命题与推论 2）。
func TestViolatedMatchesResidualSign(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for k := 0; k < 5000; k++ {
		nvar := 1 + rng.Intn(8)
		vals := make([]float64, nvar)
		for i := range vals {
			vals[i] = rng.NormFloat64() * 100
		}
		terms := make([]model.Term, 1+rng.Intn(3))
		for i := range terms {
			terms[i] = model.Term{Var: rng.Intn(nvar), Coef: rng.NormFloat64() * 4}
		}
		c := model.Constraint{
			Terms:    terms,
			Constant: rng.NormFloat64() * 50,
			Kind:     model.Kind(rng.Intn(3)),
		}
		r := solve.Residual(c, vals)
		if got, want := Violated(c, vals), r != 0; got != want {
			t.Fatalf("第 %d 例：判定=%v 但残差=%v（kind=%d）", k, got, r, c.Kind)
		}
		// 违反时残差符号必须与直接判定的方向一致。
		if r > 0 && c.Kind == model.Ge {
			t.Fatalf("第 %d 例：Ge 违反的残差应为负，实为 %v", k, r)
		}
		if r < 0 && c.Kind == model.Le {
			t.Fatalf("第 %d 例：Le 违反的残差应为正，实为 %v", k, r)
		}
	}
}

// sample 是一组人工标注样本：一组违反记录 + 人工排定的修复顺序（最该先修的在前）。
type sample struct {
	name  string
	group string // "A" 残差同量级，"B" 残差跨量级
	items []Violation
	want  []int // 人工标注：约束编号按修复 urgency 降序
}

func v(id int, residual float64, priority int) Violation {
	return Violation{ConstraintID: id, Residual: residual, Priority: priority}
}

// handSamples 返回十组人工标注样本。A 组残差同量级，原始乘积与人工判断一致；
// B 组残差跨量级，人工判断里优先级应压过低优先级的大残差。
func handSamples() []sample {
	return []sample{
		// ---- A 组：残差同量级 ----
		{name: "A1", group: "A",
			items: []Violation{v(0, 4, 2), v(1, 1, 3), v(2, 2, 2), v(3, 3, 1)},
			want:  []int{0, 2, 1, 3}},
		{name: "A2", group: "A",
			items: []Violation{v(0, 2, 1), v(1, 6, 2), v(2, 3, 3)},
			want:  []int{1, 2, 0}},
		{name: "A3", group: "A",
			items: []Violation{v(0, 1, 1), v(1, 2, 2), v(2, 4, 2), v(3, 3, 3)},
			want:  []int{3, 2, 1, 0}},
		{name: "A4", group: "A",
			items: []Violation{v(0, 5, 3), v(1, 4, 3), v(2, 2, 2)},
			want:  []int{0, 1, 2}},
		{name: "A5", group: "A",
			items: []Violation{v(0, 3, 1), v(1, 1, 2), v(2, 2, 3), v(3, 4, 1)},
			want:  []int{2, 3, 0, 1}},
		// ---- B 组：残差跨量级，人工判断优先级优先 ----
		{name: "B1", group: "B", // 顶优先级差 2px 比低优先级差 400px 更该先修
			items: []Violation{v(0, 2, 3), v(1, 400, 1)},
			want:  []int{0, 1}},
		{name: "B2", group: "B", // 300px 的 p2 确实比 1px 的 p3 急
			items: []Violation{v(0, 300, 2), v(1, 1, 3)},
			want:  []int{0, 1}},
		{name: "B3", group: "B",
			items: []Violation{v(0, 5, 3), v(1, 800, 1), v(2, 20, 2)},
			want:  []int{0, 2, 1}},
		{name: "B4", group: "B",
			items: []Violation{v(0, 0.5, 3), v(1, 50, 2), v(2, 900, 1)},
			want:  []int{1, 2, 0}},
		{name: "B5", group: "B",
			items: []Violation{v(0, 3, 3), v(1, 600, 1), v(2, 8, 2), v(3, 1.5, 3)},
			want:  []int{0, 3, 1, 2}},
	}
}

// 排序核对：十组人工样本逐条对照，报每组错排条数；
// 若原始乘积在两组上表现相反，则乘积权重需要归一，归一后应全对。
func TestSortAgainstHandLabels(t *testing.T) {
	samples := handSamples()
	if len(samples) < 10 {
		t.Fatalf("人工样本不得少于十组，当前 %d 组", len(samples))
	}
	rawErrs := map[string]int{}
	normErrs := map[string]int{}
	for _, s := range samples {
		raw := append([]Violation(nil), s.items...)
		SortByUrgency(raw, false)
		re := Misordered(raw, s.want)

		norm := append([]Violation(nil), s.items...)
		SortByUrgency(norm, true)
		ne := Misordered(norm, s.want)

		rawErrs[s.group] += re
		normErrs[s.group] += ne
		t.Logf("样本 %s（%s 组）：错排 原始=%d 归一=%d 标注=%v 原始序=%v 归一序=%v",
			s.name, s.group, re, ne, s.want, Order(raw), Order(norm))
	}
	t.Logf("分组错排条数：原始乘积 A=%d B=%d；归一乘积 A=%d B=%d",
		rawErrs["A"], rawErrs["B"], normErrs["A"], normErrs["B"])

	totalRaw := rawErrs["A"] + rawErrs["B"]
	totalNorm := normErrs["A"] + normErrs["B"]
	if rawErrs["A"] == 0 && rawErrs["B"] > 0 {
		t.Logf("结论：原始乘积在两组样本上表现相反（A 组全对、B 组错 %d 条），"+
			"乘积权重需要归一", rawErrs["B"])
	}
	if totalNorm > totalRaw {
		t.Fatalf("归一后错排反而增多：原始 %d 条，归一 %d 条", totalRaw, totalNorm)
	}
	if totalNorm != 0 {
		t.Fatalf("归一后仍有 %d 条错排", totalNorm)
	}
}
