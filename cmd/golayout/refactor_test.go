package main

import (
	"errors"
	"testing"

	"golayout/internal/segment"
)

func TestScenarioSnapshots(t *testing.T) {
	ss, err := buildScenarios()
	if err != nil {
		t.Fatal(err)
	}
	// name -> {断点数, 段数上界 n, 下界 c, 承重屏障数, 可并未并边数}
	want := []struct {
		k, n, c, barriers, mergeable int
	}{
		{2, 3, 1, 0, 2},
		{3, 4, 2, 1, 2},
		{4, 5, 2, 1, 3},
		{5, 6, 3, 2, 3},
	}
	for i, s := range ss {
		snap := s.fun.Snapshot(s.name)
		w := want[i]
		if snap.K != w.k || snap.N != w.n || snap.C != w.c {
			t.Fatalf("%s 期望 K=%d n=%d c=%d，实得 K=%d n=%d c=%d",
				s.name, w.k, w.n, w.c, snap.K, snap.N, snap.C)
		}
		if snap.Low != w.c || snap.High != w.n {
			t.Fatalf("%s 区间应为 [%d,%d]，实得 [%d,%d]", s.name, w.c, w.n, snap.Low, snap.High)
		}
		var b, m int
		for _, p := range snap.Pairs {
			if p.LoadBearing {
				b++
			} else {
				m++
			}
		}
		if b != w.barriers || m != w.mergeable {
			t.Fatalf("%s 期望屏障 %d 可并边 %d，实得 %d/%d", s.name, w.barriers, w.mergeable, b, m)
		}
		// 全量合并不动点 = c。
		f := s.fun.Clone()
		merges, barriers := f.Coalesce()
		if len(merges) != w.mergeable || len(barriers) != w.barriers || f.N() != w.c {
			t.Fatalf("%s 全量合并后期望 merges=%d barriers=%d N=%d，实得 %d/%d/%d",
				s.name, w.mergeable, w.barriers, w.c, len(merges), len(barriers), f.N())
		}
	}
}

func TestDeleteSequenceOnD(t *testing.T) {
	ss, err := buildScenarios()
	if err != nil {
		t.Fatal(err)
	}
	d := ss[3].fun.Clone()
	// 2400 是承重边（带 [400,430] 与 [460,480]，空隙 (430,460)），删除被拒且段数不变。
	before := d.N()
	if _, err := d.Remove(2400); !errors.Is(err, segment.ErrLoadBearing) {
		t.Fatalf("2400 应承重拒绝，得 %v", err)
	}
	if d.N() != before {
		t.Fatalf("承重拒绝后段数不得变化: %d -> %d", before, d.N())
	}
	// 2200 合法合并（[340,420]∩[400,430]），段数减一。
	if _, err := d.Remove(2200); err != nil {
		t.Fatalf("2200 应合法: %v", err)
	}
	// 1920 合法合并（[300,360]∩并后带 [340,430]）。
	if _, err := d.Remove(1920); err != nil {
		t.Fatalf("1920 应合法: %v", err)
	}
	// 1080 合法合并。
	if _, err := d.Remove(1080); err != nil {
		t.Fatalf("1080 应合法: %v", err)
	}
	// 1440 是最后屏障（[60,260] 与 [300,430] 不交），拒绝；段数停在下界。
	if _, err := d.Remove(1440); !errors.Is(err, segment.ErrLoadBearing) {
		t.Fatalf("1440 最终应承重拒绝，得 %v", err)
	}
	if d.N() != d.Components() || d.Components() != 3 {
		t.Fatalf("结束段数应停在下界 c=3，实得 N=%d c=%d", d.N(), d.Components())
	}
}
