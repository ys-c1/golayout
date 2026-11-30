// Package fold 分析面板折叠动画的可见区域：按进度裁剪的矩形与实际
// 内容矩形不重合时，背后场景被露出的像素量。
//
// 几何约定：面板高 H，折线（折痕）在 y=creaseY，面板展开时占
// [creaseY-H, creaseY]。折叠进度 p∈[0,1] 时：
//
//	裁剪矩形（布局给出的可见区域）高 H(1-p)，贴折线向上收；
//	内容矩形（实际画出的面板）高 H(1-p)^2，贴折线向上收。
//
// 两者底边相同，裁剪矩形更高，差值 H·p·(1-p) 就是露出背后的高度。
// 内容比裁剪多收一次，是因为折叠变换在容器与面板层上各作用一次
// （布局层高度按线性进度、绘制层再乘一次同一进度），这是合成路径
// 上常见的双重变换缺陷。
package fold

import (
	"errors"
	"fmt"
	"math"
)

// 参数错误。
var (
	ErrHeight    = errors.New("面板高度必须为正")
	ErrProgress  = errors.New("进度必须在 [0,1] 内")
	ErrDuration  = errors.New("时长必须为正")
	ErrRate      = errors.New("帧率必须为正")
	ErrTolerance = errors.New("容差不能为负")
)

// Rect 是轴对齐矩形，X、Y 为左上角，W、H 为宽高（像素）。
type Rect struct {
	X, Y, W, H float64
}

func (r Rect) Bottom() float64 { return r.Y + r.H }

func checkProgress(panelH, p float64) error {
	if !(panelH > 0) || math.IsInf(panelH, 0) {
		return fmt.Errorf("%w: H=%v", ErrHeight, panelH)
	}
	if math.IsNaN(p) || p < 0 || p > 1 {
		return fmt.Errorf("%w: p=%v", ErrProgress, p)
	}
	return nil
}

// ClipRect 返回进度 p 下容器按布局裁剪出的可见矩形。
// 高度 H(1-p)，以折线为底边。
func ClipRect(x, creaseY, width, panelH, p float64) (Rect, error) {
	if err := checkProgress(panelH, p); err != nil {
		return Rect{}, err
	}
	h := panelH * (1 - p)
	return Rect{X: x, Y: creaseY - h, W: width, H: h}, nil
}

// ContentRect 返回进度 p 下实际绘制的面板内容矩形。
// 高度 H(1-p)^2，以折线为底边。
func ContentRect(x, creaseY, width, panelH, p float64) (Rect, error) {
	if err := checkProgress(panelH, p); err != nil {
		return Rect{}, err
	}
	s := 1 - p
	h := panelH * s * s
	return Rect{X: x, Y: creaseY - h, W: width, H: h}, nil
}

// Reveal 返回进度 p 处的露出高度（像素），即裁剪矩形与内容矩形之差：
//
//	H(1-p) - H(1-p)^2 = H·p·(1-p).
func Reveal(panelH, p float64) (float64, error) {
	if err := checkProgress(panelH, p); err != nil {
		return 0, err
	}
	return panelH * p * (1 - p), nil
}

// PeakProgress 是露出量取最大值的进度。
const PeakProgress = 0.5

// PeakReveal 返回最大露出高度，等于 H/4。
func PeakReveal(panelH float64) (float64, error) {
	if !(panelH > 0) || math.IsInf(panelH, 0) {
		return 0, fmt.Errorf("%w: H=%v", ErrHeight, panelH)
	}
	return panelH / 4, nil
}

// Tolerance 描述“裁剪误差不超过 tol 像素”的进度集合。
// All 为真表示整个 [0,1] 都满足；否则集合为 [0,Lo] ∪ [Hi,1]。
type Tolerance struct {
	All    bool
	Lo, Hi float64
}

// ForTolerance 解 H·p·(1-p) ≤ tol。
//
// 判别式非负即 tol ≤ H/4；此时两根 p=(1±√(1-4·tol/H))/2。
// tol=0 时只在 p=0 与 p=1 取等，退化为两个点。
func ForTolerance(panelH, tol float64) (Tolerance, error) {
	if !(panelH > 0) || math.IsInf(panelH, 0) {
		return Tolerance{}, fmt.Errorf("%w: H=%v", ErrHeight, panelH)
	}
	if math.IsNaN(tol) || tol < 0 {
		return Tolerance{}, fmt.Errorf("%w: tol=%v", ErrTolerance, tol)
	}
	if tol >= panelH/4 {
		return Tolerance{All: true, Lo: 0, Hi: 1}, nil
	}
	if tol == 0 {
		return Tolerance{Lo: 0, Hi: 1}, nil
	}
	d := math.Sqrt(1 - 4*tol/panelH)
	lo := (1 - d) / 2
	return Tolerance{Lo: lo, Hi: 1 - lo}, nil
}

// Window 是一段满足容差的进度区间及其对应的时间区间（秒）。
type Window struct {
	ProgressLo, ProgressHi float64
	Start, End             float64
}

// Windows 返回容差内的进度窗口。通常为贴着 0 和 1 的两段；
// 容差覆盖整个峰值时为单独一整段。
func Windows(panelH, duration, tol float64) ([]Window, error) {
	if !(duration > 0) || math.IsInf(duration, 0) {
		return nil, fmt.Errorf("%w: T=%v", ErrDuration, duration)
	}
	t, err := ForTolerance(panelH, tol)
	if err != nil {
		return nil, err
	}
	if t.All {
		return []Window{{ProgressLo: 0, ProgressHi: 1, Start: 0, End: duration}}, nil
	}
	return []Window{
		{ProgressLo: 0, ProgressHi: t.Lo, Start: 0, End: t.Lo * duration},
		{ProgressLo: t.Hi, ProgressHi: 1, Start: t.Hi * duration, End: duration},
	}, nil
}

// Sample 是一帧的进度、时刻与模型露出量。
type Sample struct {
	Frame    int
	Progress float64
	Time     float64
	Reveal   float64
}

// Frames 把时长 duration、帧率 fps 的动画按等间隔采样，
// 返回 n+1 帧，其中 n = round(duration·fps)，进度为 i/n。
func Frames(panelH, duration float64, fps int) ([]Sample, error) {
	if !(duration > 0) || math.IsInf(duration, 0) {
		return nil, fmt.Errorf("%w: T=%v", ErrDuration, duration)
	}
	if fps <= 0 || fps > 1_000_000 {
		return nil, fmt.Errorf("%w: fps=%d", ErrRate, fps)
	}
	n := int(math.Round(duration * float64(fps)))
	if n < 1 {
		return nil, fmt.Errorf("%w: %.6gs 内不足一帧", ErrRate, duration)
	}
	out := make([]Sample, 0, n+1)
	for i := 0; i <= n; i++ {
		p := float64(i) / float64(n)
		d, err := Reveal(panelH, p)
		if err != nil {
			return nil, err
		}
		out = append(out, Sample{Frame: i, Progress: p, Time: float64(i) / float64(fps), Reveal: d})
	}
	return out, nil
}
