package linebreak

// RNG 是一个确定性 xorshift 生成器，保证语料可复现，不依赖 math/rand 的版本差异。
type RNG struct{ state uint64 }

// NewRNG 建生成器；种子为 0 时替换成固定非零值。
func NewRNG(seed uint64) *RNG {
	if seed == 0 {
		seed = 0x9e3779b97f4a7c15
	}
	return &RNG{state: seed}
}

// Uint64 返回下一个 64 位随机数。
func (r *RNG) Uint64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

// Intn 返回 [0,n) 上的均匀整数。
func (r *RNG) Intn(n int) int {
	if n <= 0 {
		return 0
	}
	return int(r.Uint64() % uint64(n))
}

// Range 返回 [lo,hi] 上的均匀整数。
func (r *RNG) Range(lo, hi int) int {
	if hi < lo {
		return lo
	}
	return lo + r.Intn(hi-lo+1)
}

// RandomClauses 把 n 个整字切成若干小句，每句长度在 1..maxClause 上均匀。
func RandomClauses(r *RNG, n, maxClause int) []int {
	if n <= 0 {
		return nil
	}
	if maxClause < 1 {
		maxClause = 1
	}
	out := make([]int, 0, n)
	for n > 0 {
		hi := maxClause
		if hi > n {
			hi = n
		}
		x := r.Range(1, hi)
		out = append(out, x)
		n -= x
	}
	return out
}

// Sample 是一次断行的完整记录。
type Sample struct {
	N        int     // 句子总字数
	Clauses  []int   // 小句长度
	Greedy   []int   // 贪心断行后的各行字数
	Adjusted []int   // 回改后的各行字数
	Events   []Event // 回改事件，自右向左
}

// Analyze 对一组小句做贪心断行与回改。
func Analyze(clauses []int, capacity int) Sample {
	sum := 0
	for _, x := range clauses {
		sum += x
	}
	g := Greedy(clauses, capacity)
	a, ev := Retreat(g, Threshold(capacity))
	return Sample{
		N:        sum,
		Clauses:  append([]int(nil), clauses...),
		Greedy:   g,
		Adjusted: a,
		Events:   ev,
	}
}

// Moved 返回回改中移动的整字总数。
func (s Sample) Moved() int {
	t := 0
	for _, e := range s.Events {
		t += e.Moved
	}
	return t
}

// GroupMeasure 是一组句子的统计。
type GroupMeasure struct {
	Samples    int
	MeanEvents float64 // 每句平均回改事件
	MeanMoved  float64 // 每句平均回退整字数
	MeanLines  float64
	MeanBound  float64 // 每句 floor(L/2) 的平均
	MaxEvents  int     // 单句最多回改事件
	MaxRatio   float64 // 单句事件数 / floor(L/2) 的最大值
	Best       Sample  // 达到 MaxRatio 的样本（并列取行数更少者）
	BestBound  int     // Best 的 floor(L/2)
	LastDefic  float64 // 末行亏行的比例
	Reach      float64 // 事件数正好等于 floor(L/2)（且 >0）的样本比例
	ReachBest  Sample  // 达界且 ⌊L/2⌋ 最大的样本
	ReachBound int
}

func (g *GroupMeasure) add(s Sample, capacity int) {
	L := len(s.Greedy)
	bound := L / 2
	ev := len(s.Events)
	g.MeanEvents += float64(ev)
	g.MeanMoved += float64(s.Moved())
	g.MeanLines += float64(L)
	g.MeanBound += float64(bound)
	if s.Greedy[L-1] < Threshold(capacity) {
		g.LastDefic++
	}
	if ev > g.MaxEvents {
		g.MaxEvents = ev
	}
	ratio := 0.0
	if bound > 0 {
		ratio = float64(ev) / float64(bound)
	} else if ev > 0 {
		ratio = 1
	}
	if ratio > g.MaxRatio || (ratio == g.MaxRatio && len(s.Greedy) < len(g.Best.Greedy)) {
		g.MaxRatio = ratio
		g.Best = s
		g.BestBound = bound
	}
	if bound > 0 && ev == bound {
		g.Reach++
		if bound > g.ReachBound {
			g.ReachBound = bound
			g.ReachBest = s
		}
	}
}

func (g *GroupMeasure) finish() {
	k := float64(g.Samples)
	if k == 0 {
		return
	}
	g.MeanEvents /= k
	g.MeanMoved /= k
	g.MeanLines /= k
	g.MeanBound /= k
	g.LastDefic /= k
	g.Reach /= k
}

// MeasureFixed 用固定句长 n 采样 samples 条句子。
func MeasureFixed(cfg Config, n, samples int, seed uint64) GroupMeasure {
	rng := NewRNG(seed)
	c := Capacity(cfg.ScreenWidth, cfg.WidthRatio, cfg.FontSize)
	var g GroupMeasure
	g.Samples = samples
	for i := 0; i < samples; i++ {
		g.add(Analyze(RandomClauses(rng, n, cfg.MaxClause), c), c)
	}
	g.finish()
	return g
}

// MeasureRange 用 [lo,hi] 上均匀的句长采样 samples 条句子。
func MeasureRange(cfg Config, lo, hi, samples int, seed uint64) GroupMeasure {
	rng := NewRNG(seed)
	c := Capacity(cfg.ScreenWidth, cfg.WidthRatio, cfg.FontSize)
	var g GroupMeasure
	g.Samples = samples
	for i := 0; i < samples; i++ {
		g.add(Analyze(RandomClauses(rng, rng.Range(lo, hi), cfg.MaxClause), c), c)
	}
	g.finish()
	return g
}

// Tight 构造恰好达到紧界 floor(L/2) 的句子：形如 C,s1,C,s2,...,C,sk，
// 每段长块占满一行，随后的短块（1..m-1）自成一行并从左侧长块取字。
// 返回小句长度与断行记录；若该句长下不存在这样的分解则第二返回值为 false。
func Tight(n, capacity int) (Sample, bool) {
	m := Threshold(capacity)
	if capacity <= 0 || m <= 1 {
		return Sample{}, false
	}
	// 找 k 使 n = k*C + R，k <= R <= k*(m-1)：k 段长块与 k 段短块，共 2k 行。
	maxK := n / (capacity + 1)
	for k := maxK; k >= 1; k-- {
		r := n - k*capacity
		lo, hi := k, k*(m-1)
		if r < lo || r > hi {
			continue
		}
		// 把 r 拆成 k 个 [1,m-1] 的整数。
		parts := make([]int, k)
		for i := range parts {
			parts[i] = 1
		}
		rest := r - k
		for i := 0; i < k && rest > 0; i++ {
			add := m - 1 - 1 // 每段还能加多少
			if add > rest {
				add = rest
			}
			parts[i] += add
			rest -= add
		}
		if rest != 0 {
			continue
		}
		clauses := make([]int, 0, 2*k)
		for i := 0; i < k; i++ {
			clauses = append(clauses, capacity, parts[i])
		}
		s := Analyze(clauses, capacity)
		return s, true
	}
	return Sample{}, false
}
