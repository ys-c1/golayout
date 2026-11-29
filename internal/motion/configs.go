// Package motion 的配表：四套 HUD 布局，元素数取 5 与 8，
// 每档分稀疏（base）与加密（dense）两套，加密套只增不删约束。
//
// 符号约定与求解器一致：约束表达式 s=Constant+Σcoef·var，
// Ge 表示 s>=0、Le 表示 s<=0、Eq 表示 s=0。因此 “x>=c” 写成 Constant=-c。
package motion

import "golayout/internal/model"

// 画布尺寸，像素。
const (
	CanvasW = 1280.0
	CanvasH = 720.0
)

// Spec 是一个 HUD 元素的名称与尺寸（w,h 固定，分析的是 x,y）。
type Spec struct {
	Name string
	W, H float64
}

// 5 元素档：顶栏、小地图、摇杆、技能键、血条。
func fiveSpecs() []Spec {
	return []Spec{
		{Name: "顶栏", W: 1100, H: 60},
		{Name: "小地图", W: 160, H: 120},
		{Name: "摇杆", W: 140, H: 140},
		{Name: "技能键", W: 100, H: 100},
		{Name: "血条", W: 300, H: 30},
	}
}

// 8 元素档：在 5 元素基础上加入任务、Buff、提示条。
func eightSpecs() []Spec {
	return append(fiveSpecs(),
		Spec{Name: "任务", W: 260, H: 150},
		Spec{Name: "Buff", W: 200, H: 40},
		Spec{Name: "提示条", W: 400, H: 44},
	)
}

// 变量编号：元素 i 的 x,y,w,h 依次为 4i,4i+1,4i+2,4i+3。
func xVar(i int) int { return 4 * i }
func yVar(i int) int { return 4*i + 1 }
func wVar(i int) int { return 4*i + 2 }
func hVar(i int) int { return 4*i + 3 }

// 等式：表达式 = 0，即 Constant+Σcoef·var=0。
func eq(name string, terms []model.Term, c float64) model.Constraint {
	return model.Constraint{Name: name, Terms: terms, Constant: c, Kind: model.Eq, Priority: 2}
}

// le：表达式 <= 0。
func le(name string, terms []model.Term, c float64) model.Constraint {
	return model.Constraint{Name: name, Terms: terms, Constant: c, Kind: model.Le, Priority: 2}
}

// ge：表达式 >= 0。
func ge(name string, terms []model.Term, c float64) model.Constraint {
	return model.Constraint{Name: name, Terms: terms, Constant: c, Kind: model.Ge, Priority: 2}
}

// 四条画布边界：x>=0、x+w<=W、y>=0、y+h<=H。
func canvasBounds(specs []Spec) []model.Constraint {
	cs := make([]model.Constraint, 0, len(specs)*4)
	for i, s := range specs {
		n := s.Name
		cs = append(cs,
			ge(n+".左贴画布", []model.Term{{Var: xVar(i), Coef: 1}}, 0),
			le(n+".右贴画布", []model.Term{{Var: xVar(i), Coef: 1}, {Var: wVar(i), Coef: 1}}, -CanvasW),
			ge(n+".上贴画布", []model.Term{{Var: yVar(i), Coef: 1}}, 0),
			le(n+".下贴画布", []model.Term{{Var: yVar(i), Coef: 1}, {Var: hVar(i), Coef: 1}}, -CanvasH),
		)
	}
	return cs
}

// 固定尺寸：w、h 各一条等式。
func sizeFixes(specs []Spec) []model.Constraint {
	cs := make([]model.Constraint, 0, len(specs)*2)
	for i, s := range specs {
		cs = append(cs,
			eq(s.Name+".宽固定", []model.Term{{Var: wVar(i), Coef: 1}}, -s.W),
			eq(s.Name+".高固定", []model.Term{{Var: hVar(i), Coef: 1}}, -s.H),
		)
	}
	return cs
}

// 元素 a 的右边与元素 b 的左边保持 gap 像素：xb-(xa+wa)>=gap。
func gapRight(name string, a, b int, gap float64) model.Constraint {
	return ge(name, []model.Term{
		{Var: xVar(b), Coef: 1},
		{Var: xVar(a), Coef: -1},
		{Var: wVar(a), Coef: -1},
	}, -gap)
}

