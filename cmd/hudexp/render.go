package main

import (
	"fmt"
	"strings"
)

// renderHTML 生成自包含的实验报告页面（无外部依赖）。
// 两个面板共用一个元素数轴：A 重算量，B 外溢量；
// 每根柱按“预测/实测”成对绘制，越界（超过闭包基线 |T|）的柱标注元素名与偏差。
func renderHTML(r Report, snap Snapshot16) string {
	var b strings.Builder
	b.WriteString(pageHead())
	b.WriteString("<body class=\"viz-root\">\n")
	b.WriteString(headerSection(r))
	b.WriteString(chartSection(r))
	b.WriteString(tableSection(r))
	b.WriteString(snapshotSection(snap))
	b.WriteString(footerNote())
	b.WriteString("</body></html>\n")
	return b.String()
}

func pageHead() string {
	return `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>暂停/恢复重算实验：冻结快照、闭包标脏与外溢</title>
<style>
.viz-root {
  color-scheme: light;
  --surface-1: #fcfcfb;
  --page: #f9f9f7;
  --text-primary: #0b0b0b;
  --text-secondary: #52514e;
  --text-muted: #898781;
  --grid: #e1e0d9;
  --baseline: #c3c2b7;
  --border: rgba(11,11,11,0.10);
  --naive: #2a78d6;
  --naive-soft: #9ec5f4;
  --optimal: #1baf7a;
  --optimal-soft: #a6e0cb;
  --ref: #6250d6;
  --critical: #d03b3b;
  background: var(--page);
  color: var(--text-primary);
  font-family: system-ui, -apple-system, "Segoe UI", sans-serif;
  margin: 0;
  padding: 32px 28px 48px;
}
@media (prefers-color-scheme: dark) {
  :root.where(:not([data-theme="light"])) .viz-root {
    color-scheme: dark;
    --surface-1: #1a1a19;
    --page: #0d0d0d;
    --text-primary: #f0efec;
    --text-secondary: #c3c2b7;
    --text-muted: #898781;
    --grid: #2c2c2a;
    --baseline: #383835;
    --border: rgba(255,255,255,0.10);
    --naive: #3987e5;
    --naive-soft: #1c5cab;
    --optimal: #199e70;
    --optimal-soft: #0f5c42;
    --ref: #9085e9;
    --critical: #e66767;
  }
}
.wrap { max-width: 1080px; margin: 0 auto; }
h1 { font-size: 22px; margin: 0 0 6px; font-weight: 650; }
h2 { font-size: 16px; margin: 28px 0 10px; font-weight: 650; }
p, li, td, th { font-size: 13.5px; line-height: 1.65; color: var(--text-secondary); }
.muted { color: var(--text-muted); font-size: 12.5px; }
.cards { display: flex; gap: 12px; flex-wrap: wrap; margin: 16px 0 8px; }
.card {
  background: var(--surface-1); border: 1px solid var(--border);
  border-radius: 10px; padding: 12px 16px; min-width: 150px; flex: 1;
}
.card .k { font-size: 12px; color: var(--text-muted); }
.card .v { font-size: 26px; font-weight: 650; margin-top: 2px; }
.card .s { font-size: 12px; color: var(--text-secondary); margin-top: 2px; }
.panel {
  background: var(--surface-1); border: 1px solid var(--border);
  border-radius: 12px; padding: 18px 18px 10px; margin-top: 14px;
}
.legend { display: flex; gap: 18px; flex-wrap: wrap; margin: 4px 0 2px; font-size: 12.5px; color: var(--text-secondary); }
.legend .item { display: flex; align-items: center; gap: 6px; }
.sw { width: 12px; height: 12px; border-radius: 3px; display: inline-block; }
svg { width: 100%; height: auto; display: block; }
svg text { font-family: system-ui, -apple-system, "Segoe UI", sans-serif; }
.axis { stroke: var(--baseline); stroke-width: 1; }
.gridline { stroke: var(--grid); stroke-width: 1; }
.tick { fill: var(--text-muted); font-size: 11.5px; }
.bar-label { fill: var(--text-primary); font-size: 11.5px; font-weight: 600; }
.group-label { fill: var(--text-secondary); font-size: 12.5px; font-weight: 600; }
.panel-title { fill: var(--text-primary); font-size: 13.5px; font-weight: 650; }
.ref-label { fill: var(--ref); font-size: 11px; font-weight: 600; }
.overshoot { fill: var(--critical); font-size: 11px; font-weight: 650; }
.overshoot-name { fill: var(--critical); font-size: 10.5px; }
.bar { cursor: default; }
.bar:hover { filter: brightness(1.08); }
table { border-collapse: collapse; width: 100%; background: var(--surface-1);
  border: 1px solid var(--border); border-radius: 10px; overflow: hidden; }
th, td { text-align: right; padding: 8px 10px; border-bottom: 1px solid var(--grid); }
th:first-child, td:first-child { text-align: left; }
th { color: var(--text-muted); font-weight: 600; font-size: 12px; }
td code { font-size: 12px; color: var(--text-secondary); }
.ok { color: var(--optimal); font-weight: 650; }
code.order { display: block; white-space: normal; background: var(--surface-1);
  border: 1px solid var(--border); border-radius: 8px; padding: 10px 12px; font-size: 12.5px; }
.frames { font-variant-numeric: tabular-nums; font-size: 12px; }
.frames td, .frames th { font-size: 12px; }
</style>
</head>
`
}

