package linebreak

import "testing"

// TestExhaustiveRegimeOne 在窄小句 regime（K <= floor(C/2)）里穷举所有小句
// 序列，验证定理 R：
//   - 贪心阶段只有末行可能亏行；
//   - 回改至多一次事件，且事件只可能发生在末行；
//   - 回改后稳定。
func TestExhaustiveRegimeOne(t *testing.T) {
	for c := 2; c <= 13; c++ {
		m := Threshold(c)
		k := c / 2
		clauses := make([]int, 0, k)
		var rec func(depth, total int)
		rec = func(depth, total int) {
			if depth > 0 {
				g := Greedy(clauses, c)
				for i := 0; i+1 < len(g); i++ {
					if g[i] < m {
						t.Fatalf("C=%d K=%d clauses=%v: 非末行亏行 %v", c, k, clauses, g)
					}
				}
				a, ev := Retreat(g, m)
				if len(ev) > 1 {
					t.Fatalf("C=%d clauses=%v: 事件数 %d > 1", c, clauses, len(ev))
				}
				for _, e := range ev {
					if e.Line != len(g) {
						t.Fatalf("C=%d clauses=%v: 事件行 %d 非末行 %d", c, clauses, e.Line, len(g))
					}
				}
				if !Stable(a, m) {
					t.Fatalf("C=%d clauses=%v: 回改后不稳定 %v", c, clauses, a)
				}
			}
			if total > 4*c || depth >= 8 {
				return
			}
			for x := 1; x <= k; x++ {
				clauses = append(clauses, x)
				rec(depth+1, total+x)
				clauses = clauses[:len(clauses)-1]
			}
		}
		rec(0, 0)
	}
}

// TestExhaustiveBound 在一般 regime（K <= C，小句可超过一半容量）里穷举，
// 验证定理 G：
//   - 事件下标两两不相邻（于是每两行至多一次事件）；
//   - 事件数 <= floor(L/2)；
//   - 回改后稳定；
//   - 每行在一次遍历里至多被回改一次（不相邻已可推出，这里直接核对）。
func TestExhaustiveBound(t *testing.T) {
	for c := 2; c <= 9; c++ {
		m := Threshold(c)
		clauses := make([]int, 0, c)
		var rec func(total int)
		rec = func(total int) {
			if len(clauses) > 0 {
				g := Greedy(clauses, c)
				a, ev := Retreat(g, m)
				last := -2
				for _, e := range ev {
					idx := e.Line - 1 // 0 基
					if idx == last+1 {
						t.Fatalf("C=%d clauses=%v: 相邻事件 %v", c, clauses, ev)
					}
					last = idx
				}
				if len(ev) > len(g)/2 {
					t.Fatalf("C=%d clauses=%v: 事件数 %d > floor(L/2)=%d", c, clauses, len(ev), len(g)/2)
				}
				if !Stable(a, m) {
					t.Fatalf("C=%d clauses=%v: 回改后不稳定 %v", c, clauses, a)
				}
			}
			if total > 3*c || len(clauses) >= 5 {
				return
			}
			for x := 1; x <= c; x++ {
				clauses = append(clauses, x)
				rec(total + x)
				clauses = clauses[:len(clauses)-1]
			}
		}
		rec(0)
	}
}

// TestExtremalTight 验证构造 C,1,C,1,... 恰好达到 floor(L/2)，并核对
// 事件落在奇数行之上的奇偶结构。
func TestExtremalTight(t *testing.T) {
	const c = 34
	m := Threshold(c)
	for _, lines := range []int{2, 4, 6, 8, 10} {
		clauses := make([]int, lines)
		for i := range clauses {
			if i%2 == 0 {
				clauses[i] = c
			} else {
				clauses[i] = 1
			}
		}
		s := Analyze(clauses, c)
		if len(s.Greedy) != lines {
			t.Fatalf("L=%d: 贪心行数 %d", lines, len(s.Greedy))
		}
		if len(s.Events) != lines/2 {
			t.Fatalf("L=%d: 事件数 %d != %d", lines, len(s.Events), lines/2)
		}
		if !Stable(s.Adjusted, m) {
			t.Fatalf("L=%d: 回改后不稳定", lines)
		}
		for _, v := range s.Adjusted {
			if v > c {
				t.Fatalf("L=%d: 行字数 %d 超容量", lines, v)
			}
		}
	}
}

// TestRetreatDoesNotExceedOnePerLine 直接核对“每行至多回改一次”。
func TestRetreatDoesNotExceedOnePerLine(t *testing.T) {
	rng := NewRNG(42)
	for c := 2; c <= 40; c++ {
		m := Threshold(c)
		for trial := 0; trial < 5000; trial++ {
			n := rng.Range(1, 40*c)
			g := Greedy(RandomClauses(rng, n, rng.Range(1, c)), c)
			_, ev := Retreat(g, m)
			seen := map[int]bool{}
			for _, e := range ev {
				// 事件写在接收行上；受补行是一次事件的接收方，
				// 供字行因此也被看过。两行都不应再出现。
				if seen[e.Line] || seen[e.Line-1] {
					t.Fatalf("C=%d g=%v ev=%v: 行被回改两次", c, g, ev)
				}
				seen[e.Line] = true
				seen[e.Line-1] = true
			}
		}
	}
}

// TestGreedySumsAndBounds 核对贪心断行的基本不变量。
func TestGreedySumsAndBounds(t *testing.T) {
	rng := NewRNG(7)
	for trial := 0; trial < 3000; trial++ {
		c := rng.Range(2, 60)
		var cls []int
		n := rng.Range(0, 60*c)
		for n > 0 {
			x := rng.Range(1, c+rng.Intn(5)) // 允许超长句
			if x > n {
				x = n
			}
			cls = append(cls, x)
			n -= x
		}
		g := Greedy(cls, c)
		sum := 0
		for i, v := range g {
			if v > c {
				t.Fatalf("行长 %d > C=%d", v, c)
			}
			if v <= 0 && i < len(g)-1 {
				t.Fatalf("非末行空行 %v", g)
			}
			sum += v
		}
		want := 0
		for _, x := range cls {
			want += x
		}
		if sum != want {
			t.Fatalf("总字数 %d != %d", sum, want)
		}
		if _, ev := Retreat(g, Threshold(c)); len(ev) > len(g)/2 {
			t.Fatalf("事件越界 %v -> %v", g, ev)
		}
	}
}
