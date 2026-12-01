// Command rebuildsim 输出 HUD 分辨率切换重建的粒度-尖峰-总耗时明细、
// 可行区域与四组元素数的尖峰报告。
//
// 用法：
//
//	go run ./cmd/rebuildsim <输出目录>
//
// 输出：
//   - granularity.csv  四组元素数 × 各粒度的尖峰、总耗时、帧数、掉帧、可行
//   - region.csv       粒度 × 允许掉帧数的可行格点
//   - report.txt       区域边界、四组尖峰与采样摊开、超限明细、总耗时曲线
//
// 采样：输出目录下若有 samples.csv（列 elements,pieces,us），报告用它
// 作为实测采样；否则用固定种子生成 ±6% 的模拟值，并在报告里标明。
package main

import (
	"encoding/csv"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"

	"golayout/internal/rebuild"
)

// 标定（文档第 0 节）：12 元素 HUD 为 240 节点，全量重建 24ms，
// 其中固定开销 F=2ms，单节点 c=275/3us（240 × 275/3 = 22ms，加 F 即 24ms）。
var (
	model = rebuild.CostModel{FixedUs: 2000, PerNodeUs: 275.0 / 3}
	frame = rebuild.Frame{BudgetUs: 16000, MaxDrops: 2}
)

// 四组元素数：12 与 24 是需求给的示例，48、96 用来展示区域随规模塌缩。
var elements = []int{12, 24, 48, 96}

// 每个元素的节点数：12 元素 → 240 节点，其余按同密度线性。
func nodesOf(elements int) int { return elements * 20 }

// 增量重建取 1/8 粒度，与全量对比。
const incP = 0.125

// 粒度扫描：份数 k，对应粒度 1/k。
var pieceCounts = []int{1, 2, 3, 4, 6, 8, 12, 16}

func main() {
	dir := "artifacts/rebuild"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	samples, synthetic, err := loadSamples(filepath.Join(dir, "samples.csv"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if samples == nil {
		samples, synthetic = synthSamples()
	}

	writeGranularity(filepath.Join(dir, "granularity.csv"))
	writeRegion(filepath.Join(dir, "region.csv"))
	if err := writeReport(filepath.Join(dir, "report.txt"), samples, synthetic); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("输出写入", dir)
}

type sampleKey struct {
	elements int
	pieces   int
}

func loadSamples(path string) (map[sampleKey]float64, bool, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = 3
	recs, err := r.ReadAll()
	if err != nil {
		return nil, false, fmt.Errorf("samples.csv: %w", err)
	}
	out := map[sampleKey]float64{}
	for i, rec := range recs {
		if i == 0 {
			continue
		}
		e, err1 := strconv.Atoi(rec[0])
		k, err2 := strconv.Atoi(rec[1])
		us, err3 := strconv.ParseFloat(rec[2], 64)
		if err1 != nil || err2 != nil || err3 != nil {
			return nil, false, fmt.Errorf("samples.csv 第 %d 行非法: %v", i+1, rec)
		}
		out[sampleKey{elements: e, pieces: k}] = us
	}
	return out, false, nil
}

// synthSamples 生成固定种子的模拟采样，相对模型 ±6%。
// 占位数据，报告里会标注；真实采样用 samples.csv 覆盖。
func synthSamples() (map[sampleKey]float64, bool) {
	rng := rand.New(rand.NewSource(20261202))
	out := map[sampleKey]float64{}
	for _, e := range elements {
		N := nodesOf(e)
		for _, k := range []int{1, rebuild.Pieces(incP)} {
			out[sampleKey{elements: e, pieces: k}] = model.Spike(N, k) * (1 + 0.06*(rng.Float64()*2-1))
		}
	}
	return out, true
}

func writeGranularity(path string) {
	f := mustCreate(path)
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"elements", "nodes", "pieces", "p", "piece_nodes", "spike_ms", "total_ms", "frames", "drops", "feasible"})
	for _, e := range elements {
		N := nodesOf(e)
		for _, k := range pieceCounts {
			k = rebuild.Pieces(rebuild.Granularity(k))
			total := model.Total(N, k)
			frames := rebuild.Frames(total, frame)
			w.Write([]string{
				strconv.Itoa(e), strconv.Itoa(N), strconv.Itoa(k),
				fmt.Sprintf("%.6g", rebuild.Granularity(k)),
				strconv.Itoa(rebuild.MaxPieceNodes(N, k)),
				fmt.Sprintf("%.3f", model.Spike(N, k)/1000),
				fmt.Sprintf("%.3f", total/1000),
				strconv.Itoa(frames),
				strconv.Itoa(frames - 1),
				fmt.Sprintf("%v", rebuild.Feasible(model, N, rebuild.Granularity(k), frame)),
			})
		}
	}
}

