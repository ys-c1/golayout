package linebreak

// nextFill 是填字量马尔可夫链的一步：当前行已有 a 字，来一个小句 x，
// 能放下就变成 a+x，放不下就换行、新行从 x 起。
func nextFill(a, x, capacity int) int {
	if a+x <= capacity {
		return a + x
	}
	return x
}

// StationaryFill 返回小句长度在 1..K 上均匀时填字量的平稳分布（从均匀
// 初值幂迭代）。
func StationaryFill(capacity, maxClause int) []float64 {
	if capacity <= 0 {
		return nil
	}
	if maxClause <= 0 || maxClause > capacity {
		maxClause = capacity
	}
	pi := make([]float64, capacity)
	next := make([]float64, capacity)
	for i := range pi {
		pi[i] = 1 / float64(capacity)
	}
	invK := 1 / float64(maxClause)
	for it := 0; it < 100000; it++ {
		for i := range next {
			next[i] = 0
		}
		for a := 1; a <= capacity; a++ {
			pa := pi[a-1]
			if pa == 0 {
				continue
			}
			for x := 1; x <= maxClause; x++ {
				next[nextFill(a, x, capacity)-1] += pa * invK
			}
		}
		delta := 0.0
		for i := range pi {
			if d := abs(next[i] - pi[i]); d > delta {
				delta = d
			}
		}
		copy(pi, next)
		if delta < 1e-14 {
			break
		}
	}
	return pi
}

// SmoothDeficiency 是平稳模型下“行内亏行”概率的闭式近似 C/(2C+K)。
// 它在 C 上严格递增，因而随字号递减；由于 m=ceil(C/2) 的奇偶锯齿，
// 精确的链式概率只在台阶内大致递增，闭式只用于趋势判断。
func SmoothDeficiency(capacity, maxClause int) float64 {
	if capacity <= 0 {
		return 0
	}
	return float64(capacity) / (2*float64(capacity) + float64(maxClause))
}

// ChainDeficiency 是链式平稳分布下填字量小于阈值的概率（精确值）。
func ChainDeficiency(capacity, maxClause int) float64 {
	pi := StationaryFill(capacity, maxClause)
	m := Threshold(capacity)
	q := 0.0
	for a := 1; a < m && a-1 < len(pi); a++ {
		q += pi[a-1]
	}
	return q
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
