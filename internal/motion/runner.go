// runner：调用现有投影求解器求四套配表，再逐元素逐轴做解析区间与像素拖拽对照。
package motion

import (
	"fmt"
	"math"

	"golayout/api"
	"golayout/internal/model"
)

// AxisRow 是一个元素一条轴（横/纵）的完整对照行。
type AxisRow struct {
	Element string `json:"element"`
	Axis    string `json:"axis"`
	// 解点坐标与解析区间。
	Solved float64 `json:"solved"`
	Lo     float64 `json:"lo"`
	Hi     float64 `json:"hi"`
	LoName string  `json:"loConstraint"`
	HiName string  `json:"hiConstraint"`
	Width  float64 `json:"analyticWidth"`
	// 实测拖拽：负向、正向可走像素，合计宽度。
	DragNeg  int     `json:"dragNeg"`
	DragPos  int     `json:"dragPos"`
	DragW    int     `json:"dragWidth"`
	WidthErr float64 `json:"widthError"` // 解析宽度 - 实测宽度
	// Pinched 标记算宽了的行，记录实测侧实际夹住它的约束名（取两侧各一条）。
	Pinched    bool     `json:"pinched,omitempty"`
	PinchNames []string `json:"pinchConstraints,omitempty"`
}

// TableReport 是一套配表的结果。
type TableReport struct {
	Name        string    `json:"table"`
	ElementN    int       `json:"elements"`
	ConstraintN int       `json:"constraints"`
	Residual    float64   `json:"residual"`
	Rows        []AxisRow `json:"rows"`
	MaxWidthErr float64   `json:"maxWidthError"` // 该套配表只记这一个宽度误差数
	ZeroAxes    []string  `json:"zeroLengthAxes"`
	FreeAxes    []string  `json:"freeDirectionAxes"` // 方向数为 0 的轴（见报告定义）
}

// pinchAtValue 从 base 解出发，把变量 k 放到绝对值 target 处，
// 返回首个被违反的约束名（用于定位夹住某侧解析端点的约束）。
func pinchAtValue(cs []model.Constraint, base []float64, k int, target float64) string {
	work := make([]float64, len(base))
	copy(work, base)
	work[k] = target
	for _, c := range cs {
		if !feasible(c, raw(c, work)) {
			return c.Name
		}
	}
	return ""
}

// SnapLayout 把收敛解吸附成整数像素的名义基准点。
//
// 配表含半像素对齐线（如 x>=24.5），收敛解会停在 .5 位置。解析区间要回答策划
// “名义布局下能挪多远”，需要一个整数基准：逐变量四舍五入，再校回该变量的解析
// 区间内最近的可行整数。钉在半像素上的零宽度轴没有整数可行点，保留收敛原值。
func SnapLayout(cs []model.Constraint, l *api.Layout) error {
	base := make([]float64, len(l.Vals))
	copy(base, l.Vals)
	// 每个变量独立吸附：区间始终相对收敛原解计算，避免一个变量先被圆整后
	// 通过耦合约束把另一个变量的基点推出可行域。
	for k := range l.Vals {
		in, err := Analytic(cs, base, k)
		if err != nil {
			copy(l.Vals, base)
			return fmt.Errorf("原解不可行(var=%d): %w", k, err)
		}
		lo := math.Ceil(in.Lo - FeasTol)
		hi := math.Floor(in.Hi + FeasTol)
		// 半像素钉死轴（如区间 [24.5,24.5]）没有任何整数可行点：
		// 保留投影解原值，不强行吸附，否则会造出违反等式的基准点。
		if lo > hi {
			l.Vals[k] = base[k]
			continue
		}
		v := math.Round(base[k])
		if v < lo {
			v = lo
		}
		if v > hi {
			v = hi
		}
		l.Vals[k] = v
	}
	// 终检：基准点必须满足全部约束（半像素钉死轴保留投影解，同样满足）。
	for _, c := range cs {
		if !feasible(c, raw(c, l.Vals)) {
			copy(l.Vals, base)
			return fmt.Errorf("吸附基准点违反约束 %s", c.Name)
		}
	}
	return nil
}

