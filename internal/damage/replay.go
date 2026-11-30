package damage

import (
	"encoding/json"
	"os"
)

// ReplayEvent 是录像中一次合并事件的记录：
// Hits 为合并前各条数字，Observed 为录像里合并后实际显示的标记，
// ObservedValue 为实际显示的数值。
type ReplayEvent struct {
	ID            string   `json:"id"`
	Hits          []Hit    `json:"hits"`
	Observed      []Marker `json:"observedMarkers"`
	ObservedValue int      `json:"observedValue"`
}

// ReplayGroup 是一组同一暴击等级（level）的录像事件。
type ReplayGroup struct {
	Level  int           `json:"level"`
	Name   string        `json:"name"`
	Events []ReplayEvent `json:"events"`
}

// MissingRow 是一条经核对发现标记缺失的事件。
//
// Deviation 为缺失偏差：缺几个标记；RelDeviation 为缺失标记占应保留集合的比例。
type MissingRow struct {
	EventID      string   `json:"eventId"`
	Level        int      `json:"level"`
	MergedCount  int      `json:"mergedCount"`
	Expected     []Marker `json:"expected"`
	Observed     []Marker `json:"observed"`
	Missing      []Marker `json:"missing"`
	Deviation    int      `json:"deviation"`
	RelDeviation float64  `json:"relDeviation"`
}

// GroupReport 是一组录像的核对结果。
type GroupReport struct {
	Level           int          `json:"level"`
	Name            string       `json:"name"`
	Events          int          `json:"events"`
	MissingEvents   int          `json:"missingEvents"`
	MissingMarkers  int          `json:"missingMarkers"`
	ValueMismatches int          `json:"valueMismatches"`
	Rows            []MissingRow `json:"rows"`
}

// VerifyGroup 对一组录像逐个事件核对：
// 应保留集合取并集，与录像观测做集合差；同时核对数值之和。
func VerifyGroup(g ReplayGroup) GroupReport {
	r := GroupReport{Level: g.Level, Name: g.Name, Events: len(g.Events)}
	for _, e := range g.Events {
		want := Merge(e.Hits)
		miss := Missing(want.Markers, e.Observed)
		if e.ObservedValue != want.Value {
			r.ValueMismatches++
		}
		if len(miss) == 0 {
			continue
		}
		r.MissingEvents++
		r.MissingMarkers += len(miss)
		rel := 0.0
		if len(want.Markers) > 0 {
			rel = float64(len(miss)) / float64(len(want.Markers))
		}
		r.Rows = append(r.Rows, MissingRow{
			EventID:      e.ID,
			Level:        g.Level,
			MergedCount:  len(e.Hits),
			Expected:     want.Markers,
			Observed:     append([]Marker(nil), e.Observed...),
			Missing:      miss,
			Deviation:    len(miss),
			RelDeviation: rel,
		})
	}
	return r
}

// LoadReplay 从 JSON 文件读取录像分组。
func LoadReplay(path string) ([]ReplayGroup, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var gs []ReplayGroup
	if err := json.Unmarshal(b, &gs); err != nil {
		return nil, err
	}
	return gs, nil
}
