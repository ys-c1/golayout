# -*- coding: utf-8 -*-
"""技能描述面板末行裁切回归：几何建模、数值核对、对照截图渲染。

模型坐标（单位 px，原点在面板左上角，y 向下）：
  H   面板高度（固定）
  t   内容顶距（设计上底边内距也应为 t）
  缺陷写法：可用高 A_bug = H - t  —— 末行底边 = 面板高 - 内容顶距
  正确写法：可用高 A_fix = H - 2t
  s   字号；k 行距系数；行高 lh = s*k（继承字号小数）
  n   实际渲染行数（渲染器按上取整取整行）
  末行底边 y_b = t + n*lh；物理下沿 y = H
  越界量 Delta = y_b - H = n*lh - (H - t) = n*lh - A_bug
"""
import json
import math
import os

from PIL import Image, ImageChops, ImageDraw, ImageFont

OUT = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))),
                   "artifacts", "linefit")
os.makedirs(OUT, exist_ok=True)

# ---- 基准参数（缺陷单复现环境，单位 px）-----------------------------------
H = 120.0          # 面板高度（现状固定值）
T = 12.0           # 内容顶距
A_BUG = H - T      # 缺陷代码给文本容器的可用高 = 108
A_FIX = H - 2 * T  # 正确可用高 = 96
ENV = 200.0        # 面板+技能栏纵向总预算（取舍分析用）
B_MIN = 40.0       # 技能栏最小可接受高
H_MAX = ENV - B_MIN  # 面板允许的最大高 = 160

CASES = [  # (字号 s, 行距系数 k)
    (16, 1.4),
    (16, 1.5),
    (18, 1.4),
    (18, 1.5),
]
LINE_GROUPS = [5, 6, 7, 8]  # 四组行数

FONT_PATH = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"


def f(size, idx=0):
    return ImageFont.truetype(FONT_PATH, size)


# ---- 1. 行高与小数继承 -----------------------------------------------------
line_heights = []
for s, k in CASES:
    lh = s * k
    line_heights.append({
        "s": s, "k": k, "lh": lh,
        "integer": abs(lh - round(lh)) < 1e-9,
    })

# ---- 2. 缺陷容器可容纳行数（一般不是整数）---------------------------------
fit_bug, fit_fix = [], []
for c in line_heights:
    lh = c["lh"]
    fit_bug.append({"lh": lh, "q_bug": A_BUG / lh,
                    "ceil": math.ceil(A_BUG / lh),
                    "is_integer": abs(A_BUG / lh - round(A_BUG / lh)) < 1e-9})
    fit_fix.append({"lh": lh, "q_fix": A_FIX / lh,
                    "floor": math.floor(A_FIX / lh)})

# ---- 3. 四组行数越界量 Delta -----------------------------------------------
overrun = []  # n -> 四种行高各自的 Delta
for n in LINE_GROUPS:
    row = {"n": n, "cells": []}
    for c in line_heights:
        lh = c["lh"]
        yb = T + n * lh                 # 末行底边
        delta = yb - H                  # 越过物理下沿的像素
        row["cells"].append({
            "s": c["s"], "k": c["k"], "lh": lh,
            "yb": yb, "delta": delta,
            "delta_lines": delta / lh,
            "over_one_line": delta > lh + 1e-9,
        })
    overrun.append(row)

# ---- 4. 面板高度下界反解 H_min(n) = 2t + n*lh -----------------------------
hmin = []
for n in LINE_GROUPS:
    row = {"n": n, "cells": []}
    for c in line_heights:
        lh = c["lh"]
        exact = 2 * T + n * lh
        row["cells"].append({"lh": lh, "h_min_exact": exact,
                             "h_min_px": math.ceil(exact)})
    hmin.append(row)

# 最大可容纳行数：H_min(n) <= H_MAX
nmax = []
for c in line_heights:
    lh = c["lh"]
    n_keep = math.floor((H_MAX - 2 * T) / lh)
    nmax.append({"lh": lh, "n_max": n_keep,
                 "h_min_at_nmax": math.ceil(2 * T + n_keep * lh),
                 "bar_at_nmax": ENV - math.ceil(2 * T + n_keep * lh)})

data = {
    "params": {"H": H, "t": T, "A_bug": A_BUG, "A_fix": A_FIX,
               "envelope": ENV, "bar_min": B_MIN, "H_max": H_MAX},
    "line_heights": line_heights,
    "fit_bug": fit_bug,
    "fit_fix": fit_fix,
    "overrun": overrun,
    "hmin": hmin,
    "nmax": nmax,
}
with open(os.path.join(OUT, "tables.json"), "w", encoding="utf-8") as fp:
    json.dump(data, fp, ensure_ascii=False, indent=2)

