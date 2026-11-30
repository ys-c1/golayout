// Command reusepool 读取示例四组（峰值 9/14 × 池大小），逐组核对错乱数与
// 残留数，生成 artifacts/reuse_pool/ 下的对照表与结论，并打印可用区间。
//
// 用法：
//
//	go run ./cmd/reusepool [输出目录]
//
// 输出目录默认 artifacts/reuse_pool。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golayout/internal/reusepool"
)

func main() {
	outDir := "artifacts/reuse_pool"
	if len(os.Args) > 1 {
		outDir = os.Args[1]
	}
	if err := run(outDir); err != nil {
		fmt.Fprintln(os.Stderr, "reusepool:", err)
		os.Exit(1)
	}
}

type report struct {
	Tolerance int                `json:"tolerance"`
	Groups    []reusepool.Row    `json:"groups"`
	Windows   []reusepool.Window `json:"windows"`
}

func run(outDir string) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	groups := reusepool.SampleGroups()
	rows := reusepool.Reconcile(groups)

	// 峰值 9 与 14 各自的可用区间。
	windows := []reusepool.Window{}
	for _, p := range []int{9, 14} {
		windows = append(windows, reusepool.WindowFor(p))
	}

	if err := writeCSV(filepath.Join(outDir, "groups.csv"), rows); err != nil {
		return err
	}
	b, err := json.MarshalIndent(report{Tolerance: reusepool.ResidualTolerance, Groups: rows, Windows: windows}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "groups.json"), append(b, '\n'), 0o644); err != nil {
		return err
	}
	printRows(rows, windows)
	return nil
}

func writeCSV(path string, rows []reusepool.Row) error {
	var sb strings.Builder
	sb.WriteString("id,peak,k,k_min,k_max,delta_k,misplaced,residue,over_residue,kind,in_window\n")
	for _, r := range rows {
		v := r.Verdict
		sb.WriteString(fmt.Sprintf("%s,%d,%d,%d,%d,%d,%d,%d,%t,%s,%t\n",
			r.ID, v.Peak, v.K, v.KMin, v.KMax, v.DeltaK(),
			v.Misplaced, v.Residue, v.OverResidue, v.Kind, v.InWindow))
	}
	return os.WriteFile(path, []byte(sb.String()), 0o644)
}

func printRows(rows []reusepool.Row, windows []reusepool.Window) {
	fmt.Printf("允许残留上限 R=%d\n", reusepool.ResidualTolerance)
	for _, w := range windows {
		fmt.Printf("峰值 n=%d 可用区间 k∈[%d,%d]\n", w.Peak, w.KMin, w.KMax)
	}
	for _, r := range rows {
		v := r.Verdict
		fmt.Printf("%s 峰值=%d 池=%d Δ=k-n=%+d 错乱=%d 残留=%d 类别=%s 在区间=%v\n",
			r.ID, v.Peak, v.K, v.DeltaK(), v.Misplaced, v.Residue, v.Kind, v.InWindow)
	}
}
