// Command coolbadge 分析冷却数字与角标在图标上的位置分配。
//
// 位置模型：每个元素的位置 = 锚点 + 偏移。可用锚点只有
// 四个角与四个边中点；容量规则为角各容 1、长边（上/下）各容 2、
// 短边（左/右）各容 1，共 10 个槽位。两个可区分元素分配到不同
// 槽位，方案数 P(10,2)=90，与图标像素尺寸无关。
//
// 输出到 artifacts/coolbadge/：
//   - schemes.md     全部 90 个方案及四组尺寸下的遮挡面积
//   - flags.md       遮挡超过一成的方案清单（尺寸、方案、面积、偏差）
//   - sheet_WxH.svg  每组尺寸的 90 方案截图摊开
package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// 元素盒尺寸（像素）。字号不随图标尺寸变化，故两组元素盒固定。
const (
	cdW, cdH = 18.0, 12.0 // 冷却数字：两位数字加内边距
	bW, bH   = 12.0, 12.0 // 角标
)

// Slot 是一个可放置一个元素的槽位，坐标为图标宽高的比例。
type Slot struct {
	Name   string
	FX, FY float64
}

// 槽位 = 4 角（容 1）+ 长边 T1/T2、B1/B2（上/下各容 2）+ 短边 L/R（左/右各容 1）。
var slots = []Slot{
	{"TL", 0, 0}, {"TR", 1, 0}, {"BL", 0, 1}, {"BR", 1, 1},
	{"T1", 1.0 / 3, 0}, {"T2", 2.0 / 3, 0},
	{"B1", 1.0 / 3, 1}, {"B2", 2.0 / 3, 1},
	{"L", 0, 0.5}, {"R", 1, 0.5},
}

// Size 是一组图标尺寸（4:3，长边水平）。
type Size struct{ W, H float64 }

var sizes = []Size{{64, 48}, {48, 36}, {32, 24}, {24, 18}}

// Scheme 把冷却数字与角标分配到两个不同槽位。
type Scheme struct {
	ID   string
	CD, B int
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "coolbadge:", err)
		os.Exit(1)
	}
}

func run() error {
	out := filepath.Join("artifacts", "coolbadge")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}

	schemes := enumerate()
	// ov[scheme][size] = 重叠面积 px²
	ov := make([][]float64, len(schemes))
	for i, sc := range schemes {
		ov[i] = make([]float64, len(sizes))
		for j, sz := range sizes {
			ov[i][j] = overlapArea(slots[sc.CD], slots[sc.B], sz)
		}
	}

	if err := writeSchemes(filepath.Join(out, "schemes.md"), schemes, ov); err != nil {
		return err
	}
	if err := writeFlags(filepath.Join(out, "flags.md"), schemes, ov); err != nil {
		return err
	}
	for j, sz := range sizes {
		name := fmt.Sprintf("sheet_%dx%d.svg", int(sz.W), int(sz.H))
		if err := writeSheet(filepath.Join(out, name), schemes, ov, j, sz); err != nil {
			return err
		}
	}

	// 标准输出摘要。
	fmt.Printf("槽位=%d 方案=%d（与图标尺寸无关）\n", len(slots), len(schemes))
	for j, sz := range sizes {
		n, maxPct := 0, 0.0
		for i := range schemes {
			p := pct(ov[i][j])
			if p > 10 {
				n++
			}
			if p > maxPct {
				maxPct = p
			}
		}
		fmt.Printf("尺寸 %dx%d: 超一成方案=%d 最大遮挡=%.1f%%\n",
			int(sz.W), int(sz.H), n, maxPct)
	}
	return nil
}

// enumerate 列出全部有序分配：P(10,2)=90。
func enumerate() []Scheme {
	out := make([]Scheme, 0, len(slots)*(len(slots)-1))
	n := 0
	for cd := range slots {
		for b := range slots {
			if cd == b {
				continue // 协议：同一位置只允许一个信息元素
			}
			n++
			out = append(out, Scheme{ID: fmt.Sprintf("S%02d", n), CD: cd, B: b})
		}
	}
	return out
}

