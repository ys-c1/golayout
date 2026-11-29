package main

import (
	"fmt"
	"os"
	"text/tabwriter"

	"golayout/internal/segment"
)

// 屏宽域统一取 720..2560；四组断点集的断点数从两处加到五处。
const (
	wMin = 720.0
	wMax = 2560.0
)

type scenario struct {
	name string
	fun  *segment.Function
}

// buildScenarios 构造四组断点集。增点只做分裂，因此初始段数恒为 |B|+1；
// 哪些边界能并、哪些承重，完全由相邻段可容许带决定。
func buildScenarios() ([]scenario, error) {
	b := func(lo, hi float64) segment.Band {
		bd, err := segment.NewBand(lo, hi)
		if err != nil {
			panic(err)
		}
		return bd
	}

	// A：两处断点，三段带首尾交叠，连通分支 1，全量合并后只剩一段。
	a, err := segment.NewFunction(wMin, wMax, b(60, 480), "P1")
	if err != nil {
		return nil, err
	}
	if err := a.Insert(1080, b(60, 320), b(200, 480), "P1", "P2R"); err != nil {
		return nil, err
	}
	if err := a.Insert(1440, b(200, 320), b(200, 480), "P2", "P3"); err != nil {
		return nil, err
	}

	// B：三处断点，中间一条屏障，连通分支 2。
	bld, err := segment.NewFunction(wMin, wMax, b(60, 480), "P1")
	if err != nil {
		return nil, err
	}
	if err := bld.Insert(1080, b(60, 180), b(120, 480), "P1", "P2R"); err != nil {
		return nil, err
	}
	if err := bld.Insert(1440, b(120, 260), b(300, 480), "P2", "P3R"); err != nil {
		return nil, err
	}
	if err := bld.Insert(1920, b(300, 360), b(340, 480), "P3", "P4"); err != nil {
		return nil, err
	}

	// C：四处断点，仍是一条屏障，连通分支 2；可并未并的相邻段更多。
	c, err := segment.NewFunction(wMin, wMax, b(60, 480), "P1")
	if err != nil {
		return nil, err
	}
	if err := c.Insert(1080, b(60, 180), b(120, 480), "P1", "P2R"); err != nil {
		return nil, err
	}
	if err := c.Insert(1440, b(120, 260), b(300, 480), "P2", "P3R"); err != nil {
		return nil, err
	}
	if err := c.Insert(1920, b(300, 360), b(340, 480), "P3", "P4R"); err != nil {
		return nil, err
	}
	if err := c.Insert(2200, b(340, 420), b(400, 480), "P4", "P5"); err != nil {
		return nil, err
	}

	// D：五处断点，两条屏障（中间一条、尾部一条），连通分支 3。
	d, err := segment.NewFunction(wMin, wMax, b(60, 480), "P1")
	if err != nil {
		return nil, err
	}
	if err := d.Insert(1080, b(60, 180), b(120, 480), "P1", "P2R"); err != nil {
		return nil, err
	}
	if err := d.Insert(1440, b(120, 260), b(300, 480), "P2", "P3R"); err != nil {
		return nil, err
	}
	if err := d.Insert(1920, b(300, 360), b(340, 480), "P3", "P4R"); err != nil {
		return nil, err
	}
	if err := d.Insert(2200, b(340, 420), b(400, 480), "P4", "P5R"); err != nil {
		return nil, err
	}
	if err := d.Insert(2400, b(400, 430), b(460, 480), "P5", "P6"); err != nil {
		return nil, err
	}

	out := []scenario{
		{name: "A(断点×2)", fun: a},
		{name: "B(断点×3)", fun: bld},
		{name: "C(断点×4)", fun: c},
		{name: "D(断点×5)", fun: d},
	}
	for _, s := range out {
		for i := range s.fun.Pieces {
			s.fun.Pieces[i].Label = fmt.Sprintf("P%d", i+1)
		}
	}
	return out, nil
}

