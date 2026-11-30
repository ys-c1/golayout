#!/usr/bin/env python3
"""根据 measure.json 生成两张静态 SVG:
  1. capacity.svg  四组字号: 单行容量上界 C0、实测折行行数 vs 容量下界行数
  2. wrapping.svg  18px 与 26px 两行折行示意图: 末字后沿 δ 空白可视化
建议以 `python3 -I` 运行。
"""
import json
import sys

SITE = "/home/ys/.local/lib/python3.14/site-packages"
if SITE not in sys.path:
    sys.path.insert(0, SITE)

BASE = "/home/ys/feedback/uidreczz28fXZzVzKXF/artifacts/caption"
MEASURE = f"{BASE}/measure.json"

# dataviz 参考调色板(浅色, 已通过 validate_palette.js 校验)
SURFACE = "#fcfcfb"
INK = "#0b0b0b"
INK2 = "#52514e"
MUTED = "#898781"
GRID = "#e7e6e2"
AXIS = "#c3c2b7"
BLUE = "#2a78d6"
ORANGE = "#eb6834"
BLUE_FAINT = "#2a78d6"
WHITE_GAP = "#f0efec"
FONT_FAMILY = "Noto Sans CJK SC, Source Han Sans SC, system-ui, sans-serif"


def esc(s):
    return str(s).replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")