// overlapArea 计算两元素盒的重叠面积。元素盒以锚点为中心。
// 单边交集宽 = min(各自边长, 半边长和−中心距)，以覆盖包含情形。
func overlapArea(cd, b Slot, sz Size) float64 {
	dx := math.Abs(cd.FX-b.FX) * sz.W
	dy := math.Abs(cd.FY-b.FY) * sz.H
	ox := math.Min(math.Min(cdW, bW), (cdW+bW)/2-dx)
	oy := math.Min(math.Min(cdH, bH), (cdH+bH)/2-dy)
	if ox <= 0 || oy <= 0 {
		return 0
	}
	return ox * oy
}

// pct 把重叠面积折算为占较小元素（角标 144px²）的百分比。
func pct(area float64) float64 {
	return area / math.Min(cdW*cdH, bW*bH) * 100
}

func cell(area float64) string {
	if area <= 0 {
		return "0"
	}
	s := fmt.Sprintf("%.0fpx² %.1f%%", area, pct(area))
	if pct(area) > 10 {
		s += " ⚠"
	}
	return s
}

func writeSchemes(path string, schemes []Scheme, ov [][]float64) error {
	var sb strings.Builder
	sb.WriteString("# 全部可行位置分配方案（90 个，不随图标尺寸变化）\n\n")
	sb.WriteString("槽位：角 TL/TR/BL/BR（各容 1）；长边 T1/T2、B1/B2（上/下各容 2）；短边 L/R（左/右各容 1）。\n")
	fmt.Fprintf(&sb, "元素盒：冷却数字 %.0fx%.0f，角标 %.0fx%.0f（固定像素，不随图标缩放）。\n", cdW, cdH, bW, bH)
	sb.WriteString("遮挡 = 两元素盒重叠面积 ÷ 较小元素面积（角标 144px²）；⚠ = 遮挡超一成。\n\n")
	sb.WriteString("| 方案 | 冷却数字 | 角标 |")
	for _, sz := range sizes {
		fmt.Fprintf(&sb, " %dx%d |", int(sz.W), int(sz.H))
	}
	sb.WriteString("\n|---|---|---|")
	for range sizes {
		sb.WriteString("---|")
	}
	sb.WriteString("\n")
	for i, sc := range schemes {
		fmt.Fprintf(&sb, "| %s | %s | %s |", sc.ID, slots[sc.CD].Name, slots[sc.B].Name)
		for j := range sizes {
			fmt.Fprintf(&sb, " %s |", cell(ov[i][j]))
		}
		sb.WriteString("\n")
	}
	return os.WriteFile(path, []byte(sb.String()), 0o644)
}

func writeFlags(path string, schemes []Scheme, ov [][]float64) error {
	var sb strings.Builder
	sb.WriteString("# 遮挡超过一成的方案清单\n\n")
	sb.WriteString("偏差 = 遮挡比 − 10%（百分点）。\n\n")
	sb.WriteString("| 尺寸 | 方案 | 冷却数字 | 角标 | 遮挡面积 | 遮挡比 | 偏差 |\n")
	sb.WriteString("|---|---|---|---|---|---|---|\n")
	total := 0
	for j, sz := range sizes {
		// 按遮挡比从大到小。
		idx := make([]int, 0)
		for i := range schemes {
			if pct(ov[i][j]) > 10 {
				idx = append(idx, i)
			}
		}
		for a := 0; a < len(idx); a++ {
			for b := a + 1; b < len(idx); b++ {
				if ov[idx[b]][j] > ov[idx[a]][j] {
					idx[a], idx[b] = idx[b], idx[a]
				}
			}
		}
		for _, i := range idx {
			sc := schemes[i]
			p := pct(ov[i][j])
			fmt.Fprintf(&sb, "| %dx%d | %s | %s | %s | %.0fpx² | %.1f%% | +%.1f |\n",
				int(sz.W), int(sz.H), sc.ID, slots[sc.CD].Name, slots[sc.B].Name,
				ov[i][j], p, p-10)
			total++
		}
	}
	fmt.Fprintf(&sb, "\n合计 %d 条。\n", total)
	return os.WriteFile(path, []byte(sb.String()), 0o644)
}