// 元素 b 的上边与元素 a 的下边保持 gap 像素：yb-(ya+ha)>=gap。
func gapBelow(name string, a, b int, gap float64) model.Constraint {
	return ge(name, []model.Term{
		{Var: yVar(b), Coef: 1},
		{Var: yVar(a), Coef: -1},
		{Var: hVar(a), Coef: -1},
	}, -gap)
}

// 顶栏、小地图、摇杆、技能键、血条 的公共基约束（5 元素与 8 元素共用前 5 个编号）。
func baseCommon(specs []Spec) []model.Constraint {
	cs := append([]model.Constraint{}, canvasBounds(specs)...)
	cs = append(cs, sizeFixes(specs)...)
	const top, mapI, joy, skill, hp = 0, 1, 2, 3, 4
	// 顶栏贴顶；右侧至少留 100px（x+w<=1180），配合画布 x>=0 得到非零横向区间。
	cs = append(cs, eq("顶栏.贴顶", []model.Term{{Var: yVar(top), Coef: 1}}, 0))
	cs = append(cs, le("顶栏.右边留100", []model.Term{
		{Var: xVar(top), Coef: 1}, {Var: wVar(top), Coef: 1}}, -(CanvasW-100)))
	// 小地图在顶栏下方 16px、右边与画布留 24px；横向不做等式，保留自由度。
	cs = append(cs, gapBelow("小地图.顶栏下16", top, mapI, 16))
	cs = append(cs, le("小地图.右留24", []model.Term{
		{Var: xVar(mapI), Coef: 1}, {Var: wVar(mapI), Coef: 1}}, -(CanvasW-24)))
	// 摇杆贴左下角区域：左边留 24.5（半像素对齐线），下边留 24（y+h<=696）。
	// 半像素边界使解析区间端点落在小数上，整像素拖拽必然比名义区间窄半像素。
	cs = append(cs, ge("摇杆.左留24.5", []model.Term{{Var: xVar(joy), Coef: 1}}, -24.5))
	cs = append(cs, le("摇杆.下留24", []model.Term{
		{Var: yVar(joy), Coef: 1}, {Var: hVar(joy), Coef: 1}}, -(CanvasH-24)))
	// 技能键在摇杆右侧 40px、下边与摇杆齐平。
	cs = append(cs, gapRight("技能键.摇杆右40", joy, skill, 40))
	cs = append(cs, eq("技能键.与摇杆底齐", []model.Term{
		{Var: yVar(skill), Coef: 1}, {Var: hVar(skill), Coef: 1},
		{Var: yVar(joy), Coef: -1}, {Var: hVar(joy), Coef: -1}}, 0))
	// 血条在摇杆上方 30px、左边不出血（横向其余自由）。
	cs = append(cs, gapBelow("血条.摇杆上30", hp, joy, 30))
	cs = append(cs, ge("血条.左贴画布", []model.Term{{Var: xVar(hp), Coef: 1}}, 0))
	return cs
}

// Base5：5 元素稀疏套。
func Base5() (string, []Spec, []model.Constraint) {
	specs := fiveSpecs()
	return "T1-5元素稀疏", specs, baseCommon(specs)
}

// Dense5：5 元素加密套，在 Base5 上逐条增加等式与间距约束。
func Dense5() (string, []Spec, []model.Constraint) {
	specs := fiveSpecs()
	cs := baseCommon(specs)
	const top, mapI, joy, skill, hp = 0, 1, 2, 3, 4
	cs = append(cs,
		eq("顶栏.钉在左边", []model.Term{{Var: xVar(top), Coef: 1}}, 0),
		eq("血条.横向居中", []model.Term{{Var: xVar(hp), Coef: 1}}, -(CanvasW-specs[hp].W)/2),
		eq("小地图.右贴24", []model.Term{
			{Var: xVar(mapI), Coef: 1}, {Var: wVar(mapI), Coef: 1}}, -(CanvasW-24)),
		eq("摇杆.钉在左24.5", []model.Term{{Var: xVar(joy), Coef: 1}}, -24.5),
		eq("技能键.钉在摇杆右", []model.Term{
			{Var: xVar(skill), Coef: 1}, {Var: xVar(joy), Coef: -1},
			{Var: wVar(joy), Coef: -1}}, -40),
		le("小地图.下边留32.5", []model.Term{
			{Var: yVar(mapI), Coef: 1}, {Var: hVar(mapI), Coef: 1}}, -(CanvasH-32.5)),
		le("血条.右留100", []model.Term{
			{Var: xVar(hp), Coef: 1}, {Var: wVar(hp), Coef: 1}}, -(CanvasW-100)),
	)
	return "T2-5元素加密", specs, cs
}

