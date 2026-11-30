package anchorcov

import (
	"encoding/json"
	"fmt"
	"os"
)

// LoadTable 从 JSON 文件读一套配表。
func LoadTable(path string) (Table, error) {
	var t Table
	b, err := os.ReadFile(path)
	if err != nil {
		return t, err
	}
	if err := json.Unmarshal(b, &t); err != nil {
		return t, fmt.Errorf("解析 %s 失败: %w", path, err)
	}
	if len(t.Elements) == 0 {
		return t, fmt.Errorf("%s: 配表为空", path)
	}
	return t, nil
}

// BuildSummary 汇总多套分析结果。
func BuildSummary(reps []TableReport) Summary {
	sum := Summary{BandMin: BandRhoMin, BandMax: BandRhoMax}
	for _, r := range reps {
		if !r.InInterval {
			sum.OutOfIntervalCount++
		}
		sum.Tables = append(sum.Tables, TableStat{
			Table: r.ID, Label: r.Label, N: r.N, SCount: r.SCount,
			Rho: r.Rho, RDep: r.RDep, RRelative: r.RRelative, RIneq: r.RIneq,
			InInterval: r.InInterval, ErrCount: r.ErrCount, ErrRho: r.ErrRho,
			SMin: r.SMin, SMax: r.SMax, RhoLo: r.RhoLo, RhoHi: r.RhoHi,
		})
	}
	sum.AnyOutOfInterval = sum.OutOfIntervalCount > 0
	return sum
}

// MarshalJSON 把分析结果按教材使用的文件结构序列化。
func MarshalJSON(sum Summary, reps []TableReport) ([]byte, error) {
	out := struct {
		Summary Summary       `json:"summary"`
		Tables  []TableReport `json:"tables"`
	}{Summary: sum, Tables: reps}
	return json.MarshalIndent(out, "", "  ")
}