def capacity_svg(d):
    rows = d["rows"]
    W, H = 780, 500
    x0, x1 = 72, 732
    y_base, y_top = 380, 78
    y_max = 18
    groups = len(rows)
    slot = (x1 - x0) / groups
    bw = 22
    gap = 10

    def y(v):
        return y_base - (v / y_max) * (y_base - y_top)

    p = [f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" viewBox="0 0 {W} {H}" font-family="{FONT_FAMILY}">']
    p.append(f'<rect width="{W}" height="{H}" fill="{SURFACE}"/>')
    p.append(f'<text x="{x0}" y="30" font-size="16" font-weight="600" fill="{INK}">字幕单行容量上界与空格优先折行实测（框宽 {d["box"]} px = 屏宽 {int(d["screen"])} 的六成）</text>')
    p.append(f'<text x="{x0}" y="50" font-size="12" fill="{INK2}">语料 {d["T"]} 字 / {d["spaceCount"]} 个词间空格 · {esc(d["font"])} · 断行按空格优先，整词超框才硬切 · δ = 框宽 − 末字后沿</text>')

    for tick in range(0, y_max + 1, 3):
        yy = y(tick)
        p.append(f'<line x1="{x0}" y1="{yy:.1f}" x2="{x1}" y2="{yy:.1f}" stroke="{GRID}" stroke-width="1"/>')
        p.append(f'<text x="{x0 - 10}" y="{yy + 4:.1f}" font-size="11" fill="{INK2}" text-anchor="end">{tick}</text>')
    p.append(f'<line x1="{x0}" y1="{y_base}" x2="{x1}" y2="{y_base}" stroke="{AXIS}" stroke-width="1.2"/>')
    p.append(f'<text x="{x0 - 46}" y="{(y_base + y_top) / 2:.0f}" font-size="11" fill="{INK2}" transform="rotate(-90 {x0 - 46} {(y_base + y_top) / 2:.0f})" text-anchor="middle">行数 / 单行字数</text>')

    for i, r in enumerate(rows):
        cx = x0 + slot * (i + 0.5)
        x_l = cx - bw - gap / 2
        x_r = cx + gap / 2
        # 容量下界行数 Lcap (浅蓝柱) 与实测行数 L (橙柱)
        for x, val, color, op in ((x_l, r["Lcap"], BLUE, 0.30), (x_r, r["lines"], ORANGE, 1.0)):
            yy = y(val)
            p.append(f'<rect x="{x:.1f}" y="{yy:.1f}" width="{bw}" height="{y_base - yy:.1f}" rx="4" fill="{color}" fill-opacity="{op}"/>')
            p.append(f'<text x="{x + bw / 2:.1f}" y="{yy - 6:.1f}" font-size="11" font-weight="600" fill="{INK}" text-anchor="middle">{val}</text>')
        # C0 用蓝色横线(全宽 2*bw+gap)标注
        c_y = y(r["C0"])
        p.append(f'<line x1="{x_l:.1f}" y1="{c_y:.1f}" x2="{x_r + bw:.1f}" y2="{c_y:.1f}" stroke="{BLUE}" stroke-width="2.5" stroke-linecap="round"/>')
        p.append(f'<text x="{cx:.1f}" y="{c_y - 7:.1f}" font-size="10.5" fill="{BLUE}" text-anchor="middle">C₀={r["C0"]}</text>')
        # x 轴组标签
        p.append(f'<text x="{cx:.1f}" y="{y_base + 22}" font-size="12.5" font-weight="600" fill="{INK}" text-anchor="middle">{r["size"]} px</text>')
        p.append(f'<text x="{cx:.1f}" y="{y_base + 40}" font-size="10.5" fill="{INK2}" text-anchor="middle">实测 {r["lines"]} 行 · 硬折 {r["linesHard"]} 行</text>')
        p.append(f'<text x="{cx:.1f}" y="{y_base + 56}" font-size="10.5" fill="{INK2}" text-anchor="middle">δ̄={r["dBarNom"]:.1f}px（{r["dBarNom"] / r["size"]:.2f} 字宽）</text>')
        p.append(f'<text x="{cx:.1f}" y="{y_base + 72}" font-size="10.5" fill="{INK2}" text-anchor="middle">字宽 RMS 误差 {r["glyphRmsWidthErr"] * 100:.3f}%</text>')

    leg_y = H - 26
    items = [
        (BLUE, 0.30, "容量下界行数 L_cap = ⌈T / C₀⌉"),
        (ORANGE, 1.0, "空格优先实测行数 L"),
    ]
    lx = x0
    for color, op, label in items:
        p.append(f'<rect x="{lx}" y="{leg_y - 9}" width="12" height="12" rx="2.5" fill="{color}" fill-opacity="{op}"/>')
        p.append(f'<text x="{lx + 18}" y="{leg_y + 1}" font-size="11.5" fill="{INK2}">{esc(label)}</text>')
        lx += 250
    p.append(f'<line x1="{lx}" y1="{leg_y - 3}" x2="{lx + 22}" y2="{leg_y - 3}" stroke="{BLUE}" stroke-width="2.5" stroke-linecap="round"/>')
    p.append(f'<text x="{lx + 28}" y="{leg_y + 1}" font-size="11.5" fill="{INK2}">单行容量上界 C₀ = ⌊W / s⌋</text>')
    p.append("</svg>")
    return "\n".join(p)


def wrapping_svg(d):
    """18px 与 26px 各取代表性两行, 用等比缩放画框宽与 δ 空白。"""
    rows = {r["size"]: r for r in d["rows"]}
    W, H = 820, 520
    x0 = 90
    box_w = 560  # 框宽 W 的绘图长度
    scale = box_w / d["box"]
    p = [f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" viewBox="0 0 {W} {H}" font-family="{FONT_FAMILY}">']
    p.append(f'<rect width="{W}" height="{H}" fill="{SURFACE}"/>')
    p.append(f'<text x="{x0}" y="30" font-size="16" font-weight="600" fill="{INK}">折行处空白 δ：框宽减去最后一个字的墨水后沿</text>')
    p.append(f'<text x="{x0}" y="50" font-size="12" fill="{INK2}">框宽 W = {d["box"]} px（屏宽六成）· 灰块为每行 δ 空白 · 蓝为文本实际占用 · 绘图按 {scale:.2f} px/px 等比放大</text>')

    y = 86
    for size in (18, 26):
        r = rows[size]
        p.append(f'<text x="{x0}" y="{y - 12}" font-size="13" font-weight="600" fill="{INK}">字号 {size} px · 单行容量上界 C₀ = {r["C0"]} 字 · 实测 {r["lines"]} 行（硬折 {r["linesHard"]} 行，多 {r["extra"]} 行）</text>')
        # 取前两行 + 最宽 δ 的一行, 最多展示 3 行
        idxs = list(range(min(2, len(r["lineTexts"]))))
        max_i = max(range(len(r["lineTexts"])), key=lambda k: r["lineWhiteNom"][k])
        if max_i not in idxs:
            idxs.append(max_i)
        for k in idxs:
            ln = r["lineTexts"][k]
            delta = r["lineWhiteNom"][k]
            used = d["box"] - delta
            # 框
            p.append(f'<rect x="{x0}" y="{y}" width="{box_w}" height="34" rx="4" fill="none" stroke="{AXIS}" stroke-width="1.2"/>')
            # 文本占用
            uw = used * scale
            p.append(f'<rect x="{x0}" y="{y}" width="{uw:.1f}" height="34" rx="4" fill="{BLUE}" fill-opacity="0.16"/>')
            # δ 空白
            p.append(f'<rect x="{x0 + uw:.1f}" y="{y}" width="{delta * scale:.1f}" height="34" rx="4" fill="{WHITE_GAP}"/>')
            # 末字后沿竖线
            p.append(f'<line x1="{x0 + uw:.1f}" y1="{y - 3}" x2="{x0 + uw:.1f}" y2="{y + 37}" stroke="{ORANGE}" stroke-width="1.6"/>')
            p.append(f'<text x="{x0 + 8}" y="{y + 22}" font-size="12.5" fill="{INK}">{esc(ln)}</text>')
            label_x = min(x0 + uw + (delta * scale) / 2, x0 + box_w - 6)
            if delta * scale > 46:
                p.append(f'<text x="{label_x:.1f}" y="{y + 22}" font-size="11" fill="{INK2}" text-anchor="middle">δ={delta:.1f}px</text>')
            else:
                p.append(f'<text x="{x0 + box_w + 8}" y="{y + 22}" font-size="11" fill="{ORANGE}">δ={delta:.1f}px</text>')
            y += 46
        # 汇总条
        dbar = r["dBarNom"]
        p.append(f'<text x="{x0}" y="{y + 4}" font-size="11.5" fill="{INK2}">合计 D = {r["D_nom"]:.1f} px · 均值 δ̄ = {dbar:.1f} px ≈ {dbar / size:.2f} 个字宽 · 容量抬高（槽位）(L−1)·C₀ = {r["raiseSlots"]} 字，断行口径净增 {r["raiseCharsStrict"]:.1f} 字宽（整框口径 {r["raiseCharsLoose"]:.1f}）</text>')
        y += 34
        if size == 18:
            p.append(f'<line x1="{x0}" y1="{y + 6}" x2="{x0 + box_w}" y2="{y + 6}" stroke="{GRID}" stroke-width="1"/>')
            y += 30

    p.append("</svg>")
    return "\n".join(p)


def main():
    with open(MEASURE, encoding="utf-8") as fh:
        d = json.load(fh)
    with open(f"{BASE}/capacity.svg", "w", encoding="utf-8") as fh:
        fh.write(capacity_svg(d))
    with open(f"{BASE}/wrapping.svg", "w", encoding="utf-8") as fh:
        fh.write(wrapping_svg(d))
    print("wrote capacity.svg and wrapping.svg")


if __name__ == "__main__":
    main()