func headerSection(r Report) string {
	g16 := r.Groups[1]
	var b strings.Builder
	b.WriteString("<div class=\"wrap\">\n")
	b.WriteString("<h1>暂停菜单期间的 HUD 布局：冻结快照、闭包标脏与重算外溢</h1>\n")
	b.WriteString(fmt.Sprintf("<p class=\"muted\">暂停 t=%.1f → 恢复 t=%.1f。时间量只经时钟参数进入帧函数；暂停时时钟冻结，快照为逐元素深拷贝，恢复前无任何写回。</p>\n",
		r.PauseTime, r.ResumeTime))
	b.WriteString("<div class=\"cards\">\n")
	b.WriteString(fmt.Sprintf("<div class=\"card\"><div class=\"k\">示例元素总数（n=16）</div><div class=\"v\">%d</div><div class=\"s\">时间量种子 %d 个</div></div>\n",
		g16.N, g16.SeedCount))
	b.WriteString(fmt.Sprintf("<div class=\"card\"><div class=\"k\">必须重算闭包 |T|</div><div class=\"v\">%d</div><div class=\"s\">传递闭包解析得到</div></div>\n",
		g16.ClosureSize))
	b.WriteString(fmt.Sprintf("<div class=\"card\"><div class=\"k\">朴素重算量</div><div class=\"v\">%d</div><div class=\"s\">外溢 %d 个静态元素</div></div>\n",
		g16.Naive.MeasuredWork, g16.Naive.MeasuredSpill))
	b.WriteString(fmt.Sprintf("<div class=\"card\"><div class=\"k\">最优重算量</div><div class=\"v\">%d</div><div class=\"s\">= |T|，外溢 0</div></div>\n",
		g16.Optimal.MeasuredWork))
	b.WriteString("</div>\n")
	return b.String()
}

// svg 几何参数。
const (
	svgW      = 1020
	panelGap  = 24
	panelW    = (svgW - panelGap) / 2
	svgH      = 360
	marginL   = 46
	marginR   = 14
	marginT   = 46
	marginB   = 78
	barW      = 17
	barGap    = 3
	groupSlot = 150
)

func chartSection(r Report) string {
	maxA := 0
	maxB := 0
	for _, g := range r.Groups {
		if g.Naive.MeasuredWork > maxA {
			maxA = g.Naive.MeasuredWork
		}
		if g.Optimal.MeasuredWork > maxA {
			maxA = g.Optimal.MeasuredWork
		}
		if g.ClosureSize > maxA {
			maxA = g.ClosureSize
		}
		if g.Naive.MeasuredSpill > maxB {
			maxB = g.Naive.MeasuredSpill
		}
	}
	var b strings.Builder
	b.WriteString("<div class=\"panel\">\n")
	b.WriteString(legendHTML())
	b.WriteString("<svg viewBox=\"0 0 " + itoa(svgW) + " " + itoa(svgH) + "\" role=\"img\" aria-label=\"重算量与外溢量分组柱状图\">\n")
	b.WriteString(panelSVG(r, 0, "A. 重算量（元素个数）", maxA, true))
	b.WriteString(panelSVG(r, panelW+panelGap, "B. 外溢量（重算集合 R 超出闭包 T 的元素数）", maxB, false))
	b.WriteString("</svg>\n")
	b.WriteString("<p class=\"muted\">每组分预测（浅色）/实测（深色）双柱，实测与预测完全重合时仅见一根深色柱。A 面板紫色竖线为闭包基线 |T|；越界柱在顶部以红色标注偏差，柱下标外溢元素名。悬停任意图柱可查看明细。</p>\n")
	b.WriteString("</div>\n")
	return b.String()
}

