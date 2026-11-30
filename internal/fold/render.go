package fold

import (
	"fmt"
	"math"
)

// 本文件把折叠帧画成 RGB24 像素缓冲，并只凭像素反读内容顶边，
// 用作“录屏核对”。背景是彩色棋盘，面板一律是灰色，因此
// “灰色像素 = 面板内容”这一判据不依赖渲染内部状态。

// 录像尺寸与面板的固定摆位（像素）。
const (
	FrameW  = 480
	FrameH  = 720
	PanelX  = 80
	PanelW  = 320
	CreaseY = 600
)

// 背景棋盘两色与格子边长。两色都不是灰的，避免与面板混淆。
const sceneCell = 24

var sceneColors = [2][3]byte{
	{208, 72, 52},
	{24, 132, 168},
}

func sceneAt(x, y int) [3]byte {
	return sceneColors[((x/sceneCell)+(y/sceneCell))&1]
}

func panelChrome(band int, top bool) [3]byte {
	if top {
		return [3]byte{112, 112, 112}
	}
	if band&1 == 0 {
		return [3]byte{232, 232, 232}
	}
	return [3]byte{204, 204, 204}
}

func isGrey(c [3]byte) bool {
	d := func(a, b byte) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	return d(c[0], c[1]) <= 4 && d(c[1], c[2]) <= 4 && d(c[0], c[2]) <= 4
}

// RowSpan 把连续纵向区间 [top, top+h) 转成按像素中心落在区间内取整的行号
// 半开区间 [lo, hi)。像素 y 的中心为 y+0.5。
func RowSpan(top, h float64) (lo, hi int) {
	if h <= 0 {
		return 0, 0
	}
	return int(math.Ceil(top - 0.5)), int(math.Ceil(top + h - 0.5))
}

func setPx(buf []byte, x, y int, c [3]byte) {
	if x < 0 || y < 0 || x >= FrameW || y >= FrameH {
		return
	}
	o := (y*FrameW + x) * 3
	buf[o], buf[o+1], buf[o+2] = c[0], c[1], c[2]
}

// PxAt 读第 y 行第 x 列的 RGB。
func PxAt(buf []byte, x, y int) ([3]byte, bool) {
	if x < 0 || y < 0 || x >= FrameW || y >= FrameH {
		return [3]byte{}, false
	}
	o := (y*FrameW + x) * 3
	return [3]byte{buf[o], buf[o+1], buf[o+2]}, true
}

// NewScene 返回一帧只有背景棋盘的 RGB24 缓冲。
func NewScene() []byte {
	buf := make([]byte, FrameW*FrameH*3)
	for y := 0; y < FrameH; y++ {
		for x := 0; x < FrameW; x++ {
			setPx(buf, x, y, sceneAt(x, y))
		}
	}
	return buf
}

// DrawFrame 在背景上画出进度 p 的折叠面板。
//
// buggy 模式的内容矩形高 H(1-p)^2（双重变换），正确实现的内容矩形
// 与裁剪矩形等高 H(1-p)。两种模式都按裁剪矩形裁掉超出部分。
func DrawFrame(buf []byte, panelH, p float64, buggy bool) error {
	if err := checkProgress(panelH, p); err != nil {
		return err
	}
	if len(buf) != FrameW*FrameH*3 {
		return fmt.Errorf("缓冲长度 %d 应为 %d", len(buf), FrameW*FrameH*3)
	}
	// 每帧从干净背景重画，避免上一帧的面板像素残留。
	for y := 0; y < FrameH; y++ {
		for x := 0; x < FrameW; x++ {
			setPx(buf, x, y, sceneAt(x, y))
		}
	}
	clip, err := ClipRect(PanelX, CreaseY, PanelW, panelH, p)
	if err != nil {
		return err
	}
	contentH := clip.H
	if buggy {
		contentH = panelH * (1 - p) * (1 - p)
	}
	contentTop := float64(CreaseY) - contentH
	clipLo, clipHi := RowSpan(clip.Y, clip.H)
	contentLo, contentHi := RowSpan(contentTop, contentH)
	// 内容矩形与裁剪矩形的交集才是可见面板；两矩形上方不交的部分
	// 保持背景，就是露出的部分。
	lo, hi := clipLo, clipHi
	if contentLo > lo {
		lo = contentLo
	}
	if contentHi < hi {
		hi = contentHi
	}
	for y := lo; y < hi; y++ {
		top := y-contentLo < 2
		band := (y - contentLo) / sceneCell
		c := panelChrome(band, top)
		for x := PanelX; x < PanelX+PanelW; x++ {
			setPx(buf, x, y, c)
		}
	}
	return nil
}

// Measurement 是单帧的像素测量结果。
type Measurement struct {
	ClipTopRow    int // 裁剪矩形顶边（按布局进度推算）
	ContentTopRow int // 面板内容实际顶边（从像素读出）；-1 表示内容不足一像素
	Exposed       int // 露出像素 = ContentTopRow - ClipTopRow，无内容时为整段裁剪
	Continuous    float64
}

// Measure 只凭像素读出面板内容顶边，返回露出像素。
//
// 裁剪矩形顶边由布局进度给出（y = 折线 - H(1-p)），面板内容顶边从录屏
// 像素读出：自裁剪顶边向下逐行找第一行灰色像素。两者之间的行都是
// 没有被内容盖住、露出背后场景的行，因此露出像素即行号差。
// 内容不足一像素、整段裁区都是背景时，露出即整段裁区高度。
// p=1 时裁剪高为 0，视为无露出。
func Measure(buf []byte, panelH, p float64) (Measurement, error) {
	if err := checkProgress(panelH, p); err != nil {
		return Measurement{}, err
	}
	clipH := panelH * (1 - p)
	clipLo, clipHi := RowSpan(float64(CreaseY)-clipH, clipH)
	m := Measurement{ClipTopRow: clipLo, ContentTopRow: -1, Continuous: panelH * p * (1 - p)}
	if clipLo >= clipHi {
		return m, nil
	}
	xs := [3]int{PanelX + PanelW/4, PanelX + PanelW/2, PanelX + 3*PanelW/4}
	for y := clipLo; y < clipHi; y++ {
		grey := 0
		for _, x := range xs {
			if c, ok := PxAt(buf, x, y); ok && isGrey(c) {
				grey++
			}
		}
		if grey >= 2 {
			m.ContentTopRow = y
			break
		}
	}
	if m.ContentTopRow < 0 {
		m.Exposed = clipHi - clipLo
		return m, nil
	}
	for y := clipLo; y < m.ContentTopRow; y++ {
		if c, ok := PxAt(buf, PanelX+PanelW/2, y); ok && isGrey(c) {
			return m, fmt.Errorf("露出条带 y=%d 混入面板像素", y)
		}
	}
	m.Exposed = m.ContentTopRow - clipLo
	return m, nil
}
