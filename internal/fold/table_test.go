package fold

import (
	"bytes"
	"strings"
	"testing"
)

func sampleRows() []FrameRow {
	rows := []FrameRow{}
	fs, _ := Frames(240, 0.25, 60)
	for _, s := range fs {
		rows = append(rows, CompareRow(240, s.Frame, s.Progress, s.Time, s.Reveal, Pixels(s.Reveal)))
	}
	return rows
}

func TestPredictionsAtAllHeights(t *testing.T) {
	ps, err := PredictionAt([]float64{120, 180, 240, 360}, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	wantPx := []int{30, 45, 60, 90}
	for i, p := range ps {
		if p.ModelPixels != wantPx[i] {
			t.Fatalf("H=%v: 中点模型像素 %d 应为 %d", p.PanelH, p.ModelPixels, wantPx[i])
		}
		if p.Exceed != wantPx[i]-1 {
			t.Fatalf("H=%v: 超出一像素的量 %d 应为 %d", p.PanelH, p.Exceed, wantPx[i]-1)
		}
	}
}

func TestCompareRowFlags(t *testing.T) {
	if r := CompareRow(240, 0, 0, 0, 0, 0); r.Flag || r.Exceed != 0 {
		t.Fatalf("零露出不应标出: %+v", r)
	}
	if r := CompareRow(240, 1, 0.0666667, 0.0167, 14.9333, 15); !r.Flag || r.Exceed != 14 || r.Diff != 0 {
		t.Fatalf("15 像素露出应标记超出一像素 14: %+v", r)
	}
	if r := CompareRow(240, 99, 0.5, 0.125, 60, 60); r.Exceed != 59 || r.Diff != 0 {
		t.Fatalf("中点核对行不对: %+v", r)
	}
}

func TestFrameCSVRoundTrip(t *testing.T) {
	rows := sampleRows()
	var b bytes.Buffer
	if err := WriteFrameCSV(&b, rows); err != nil {
		t.Fatal(err)
	}
	back, err := ReadFrameCSV(strings.NewReader(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != len(rows) {
		t.Fatalf("读回 %d 行，写出 %d 行", len(back), len(rows))
	}
	for i := range rows {
		a, r := rows[i], back[i]
		if a.PanelH != r.PanelH || a.Frame != r.Frame || a.ModelPx != r.ModelPx ||
			a.ActualPx != r.ActualPx || a.Diff != r.Diff || a.Exceed != r.Exceed || a.Flag != r.Flag {
			t.Fatalf("第 %d 行读回不一致: %+v vs %+v", i, a, r)
		}
		if !strings.Contains(b.String(), "revealed") {
			t.Fatalf("表里应有 revealed 标记")
		}
	}
}

func TestFrameCSVRejectsGarbage(t *testing.T) {
	if _, err := ReadFrameCSV(strings.NewReader("a,b\n1,2\n")); err == nil {
		t.Fatalf("错表头应报错")
	}
	if _, err := ReadFrameCSV(strings.NewReader("")); err == nil {
		t.Fatalf("空表应报错")
	}
	bad := strings.Join(frameHeader, ",") + "\n240,1,0.1,0.01,10,10,10,0,9,bogus\n"
	if _, err := ReadFrameCSV(strings.NewReader(bad)); err == nil {
		t.Fatalf("非法标记应报错")
	}
}
