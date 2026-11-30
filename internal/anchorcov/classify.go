package anchorcov

import "fmt"

// 锚点组合与规则类型常量。
const (
	AnchorL = "L" // 左上
	AnchorR = "R" // 右上
	AnchorC = "C" // 居中

	TypeContainer = "container"
	TypeRelative  = "relative"
	TypeIneq      = "ineq"

	KindC = "C" // 两轴都被锚点覆盖，跟着容器走
	KindS = "S" // 至少一轴不覆盖，必须单独写约束
)

// anchorContainerAxes 返回锚点组合下容器能给公式的位置轴。
//
// 三种组合都同时定 x、y 两轴（见教材第 1 节锚点公式表），所以本数据里
// 恒返回 "xy"。单独留一个函数是为了把“容器在某轴是否有公式”这个事实集中
// 在一处：若将来出现只给横向的居中组合，改这里即可，判据本身不动。
func anchorContainerAxes(anchor string) (string, error) {
	switch anchor {
	case AnchorL, AnchorR, AnchorC:
		return "xy", nil
	default:
		return "", fmt.Errorf("未知锚点组合 %q（只接受 L/R/C）", anchor)
	}
}

// Classify 对单元素逐轴判覆盖，返回 Cover。不读任何尺寸/屏宽数值。
func Classify(tableID string, e Element) (Cover, error) {
	axes, err := anchorContainerAxes(e.Anchor)
	if err != nil {
		return Cover{}, fmt.Errorf("表 %s 元素 %s: %w", tableID, e.Name, err)
	}

	// 先把两条轴的规则收进 map，并校验轴合法、不重不漏。
	byAxis := map[string]Rule{}
	for _, r := range e.Rules {
		if r.Axis != "x" && r.Axis != "y" {
			return Cover{}, fmt.Errorf("表 %s 元素 %s: 规则轴 %q 非法", tableID, e.Name, r.Axis)
		}
		if _, dup := byAxis[r.Axis]; dup {
			return Cover{}, fmt.Errorf("表 %s 元素 %s: 轴 %s 规则重复", tableID, e.Name, r.Axis)
		}
		byAxis[r.Axis] = r
	}
	for _, axis := range []string{"x", "y"} {
		if _, ok := byAxis[axis]; !ok {
			return Cover{}, fmt.Errorf("表 %s 元素 %s: 缺 %s 轴规则", tableID, e.Name, axis)
		}
	}

	cv := Cover{
		Table:         tableID,
		Name:          e.Name,
		Anchor:        e.Anchor,
		ContainerAxes: axes,
		Contributions: []string{},
	}

	hasRelative := false
	hasIneq := false
	for _, axis := range []string{"x", "y"} {
		r := byAxis[axis]
		// 覆盖当且仅当：容器在该轴有公式，且该轴声明的是 container 规则。
		covered := containsAxis(axes, axis) && r.Type == TypeContainer
		if axis == "x" {
			cv.CoveredX = covered
		} else {
			cv.CoveredY = covered
		}
		if covered {
			continue
		}
		// 未覆盖轴：记录理由。
		switch r.Type {
		case TypeRelative:
			hasRelative = true
			cv.Contributions = append(cv.Contributions, axis+":"+TypeRelative)
		case TypeIneq:
			hasIneq = true
			cv.Contributions = append(cv.Contributions, axis+":"+TypeIneq)
		default:
			return Cover{}, fmt.Errorf("表 %s 元素 %s: 轴 %s 规则类型 %q 非法",
				tableID, e.Name, axis, r.Type)
		}
	}

	switch {
	case cv.CoveredX && cv.CoveredY:
		cv.D = "xy"
		cv.Kind = KindC
	case cv.CoveredX && !cv.CoveredY:
		cv.D = "x"
		cv.Kind = KindS
	case !cv.CoveredX && cv.CoveredY:
		cv.D = "y"
		cv.Kind = KindS
	default:
		cv.D = "none"
		cv.Kind = KindS
	}

	switch {
	case hasRelative && hasIneq:
		cv.Reason = "ineq+relative"
	case hasRelative:
		cv.Reason = "relative"
	case hasIneq:
		cv.Reason = "ineq"
	}
	return cv, nil
}

func containsAxis(axes, axis string) bool {
	for _, a := range axes {
		if string(a) == axis {
			return true
		}
	}
	return false
}

// Analyze 分析整套配表：逐元素分类、统计 S 数、占比与非容器依赖规则数。
func Analyze(t Table) (TableReport, error) {
	rep := TableReport{ID: t.ID, Label: t.Label, N: len(t.Elements), Covers: make([]Cover, 0, len(t.Elements))}
	names := map[string]bool{}
	for _, e := range t.Elements {
		if names[e.Name] {
			return rep, fmt.Errorf("表 %s: 元素名 %q 重复", t.ID, e.Name)
		}
		names[e.Name] = true
	}
	for _, e := range t.Elements {
		// relative 引用必须指向同表已声明元素。
		for _, r := range e.Rules {
			if r.Type == TypeRelative && !names[r.Ref] {
				return rep, fmt.Errorf("表 %s 元素 %s: relative 引用不存在的 %q", t.ID, e.Name, r.Ref)
			}
		}
		cv, err := Classify(t.ID, e)
		if err != nil {
			return rep, err
		}
		rep.Covers = append(rep.Covers, cv)
		if cv.Kind == KindS {
			rep.SCount++
		}
		for _, r := range e.Rules {
			switch r.Type {
			case TypeRelative:
				rep.RRelative++
			case TypeIneq:
				rep.RIneq++
			}
		}
	}
	rep.RDep = rep.RRelative + rep.RIneq
	rep.Rho = float64(rep.SCount) / float64(rep.N)
	rep.IntervalVerdict = EvaluateInterval(rep.N, rep.SCount)
	return rep, nil
}