// RunTable 求解一套配表并产出对照报告。
func RunTable(name string, specs []Spec, cs []model.Constraint) (*TableReport, error) {
	// 引擎实测解：投影迭代收敛到配表的（含半像素）解点，拖拽实测从这里起步。
	engLayout := api.NewLayout(len(specs))
	engOpt := api.Options{Iterations: 512, Epsilon: 1e-9}
	if _, err := api.Solve(cs, engLayout, engOpt); err != nil {
		return nil, fmt.Errorf("配表 %s 引擎求解失败: %w", name, err)
	}
	engine := make([]float64, len(engLayout.Vals))
	copy(engine, engLayout.Vals)

	// 名义解：充分迭代后吸附到整数可行点，作为解析区间的基准。
	l := api.NewLayout(len(specs))
	opt := api.Options{Iterations: 512, Epsilon: 1e-9}
	res, err := api.Solve(cs, l, opt)
	if err != nil {
		return nil, fmt.Errorf("配表 %s 求解失败: %w", name, err)
	}
	if err := SnapLayout(cs, l); err != nil {
		return nil, fmt.Errorf("配表 %s: %w", name, err)
	}

	rep := &TableReport{
		Name: name, ElementN: len(specs), ConstraintN: len(cs), Residual: res,
	}
	for i, s := range specs {
		for _, ax := range []struct {
			label string
			k     int
		}{{"横", xVar(i)}, {"纵", yVar(i)}} {
			in, err := Analytic(cs, l.Vals, ax.k)
			if err != nil {
				return nil, fmt.Errorf("%s %s%s轴: %w", name, s.Name, ax.label, err)
			}
			// 实测拖拽从引擎收敛解起步，以 1 整像素为步长行走；半像素约束使
			// 收敛解本身停在 .5 位置，整数步长因此够不到解析端点。
			neg, pos := Drag(cs, engine, ax.k)
			row := AxisRow{
				Element: s.Name, Axis: ax.label,
				Solved: l.Vals[ax.k], Lo: in.Lo, Hi: in.Hi,
				LoName: in.LoName, HiName: in.HiName,
				Width: in.Width(), DragNeg: neg, DragPos: pos, DragW: neg + pos,
			}
			row.WidthErr = row.Width - float64(row.DragW)
			// 算宽了：像素行走比解析区间窄。引擎解可能停在半像素（如 204.5），
			// 而拖拽只能走整像素。逐侧比较解析侧距与实测整数侧距，哪一侧实测够不到
			// 解析端点，就把该变量直接放到“越过解析端点一点”的位置，
			// 第一个被违反的约束正是夹住该侧的那条。
			if row.WidthErr > 1e-6 {
				row.Pinched = true
				engV := engine[ax.k]
				analyticNeg := engV - in.Lo // 解析允许的负向距离（>=0）
				analyticPos := in.Hi - engV // 解析允许的正向距离（>=0）
				if float64(neg) < analyticNeg-1e-9 {
					if nm := pinchAtValue(cs, engine, ax.k, in.Lo-0.5); nm != "" {
						row.PinchNames = append(row.PinchNames, nm)
					}
				}
				if float64(pos) < analyticPos-1e-9 {
					if nm := pinchAtValue(cs, engine, ax.k, in.Hi+0.5); nm != "" &&
						(len(row.PinchNames) == 0 || row.PinchNames[0] != nm) {
						row.PinchNames = append(row.PinchNames, nm)
					}
				}
			}
			if math.Abs(row.WidthErr) > math.Abs(rep.MaxWidthErr) {
				rep.MaxWidthErr = row.WidthErr
			}
			if row.Width <= 1e-9 {
				rep.ZeroAxes = append(rep.ZeroAxes, s.Name+ax.label)
			}
			// 方向数：能离开当前解的方向计数（0、1、2）。宽度为零即方向数为 0。
			if neg == 0 && pos == 0 {
				rep.FreeAxes = append(rep.FreeAxes, s.Name+ax.label)
			}
			rep.Rows = append(rep.Rows, row)
		}
	}
	return rep, nil
}

// RunAll 跑四套配表。
func RunAll() ([]*TableReport, error) {
	tables := AllTables()
	out := make([]*TableReport, 0, len(tables))
	for _, t := range tables {
		rep, err := RunTable(t.Name, t.Specs, t.Cs)
		if err != nil {
			return nil, err
		}
		out = append(out, rep)
	}
	return out, nil
}
