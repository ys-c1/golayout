package anim

import (
	"math"
	"testing"
)

func TestSecondsToFrames(t *testing.T) {
	cases := map[float64]int{0.3: 18, 0.6: 36, 0.9: 54, 1.2: 72}
	for sec, want := range cases {
		if got := SecondsToFrames(sec); got != want {
			t.Errorf("SecondsToFrames(%v) = %d, want %d", sec, got, want)
		}
	}
}

func TestWindowBounds(t *testing.T) {
	// u=0.3（base 占 0.7），R=4.8 → 下界恒为 16 帧；上界 T*N 随动画长度增长。
	r, u, tt := 4.8, 0.3, 0.5
	wantLo := r / u
	for _, n := range []int{18, 36, 54, 72} {
		lo, hi, ok := UsableRange(n, r, u, tt)
		if math.Abs(lo-wantLo) > 1e-12 {
			t.Fatalf("N=%d lo=%v want %v", n, lo, wantLo)
		}
		if math.Abs(hi-tt*float64(n)) > 1e-12 {
			t.Fatalf("N=%d hi=%v want %v", n, hi, tt*float64(n))
		}
		// 上界：18→9、36→18、54→27、72→36；下界恒 16。故 18 帧组不可行，其余可行。
		if n == 18 && ok {
			t.Fatalf("N=18 应无可行窗口，得到 [%v,%v]", lo, hi)
		}
		if n != 18 && !ok {
			t.Fatalf("N=%d 应有可行窗口，得到 [%v,%v]", n, lo, hi)
		}
	}
}

func TestOverlapRule(t *testing.T) {
	// 背靠背：两次补算起始间隔 = 下一段动画长度 N。N < W 即重叠。
	ov, rem := Overlap(18, 18, 0, 20, 4.8, EvenSliced) // 间隔 18 < 20
	if !ov {
		t.Fatal("间隔 18 < 窗口 20 应判重叠")
	}
	// 均匀切片：18 帧内已消化 18*(4.8/20)=4.32，剩 0.48 帧工作量。
	if math.Abs(rem-0.48) > 1e-9 {
		t.Fatalf("重叠剩余工作量=%v, want 0.48", rem)
	}
	if ov, _ := Overlap(36, 36, 0, 20, 4.8, EvenSliced); ov {
		t.Fatal("间隔 36 >= 窗口 20 不应重叠")
	}
	// FrontLoaded：18 帧足以消化 R=4.8，虽按口径判重叠但无剩余工作量。
	ov, rem = Overlap(18, 18, 0, 20, 4.8, FrontLoaded)
	if !ov || rem != 0 {
		t.Fatalf("FrontLoaded 重叠应无剩余，得到 ov=%v rem=%v", ov, rem)
	}
}

func TestRunJankPolicies(t *testing.T) {
	// W=16 时均匀切片每帧补算 4.8/16=0.3，加 base=0.7 恰好 1.0，不卡。
	ev := BackToBack(72, 0, 3)
	es := Run(ev, 4.8, 16, 0.7, EvenSliced)
	if es.JankFrames != 0 {
		t.Fatalf("均匀切片恰好打满预算不应卡顿，得到 %d 帧", es.JankFrames)
	}
	// 朴素压栈：头 5 帧（ceil(4.8)）每帧 1.0 补算 + 0.7 base = 1.7，必卡。
	fl := Run(ev, 4.8, 16, 0.7, FrontLoaded)
	if fl.JankFrames == 0 {
		t.Fatal("朴素压栈应产生卡顿")
	}
}

func TestRunOverlapCount(t *testing.T) {
	// 窗口超过动画长度时，4 段背靠背产生 3 次重叠。
	ev := BackToBack(18, 0, 4)
	res := Run(ev, 4.8, 24, 0.0, EvenSliced)
	if res.OverlapCount != 3 {
		t.Fatalf("应产生 3 次重叠，得到 %d", res.OverlapCount)
	}
	if res.OverlapFrames <= 0 {
		t.Fatal("重叠帧应 > 0")
	}
}
