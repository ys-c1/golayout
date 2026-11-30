// Package anchorcov 按“锚点组合是否覆盖元素的位置轴”逐元素判定 HUD 元素
// 是跟着容器走（C 类）还是必须单独写约束（S 类），并统计单独约束占比 ρ 与
// 可用区间。
//
// 判定是纯结构判定：只读配表声明的规则类型与引用名，不求解任何坐标，也不
// 读元素尺寸与容器宽高的数值。TestCoverageIndependentOfGeometry 用两组极
// 不同的尺寸/屏宽跑同一套规则，分类名单逐元素不变。
package anchorcov

// Container 是容器几何。分类器只校验其字段是否给出，不读数值。
type Container struct {
	W  float64 `json:"W"`
	H  float64 `json:"H"`
	Gx float64 `json:"gx"`
	Gy float64 `json:"gy"`
}

// Rule 是元素在一条位置轴上的布局规则。
//
// Type 取值：
//   - "container"：该轴由锚点组合贴容器推出；
//   - "relative"：该轴相对另一元素（Ref）定位，容器推不出；
//   - "ineq"：该轴是不等式约束（不出屏/不重叠），锚点只给单点，推不出。
type Rule struct {
	Axis string  `json:"axis"`           // "x" 或 "y"
	Type string  `json:"type"`           // "container" | "relative" | "ineq"
	Ref  string  `json:"ref,omitempty"`  // relative 时引用的元素名
	Rel  string  `json:"rel,omitempty"`  // after/before/below/above/inset
	Gap  float64 `json:"gap,omitempty"`  // 与引用元素的间距（固定像素）
	Expr string  `json:"expr,omitempty"` // ineq 时的人读表达式
}

// Size 是元素自身尺寸，由尺寸约束给，不计入位置覆盖判定。
type Size struct {
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Element 是配表中的一个 HUD 元素。
type Element struct {
	Name   string `json:"name"`
	Anchor string `json:"anchor"` // L 左上 | R 右上 | C 居中
	Size   Size   `json:"size"`
	Rules  []Rule `json:"rules"`
}

// Table 是一套 HUD 配表。
type Table struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	Container Container `json:"container"`
	Elements  []Element `json:"elements"`
}

// Cover 是单个元素的逐轴覆盖判定。
type Cover struct {
	Table         string   `json:"table"`
	Name          string   `json:"name"`
	Anchor        string   `json:"anchor"`
	ContainerAxes string   `json:"containerAxes"` // 容器在该锚点下有公式的轴，本数据恒为 "xy"
	D             string   `json:"D"`             // 锚点实际覆盖的位置轴：xy | x | y | none
	CoveredX      bool     `json:"covered_x"`
	CoveredY      bool     `json:"covered_y"`
	Kind          string   `json:"kind"`          // C 两轴覆盖 | S 至少一轴不覆盖
	Reason        string   `json:"reason"`        // S 类理由：relative | ineq | ineq+relative
	Contributions []string `json:"contributions"` // 每条未覆盖轴的 "轴:类型"
}

// IntervalVerdict 是一套表在“元素个数空间”里的区间判定。
type IntervalVerdict struct {
	SMin       int     `json:"s_min"`  // 窗口内最少 S 个数（ceil(2n/5)）
	SMax       int     `json:"s_max"`  // 窗口内最多 S 个数（floor(2n/3)）
	RhoLo      float64 `json:"rho_lo"` // SMin/n
	RhoHi      float64 `json:"rho_hi"` // SMax/n
	InInterval bool    `json:"in_interval"`
	// ErrCount 带符号越界元素数：S 不足为正（需补进 S 的元素数），
	// S 过多为负（需清出 S 的元素数），在窗口内为 0。
	ErrCount int     `json:"err_count"`
	ErrRho   float64 `json:"err_rho"` // ErrCount/n，即占比误差
}

// TableReport 是一套配表的完整分析结果。
type TableReport struct {
	ID        string  `json:"id"`
	Label     string  `json:"label"`
	N         int     `json:"n"`
	SCount    int     `json:"s_count"`
	Rho       float64 `json:"rho"`
	RDep      int     `json:"r_dep"` // 非容器依赖规则总数 = RRelative + RIneq
	RRelative int     `json:"r_relative"`
	RIneq     int     `json:"r_ineq"`
	Covers    []Cover `json:"covers"`
	IntervalVerdict
}

// Summary 是四套配表的汇总。
type Summary struct {
	BandMin            float64     `json:"band_min"` // 设计带下界 2/5
	BandMax            float64     `json:"band_max"` // 设计带上界 2/3
	Tables             []TableStat `json:"tables"`
	OutOfIntervalCount int         `json:"out_of_interval_count"`
	AnyOutOfInterval   bool        `json:"any_out_of_interval"`
}

// TableStat 是汇总里的单表行。
type TableStat struct {
	Table      string  `json:"table"`
	Label      string  `json:"label"`
	N          int     `json:"n"`
	SCount     int     `json:"s_count"`
	Rho        float64 `json:"rho"`
	RDep       int     `json:"r_dep"`
	RRelative  int     `json:"r_relative"`
	RIneq      int     `json:"r_ineq"`
	InInterval bool    `json:"in_interval"`
	ErrCount   int     `json:"err_count"`
	ErrRho     float64 `json:"err_rho"`
	SMin       int     `json:"s_min"`
	SMax       int     `json:"s_max"`
	RhoLo      float64 `json:"rho_lo"`
	RhoHi      float64 `json:"rho_hi"`
}
