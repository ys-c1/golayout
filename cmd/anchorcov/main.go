// Command anchorcov 读取四套 HUD 配表，逐元素做锚点覆盖判定，生成
// artifacts/anchor_coverage/coverage.csv 与 tables.json，并打印占比与区间。
//
// 用法：
//
//	go run ./cmd/anchorcov [输出目录]
//
// 输出目录默认 artifacts/anchor_coverage。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golayout/internal/anchorcov"
)

var tableFiles = []string{
	"testdata/anchor/t9a.json",
	"testdata/anchor/t9b.json",
	"testdata/anchor/t13a.json",
	"testdata/anchor/t13b.json",
}

func main() {
	outDir := "artifacts/anchor_coverage"
	if len(os.Args) > 1 {
		outDir = os.Args[1]
	}
	if err := run(outDir); err != nil {
		fmt.Fprintln(os.Stderr, "anchorcov:", err)
		os.Exit(1)
	}
}

func run(outDir string) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	reps := make([]anchorcov.TableReport, 0, len(tableFiles))
	for _, f := range tableFiles {
		t, err := anchorcov.LoadTable(f)
		if err != nil {
			return err
		}
		rep, err := anchorcov.Analyze(t)
		if err != nil {
			return err
		}
		reps = append(reps, rep)
	}
	sum := anchorcov.BuildSummary(reps)

	if err := writeCSV(filepath.Join(outDir, "coverage.csv"), reps); err != nil {
		return err
	}
	b, err := anchorcov.MarshalJSON(sum, reps)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "tables.json"), append(b, '\n'), 0o644); err != nil {
		return err
	}
	printSummary(sum, reps)
	return nil
}

func writeCSV(path string, reps []anchorcov.TableReport) error {
	var sb strings.Builder
	sb.WriteString("table,n,element,anchor,containerAxes,D,covered_x,covered_y,kind,reason,contributions,s_count,rho,s_min,s_max,rho_lo,rho_hi,in_interval,err_count,err_rho\n")
	for _, r := range reps {
		for _, c := range r.Covers {
			contrib := strings.Join(c.Contributions, "|")
			if contrib == "" {
				contrib = "-"
			}
			reason := c.Reason
			if reason == "" {
				reason = "-"
			}
			sb.WriteString(fmt.Sprintf(
				"%s,%d,%s,%s,%s,%s,%t,%t,%s,%s,%s,%d,%.4f,%d,%d,%.4f,%.4f,%t,%d,%.4f\n",
				r.ID, r.N, c.Name, c.Anchor, c.ContainerAxes, c.D,
				c.CoveredX, c.CoveredY, c.Kind, reason, contrib,
				r.SCount, r.Rho, r.SMin, r.SMax, r.RhoLo, r.RhoHi,
				r.InInterval, r.ErrCount, r.ErrRho))
		}
	}
	return os.WriteFile(path, []byte(sb.String()), 0o644)
}

func printSummary(sum anchorcov.Summary, reps []anchorcov.TableReport) {
	fmt.Printf("设计带 [2/5, 2/3] = [%.4f, %.4f]\n", sum.BandMin, sum.BandMax)
	for _, r := range reps {
		fmt.Printf("%-5s %s n=%d |S|=%d ρ=%.4f r_dep=%d(rel=%d,ineq=%d) 窗口[%.4f,%.4f](S∈[%d,%d]) 在区间=%v\n",
			r.ID, r.Label, r.N, r.SCount, r.Rho, r.RDep, r.RRelative, r.RIneq,
			r.RhoLo, r.RhoHi, r.SMin, r.SMax, r.InInterval)
	}
	fmt.Printf("越界套数=%d\n", sum.OutOfIntervalCount)
}
