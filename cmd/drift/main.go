// drift 用精确有理数（big.Rat）分析 Quantize 两个分支在 HUD 序列上的漂移，
// 不使用浮点参与任何判定，并把结果写成 JSON 供渲染截图与撰写报告使用。
package main

import (
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strconv"
)

type row struct {
	K          int    `json:"k"`
	Ideal      string `json:"ideal"`       // 精确理想位置 p_k，分数形式
	IdealFloat string `json:"ideal_float"` // 十进制，保留 4 位
	FloorPos   int    `json:"floor_pos"`
	RoundPos   int    `json:"round_pos"`
	PerElement int    `json:"per_element"`
	Cumulative int    `json:"cumulative"`
}

type caseResult struct {
	Scale      string `json:"scale"`
	ScaleFloat string `json:"scale_float"`
	N          int    `json:"n"`
	Rows       []row  `json:"rows"`
	EndDrift   int    `json:"end_drift"`
}

type interval struct {
	Lo   string `json:"lo"`
	Hi   string `json:"hi"`
	Note string `json:"note"` // 端点开闭说明
}

type zeroSet struct {
	N         int        `json:"n"`
	Intervals []interval `json:"intervals"` // [1,2) 内的零漂移集合
	Formula   string     `json:"formula"`
}

type report struct {
	Cases   []caseResult `json:"cases"`
	ZeroSet []zeroSet    `json:"zero_sets"`
}

func main() {
	outDir := "analysis/out"
	if len(os.Args) > 1 {
		outDir = os.Args[1]
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		panic(err)
	}

	rep := report{}

	// 四组示例：元素数 12/20，缩放比 1.25(=5/4) 与 1.5(=3/2)。
	for _, sc := range []struct{ num, den int64 }{{5, 4}, {3, 2}} {
		s := big.NewRat(sc.num, sc.den)
		for _, n := range []int{12, 20} {
			rep.Cases = append(rep.Cases, buildCase(s, n))
		}
	}

	// 零漂移集合，精确枚举。
	for _, n := range []int{12, 20} {
		rep.ZeroSet = append(rep.ZeroSet, buildZeroSet(n))
	}

	f, err := os.Create(filepath.Join(outDir, "drift_report.json"))
	if err != nil {
		panic(err)
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		panic(err)
	}
	f.Close()

	// 同时打印一份人类可读摘要到 stdout。
	for _, c := range rep.Cases {
		println("scale=" + c.ScaleFloat + " n=" + itoa(c.N) +
			" endDrift=" + itoa(c.EndDrift) +
			" over2px=" + boolStr(c.EndDrift > 2))
	}
	for _, z := range rep.ZeroSet {
		for _, iv := range z.Intervals {
			println("n=" + itoa(z.N) + " zero-drift in [1,2): [" + iv.Lo + ", " + iv.Hi + ")")
		}
	}
}

func buildCase(s *big.Rat, n int) caseResult {
	c := caseResult{
		Scale:      s.RatString(),
		ScaleFloat: decimal(s),
		N:          n,
		Rows:       make([]row, 0, n),
	}
	cum := 0
	for k := 1; k <= n; k++ {
		p := new(big.Rat).Mul(s, big.NewRat(int64(k), 1))
		fp := quant(false, p)
		rp := quant(true, p)
		d := rp - fp
		cum += d
		c.Rows = append(c.Rows, row{
			K:          k,
			Ideal:      p.RatString(),
			IdealFloat: decimal(p),
			FloorPos:   fp,
			RoundPos:   rp,
			PerElement: d,
			Cumulative: cum,
		})
	}
	c.EndDrift = cum
	return c
}

// buildZeroSet 在 [1,2) 内精确枚举零漂移集合。
//
// 漂移条件 {s*k} >= 1/2 只在 s 越过有理数 (m+1/2)/k 时翻转，因此把所有
// 候选断点排序、对每个相邻区间取中点用整条链检验，即可得到精确集合。
func buildZeroSet(n int) zeroSet {
	one, two := big.NewRat(1, 1), big.NewRat(2, 1)
	half := big.NewRat(1, 2)
	bounds := []*big.Rat{new(big.Rat).Set(one)}
	seen := map[string]bool{one.RatString(): true}

	for k := 1; k <= n; k++ {
		kr := big.NewRat(int64(k), 1)
		for m := 1; m <= 2*k; m++ { // s=(m+1/2)/k，落在 [1,2) 的部分
			x := new(big.Rat).Quo(
				new(big.Rat).Add(big.NewRat(int64(m), 1), half), kr)
			if x.Cmp(one) > 0 && x.Cmp(two) < 0 && !seen[x.RatString()] {
				seen[x.RatString()] = true
				bounds = append(bounds, new(big.Rat).Set(x))
			}
		}
	}
	sort.Slice(bounds, func(i, j int) bool { return bounds[i].Cmp(bounds[j]) < 0 })

	z := zeroSet{
		N: n,
		Formula: "s>=1 时对每个正整数 m：[m, m+1/(2n))；" +
			"无限链（n→∞）退化为只有整数缩放比零漂移",
	}
	for i := 0; i+1 < len(bounds); i++ {
		lo, hi := bounds[i], bounds[i+1]
		mid := new(big.Rat).Quo(new(big.Rat).Add(lo, hi), big.NewRat(2, 1))
		if chainDrift(n, mid) == 0 {
			z.Intervals = append(z.Intervals, interval{
				Lo:   decimal(lo),
				Hi:   decimal(hi),
				Note: "左闭右开：右端点处 k=n 的小数部分恰为 1/2，必漂移",
			})
		}
	}
	return z
}

// chainDrift 精确重放链并返回末端累积漂移。
func chainDrift(n int, s *big.Rat) int {
	d := 0
	for k := 1; k <= n; k++ {
		p := new(big.Rat).Mul(s, big.NewRat(int64(k), 1))
		d += quant(true, p) - quant(false, p)
	}
	return d
}

// quant 精确取整：round=true 走四舍五入分支，否则 floor 分支。
func quant(round bool, r *big.Rat) int {
	num, den := r.Num(), new(big.Int).Set(r.Denom())
	q, rem := new(big.Int), new(big.Int)
	q.QuoRem(num, den, rem)
	if round && new(big.Int).Mul(rem, big.NewInt(2)).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	return int(q.Int64())
}

func decimal(r *big.Rat) string {
	f, _ := r.Float64()
	return strconv.FormatFloat(f, 'f', 4, 64)
}

func itoa(n int) string { return big.NewInt(int64(n)).String() }
func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
