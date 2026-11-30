// minimapbench 跑兼容性矩阵：四台机型各一次拖动，输出缺失字段、偏移与核对值。
//
//	go run ./cmd/minimapbench            # 人读表格
//	go run ./cmd/minimapbench -json      # 机读 JSON
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"golayout/internal/minimap"
)

type row struct {
	Device       string    `json:"device"`
	KeyFields    int       `json:"key_fields"`
	TerrainField int       `json:"terrain_fields"`
	MarkerField  int       `json:"marker_fields"`
	Missing      []string  `json:"missing_fields"`
	TerrainOK    bool      `json:"terrain_refreshed"`
	MarkerStuck  bool      `json:"marker_stuck"`
	PredictedPx  float64   `json:"predicted_offset_px"`
	MeasuredPx   float64   `json:"measured_offset_px"`
	DeviationPx  float64   `json:"deviation_px"`
	OffsetCells  float64   `json:"offset_cells"`
	StuckMarker  int       `json:"stuck_marker"`
	LastUpdate   int       `json:"last_marker_update_frame"`
	TerrainGot   int64     `json:"terrain_got"`
	TerrainWant  int64     `json:"terrain_want"`
	PerMarkerPx  []float64 `json:"per_marker_px"`
	FixedOffset  float64   `json:"fixed_offset_px"`
	FixedStuck   bool      `json:"fixed_marker_stuck"`
}

func main() {
	asJSON := flag.Bool("json", false, "输出 JSON")
	flag.Parse()

	var rows []row
	for _, d := range minimap.Matrix() {
		st := minimap.Measure(d)
		tr, mk, tot := d.Counts()
		miss := make([]string, len(st.Missing))
		for i, f := range st.Missing {
			miss[i] = f.String()
		}
		per := make([]float64, minimap.MarkerCount)
		for i, v := range st.PerMarker {
			per[i] = round2(v)
		}
		fixedDev := d
		fixedDev.Present = minimap.RequiredFields()
		fst := minimap.Measure(fixedDev)

		rows = append(rows, row{
			Device: d.Name, KeyFields: tot, TerrainField: tr, MarkerField: mk,
			Missing: miss, TerrainOK: st.TerrainOK, MarkerStuck: st.MarkerStuck,
			PredictedPx: round2(st.PredictedPx), MeasuredPx: round2(st.MeasuredPx),
			DeviationPx: round2(st.DeviationPx), OffsetCells: round3(st.OffsetCells),
			StuckMarker: st.StuckMarker, LastUpdate: st.LastUpdate,
			TerrainGot: st.TerrainGot, TerrainWant: st.TerrainWant,
			PerMarkerPx: per,
			FixedOffset: round2(fst.MeasuredPx),
			FixedStuck:  fst.MarkerStuck,
		})
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(map[string]any{
			"required_fields": fieldList(minimap.RequiredFields()),
			"terrain_fields":  fieldList(minimap.TerrainDeps()),
			"marker_fields":   fieldList(minimap.MarkerDeps()),
			"rows":            rows,
		}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	fmt.Printf("必需字段 %d 个：%v\n", len(minimap.RequiredFields()), fieldList(minimap.RequiredFields()))
	fmt.Printf("  地形 %d + 标记 %d\n\n", len(minimap.TerrainDeps()), len(minimap.MarkerDeps()))
	fmt.Printf("%-12s %5s %10s %8s %7s %9s %8s %8s %10s %8s %s\n",
		"机型", "键字段", "缺失字段", "地形刷新", "标记停", "预测px", "实测px", "偏差px", "格数", "修复后px", "最大偏移标记")
	for _, r := range rows {
		miss := "-"
		if len(r.Missing) > 0 {
			miss = ""
			for i, m := range r.Missing {
				if i > 0 {
					miss += ","
				}
				miss += m
			}
		}
		fmt.Printf("%-12s %5d %10s %8v %7v %9.2f %8.2f %8.2f %10.3f %8.2f #%d\n",
			r.Device, r.KeyFields, miss, r.TerrainOK, r.MarkerStuck,
			r.PredictedPx, r.MeasuredPx, r.DeviationPx, r.OffsetCells,
			r.FixedOffset, r.StuckMarker)
	}
}

func fieldList(fs []minimap.Field) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.String()
	}
	return out
}

func round2(v float64) float64 { return float64(int(v*100+0.5)) / 100 }
func round3(v float64) float64 { return float64(int(v*1000+0.5)) / 1000 }
