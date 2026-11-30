package damage

import "testing"

// TestReplayFixtures 对四组录像逐个事件核对，锁定每组的标记缺失数。
func TestReplayFixtures(t *testing.T) {
	cases := []struct {
		path           string
		level          int
		missingEvents  int
		missingMarkers int
	}{
		{"testdata/replay_level1.json", 1, 2, 2},
		{"testdata/replay_level2.json", 2, 4, 4},
		{"testdata/replay_level3.json", 3, 3, 5},
		{"testdata/replay_level4.json", 4, 3, 6},
	}
	totalEvents, totalMarkers, totalValues := 0, 0, 0
	for _, c := range cases {
		gs, err := LoadReplay(c.path)
		if err != nil {
			t.Fatalf("读 %s 失败: %v", c.path, err)
		}
		if len(gs) != 1 || gs[0].Level != c.level {
			t.Fatalf("%s 分组不对: %+v", c.path, gs)
		}
		r := VerifyGroup(gs[0])
		if r.MissingEvents != c.missingEvents || r.MissingMarkers != c.missingMarkers {
			t.Fatalf("L%d 期望缺事件 %d/缺标记 %d，实为 %d/%d，明细 %+v",
				c.level, c.missingEvents, c.missingMarkers,
				r.MissingEvents, r.MissingMarkers, r.Rows)
		}
		if r.ValueMismatches != 0 {
			t.Fatalf("L%d 数值之和不应有偏差，实为 %d", c.level, r.ValueMismatches)
		}
		totalEvents += r.MissingEvents
		totalMarkers += r.MissingMarkers
		totalValues += r.ValueMismatches
	}
	if totalEvents != 12 || totalMarkers != 17 || totalValues != 0 {
		t.Fatalf("四组合计应为缺事件12/缺标记17/数值偏差0，实为 %d/%d/%d",
			totalEvents, totalMarkers, totalValues)
	}
}
