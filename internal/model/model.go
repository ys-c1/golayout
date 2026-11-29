// Package model 定义约束与布局，供各层共用。
package model

import "errors"

var (
	ErrBadOption  = errors.New("参数非法")
	ErrConflict   = errors.New("约束冲突")
	ErrNoProgress = errors.New("超出轮数上界仍无进展")
)

// Kind 是约束类型。
type Kind int

const (
	Eq Kind = iota // 等式
	Le             // 小于等于
	Ge             // 大于等于
)

// Term 是约束中的一项，变量用编号表示。
type Term struct {
	Var  int
	Coef float64
}

// Constraint 是一条线性约束 sum(coef*var) + Constant (Kind) 0。
type Constraint struct {
	Name     string
	Terms    []Term
	Constant float64
	Kind     Kind
	Priority int // 数值越大越先满足
}

// Layout 是一组框的坐标与尺寸，按变量编号存放：x,y,w,h 依次排。
type Layout struct {
	Count int
	Vals  []float64
}

// NewLayout 建一个零布局。
func NewLayout(count int) *Layout {
	return &Layout{Count: count, Vals: make([]float64, count*4)}
}

// Box 取第 i 个框的 x,y,w,h。
func (l *Layout) Box(i int) (x, y, w, h float64) {
	o := i * 4
	return l.Vals[o], l.Vals[o+1], l.Vals[o+2], l.Vals[o+3]
}

// Set 设置第 i 个框。
func (l *Layout) Set(i int, x, y, w, h float64) {
	o := i * 4
	l.Vals[o], l.Vals[o+1], l.Vals[o+2], l.Vals[o+3] = x, y, w, h
}