# ============================== 截图渲染 ====================================
COL_NORMAL = (38, 50, 66)
COL_PANEL_BG = (250, 250, 252)
COL_PANEL_BORDER = (70, 82, 105)
COL_EDGE = (200, 48, 48)
COL_SAFE = (40, 130, 90)
COL_HEADER = (235, 238, 245)
COL_GREY = (90, 96, 110)
SAMPLE = ("技能描述：主动施放后为周围友方单位恢复生命值并附加护盾，"
          "持续期间每零点五秒结算一次治疗量，效果受法术强度加成。")


def rgba(col, a=255):
    return tuple(col) + (a,)


def measure(draw, txt, font):
    return draw.textlength(txt, font=font)


def render_panel(s, k, lh, n, scale=2, cell_w=600):
    """渲染单个迷你面板：真实面板裁切 + 越界鬼影 + 尺寸标注，高度随越界量自适应。"""
    font_h, font_s = f(18), f(14)
    font_g = f(int(round(s * scale * 0.86)))
    px, py = 70, 56
    pw = cell_w - px - 150                 # 右侧留 150px 给 Δ 标注
    ph = int(H * scale)
    yb = T + n * lh
    delta = yb - H
    panel_bottom = py + ph
    ghost_bottom = max(panel_bottom, py + int(math.ceil(yb * scale)) + 24)
    cell_h = ghost_bottom + 44

    img = Image.new("RGBA", (cell_w, cell_h), rgba((255, 255, 255)))
    d = ImageDraw.Draw(img)

    d.rectangle([0, 0, cell_w, 40], fill=rgba(COL_HEADER))
    d.text((12, 9), f"s={s}　k={k}　lh={lh:g}px　n={n}",
           font=font_h, fill=rgba((30, 38, 55)))

    d.rectangle([px, py, px + pw, panel_bottom], fill=rgba(COL_PANEL_BG),
                outline=rgba(COL_PANEL_BORDER), width=2)

    # 整段文字画在独立图层
    txt_layer = Image.new("RGBA", (cell_w, cell_h), (0, 0, 0, 0))
    tl = ImageDraw.Draw(txt_layer)
    gap = (lh - s) / 2.0
    # 按面板可用宽度截断每行示例文字
    max_w = pw - 20
    for i in range(n):
        top = py + (T + i * lh + gap) * scale
        prefix = f"第{i + 1}行 "
        avail = max_w - measure(tl, prefix, font_g)
        cut = 0
        body = ""
        while cut < len(SAMPLE) and measure(tl, body + SAMPLE[cut], font_g) <= avail:
            body += SAMPLE[cut]
            cut += 1
        tl.text((px + 10, top), prefix + body, font=font_g, fill=rgba(COL_NORMAL))
    img.alpha_composite(txt_layer)

    # 鬼影：仅面板下沿以下、35% 透明
    ghost = txt_layer.copy()
    _, _, _, a = ghost.split()
    region = Image.new("L", (cell_w, cell_h), 0)
    ImageDraw.Draw(region).rectangle([px, panel_bottom, px + pw, cell_h], fill=255)
    ghost.putalpha(ImageChops.multiply(Image.eval(a, lambda v: int(v * 0.35)),
                                       region))
    img.alpha_composite(ghost)

    # 刻度线
    y_top = py + T * scale
    d.line([px - 8, y_top, px, y_top], fill=rgba(COL_PANEL_BORDER), width=2)
    d.line([px + pw, y_top, px + pw + 8, y_top], fill=rgba(COL_PANEL_BORDER), width=2)

    y_safe = py + (H - T) * scale
    for x in range(px, px + pw, 12):
        d.line([x, y_safe, min(x + 7, px + pw), y_safe],
               fill=rgba(COL_SAFE), width=2)
    d.line([px, panel_bottom, px + pw, panel_bottom], fill=rgba(COL_EDGE), width=3)

    # 右侧 Δ 标注（独立留白区，不压字）
    x_arr = px + pw + 34
    if delta > 0:
        y_yb = py + int(round(yb * scale))
        span = y_yb - panel_bottom
        if span < 16:
            # 越界不足 8 模型像素，箭头画不下：用单个下指三角标记
            d.polygon([(x_arr - 6, panel_bottom), (x_arr + 6, panel_bottom),
                       (x_arr, panel_bottom + 10)], fill=rgba(COL_EDGE))
        else:
            y_a, y_b = panel_bottom + 7, y_yb - 7
            d.line([x_arr, y_a, x_arr, y_b], fill=rgba(COL_EDGE), width=2)
            d.polygon([(x_arr - 5, panel_bottom + 6), (x_arr + 5, panel_bottom + 6),
                       (x_arr, panel_bottom)], fill=rgba(COL_EDGE))
            d.polygon([(x_arr - 5, y_yb - 6), (x_arr + 5, y_yb - 6),
                       (x_arr, y_yb)], fill=rgba(COL_EDGE))
        tag1 = f"Δ={delta:g}px"
        tag2 = f"{delta / lh:.2f} 行"
        d.text((x_arr + 10, (panel_bottom + y_yb) / 2 - 18), tag1,
               font=font_s, fill=rgba(COL_EDGE))
        d.text((x_arr + 10, (panel_bottom + y_yb) / 2 + 2), tag2,
               font=font_s, fill=rgba(COL_EDGE))
    else:
        d.text((x_arr, panel_bottom - 8), "未越界", font=font_s,
               fill=rgba(COL_SAFE))

    note = (f"yb=t+n·lh={T:g}+{n}×{lh:g}={yb:g}px；H={H:g}px；"
            f"绿虚线 H−t={H - T:g}px")
    d.text((px, cell_h - 24), note, font=font_s, fill=rgba(COL_GREY))
    return img


