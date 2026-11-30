package reusepool

// Group 是一组“峰值 n / 池大小 k”的核对输入。
type Group struct {
	ID   string
	Peak int
	K    int
}

// SampleGroups 是示例四组：峰值取 9 与 14，各自覆盖过小、恰好下界、
// 恰好在区间上界、过大四种情形。
func SampleGroups() []Group {
	return []Group{
		{ID: "G1", Peak: 9, K: 8},   // k<峰值：过小，回收错乱
		{ID: "G2", Peak: 9, K: 14},  // k>峰值+2：过大，残留超标
		{ID: "G3", Peak: 14, K: 16}, // k=峰值+2：恰好区间上界
		{ID: "G4", Peak: 14, K: 20}, // k>峰值+2：过大，残留超标
	}
}

// Row 是一组核对结果。
type Row struct {
	ID      string
	Verdict Verdict
}

// Reconcile 对每组求判定。
func Reconcile(gs []Group) []Row {
	out := make([]Row, len(gs))
	for i, g := range gs {
		out[i] = Row{ID: g.ID, Verdict: Check(g.Peak, g.K)}
	}
	return out
}
