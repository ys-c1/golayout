package hud

// Scenario 是一组实验配置。
type Scenario struct {
	Name   string
	N      int
	Graph  *Graph
	Detail string // n=16 场景附带的说明
}

// Scenarios 构造四组实验。n=16 为手工指定的 HUD 实例：
// 共 16 个元素，直接依赖时间量的种子恰为 5 个。
func Scenarios() ([]Scenario, error) {
	builders := []func() (*Graph, string, error){
		scenario8, scenario16, scenario24, scenario32,
	}
	out := make([]Scenario, 0, len(builders))
	for _, b := range builders {
		g, detail, err := b()
		if err != nil {
			return nil, err
		}
		out = append(out, Scenario{
			Name:   nameOf(len(g.order)),
			N:      len(g.order),
			Graph:  g,
			Detail: detail,
		})
	}
	return out, nil
}

func nameOf(n int) string {
	switch n {
	case 8:
		return "n=8"
	case 16:
		return "n=16（示例）"
	case 24:
		return "n=24"
	default:
		return "n=32"
	}
}

// scenario16：题目指定的示例。树结构（缩进表示包含）：
//
//	Root（一次性，静态）
//	├─ TopBar（一次性，静态）
//	│   ├─ ScoreText（依赖 TimerText）        静态
//	│   ├─ TimerText                         时间量 ①
//	│   └─ CoinIcon                          静态
//	├─ BuffPanel（一次性，时间量）            时间量 ②
//	│   ├─ BuffIcon1                         时间量 ③
//	│   ├─ BuffIcon2                         静态（外溢受害者）
//	│   └─ BuffLabel（依赖 BuffIcon2）        静态（外溢受害者）
//	├─ MinimapPanel（一次性，时间量）         时间量 ④
//	│   ├─ MapCanvas                         静态（外溢受害者）
//	│   └─ MapLabel                          静态（外溢受害者）
//	├─ HintText / HealthBar                  静态
//	└─ QuestPanel（一次性，静态）
//	Crosshair                                 时间量 ⑤（Root 之外的独立节点）
func scenario16() (*Graph, string, error) {
	elems := []Elem{
		{ID: "Root", OneShot: true},
		{ID: "TopBar", Parent: "Root", OneShot: true},
		{ID: "ScoreText", Parent: "TopBar", Deps: []string{"TimerText"}},
		{ID: "TimerText", Parent: "TopBar", TimeDep: true},
		{ID: "CoinIcon", Parent: "TopBar"},
		{ID: "BuffPanel", Parent: "Root", OneShot: true, TimeDep: true},
		{ID: "BuffIcon1", Parent: "BuffPanel", TimeDep: true},
		{ID: "BuffIcon2", Parent: "BuffPanel"},
		{ID: "BuffLabel", Parent: "BuffPanel", Deps: []string{"BuffIcon2"}},
		{ID: "MinimapPanel", Parent: "Root", OneShot: true, TimeDep: true},
		{ID: "MapCanvas", Parent: "MinimapPanel"},
		{ID: "MapLabel", Parent: "MinimapPanel"},
		{ID: "HintText", Parent: "Root"},
		{ID: "HealthBar", Parent: "Root"},
		{ID: "QuestPanel", Parent: "Root", OneShot: true},
		{ID: "Crosshair", TimeDep: true},
	}
	g, err := NewGraph(elems)
	if err != nil {
		return nil, "", err
	}
	detail := "16 个元素；时间量种子 S={TimerText, BuffPanel, BuffIcon1, MinimapPanel, Crosshair} 共 5 个。" +
		"闭包 T 只有 6 个元素，但 BuffPanel、MinimapPanel 两个一次性容器把各自的静态子树" +
		"（BuffIcon2、BuffLabel、MapCanvas、MapLabel）整体标脏，朴素重算外溢 4 个。"
	return g, detail, nil
}

// scenario8：最小一组，3 个时间量种子，外溢 1 个元素（LeafA）。
func scenario8() (*Graph, string, error) {
	elems := []Elem{
		{ID: "Root", OneShot: true},
		{ID: "TopBar", Parent: "Root", OneShot: true},
		{ID: "TimerText", Parent: "TopBar", TimeDep: true},
		{ID: "ScoreText", Parent: "TopBar", Deps: []string{"TimerText"}},
		{ID: "Panel", Parent: "Root", OneShot: true, TimeDep: true},
		{ID: "LeafA", Parent: "Panel"},
		{ID: "HintText", Parent: "Root"},
		{ID: "Crosshair", TimeDep: true},
	}
	g, err := NewGraph(elems)
	return g, "", err
}

