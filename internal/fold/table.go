package fold

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
)

// 像素测量口径：按像素中心落在连续露条 [c, c+R) 内计数，
// 四舍五入到整数像素。
func Pixels(continuous float64) int {
	return int(math.Round(continuous))
}

// Prediction 是一组面板高度在某一进度上的核对行（模型值）。
type Prediction struct {
	PanelH      float64
	Progress    float64
	Continuous  float64 // 连续模型 H·p·(1-p)
	ModelPixels int     // 取整后的模型像素
	Exceed      int     // 超出 1 像素的量；≤0 记为 0
}

// PredictionAt 生成全部高度的同一进度核对行。
func PredictionAt(heights []float64, p float64) ([]Prediction, error) {
	out := make([]Prediction, 0, len(heights))
	for _, h := range heights {
		d, err := Reveal(h, p)
		if err != nil {
			return nil, err
		}
		pix := Pixels(d)
		ex := pix - 1
		if ex < 0 {
			ex = 0
		}
		out = append(out, Prediction{PanelH: h, Progress: p, Continuous: d, ModelPixels: pix, Exceed: ex})
	}
	return out, nil
}

// FrameRow 是录屏逐帧核对的一行。
type FrameRow struct {
	PanelH     float64
	Frame      int
	Progress   float64
	Time       float64
	Continuous float64
	ModelPx    int
	ActualPx   int
	Diff       int // 实际 - 模型（像素）
	Exceed     int // 实际超出 1 像素的量
	Flag       bool
}

// CompareRow 用模型预测与实际像素构造一行核对结果。
func CompareRow(panelH float64, frame int, progress, t, continuous float64, actualPx int) FrameRow {
	modelPx := Pixels(continuous)
	ex := actualPx - 1
	if ex < 0 {
		ex = 0
	}
	return FrameRow{
		PanelH: panelH, Frame: frame, Progress: progress, Time: t,
		Continuous: continuous, ModelPx: modelPx, ActualPx: actualPx,
		Diff: actualPx - modelPx, Exceed: ex, Flag: actualPx > 1,
	}
}

var frameHeader = []string{
	"panel_h", "frame", "progress", "time_s",
	"continuous_reveal_px", "model_reveal_px", "measured_reveal_px",
	"diff_px", "exceed_1px", "flag",
}

// WriteFrameCSV 写出逐帧核对表。
func WriteFrameCSV(w io.Writer, rows []FrameRow) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(frameHeader); err != nil {
		return err
	}
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }
	for _, r := range rows {
		rec := []string{
			f(r.PanelH), strconv.Itoa(r.Frame), f(r.Progress), f(r.Time),
			f(r.Continuous), strconv.Itoa(r.ModelPx), strconv.Itoa(r.ActualPx),
			strconv.Itoa(r.Diff), strconv.Itoa(r.Exceed), "ok",
		}
		if r.Flag {
			rec[len(rec)-1] = "revealed"
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// ReadFrameCSV 读回逐帧核对表。只接受数字列与 ok/revealed 标记。
func ReadFrameCSV(r io.Reader) ([]FrameRow, error) {
	cr := csv.NewReader(r)
	recs, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(recs) < 2 {
		return nil, errors.New("核对表为空")
	}
	for i, h := range frameHeader {
		if recs[0][i] != h {
			return nil, fmt.Errorf("表头第 %d 列 %q 应为 %q", i, recs[0][i], h)
		}
	}
	out := make([]FrameRow, 0, len(recs)-1)
	for n, rec := range recs[1:] {
		if len(rec) != len(frameHeader) {
			return nil, fmt.Errorf("第 %d 行列数 %d", n+2, len(rec))
		}
		panelH, err := strconv.ParseFloat(rec[0], 64)
		if err != nil {
			return nil, fmt.Errorf("第 %d 行 panel_h: %w", n+2, err)
		}
		frame, err := strconv.Atoi(rec[1])
		if err != nil {
			return nil, fmt.Errorf("第 %d 行 frame: %w", n+2, err)
		}
		progress, err := strconv.ParseFloat(rec[2], 64)
		if err != nil {
			return nil, fmt.Errorf("第 %d 行 progress: %w", n+2, err)
		}
		t, err := strconv.ParseFloat(rec[3], 64)
		if err != nil {
			return nil, fmt.Errorf("第 %d 行 time_s: %w", n+2, err)
		}
		var ints [4]int
		for i := range ints {
			v, err := strconv.Atoi(rec[5+i])
			if err != nil {
				return nil, fmt.Errorf("第 %d 行第 %d 列: %w", n+2, 6+i, err)
			}
			ints[i] = v
		}
		if rec[9] != "ok" && rec[9] != "revealed" {
			return nil, fmt.Errorf("第 %d 行 flag=%q 不认识", n+2, rec[9])
		}
		out = append(out, FrameRow{
			PanelH: panelH, Frame: frame, Progress: progress, Time: t,
			Continuous: panelH * progress * (1 - progress),
			ModelPx:    ints[0], ActualPx: ints[1], Diff: ints[2], Exceed: ints[3],
			Flag: rec[9] == "revealed",
		})
	}
	return out, nil
}
