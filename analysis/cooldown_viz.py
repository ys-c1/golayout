# -*- coding: utf-8 -*-
"""生成四角度 × 两字高的遮罩示意图（8 联图），输出 cooldown_panel.png。"""
import math
import os
import sys

import numpy as np
from PIL import Image, ImageDraw

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cooldown_sim import (ANGLES, HEIGHTS, R, S, W, analytic_theta_max,
                          render_glyph, sector_mask)

SCALE = 12                      # 每像素 12 个图像像素
PAD = 26
CELL = S * SCALE + PAD * 2


def draw_cell(theta, h, d=0.0):
    img = Image.new("RGB", (CELL, CELL), "white")
    dr = ImageDraw.Draw(img)
    cx = cy = CELL // 2

    def to_img(x, y):                       # 连续坐标 → 图像坐标（y 翻转）
        return cx + x * SCALE, cy - y * SCALE

    # 圆与扇形遮罩（直接用高分辨率栅格降采样着色）
    m, _, xs, ys = sector_mask(theta, n=S * SCALE)
    overlay = Image.new("RGBA", (m.shape[1], m.shape[0]), (0, 0, 0, 0))
    om = np.asarray(overlay).copy()
    om[m] = [40, 44, 52, 150]
    overlay = Image.fromarray(om, "RGBA").resize((S * SCALE, S * SCALE),
                                                 Image.Resampling.NEAREST)
    img.paste(overlay, (cx - S * SCALE // 2, cy - S * SCALE // 2), overlay)
    dr.ellipse([cx - R * SCALE, cy - R * SCALE, cx + R * SCALE, cy + R * SCALE],
               outline="black", width=2)

    # 字形盒
    x0, y0 = to_img(-W / 2, d + h / 2)
    x1, y1 = to_img(W / 2, d - h / 2)
    dr.rectangle([x0, y0, x1, y1], outline=(200, 60, 60), width=2)
    glyph = render_glyph(h)
    # 逐像素判断笔画是否落在遮罩内：可见红、被遮罩暗灰
    n = S * SCALE
    _, inside, gxs, gys = sector_mask(theta, n=n)
    for gy in range(h):
        for gx in range(W):
            if glyph[gy, gx]:
                px = -W / 2 + gx + 0.5
                py = d + h / 2 - gy - 0.5
                ix = int(np.searchsorted(gxs, px))
                iy = int(np.searchsorted(gys, py))
                hit = 0 <= ix < n and 0 <= iy < n and m[iy, ix]
                ix2, iy2 = to_img(px, py)
                dr.rectangle([ix2 - SCALE // 2, iy2 - SCALE // 2,
                              ix2 + SCALE // 2, iy2 + SCALE // 2],
                             fill=(90, 90, 95) if hit else (180, 30, 30))

    # 左下角点与遮罩前沿射线
    corner = (-W / 2, d - h / 2)
    ccx, ccy = to_img(*corner)
    covered = analytic_theta_max(h, d) <= theta
    dr.ellipse([ccx - 5, ccy - 5, ccx + 5, ccy + 5],
               fill=(220, 0, 0) if covered else (0, 150, 0),
               outline="black")
    t = math.radians(theta)
    ex, ey = math.sin(t) * R, math.cos(t) * R
    dr.line([cx, cy, *to_img(ex, ey)], fill=(0, 90, 200), width=2)

    verdict = "LEGIBLE" if not covered else "ILLEGIBLE"
    dr.text((6, 4), f"theta={theta}  p={theta/360:.3f}  h={h}  {verdict}",
            fill="black")
    dr.text((6, CELL - 16), f"theta_max={analytic_theta_max(h, d):.1f}",
            fill=(120, 40, 40))
    return img


def main():
    rows = [Image.new("RGB", (CELL * len(ANGLES), CELL), "white") for _ in HEIGHTS]
    for ri, h in enumerate(HEIGHTS):
        for ci, th in enumerate(ANGLES):
            rows[ri].paste(draw_cell(th, h), (ci * CELL, 0))
    panel = Image.new("RGB", (CELL * len(ANGLES), CELL * len(HEIGHTS) + 24),
                      "white")
    d = ImageDraw.Draw(panel)
    d.text((6, 2), "top row h=10px, bottom row h=14px | red dot: corner swallowed by mask; green dot: corner clear | "
                   "red strokes: visible, grey strokes: masked", fill="black")
    for ri, row in enumerate(rows):
        panel.paste(row, (0, 24 + ri * CELL))
    out = "/home/ys/feedback/uidreczz28fn4pdBhR4/analysis/cooldown_panel.png"
    panel.save(out)
    print("wrote", out)


if __name__ == "__main__":
    main()