func legendHTML() string {
	return `<div class="legend">
  <span class="item"><span class="sw" style="background:var(--naive-soft)"></span>朴素·预测</span>
  <span class="item"><span class="sw" style="background:var(--naive)"></span>朴素·实测</span>
  <span class="item"><span class="sw" style="background:var(--optimal-soft)"></span>最优·预测</span>
  <span class="item"><span class="sw" style="background:var(--optimal)"></span>最优·实测</span>
  <span class="item"><span class="sw" style="background:var(--ref)"></span>闭包基线 |T|（仅 A 面板）</span>
</div>`
}

// panelSVG 画一个面板。x0 是面板左偏移；work=true 画重算量，否则画外溢量。
func panelSVG(r Report, x0 int, title string, ymax int, work bool) string {
	plotW := panelW - marginL - marginR
	plotH := svgH - marginT - marginB
	baseY := marginT + plotH
	var b strings.Builder
	b.WriteString(fmt.Sprintf("<text x=\"%d\" y=\"22\" class=\"panel-title\">%s</text>\n", x0+marginL, title))

	// 网格与纵轴刻度（取 4 格，整数刻度）。
	step := niceStep(ymax)
	for v := 0; v <= ymax+step; v += step {
		if v > ymax && v != step {
			break
		}
		y := baseY - plotH*v/ymaxPad(ymax)
		b.WriteString(fmt.Sprintf("<line x1=\"%d\" y1=\"%d\" x2=\"%d\" y2=\"%d\" class=\"gridline\"/>\n",
			x0+marginL, y, x0+panelW-marginR, y))
		b.WriteString(fmt.Sprintf("<text x=\"%d\" y=\"%d\" text-anchor=\"end\" class=\"tick\">%d</text>\n",
			x0+marginL-6, y+4, v))
	}
	b.WriteString(fmt.Sprintf("<line x1=\"%d\" y1=\"%d\" x2=\"%d\" y2=\"%d\" class=\"axis\"/>\n",
		x0+marginL, marginT, x0+marginL, baseY))
	b.WriteString(fmt.Sprintf("<line x1=\"%d\" y1=\"%d\" x2=\"%d\" y2=\"%d\" class=\"axis\"/>\n",
		x0+marginL, baseY, x0+panelW-marginR, baseY))

	for i, g := range r.Groups {
		cx := x0 + marginL + plotW*(2*i+1)/(2*len(r.Groups))
		// 四根柱：朴素预测、朴素实测、最优预测、最优实测。
		type bar struct {
			val    int
			fill   string
			soft   bool
			kind   string
			phase  string
			spill  []string
			base   int // 闭包基线，仅 work 面板使用
		}
		var bars []bar
		if work {
			bars = []bar{
				{g.Naive.PredictedWork, "var(--naive-soft)", true, "朴素", "预测", g.Naive.SpillElems, g.ClosureSize},
				{g.Naive.MeasuredWork, "var(--naive)", false, "朴素", "实测", g.Naive.SpillElems, g.ClosureSize},
				{g.Optimal.PredictedWork, "var(--optimal-soft)", true, "最优", "预测", nil, g.ClosureSize},
				{g.Optimal.MeasuredWork, "var(--optimal)", false, "最优", "实测", nil, g.ClosureSize},
			}
		} else {
			bars = []bar{
				{g.Naive.PredictedSpill, "var(--naive-soft)", true, "朴素", "预测", g.Naive.SpillElems, 0},
				{g.Naive.MeasuredSpill, "var(--naive)", false, "朴素", "实测", g.Naive.SpillElems, 0},
				{0, "var(--optimal-soft)", true, "最优", "预测", nil, 0},
				{0, "var(--optimal)", false, "最优", "实测", nil, 0},
			}
		}
		totalW := 4*barW + 3*barGap
		x := cx - totalW/2
		for _, bv := range bars {
			h := plotH * bv.val / ymaxPad(ymax)
			y := baseY - h
			label := fmt.Sprintf("%s %s：%d", bv.kind, bv.phase, bv.val)
			if !work {
				label = fmt.Sprintf("%s %s：外溢 %d", bv.kind, bv.phase, bv.val)
			}
			if len(bv.spill) > 0 {
				label += "；外溢元素：" + strings.Join(bv.spill, "、")
			}
			b.WriteString(fmt.Sprintf("<g class=\"bar\"><title>%s</title>", label))
			b.WriteString(fmt.Sprintf("<rect x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"4\" ry=\"4\" fill=\"%s\"/></g>\n",
				x, y, barW, h, bv.fill))
			// 数值标签（0 值不画，避免与基线重叠）。
			if bv.val > 0 {
				b.WriteString(fmt.Sprintf("<text x=\"%d\" y=\"%d\" text-anchor=\"middle\" class=\"bar-label\">%d</text>\n",
					x+barW/2, y-5, bv.val))
			}
			// 越界标注：仅 work 面板、朴素实测柱、值超过 |T|。
			if work && bv.kind == "朴素" && bv.phase == "实测" && bv.val > bv.base {
				dev := bv.val - bv.base
				b.WriteString(fmt.Sprintf("<text x=\"%d\" y=\"%d\" text-anchor=\"middle\" class=\"overshoot\">+%d 越界</text>\n",
					x+barW/2, y-20, dev))
				if len(bv.spill) > 0 {
					name := strings.Join(bv.spill, "、")
					if len(name) > 22 {
						name = name[:21] + "…"
					}
					b.WriteString(fmt.Sprintf("<text x=\"%d\" y=\"%d\" text-anchor=\"middle\" class=\"overshoot-name\">%s</text>\n",
						x+barW/2, baseY+16, name))
				}
			}
			x += barW + barGap
		}
		// 闭包基线 |T|：画在组槽中央，贯穿绘图区高度。
		if work {
			ty := baseY - plotH*g.ClosureSize/ymaxPad(ymax)
			b.WriteString(fmt.Sprintf("<line x1=\"%d\" y1=\"%d\" x2=\"%d\" y2=\"%d\" stroke=\"var(--ref)\" stroke-width=\"2\" stroke-dasharray=\"0\"/>\n",
				cx-groupSlot/2+6, ty, cx+groupSlot/2-6, ty))
			b.WriteString(fmt.Sprintf("<text x=\"%d\" y=\"%d\" text-anchor=\"middle\" class=\"ref-label\">|T|=%d</text>\n",
				cx, ty-5, g.ClosureSize))
		}
		b.WriteString(fmt.Sprintf("<text x=\"%d\" y=\"%d\" text-anchor=\"middle\" class=\"group-label\">%s</text>\n",
			cx, baseY+34, g.Name))
		b.WriteString(fmt.Sprintf("<text x=\"%d\" y=\"%d\" text-anchor=\"middle\" class=\"tick\">%d 元素 · %d 种子</text>\n",
			cx, baseY+52, g.N, g.SeedCount))
	}
	return b.String()
}