func writeRegion(path string) {
	f := mustCreate(path)
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"elements", "nodes", "p", "pieces", "max_drops", "feasible"})
	for _, e := range elements {
		N := nodesOf(e)
		for _, k := range pieceCounts {
			for d := 0; d <= frame.MaxDrops+1; d++ {
				fr := frame
				fr.MaxDrops = d
				w.Write([]string{
					strconv.Itoa(e), strconv.Itoa(N),
					fmt.Sprintf("%.6g", rebuild.Granularity(k)),
					strconv.Itoa(k), strconv.Itoa(d),
					fmt.Sprintf("%v", rebuild.Feasible(model, N, rebuild.Granularity(k), fr)),
				})
			}
		}
	}
}

func writeReport(path string, samples map[sampleKey]float64, synthetic bool) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	fmt.Fprintln(f, "HUD 分辨率切换重建尖峰报告")
	fmt.Fprintf(f, "模型：尖峰 spike(k) = F + ceil(N/k)·c，总耗时 total(k) = k·F + N·c\n")
	fmt.Fprintf(f, "      F = %.2fms，c = %.3fus/节点（12 元素 = 240 节点，全量 24ms 反解）\n",
		model.FixedUs/1000, model.PerNodeUs)
	fmt.Fprintf(f, "帧预算 B = %.0fms，掉帧上限 D = %d\n", frame.BudgetUs/1000, frame.MaxDrops)
	if synthetic {
		fmt.Fprintln(f, "采样：未找到 samples.csv，以下「采样」列为固定种子模拟值，仅作占位，不是设备实测。")
	} else {
		fmt.Fprintln(f, "采样：来自 samples.csv。")
	}
	fmt.Fprintln(f)

	fmt.Fprintln(f, "== 1. 可行区域边界 ==")
	fmt.Fprintln(f, "右边界 p = 1/KMin：KMin 是最小份数使尖峰 ≤ 16ms（粒度再粗则尖峰超限）。")
	fmt.Fprintln(f, "左边界 p = 1/KMax：KMax 是最大份数使总耗时 ≤ (D+1)·16ms（粒度再细则固定开销摊太多次）。")
	fmt.Fprintf(f, "区域非空当且仅当 KMin ≤ KMax；本参数下 N ≤ %d 节点（约 %d 元素）。\n\n",
		rebuild.MaxNodes(model, frame), rebuild.MaxNodes(model, frame)/20)
	fmt.Fprintf(f, "%-6s %-6s %-5s %-8s %-8s %-14s %-10s %s\n",
		"元素", "节点", "KMin", "最粗粒度", "KMax", "可行粒度区间", "最细掉帧", "区域")
	for _, e := range elements {
		N := nodesOf(e)
		b := rebuild.BoundaryOf(model, N, frame)
		span, state, drops := "—", "空", "—"
		if b.NonEmpty {
			span = fmt.Sprintf("[%.4f, %.4f]", b.PFine, b.PCoarse)
			state = "非空"
			drops = strconv.Itoa(b.DLower)
		}
		fmt.Fprintf(f, "%-6d %-6d %-5d %-8s %-8d %-14s %-10s %s\n",
			e, N, b.KMin, pstr(b.PCoarse), b.KMax, span, drops, state)
	}
	fmt.Fprintln(f)

	fmt.Fprintln(f, "== 2. 四组元素数尖峰（全量 k=1 与增量 k=8） ==")
	fmt.Fprintf(f, "%-10s %-5s %-5s %-6s %-9s %-9s %-9s %-5s %-5s %s\n",
		"状态", "元素", "节点", "粒度", "模型尖峰", "采样", "偏差", "帧", "掉帧", "判定")
	var peaks []rebuild.Peak
	for _, e := range elements {
		N := nodesOf(e)
		for _, tag := range []struct {
			label string
			p     float64
		}{{"可见全量", 1}, {"增量", incP}} {
			k := rebuild.Pieces(tag.p)
			us, ok := samples[sampleKey{elements: e, pieces: k}]
			if !ok {
				us = math.NaN()
			}
			p := rebuild.PeakFor(tag.label, model, e, N, tag.p, us, frame)
			peaks = append(peaks, p)
			fmt.Fprintf(f, "%-10s %-5d %-5d %-6s %-9s %-9s %-9s %-5d %-5d %s\n",
				p.Case, p.Elements, p.Nodes, pstr(p.P), fmtMs(p.ModelUs), fmtMs(p.SampleUs),
				fmtPct(p.Deviation), p.Frames, p.Drops, overTag(p.Over))
		}
	}
	fmt.Fprintln(f)

	fmt.Fprintln(f, "== 3. 超容限尖峰（单份尖峰 > 16ms） ==")
	nOver := 0
	for _, p := range peaks {
		if p.Over {
			nOver++
			fmt.Fprintln(f, "  "+rebuild.OverLimitLine(p))
		}
	}
	if nOver == 0 {
		fmt.Fprintln(f, "  （无）")
	}
	fmt.Fprintln(f)

	fmt.Fprintln(f, "== 4. 粒度-尖峰-总耗时（12 元素 / 240 节点） ==")
	pts := rebuild.Curve(model, nodesOf(12), []float64{1, 0.5, 1.0 / 3, 0.25, 1.0 / 6, 1.0 / 8, 1.0 / 12, 1.0 / 16}, frame)
	fmt.Fprintf(f, "%-6s %-9s %-9s %-7s %-7s %s\n", "粒度", "尖峰", "总耗时", "帧", "最小掉帧", "尖峰装帧")
	for _, p := range pts {
		fmt.Fprintf(f, "1/%-5d %-9s %-9s %-7d %-7d %v\n",
			p.Pieces, fmtMs(p.SpikeUs), fmtMs(p.TotalUs), p.Frames, p.MinDrops, p.SpikeOK)
	}
	fmt.Fprintln(f, "（尖峰随粒度变细单调下降；总耗时 k·F + N·c 单调上升。可行区间两端的取舍由此而来。）")
	fmt.Fprintln(f)

	fmt.Fprintln(f, "== 5. 左边界：每个允许掉帧数下的最细可行粒度（12 元素） ==")
	fine := rebuild.FineBoundary(model, nodesOf(12), 6, frame)
	fmt.Fprintf(f, "%-8s %s\n", "允许掉帧", "最细粒度")
	for d, p := range fine {
		if p == 0 {
			fmt.Fprintf(f, "%-8d %s\n", d, "不可行")
			continue
		}
		fmt.Fprintf(f, "%-8d %s\n", d, pstr(p))
	}
	fmt.Fprintln(f, "（掉帧上限越宽，总耗时预算越宽，允许的粒度越细；但最粗粒度 1/KMin 不随 d 变。）")
	return nil
}

func pstr(p float64) string {
	if p <= 0 {
		return "—"
	}
	return fmt.Sprintf("1/%d", int(math.Round(1/p)))
}

func fmtMs(us float64) string {
	if math.IsNaN(us) {
		return "—"
	}
	return fmt.Sprintf("%.2fms", us/1000)
}

func fmtPct(x float64) string {
	if math.IsNaN(x) {
		return "—"
	}
	return fmt.Sprintf("%+.2f%%", x*100)
}

func overTag(over bool) string {
	if over {
		return "超限"
	}
	return "未超"
}

func mustCreate(path string) *os.File {
	f, err := os.Create(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	return f
}
