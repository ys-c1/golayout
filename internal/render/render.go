// Package render 把 margin.Alloc 画成 mock 截图，并支持从像素反量留白，
// 让「分配公式 → 截图 → 实测密度」形成可核对的闭环。
//
// 配色约定（刻意只用纯色，便于像素扫描）：
//   - 背景（两侧留白）：浅灰
//   - 内容带底色：深蓝
//   - 内部沟槽：与背景同色的竖条，宽度 gH（锚定屏高）
//   - 内容卡片：亮蓝块，填满沟槽之间的区域
package render

import (
	"image"
	"image/color"
	"image/png"
	"io"
	"math"

	"golayout/internal/margin"
)

var (
	colBG     = color.RGBA{R: 0xEE, G: 0xEE, B: 0xEE, A: 0xFF} // 留白/沟槽
	colBand   = color.RGBA{R: 0x2B, G: 0x4C, B: 0x7A, A: 0xFF} // 内容带底色
	colCard   = color.RGBA{R: 0x4F, G: 0x9D, B: 0xE0, A: 0xFF} // 卡片
	colMargin = color.RGBA{R: 0xD9, G: 0x53, B: 0x4F, A: 0xFF} // 留白标尺线
)

// Frame 是一张按给定逻辑宽高渲染的截图，pxW/pxH 是像素尺寸。
type Frame struct {
	Img     *image.RGBA
	PxW     int
	PxH     int
	Alloc   margin.Alloc
	GutterW float64 // 内部沟槽逻辑宽（= gH）
}

// NewFrame 按 alloc 渲染，g 是沟槽相对屏高的比例（gutter = gH）。
// 逻辑坐标按 pxH 等比缩放到像素，所有边界四舍五入到整数像素。
func NewFrame(alloc margin.Alloc, g float64, pxH int) *Frame {
	scale := float64(pxH) / alloc.H
	pxW := int(math.Round(alloc.W * scale))
	img := image.NewRGBA(image.Rect(0, 0, pxW, pxH))

	// 1. 背景铺满（即两侧留白的颜色）。
	for y := 0; y < pxH; y++ {
		for x := 0; x < pxW; x++ {
			img.Set(x, y, colBG)
		}
	}

	// 2. 内容带。
	cx0 := int(math.Round(alloc.ContentL * scale))
	cx1 := int(math.Round((alloc.ContentL + alloc.ContentW) * scale))
	for y := 0; y < pxH; y++ {
		for x := cx0; x < cx1; x++ {
			img.Set(x, y, colBand)
		}
	}

	// 3. 内容卡片：内容带上下留 8% 边距，三个等宽卡片先铺满，
	// 再在卡片之间画两条沟槽（用背景色），保证沟槽在最上层。
	gutterPx := int(math.Round(g * alloc.H * scale))
	padY := int(math.Round(0.08 * float64(pxH)))
	cardW := (cx1 - cx0 - 2*gutterPx) / 3
	for i := 0; i < 3; i++ {
		x0 := cx0 + i*(cardW+gutterPx)
		x1 := x0 + cardW
		for y := padY; y < pxH-padY; y++ {
			for x := x0; x < x1; x++ {
				img.Set(x, y, colCard)
			}
		}
	}
	for i := 1; i <= 2; i++ {
		gx0 := cx0 + i*cardW + (i-1)*gutterPx
		for y := 0; y < pxH; y++ {
			for x := gx0; x < gx0+gutterPx; x++ {
				img.Set(x, y, colBG)
			}
		}
	}

	// 4. 左右留白标尺线（紧贴内容带外侧，1px），方便人眼读图。
	for y := 0; y < pxH; y++ {
		if cx0 > 0 {
			img.Set(cx0-1, y, colMargin)
		}
		if cx1 < pxW {
			img.Set(cx1, y, colMargin)
		}
	}

	return &Frame{Img: img, PxW: pxW, PxH: pxH, Alloc: alloc, GutterW: g * alloc.H}
}

// WritePNG 输出 PNG。
func (f *Frame) WritePNG(w io.Writer) error {
	return png.Encode(w, f.Img)
}

// Measure 是从截图像素反量出来的几何与密度数据。
type Measure struct {
	LeftPx   int     // 左留白像素（首个非背景列之前）
	RightPx  int     // 右留白像素
	BandPx   int     // 内容带像素宽
	GutterPx int     // 单条沟槽像素（带内背景色列总数 / 沟槽条数 2）
	PxW      int
	PxH      int
	// 反量留白指数 m/H：用左留白像素 / 屏高像素。
	SideIndex float64
	// 反量中间空白指数：沟槽像素 / 屏高像素。
	CenterIndex float64
	// 密度偏差 |side-center|/center。
	Deviation float64
}

// isBGAt 判断帧内 (x,y) 是否为背景色（留白与沟槽同色）。
// 直接读 RGBA 底层切片，避免 Set 触发的颜色模型转换。
func (f *Frame) isBGAt(x, y int) bool {
	o := f.Img.PixOffset(x, y)
	p := f.Img.Pix
	return p[o] == colBG.R && p[o+1] == colBG.G && p[o+2] == colBG.B
}

// Measure 从帧像素扫描：中间行上，两端连续背景列为侧留白，
// 内容带内部的背景列为沟槽。
func (f *Frame) Measure() Measure {
	y := f.PxH / 2

	left := 0
	for left < f.PxW && f.isBGAt(left, y) {
		left++
	}
	right := 0
	for right < f.PxW && f.isBGAt(f.PxW-1-right, y) {
		right++
	}
	band := f.PxW - left - right
	gutterTotal := 0
	for x := left; x < f.PxW-right; x++ {
		if f.isBGAt(x, y) {
			gutterTotal++
		}
	}
	// 密度模型的中间指数 g 是单条沟槽宽/H；截图内有两条等宽沟槽。
	gutter := gutterTotal / 2
	side := float64(left) / float64(f.PxH)
	center := float64(gutter) / float64(f.PxH)
	dev := math.Abs(side-center) / center
	return Measure{
		LeftPx: left, RightPx: right, BandPx: band, GutterPx: gutter,
		PxW: f.PxW, PxH: f.PxH,
		SideIndex: side, CenterIndex: center, Deviation: dev,
	}
}