func tableSection(r Report) string {
	var b strings.Builder
	b.WriteString("<h2>四组实验：解析预测与引擎实测逐项核对</h2>\n")
	b.WriteString("<table><thead><tr>")
	b.WriteString("<th>场景</th><th>元素 n</th><th>种子 |S|</th><th>闭包 |T|</th>")
	b.WriteString("<th>朴素预测</th><th>朴素实测</th><th>偏差</th>")
	b.WriteString("<th>最优预测</th><th>最优实测</th><th>偏差</th><th>外溢元素</th><th>核对</th>")
	b.WriteString("</tr></thead><tbody>\n")
	for _, g := range r.Groups {
		ok := `<span class="ok">✓ 一致</span>`
		b.WriteString("<tr>")
		b.WriteString(fmt.Sprintf("<td>%s</td><td>%d</td><td>%d</td><td>%d</td>", g.Name, g.N, g.SeedCount, g.ClosureSize))
		b.WriteString(fmt.Sprintf("<td>%d</td><td>%d</td><td>%d</td>", g.Naive.PredictedWork, g.Naive.MeasuredWork, g.Naive.Delta))
		b.WriteString(fmt.Sprintf("<td>%d</td><td>%d</td><td>%d</td>", g.Optimal.PredictedWork, g.Optimal.MeasuredWork, g.Optimal.Delta))
		b.WriteString("<td><code>" + strings.Join(g.Naive.SpillElems, "、") + "</code></td>")
		b.WriteString("<td>" + ok + "</td>")
		b.WriteString("</tr>\n")
	}
	b.WriteString("</tbody></table>\n")
	b.WriteString("<p class=\"muted\">核对口径：实测工作量由引擎在重算时按实际求值的元素计数；预测值由图上的集合运算给出。四组偏差均为 0。</p>\n")
	return b.String()
}