// Base8：8 元素稀疏套，前 5 个元素沿用公共基约束，再补三个新元素。
func Base8() (string, []Spec, []model.Constraint) {
	specs := eightSpecs()
	cs := baseCommon(specs)
	const quest, buff, tip = 5, 6, 7
	cs = append(cs,
		// 任务面板：顶栏下方 24，左侧留 16。
		gapBelow("任务.顶栏下24", 0, quest, 24),
		ge("任务.左留16.5", []model.Term{{Var: xVar(quest), Coef: 1}}, -16.5),
		// Buff：血条右侧 24、与血条同高。
		gapRight("Buff.血条右24", 4, buff, 24),
		eq("Buff.与血条同高", []model.Term{{Var: yVar(buff), Coef: 1}, {Var: yVar(4), Coef: -1}}, 0),
		// 提示条：底部留 80（y+h<=640），横向自由。
		le("提示条.下留80", []model.Term{
			{Var: yVar(tip), Coef: 1}, {Var: hVar(tip), Coef: 1}}, -(CanvasH-80)),
	)
	return "T3-8元素稀疏", specs, cs
}

// Dense8：8 元素加密套，在 Base8 上再钉死多个自由度。
func Dense8() (string, []Spec, []model.Constraint) {
	specs := eightSpecs()
	cs := Base8Cs(specs)
	const top, mapI, joy, skill, hp, quest, buff, tip = 0, 1, 2, 3, 4, 5, 6, 7
	_ = hp
	cs = append(cs,
		eq("顶栏.钉在左边", []model.Term{{Var: xVar(top), Coef: 1}}, 0),
		eq("小地图.右贴24", []model.Term{
			{Var: xVar(mapI), Coef: 1}, {Var: wVar(mapI), Coef: 1}}, -(CanvasW-24)),
		eq("摇杆.钉在左24.5", []model.Term{{Var: xVar(joy), Coef: 1}}, -24.5),
		eq("技能键.钉在摇杆右", []model.Term{
			{Var: xVar(skill), Coef: 1}, {Var: xVar(joy), Coef: -1},
			{Var: wVar(joy), Coef: -1}}, -40),
		eq("任务.钉在左16.5", []model.Term{{Var: xVar(quest), Coef: 1}}, -16.5),
		eq("任务.钉在顶栏下24", []model.Term{
			{Var: yVar(quest), Coef: 1}, {Var: yVar(top), Coef: -1},
			{Var: hVar(top), Coef: -1}}, -24),
		le("Buff.右留100", []model.Term{
			{Var: xVar(buff), Coef: 1}, {Var: wVar(buff), Coef: 1}}, -(CanvasW-100)),
		// 纯不等式夹出零长度：Ge 与 Le 在 x=200 处同点贴合，无需等式。
		ge("提示条.左不小于200", []model.Term{{Var: xVar(tip), Coef: 1}}, -200),
		le("提示条.左不大于200", []model.Term{{Var: xVar(tip), Coef: 1}}, -200),
	)
	// 小地图纵向再压一条，配合 Base 的“顶栏下16”等式验证 y 轴被多约束夹零。
	cs = append(cs, le("小地图.下边留32.5", []model.Term{
		{Var: yVar(mapI), Coef: 1}, {Var: hVar(mapI), Coef: 1}}, -(CanvasH-32.5)))
	return "T4-8元素加密", specs, cs
}

// Base8Cs 返回 8 元素稀疏套的约束（供 Dense8 在其上叠加）。
func Base8Cs(specs []Spec) []model.Constraint {
	_, _, cs := Base8()
	return cs
}

// AllTables 返回四套配表，顺序：5 稀疏、5 加密、8 稀疏、8 加密。
func AllTables() []struct {
	Name  string
	Specs []Spec
	Cs    []model.Constraint
} {
	n1, s1, c1 := Base5()
	n2, s2, c2 := Dense5()
	n3, s3, c3 := Base8()
	n4, s4, c4 := Dense8()
	return []struct {
		Name  string
		Specs []Spec
		Cs    []model.Constraint
	}{
		{n1, s1, c1}, {n2, s2, c2}, {n3, s3, c3}, {n4, s4, c4},
	}
}
