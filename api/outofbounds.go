package api

// Overflow 是一个元素的越界量，单位像素。
type Overflow struct {
	Index  int     // 元素编号
	Right  float64 // 右边界超出屏幕右缘的像素，不越界为 0
	Bottom float64 // 下边界超出屏幕下缘的像素，不越界为 0
}

// ScreenConstraints 为每个元素生成两条屏幕尺寸约束：
// 右边界 x+w <= screenW，下边界 y+h <= screenH。
func ScreenConstraints(count int, screenW, screenH float64) []Constraint {
	cs := make([]Constraint, 0, count*2)
	for i := 0; i < count; i++ {
		cs = append(cs,
			Constraint{
				Name:     "right",
				Terms:    []Term{{Var: i*4 + 0, Coef: 1}, {Var: i*4 + 2, Coef: 1}},
				Constant: -screenW,
				Kind:     Le,
			},
			Constraint{
				Name:     "bottom",
				Terms:    []Term{{Var: i*4 + 1, Coef: 1}, {Var: i*4 + 3, Coef: 1}},
				Constant: -screenH,
				Kind:     Le,
			},
		)
	}
	return cs
}

// OutOfBounds 一次遍历算出越界集合与越界量。
//
// 越界定义：元素的右边界 x+w 超出 screenW，或下边界 y+h 超出 screenH；
// 越界量取超出的像素数。
//
// 正确性：对第 i 个元素的右界约束 R_i: x_i+w_i-screenW <= 0，
// 按 Le 残差定义 Residual(R_i) = max(0, x_i+w_i-screenW)，
// 正好等于右向越界像素；下界约束同理。因此
//
//	i 越界  ⟺  Residual(R_i) > 0 或 Residual(B_i) > 0
//	        ⟺  i 属于 2N 条屏幕约束的违规集，
//
// 且残差值就是越界像素。对 2N 条约束各求一次残差即可，
// 每条约残差是 O(1)，整体 O(N)，无需重新求解。
func OutOfBounds(l *Layout, screenW, screenH float64) []Overflow {
	cs := ScreenConstraints(l.Count, screenW, screenH)
	var out []Overflow
	for i := 0; i < l.Count; i++ {
		r := Residual(cs[i*2], l)
		b := Residual(cs[i*2+1], l)
		if r > 0 || b > 0 {
			out = append(out, Overflow{Index: i, Right: r, Bottom: b})
		}
	}
	return out
}