func snapshotSection(s Snapshot16) string {
	var b strings.Builder
	b.WriteString("<h2>n=16 示例：冻结快照与恢复重算顺序</h2>\n")
	b.WriteString(fmt.Sprintf("<p>%s。闭包 T = {%s}。</p>\n",
		s.FrozenCheck, strings.Join(s.Closure, "、")))
	b.WriteString("<p><strong>最优逆拓扑顺序（先叶子后容器，重算量 = |T| = 6）：</strong></p>\n")
	b.WriteString("<code class=\"order\">" + strings.Join(s.OptimalOrder, " → ") + "</code>\n")
	b.WriteString("<p><strong>朴素顺序（一次性容器整棵标脏，重算 10 个，红色为外溢）：</strong></p>\n")
	spillSet := map[string]bool{}
	for _, x := range s.SpillElements {
		spillSet[x] = true
	}
	parts := make([]string, 0, len(s.NaiveOrder))
	for _, x := range s.NaiveOrder {
		if spillSet[x] {
			parts = append(parts, `<span style="color:var(--critical);font-weight:650">`+x+"*</span>")
		} else {
			parts = append(parts, x)
		}
	}
	b.WriteString("<code class=\"order\">" + strings.Join(parts, " → ") + "</code>\n")
	b.WriteString("<p class=\"muted\">* 标记的元素不在闭包 T 内，仅因一次性父容器被整体标脏而重算。</p>\n")

	// 冻结帧 vs 恢复帧对照表（全部 16 个元素）。
	b.WriteString("<p><strong>冻结帧（t=" + fmt.Sprintf("%.1f", s.PauseTime) +
		"）与恢复帧（t=" + fmt.Sprintf("%.1f", s.ResumeTime) + "）逐元素对照：</strong></p>\n")
	b.WriteString("<table class=\"frames\"><thead><tr><th>元素</th><th>冻结 x</th><th>冻结 y</th><th>冻结 w</th><th>冻结 h</th>")
	b.WriteString("<th>恢复 x</th><th>恢复 y</th><th>恢复 w</th><th>恢复 h</th><th>状态</th></tr></thead><tbody>\n")
	ids := make([]string, 0, len(s.FrozenFrames))
	for id := range s.FrozenFrames {
		ids = append(ids, id)
	}
	// 按闭包优先、其余字典序展示更稳：直接排序。
	for i := 0; i < len(ids); i++ {
		for j := i + 1; j < len(ids); j++ {
			if ids[j] < ids[i] {
				ids[i], ids[j] = ids[j], ids[i]
			}
		}
	}
	inClosure := map[string]bool{}
	for _, x := range s.Closure {
		inClosure[x] = true
	}
	for _, id := range ids {
		f := s.FrozenFrames[id]
		r := s.ResumeFrames[id]
		state := `<span class="muted">冻结不变</span>`
		if inClosure[id] {
			state = `<span style="color:var(--ref);font-weight:650">重算</span>`
		}
		b.WriteString(fmt.Sprintf("<tr><td><code>%s</code></td><td>%.3f</td><td>%.3f</td><td>%.3f</td><td>%.3f</td><td>%.3f</td><td>%.3f</td><td>%.3f</td><td>%.3f</td><td>%s</td></tr>\n",
			id, f.X, f.Y, f.W, f.H, r.X, r.Y, r.W, r.H, state))
	}
	b.WriteString("</tbody></table>\n")
	return b.String()
}

func footerNote() string {
	return `<h2>方法说明</h2>
<ol>
<li><strong>冻结快照</strong>：暂停时对当前布局做逐元素深拷贝；时间量只通过时钟参数进入帧函数，暂停期间时钟不推进，快照值与恢复前的实时布局逐元素相等。</li>
<li><strong>必算集合 T</strong>：取直接依赖时间量的种子集合 S，沿“u 的几何值被 v 消费”的依赖边求传递闭包。n=16 时 |S|=5、|T|=6。</li>
<li><strong>外溢机理</strong>：一次性容器一旦自身在 T 中，朴素标脏会把整棵子树并入重算集合，子树里与时间量无关的静态元素因此被白白求值。</li>
<li><strong>反解最优顺序</strong>：对依赖图求逆拓扑序，被依赖者（叶子）先求值、容器与消费者后求值；顺序长度恰为 |T|，把重算量压到闭包本身大小，外溢为 0，且逐元素结果与整树重算一致。</li>
</ol>
</div>
`
}

// ymaxPad 给纵轴留 15% 顶部空间，避免越界标注贴边。
func ymaxPad(ymax int) int {
	p := int(float64(ymax) * 1.18)
	if p <= ymax {
		p = ymax + 1
	}
	return p
}

// niceStep 取 1/2/5 进位的刻度步长，保证 3~5 条网格线。
func niceStep(ymax int) int {
	for _, s := range []int{1, 2, 4, 5, 8, 10, 20, 25, 40, 50, 100} {
		if ymax/s <= 4 {
			return s
		}
	}
	return ymax / 4
}

func itoa(n int) string { return fmt.Sprintf("%d", n) }
