package bind

// Spec 描述一次改名实验。
type Spec struct {
	Renamed  string // 被改名的规范字段
	OldName  string // 客户端仍在使用的旧名
	NewName  string // 上游改用的新名
	Frames   int    // 总帧数
	RenameAt int    // 改名生效帧（该帧起旧名不再投递）
	Seed     int    // 变值字段的初值
}

// NewHUD 构造一个 10 元素的游戏 HUD：7 个直连 + 3 个派生。
//
// 规范字段：hp / hp_max / mp / mp_max / score / shield。
// hp_max 在帧间保持常量（上限不变），用来证明“判定停更靠的是匹配事件而不是值变化”。
func NewHUD() []Element {
	ratio := func(v []float64) float64 { return v[0] / v[1] }
	sum := func(v []float64) float64 { return v[0] + v[1] }
	diff := func(v []float64) float64 { return v[1] - v[0] }

	return []Element{
		// —— 直连元素 ——
		NewDirect("血条", "hp", "hp"),
		NewDirect("血量数字", "hp", "hp"),
		NewDirect("血量上限", "hp_max", "hp_max"),
		NewDirect("蓝条", "mp", "mp"),
		NewDirect("蓝量数字", "mp", "mp"),
		NewDirect("分数", "score", "score"),
		NewDirect("护盾条", "shield", "shield"),
		// —— 派生元素 ——
		NewDerived("血量百分比", []string{"hp", "hp_max"}, []string{"hp", "hp_max"}, ratio),
		NewDerived("有效生命", []string{"hp", "shield"}, []string{"hp", "shield"}, sum),
		NewDerived("蓝量缺口", []string{"mp", "mp_max"}, []string{"mp", "mp_max"}, diff),
	}
}

// truthFor 生成第 frame 帧的上游真值（按规范字段名）。
// 除 hp_max 为常量外，其余字段每帧 +1，保证“停住”可被肉眼区分。
func truthFor(s Spec, frame int) Frame {
	b := float64(s.Seed + frame)
	return Frame{
		"hp":     b,
		"hp_max": 100, // 常量：上限不随帧变化
		"mp":     b + 10,
		"mp_max": b + 40,
		"score":  b + 100,
		"shield": b + 200,
	}
}

// deliverFor 按改名状态生成客户端实际收到的投递记录（按读取名）。
func deliverFor(s Spec, frame int, truth Frame) Frame {
	out := Frame{}
	for k, v := range truth {
		if frame >= s.RenameAt && k == s.Renamed {
			out[s.NewName] = v // 改名后：只投新名，旧名缺席
			continue
		}
		out[k] = v
	}
	return out
}

// Result 是单个元素的逐帧实测结果。
type Result struct {
	El         Element
	Updates    int
	Stalls     int
	StallFrame int
	Held       []float64
	HeldSame   bool // 停住期间显示值是否逐帧相等
	MaxGap     float64
	FinalValue float64
}

// Run 跑一次改名实验，返回每个元素的实测结果。
func Run(els []Element, s Spec) []Result {
	d := NewDataSource()
	// 元素显示值初始为 0，先喂一帧让它们拿到改名前的真实值。
	for f := 0; f < s.Frames; f++ {
		truth := truthFor(s, f)
		d.Publish(deliverFor(s, f, truth), truth)
		for _, e := range els {
			e.Tick(f, d)
		}
	}
	res := make([]Result, len(els))
	for i, e := range els {
		res[i] = Result{
			El:         e,
			Updates:    e.Updates(),
			Stalls:     e.Stalls(),
			StallFrame: e.StallFrame(),
			Held:       e.Held(),
			HeldSame:   allEqual(e.Held()),
			MaxGap:     e.MaxGap(),
			FinalValue: e.Current(),
		}
	}
	return res
}

// ExpectedStalls 是理论停帧数：改名生效帧（含）之后的所有帧。
func ExpectedStalls(s Spec) int {
	if s.Frames <= s.RenameAt {
		return 0
	}
	return s.Frames - s.RenameAt
}

func allEqual(xs []float64) bool {
	for i := 1; i < len(xs); i++ {
		if xs[i] != xs[0] {
			return false
		}
	}
	return true
}