for n in LINE_GROUPS:
    cells = [render_panel(s, k, s * k, n) for s, k in CASES]
    col_w = max(im.width for im in cells)
    row_h = max(im.height for im in cells) + 12
    grid = Image.new("RGBA", (col_w * 2 + 36, row_h * 2 + 24),
                     rgba((255, 255, 255)))
    for idx, im in enumerate(cells):
        x = 12 + (idx % 2) * (col_w + 12)
        y = 12 + (idx // 2) * row_h
        grid.alpha_composite(im, (x, y))
    grid.convert("RGB").save(os.path.join(OUT, f"lines_n{n}.png"))


# ---- 主图：n=5、lh=24 的半行裁切（缺陷单现象）-----------------------------
def render_hero():
    scale = 3
    w, h = 920, 640
    img = Image.new("RGBA", (w, h), rgba((255, 255, 255)))
    d = ImageDraw.Draw(img)
    title_f, lab_f = f(24), f(17)
    glyph_f = f(int(16 * scale * 0.86))
    d.text((28, 18), "复现主图：s=16, k=1.5, lh=24px, n=5 —— 末行被切掉半行",
           font=title_f, fill=rgba((30, 38, 55)))

    px, py, pw = 200, 110, 560
    ph = int(H * scale)
    d.rectangle([px, py, px + pw, py + ph], fill=rgba(COL_PANEL_BG),
                outline=rgba(COL_PANEL_BORDER), width=2)

    txt_layer = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    tl = ImageDraw.Draw(txt_layer)
    gap = (24 - 16) / 2.0
    max_w = pw - 24
    for i in range(5):
        top = py + (T + i * 24 + gap) * scale
        prefix = f"第{i + 1}行 "
        avail = max_w - measure(tl, prefix, glyph_f)
        cut, body = 0, ""
        while cut < len(SAMPLE) and measure(tl, body + SAMPLE[cut], glyph_f) <= avail:
            body += SAMPLE[cut]
            cut += 1
        tl.text((px + 12, top), prefix + body, font=glyph_f, fill=rgba(COL_NORMAL))
    img.alpha_composite(txt_layer)
    ghost = txt_layer.copy()
    _, _, _, a = ghost.split()
    region = Image.new("L", (w, h), 0)
    ImageDraw.Draw(region).rectangle([px, py + ph, px + pw, h], fill=255)
    ghost.putalpha(ImageChops.multiply(Image.eval(a, lambda v: int(v * 0.35)),
                                       region))
    img.alpha_composite(ghost)

    y_safe = py + (H - T) * scale
    for x in range(px, px + pw, 14):
        d.line([x, y_safe, min(x + 8, px + pw), y_safe],
               fill=rgba(COL_SAFE), width=2)
    d.line([px, py + ph, px + pw, py + ph], fill=rgba(COL_EDGE), width=3)

    def vdim(x, y1, y2, txt, col):
        d.line([x, y1, x, y2], fill=rgba(col), width=2)
        d.polygon([(x - 6, y1 + 7), (x + 6, y1 + 7), (x, y1)], fill=rgba(col))
        d.polygon([(x - 6, y2 - 7), (x + 6, y2 - 7), (x, y2)], fill=rgba(col))
        d.text((x + 10, (y1 + y2) / 2 - 11), txt, font=lab_f, fill=rgba(col))

    vdim(110, py, py + T * scale, f"t={T:g}px", COL_PANEL_BORDER)
    vdim(156, py, py + ph, f"H={H:g}px", COL_PANEL_BORDER)
    yb = T + 5 * 24
    vdim(px + pw + 20, py + ph, py + yb * scale, "Δ=12px\n=0.5 行", COL_EDGE)

    d.text((px, py + ph + 56),
           "绿虚线＝设计安全下沿 H−t=108px；红实线＝物理下沿 H=120px；\n"
           "半透明部分＝被面板裁掉的末行下半截（12px，恰为半行）。",
           font=lab_f, fill=rgba(COL_GREY))
    img.convert("RGB").save(os.path.join(OUT, "hero_n5_halfline.png"))


render_hero()


# ---- 取舍图：H_min 随行数线性上升 vs 面板上界 H_max ------------------------
def render_tradeoff():
    w, h = 1080, 720
    img = Image.new("RGBA", (w, h), rgba((255, 255, 255)))
    d = ImageDraw.Draw(img)
    title_f, lab_f, tick_f = f(23), f(16), f(14)
    d.text((28, 16), "取舍：面板高度下界 H_min(n)=2t+n·lh 与面板上界 H_max=160px",
           font=title_f, fill=rgba((30, 38, 55)))

    ox, oy, pw, ph = 90, 110, 760, 480
    n0, n1, y0, y1 = 4.6, 8.4, 100.0, 250.0

    def X(n):
        return ox + (n - n0) / (n1 - n0) * pw

    def Y(v):
        return oy + ph - (v - y0) / (y1 - y0) * ph

    d.rectangle([ox, oy, ox + pw, oy + ph], outline=rgba((170, 176, 188)), width=2)
    for v in range(100, 251, 25):
        yy = Y(v)
        d.line([ox, yy, ox + pw, yy], fill=rgba((232, 234, 240)), width=1)
        d.text((ox - 42, yy - 9), f"{v}", font=tick_f, fill=rgba(COL_GREY))
    for n in LINE_GROUPS:
        xx = X(n)
        d.line([xx, oy, xx, oy + ph], fill=rgba((232, 234, 240)), width=1)
        d.text((xx - 12, oy + ph + 8), f"n={n}", font=tick_f, fill=rgba(COL_GREY))
    d.text((ox - 70, oy - 28), "H_min(px)", font=lab_f, fill=rgba(COL_GREY))

    # H_max 红色不可行带（ImageDraw 不做 alpha 混合，直接用预混淡红色）
    yh = Y(H_MAX)
    d.rectangle([ox, oy, ox + pw, yh], fill=rgba((250, 229, 229)))
    d.line([ox, yh, ox + pw, yh], fill=rgba(COL_EDGE), width=2)
    d.text((ox + 12, yh - 22), f"H_max=E−b_min={H_MAX:g}px（技能栏保底，线上为不可行区）",
           font=lab_f, fill=rgba(COL_EDGE))

    colors = [(47, 106, 185), (37, 138, 92), (200, 138, 24), (170, 60, 160)]
    # 四条线的标签分别放右上、右下、左上、左下，避免在密集点互压
    label_offsets = {0: (10, -22), 1: (10, 6), 2: (-66, -22), 3: (-66, 8)}
    # 落在 H_max 线上的蓝线 n=6 点，标签改到点下方，避开 H_max 文字
    point_overrides = {(0, 6): (-68, 8)}
    for ci, (c, col) in enumerate(zip(line_heights, colors)):
        lh = c["lh"]
        pts = [(X(n), Y(2 * T + n * lh)) for n in LINE_GROUPS]
        for (x1, y1), (x2, y2) in zip(pts, pts[1:]):
            d.line([x1, y1, x2, y2], fill=rgba(col), width=3)
        for (xx, yy), n in zip(pts, LINE_GROUPS):
            d.ellipse([xx - 5, yy - 5, xx + 5, yy + 5], fill=rgba(col))
            dx, dy = point_overrides.get((ci, n), label_offsets[ci])
            d.text((xx + dx, yy + dy), f"{2 * T + n * lh:g}",
                   font=tick_f, fill=rgba(col))

    # 图例放到绘图区右侧
    lx = ox + pw + 24
    for ci, (c, col) in enumerate(zip(line_heights, colors)):
        yy = oy + 30 + ci * 30
        d.line([lx, yy, lx + 26, yy], fill=rgba(col), width=3)
        d.text((lx + 32, yy - 11),
               f"s={c['s']} k={c['k']} lh={c['lh']:g}",
               font=tick_f, fill=rgba(col))
        d.text((lx + 32, yy + 5), f"斜率 {c['lh']:g}px/行",
               font=tick_f, fill=rgba(COL_GREY))

    d.text((ox, oy + ph + 46),
           "每条线越过 H_max 的行数即不可行：lh=22.4 时 n≥7 越界，其余三种 n≥6 越界；"
           "交点位置就是加高面板与保住技能栏之间的取舍边界。",
           font=lab_f, fill=rgba(COL_GREY))
    img.convert("RGB").save(os.path.join(OUT, "tradeoff.png"))


render_tradeoff()
print("written to", OUT)
for name in sorted(os.listdir(OUT)):
    print(" -", name)
