package textwidth

import "testing"

const fs = 16.0

func TestWidthDependsOnScript(t *testing.T) {
	// 同为 4 个字符，纯中文宽度是纯英文的 2 倍：宽度与字符种类有关。
	latin := Width("abcd", fs)
	cjk := Width("夜夜夜夜", fs)
	if latin != 32 || cjk != 64 {
		t.Fatalf("latin=%v cjk=%v", latin, cjk)
	}
	// 混排比同字符数的纯英文更宽。
	mixed := Width("夜ab夜", fs)
	if mixed <= Width("abcd", fs) {
		t.Fatalf("混排应更宽: mixed=%v", mixed)
	}
}

func TestTruncateByCountOverflows(t *testing.T) {
	// 按字符数截断（保留 8 字符 + 省略号）对纯中文仍超出 128px 预算。
	s := "夜之守护者降临于此"
	got := Width(TruncateByCount(s, 8), fs)
	if got <= 128 {
		t.Fatalf("按字符数截断应溢出: %v", got)
	}
}

func TestTruncateFitsBudget(t *testing.T) {
	cases := []struct {
		s    string
		want int // 期望的截断位置 k
	}{
		{"夜之守护者降临于此", 7},  // 7*16 + 16 = 128
		{"夜幕之守护者Knight", 8},  // 6*16 + 2*8 + 16 = 128
		{"星野Cafe店长Sakura酱", 10}, // 4*16+4*8 + 2*8 + 16 = 128
	}
	for _, c := range cases {
		k, out := Truncate(c.s, 128, fs)
		if k != c.want {
			t.Errorf("%s: k=%d 期望 %d", c.s, k, c.want)
		}
		if w := Width(out, fs); w > 128 {
			t.Errorf("%s: 截断后宽 %v 超预算", c.s, w)
		}
	}
}

func TestTruncateNoOpWhenFits(t *testing.T) {
	s := "DragonSlayer2026" // 16*8 = 128，恰好不截断
	k, out := Truncate(s, 128, fs)
	if k != 16 || out != s {
		t.Fatalf("k=%d out=%q", k, out)
	}
}
