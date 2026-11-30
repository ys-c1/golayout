#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""血量文本宽度：四组（上限 × 小数位）的像素核对截图与图表。

模型（与 internal/hptext 一致）：
- 等宽字格，每格 9 px；小数点也占一格；小数位 0 时无小数点；
- 文本宽 = 整数位宽 + 小数位宽 + 小数点宽；
- 数字框宽 63 px（7 格）。

本脚本用 DejaVu Sans Mono 渲染：字号选到每字符前进宽度恰为
SCALE×9 设备像素，于是屏幕上每个字符正好占一格，可把“模型宽”与
“实测宽”逐格核对。输出：
  img/G1..G4.png      四组满血文本 + 63px 数字框（超框标红）
  img/frame_table.json 逐组实测宽（逻辑 px）与是否超框
  img/width_vs_places.png, img/readability.png
"""
import json
import os

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from PIL import Image, ImageDraw, ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
IMG = os.path.join(HERE, "img")
os.makedirs(IMG, exist_ok=True)

FONT_PATH = "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf"
CJK_PATH = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"
CELL = 9            # 逻辑字格宽 px
SCALE = 4           # 截图放大倍数
DEV_CELL = CELL * SCALE
BOX_CELLS = 7       # 数字框 7 格 = 63 px
BOX_W = CELL * BOX_CELLS
RHO = 1e-5

CAPS = [1000, 10000]
PLACES = [1, 2]

# matplotlib 中文标签
from matplotlib import font_manager
if os.path.exists(CJK_PATH):
    font_manager.fontManager.addfont(CJK_PATH)
    plt.rcParams["font.sans-serif"] = ["Noto Sans CJK SC", "DejaVu Sans"]
plt.rcParams["axes.unicode_minus"] = False


def fmt(cap, p):
    return str(cap) if p == 0 else f"{cap}." + "0" * p


def int_digits(cap):
    return len(str(cap))


def model_parts(cap, p):
    i = int_digits(cap) * CELL
    f = p * CELL
    d = CELL if p > 0 else 0
    return i, f, d, i + f + d


def font_at(cell_px):
    """选一个字号，使等宽字体的单字符前进宽度恰为 cell_px 设备像素。

    PIL 接受浮点字号；按 0.1pt 搜索，取前进宽度误差最小的字号，
    使每个字符精确落在 cell_px 的格子里（实测宽与模型宽可逐格对上）。
    """
    probe = ImageFont.truetype(FONT_PATH, 200)
    adv = probe.getlength("0")  # 200px 字号下的前进宽度
    center = 200 * cell_px / adv
    best = None
    i = int(round(center * 10)) - 60
    for k in range(i, i + 121):
        size = k / 10.0
        f = ImageFont.truetype(FONT_PATH, size)
        err = abs(f.getlength("0") - cell_px)
        if best is None or err < best[0]:
            best = (err, size, f)
    return best[2], round(best[1], 1)


FONT, FONT_SIZE = font_at(DEV_CELL)

# 配色（与 dataviz 默认调色板一致的中性墨/强调）
INK = (28, 28, 30)
MUTED = (130, 130, 138)
FRAME = (60, 60, 70)
FITS_BG = (232, 240, 236)
OVER_BG = (250, 232, 232)
OVER_INK = (190, 40, 40)
ACCENT = (38, 84, 124)
ALT = (150, 90, 40)

# matplotlib 用十六进制串（参考调色板 slots 1–2，已过 palette validator）
HX_ACCENT = "#2a78d6"
HX_ALT = "#eb6834"
HX_MUTED = "#82828a"
HX_GRID = "#e6e6e6"


def render_group(cap, p):
    text = fmt(cap, p)
    i, f, d, w = model_parts(cap, p)
    over = w > BOX_W
    pad = 2 * DEV_CELL
    text_w_dev = int(round(FONT.getlength(text)))
    label = f"{text}  model={w}px  box={BOX_W}px  " + (f"OVER +{w - BOX_W}px" if over else f"fit, slack {BOX_W - w}px")
    label_font = ImageFont.truetype(FONT_PATH, 26)
    label_w = int(round(label_font.getlength(label)))
    img_w = pad + max(BOX_W * SCALE, text_w_dev, label_w) + pad
    label_h = 60
    box_h = DEV_CELL + 24
    img_h = label_h + box_h + 2 * pad
    bg = OVER_BG if over else FITS_BG
    im = Image.new("RGB", (img_w, img_h), bg)
    dr = ImageDraw.Draw(im)

    x0 = pad
    y0 = label_h + 20               # 框顶
    yb = y0 + box_h                 # 框底
    # 数字框（63px → 252 设备像素），高度盖住整行字
    dr.rectangle([x0, y0, x0 + BOX_W * SCALE, yb], outline=FRAME, width=2)
    # 文本：以框顶为基线锚点
    color = OVER_INK if over else INK
    dr.text((x0 + 4, y0 + 2), text, font=FONT, fill=color)

    # 逐格刻度跨在框的上下沿，帮助目测每格边界
    for k in range(BOX_CELLS + 1):
        xx = x0 + k * DEV_CELL
        dr.line([xx, y0, xx, y0 + 14], fill=MUTED)
        dr.line([xx, yb - 14, xx, yb], fill=MUTED)

    # 超框时把溢出部分用红框标出
    if over:
        ox = x0 + BOX_W * SCALE
        dr.rectangle([ox, y0, x0 + text_w_dev, yb], outline=OVER_INK, width=3)
        dr.line([ox, y0, ox, yb], fill=OVER_INK, width=3)

    label = f"{text}  model={w}px  box={BOX_W}px  " + (f"OVER +{w - BOX_W}px" if over else f"fit, slack {BOX_W - w}px")
    dr.text((x0, 14), label, font=label_font, fill=color)

    name = f"G_{cap}_{p}.png"
    im.save(os.path.join(IMG, name))

    measured = text_w_dev / SCALE
    return {
        "cap": cap, "places": p, "text": text, "chars": len(text),
        "model_width": w, "measured_width": round(measured, 3),
        "model_minus_measured": round(w - measured, 3),
        "box": BOX_W, "fits": not over, "over_by": max(0, w - BOX_W),
        "file": name,
    }


def plot_width_vs_places(rows):
    """宽 vs 小数位：线性、斜率 9px/位（0→1 多一个小数点）。"""
    fig, ax = plt.subplots(figsize=(6.6, 4.0), dpi=150)
    ps = list(range(0, 5))
    colors = {1000: HX_ACCENT, 10000: HX_ALT}
    for cap in CAPS:
        ws = [model_parts(cap, p)[3] for p in ps]
        ax.plot(ps, ws, marker="o", ms=6, lw=2, color=colors[cap], label=f"上限 {cap}")
        for p, w in zip(ps, ws):
            if p > 0:
                ax.annotate(f"{w:.0f}", (p, w), textcoords="offset points",
                            xytext=(0, 7), ha="center", fontsize=8, color=colors[cap])
    ax.axhline(BOX_W, color=HX_MUTED, ls="--", lw=1.2)
    ax.text(4.02, BOX_W + 1.5, "框宽 63px", color=HX_MUTED, fontsize=8, va="bottom", ha="right")
    ax.set_xlabel("小数位 p")
    ax.set_ylabel("文本宽 (px)")
    ax.set_title("宽度：每加一位 +9px（线性）", fontsize=11)
    ax.set_xticks(ps)
    ax.grid(True, color=HX_GRID, lw=0.8)
    ax.spines["top"].set_visible(False)
    ax.spines["right"].set_visible(False)
    ax.legend(frameon=False, fontsize=9)
    fig.tight_layout()
    fig.savefig(os.path.join(IMG, "width_vs_places.png"))
    plt.close(fig)


def readability(cap, p, rho):
    x = max(10 ** (-p), cap * rho)
    return max(0.0, 1 - x)


def plot_readability():
    """可读性 R(p) 与逐档增量：增量几何递减、到可辨极限归零。"""
    fig, (a1, a2) = plt.subplots(1, 2, figsize=(10.2, 4.0), dpi=150)
    ps = list(range(0, 6))
    colors = {1000: HX_ACCENT, 10000: HX_ALT}
    for cap in CAPS:
        R = [readability(cap, p, RHO) for p in ps]
        a1.plot(ps, R, marker="o", ms=6, lw=2, color=colors[cap], label=f"上限 {cap}")
        gains = [readability(cap, p + 1, RHO) - readability(cap, p, RHO) for p in ps[:-1]]
        a2.plot(ps[:-1], gains, marker="o", ms=6, lw=2, color=colors[cap], label=f"上限 {cap}")
    a1.set_xlabel("小数位 p")
    a1.set_ylabel("可读性 R(p)")
    a1.set_title("可读性：单调饱和", fontsize=11)
    a2.set_xlabel("小数位 p")
    a2.set_ylabel("增量 R(p+1)−R(p)")
    a2.set_title("逐档增量：按 1/10 递减，归零即饱和", fontsize=11)
    for ax in (a1, a2):
        ax.set_xticks(ps)
        ax.grid(True, color=HX_GRID, lw=0.8)
        ax.spines["top"].set_visible(False)
        ax.spines["right"].set_visible(False)
        ax.legend(frameon=False, fontsize=9)
    fig.tight_layout()
    fig.savefig(os.path.join(IMG, "readability.png"))
    plt.close(fig)


def main():
    rows = [render_group(c, p) for c in CAPS for p in PLACES]
    with open(os.path.join(IMG, "frame_table.json"), "w", encoding="utf-8") as fh:
        json.dump({"font_size": FONT_SIZE, "cell_dev": DEV_CELL, "box": BOX_W,
                   "rho": RHO, "rows": rows}, fh, ensure_ascii=False, indent=2)
    plot_width_vs_places(rows)
    plot_readability()
    print(f"font_size={FONT_SIZE}  advance={FONT.getlength('0'):.3f}dev = {FONT.getlength('0')/SCALE:.3f}px/cell")
    for r in rows:
        print(f"{r['text']:>10}  model={r['model_width']:>4.0f}px  measured={r['measured_width']:>6.2f}px  "
              f"Δ={r['model_minus_measured']:+.2f}  "
              + ("OVER +%dpx" % r["over_by"] if not r["fits"] else "fit"))


if __name__ == "__main__":
    main()