// writeSheet 把 90 个方案在同一尺寸下摊开到一张 SVG。
func writeSheet(path string, schemes []Scheme, ov [][]float64, sizeIdx int, sz Size) error {
	const (
		cols   = 10
		cellW  = 150.0
		cellH  = 140.0
		margin = 16.0
		titleH = 30.0
		iconBox = 92.0
	)
	rows := (len(schemes) + cols - 1) / cols
	width := margin*2 + cols*cellW
	height := margin*2 + titleH + float64(rows)*cellH
	scale := iconBox / math.Max(sz.W, sz.H)
	iw, ih := sz.W*scale, sz.H*scale

	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" font-family="monospace">`, width, height)
	sb.WriteString("\n")
	fmt.Fprintf(&sb, `<text x="%.0f" y="20" font-size="13">图标 %dx%d — 90 方案摊开（蓝=冷却数字 %.0fx%.0f，红=角标 %.0fx%.0f；红框=遮挡超一成）</text>`,
		margin, int(sz.W), int(sz.H), cdW, cdH, bW, bH)
	sb.WriteString("\n")

	for i, sc := range schemes {
		col, row := i%cols, i/cols
		cx := margin + float64(col)*cellW
		cy := margin + titleH + float64(row)*cellH
		ix := cx + (cellW-iw)/2
		iy := cy + 4
		flag := pct(ov[i][sizeIdx]) > 10

		if flag {
			fmt.Fprintf(&sb, `<rect x="%.1f" y="%.1f" width="%.0f" height="%.0f" fill="none" stroke="#dc2828" stroke-width="1.5"/>`,
				cx+1, cy+1, cellW-2, cellH-2)
		}
		// 图标。
		fmt.Fprintf(&sb, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="#f0f0f0" stroke="#999"/>`, ix, iy, iw, ih)
		// 全部槽位锚点。
		for _, sl := range slots {
			fmt.Fprintf(&sb, `<circle cx="%.1f" cy="%.1f" r="1.1" fill="#bbb"/>`, ix+sl.FX*iw, iy+sl.FY*ih)
		}
		// 冷却数字（蓝）与角标（红），以锚点为中心。
		cd, b := slots[sc.CD], slots[sc.B]
		fmt.Fprintf(&sb, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="rgba(30,100,220,0.45)" stroke="#1e64dc"/>`,
			ix+cd.FX*iw-cdW*scale/2, iy+cd.FY*ih-cdH*scale/2, cdW*scale, cdH*scale)
		fmt.Fprintf(&sb, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="rgba(220,40,40,0.45)" stroke="#dc2828"/>`,
			ix+b.FX*iw-bW*scale/2, iy+b.FY*ih-bH*scale/2, bW*scale, bH*scale)
		// 标注。
		fmt.Fprintf(&sb, `<text x="%.1f" y="%.1f" font-size="9" text-anchor="middle">%s CD@%s B@%s</text>`,
			cx+cellW/2, iy+ih+13, sc.ID, cd.Name, b.Name)
		if flag {
			fmt.Fprintf(&sb, `<text x="%.1f" y="%.1f" font-size="9" text-anchor="middle" fill="#dc2828" font-weight="bold">%.0fpx² %.1f%% ⚠</text>`,
				cx+cellW/2, iy+ih+25, ov[i][sizeIdx], pct(ov[i][sizeIdx]))
		} else {
			fmt.Fprintf(&sb, `<text x="%.1f" y="%.1f" font-size="9" text-anchor="middle" fill="#666">%.0fpx² %.1f%%</text>`,
				cx+cellW/2, iy+ih+25, ov[i][sizeIdx], pct(ov[i][sizeIdx]))
		}
		sb.WriteString("\n")
	}
	sb.WriteString("</svg>\n")
	return os.WriteFile(path, []byte(sb.String()), 0o644)
}