func runRefactor() error {
	ss, err := buildScenarios()
	if err != nil {
		return err
	}
	snaps := make([]segment.Snapshot, len(ss))
	for i, s := range ss {
		snaps[i] = s.fun.Snapshot(s.name)
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintf(w, "屏宽域: [%.0f, %.0f]，段数区间统一为 [c, n]，c=连通分支数（下界），n=|B|+1（上界）\n\n", wMin, wMax)

	fmt.Fprintln(w, "== 一、四组断点集的段数区间与按断点数归一 ==")
	fmt.Fprintln(w, "断点集\t|B|\tn=|B|+1\tc(下界)\t区间[c,n]\t可合并次数n-c\trho_n=n/|B|\trho_c=c/|B|\t余量/|B|=(n-c)/|B|")
	for _, s := range snaps {
		fmt.Fprintf(w, "%s\t%d\t%d\t%d\t[%d,%d]\t%d\t%.3f\t%.3f\t%.3f\n",
			s.Name, s.K, s.N, s.C, s.Low, s.High, s.MergesIfCoalesce,
			float64(s.N)/float64(s.K), float64(s.C)/float64(s.K),
			float64(s.N-s.C)/float64(s.K))
	}
	w.Flush()

	fmt.Println("\n== 二、相邻段明细（增点后未做任何合并的状态：段数偏多的原因逐条列出）==")
	for _, s := range snaps {
		fmt.Printf("%s: %d 段、%d 条边界\n", s.Name, s.N, len(s.Pairs))
		for _, p := range s.Pairs {
			l, r := p.Left.Band, r2(p)
			if p.LoadBearing {
				fmt.Printf("  (%s,%s) 断点@%.0f 带[%.0f,%.0f]|带[%.0f,%.0f] 承重不可并，空隙=(%.0f,%.0f)\n",
					p.Left.Label, p.Right.Label, p.At, l.Lo, l.Hi, r.Lo, r.Hi, p.GapLo, p.GapHi)
			} else {
				fmt.Printf("  (%s,%s) 断点@%.0f 带[%.0f,%.0f]∩带[%.0f,%.0f]≠∅ 可并未并\n",
					p.Left.Label, p.Right.Label, p.At, l.Lo, l.Hi, r.Lo, r.Hi)
			}
		}
	}

	fmt.Println("\n== 三、全量合并后的不动点（未合并相邻段只剩承重屏障）==")
	for _, s := range ss {
		f := s.fun.Clone()
		merges, barriers := f.Coalesce()
		fmt.Printf("%s: 合并 %d 次 -> 段数 %d = c=%d；留存屏障 %d 条\n",
			s.name, len(merges), f.N(), f.Components(), len(barriers))
		for _, bp := range barriers {
			fmt.Printf("  未合并相邻段断点@%.0f，两侧带空隙=(%.0f,%.0f)\n", bp.At, bp.GapLo, bp.GapHi)
		}
	}

	fmt.Println("\n== 四、组间段数之差按断点数归一（原始 Δm 量纲混杂，须除以 Δ|B|）==")
	fmt.Fprintln(w, "对比\tΔn/Δ|B|\tΔc/Δ|B|")
	for i := 0; i < len(snaps); i++ {
		for j := i + 1; j < len(snaps); j++ {
			dK := snaps[j].K - snaps[i].K
			dn := snaps[j].N - snaps[i].N
			dc := snaps[j].C - snaps[i].C
			fmt.Fprintf(w, "%s→%s\t%d/%d=%.3f\t%d/%d=%.3f\n",
				snaps[i].Name, snaps[j].Name, dn, dK, float64(dn)/float64(dK),
				dc, dK, float64(dc)/float64(dK))
		}
	}
	w.Flush()

	fmt.Println("\n== 五、断点删除演示（在 D 上）：段数只会在合法合并时减一，承重删除被拒后不变 ==")
	d := ss[3].fun.Clone()
	attempts := []float64{2400, 2200, 1920, 1080, 1440}
	for _, at := range attempts {
		m, err := d.Remove(at)
		if err != nil {
			fmt.Printf("删除@%.0f 被拒: %v；段数仍为 %d（下界 c=%d）\n", at, err, d.N(), d.Components())
			continue
		}
		fmt.Printf("删除@%.0f 合法: 合并 (%s,%s)，新带[%.0f,%.0f]；段数 -> %d\n",
			at, m.Left.Label, m.Right.Label, m.Merged.Band.Lo, m.Merged.Band.Hi, d.N())
	}
	fmt.Printf("结束段数 %d，恰为连通分支数 c=%d，无法继续下降\n", d.N(), d.Components())
	return nil
}

func r2(p segment.PairInfo) segment.Band { return p.Right.Band }
