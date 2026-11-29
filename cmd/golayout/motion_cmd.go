package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"golayout/internal/motion"
)

// runMotion 跑四套配表的可动区间分析，落 JSON 与文本报告。
func runMotion() error {
	reps, err := motion.RunAll()
	if err != nil {
		return err
	}
	outDir := filepath.Join("artifacts", "motion")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	jsonPath := filepath.Join(outDir, "intervals.json")
	f, err := os.Create(jsonPath)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(reps); err != nil {
		f.Close()
		return err
	}
	f.Close()

	txtPath := filepath.Join(outDir, "intervals.txt")
	tf, err := os.Create(txtPath)
	if err != nil {
		return err
	}
	defer tf.Close()
	for _, rep := range reps {
		fmt.Fprintf(tf, "=== %s  元素=%d 约束=%d 求解残差=%.2e  套级最大宽度误差=%.4fpx ===\n",
			rep.Name, rep.ElementN, rep.ConstraintN, rep.Residual, rep.MaxWidthErr)
		fmt.Fprintln(tf, "元素     轴  解点      区间[lo, hi]            解析宽   实测(负+正)  实测宽  误差px   夹逼约束(lo / hi)")
		for _, r := range rep.Rows {
			// 消除浮点负零，避免打印出 -0.0 干扰阅读。
			solved, width, loV, hiV, errV := r.Solved, r.Width, r.Lo, r.Hi, r.WidthErr
			if math.Abs(solved) < 1e-9 {
				solved = 0
			}
			if math.Abs(width) < 1e-9 {
				width = 0
			}
			if math.Abs(loV) < 1e-9 {
				loV = 0
			}
			if math.Abs(hiV) < 1e-9 {
				hiV = 0
			}
			if math.Abs(errV) < 1e-9 {
				errV = 0
			}
			lo, hi := fmt.Sprintf("%.1f", loV), fmt.Sprintf("%.1f", hiV)
			if math.IsInf(r.Lo, -1) {
				lo = "-∞"
			}
			if math.IsInf(r.Hi, 1) {
				hi = "+∞"
			}
			fmt.Fprintf(tf, "%-6s %s  %8.1f  [%8s,%8s]  %7.1f  %5d+%-5d  %6d  %6.3f  %s / %s\n",
				r.Element, r.Axis, solved, lo, hi, width,
				r.DragNeg, r.DragPos, r.DragW, errV, r.LoName, r.HiName)
			if r.Pinched {
				fmt.Fprintf(tf, "        └─ 算宽了，像素实测被约束夹住: %v\n", r.PinchNames)
			}
		}
		fmt.Fprintf(tf, "零长度区间(方向数=0)的轴: %v\n", rep.ZeroAxes)
		fmt.Fprintln(tf)
	}
	fmt.Printf("写出 %s\n写出 %s\n", jsonPath, txtPath)
	return nil
}