// scenario24：24 个元素、8 个时间量种子；三条一次性子树共外溢 6 个静态元素。
func scenario24() (*Graph, string, error) {
	elems := []Elem{
		{ID: "Root", OneShot: true},
		{ID: "TopBar", Parent: "Root", OneShot: true},
		{ID: "TimerText", Parent: "TopBar", TimeDep: true},
		{ID: "ScoreText", Parent: "TopBar", Deps: []string{"TimerText"}},
		{ID: "CoinIcon", Parent: "TopBar"},
		{ID: "BuffPanel", Parent: "Root", OneShot: true, TimeDep: true},
		{ID: "BuffIcon1", Parent: "BuffPanel", TimeDep: true},
		{ID: "BuffIcon2", Parent: "BuffPanel", TimeDep: true},
		{ID: "BuffLabel", Parent: "BuffPanel", Deps: []string{"BuffIcon2"}},
		{ID: "MinimapPanel", Parent: "Root", OneShot: true, TimeDep: true},
		{ID: "MapCanvas", Parent: "MinimapPanel"},
		{ID: "MapLabel", Parent: "MinimapPanel"},
		{ID: "MapCompass", Parent: "MinimapPanel"},
		{ID: "MapScale", Parent: "MinimapPanel"},
		{ID: "QuestPanel", Parent: "Root", OneShot: true, TimeDep: true},
		{ID: "QuestTitle", Parent: "QuestPanel"},
		{ID: "QuestBody", Parent: "QuestPanel"},
		{ID: "HealthBar", Parent: "Root"},
		{ID: "HintText", Parent: "Root"},
		{ID: "MenuButton", Parent: "Root"},
		{ID: "PulseRing", TimeDep: true},
		{ID: "Crosshair", TimeDep: true},
		{ID: "FPSMeter"},
		{ID: "NetLatency"},
	}
	g, err := NewGraph(elems)
	return g, "", err
}

// scenario32：32 个元素、10 个时间量种子；四条一次性子树共外溢 8 个静态元素。
func scenario32() (*Graph, string, error) {
	elems := []Elem{
		{ID: "Root", OneShot: true},
		{ID: "TopBar", Parent: "Root", OneShot: true},
		{ID: "TimerText", Parent: "TopBar", TimeDep: true},
		{ID: "ScoreText", Parent: "TopBar", Deps: []string{"TimerText"}},
		{ID: "CoinIcon", Parent: "TopBar"},
		{ID: "GemIcon", Parent: "TopBar"},
		{ID: "BuffPanel", Parent: "Root", OneShot: true, TimeDep: true},
		{ID: "BuffIcon1", Parent: "BuffPanel", TimeDep: true},
		{ID: "BuffIcon2", Parent: "BuffPanel", TimeDep: true},
		{ID: "BuffLabel", Parent: "BuffPanel", Deps: []string{"BuffIcon2"}},
		{ID: "MinimapPanel", Parent: "Root", OneShot: true, TimeDep: true},
		{ID: "MapCanvas", Parent: "MinimapPanel"},
		{ID: "MapLabel", Parent: "MinimapPanel"},
		{ID: "MapCompass", Parent: "MinimapPanel"},
		{ID: "MapScale", Parent: "MinimapPanel"},
		{ID: "QuestPanel", Parent: "Root", OneShot: true, TimeDep: true},
		{ID: "QuestTitle", Parent: "QuestPanel"},
		{ID: "QuestBody", Parent: "QuestPanel"},
		{ID: "HealthBar", Parent: "Root"},
		{ID: "ManaBar", Parent: "Root"},
		{ID: "HintText", Parent: "Root"},
		{ID: "MenuButton", Parent: "Root"},
		{ID: "ChatPanel", Parent: "Root", OneShot: true, TimeDep: true},
		{ID: "ChatLine1", Parent: "ChatPanel"},
		{ID: "ChatLine2", Parent: "ChatPanel"},
		{ID: "QuestReward", Parent: "Root"},
		{ID: "PulseRing", TimeDep: true},
		{ID: "Crosshair", TimeDep: true},
		{ID: "Speedo", TimeDep: true},
		{ID: "FPSMeter"},
		{ID: "NetLatency"},
		{ID: "FrameTime"},
	}
	g, err := NewGraph(elems)
	return g, "", err
}
