#!/usr/bin/env python3
"""冷却环与角标同心环不重叠分析 + 模拟实拍渲染/像素测量。

几何约定（边长 40px 图标，圆心 (20,20)）：
  R      冷却环外边缘半径，设计固定值；环带为 [R-tc, R]
  tc     冷却环线宽（最小线宽）
  r(n)   n 位角标圆的最小内边缘半径；角标描边环带为 [r, r+tb]
  tb     角标描边线宽（最小线宽）
  D(n)=R-r(n)       题面“半径差”：外边缘减内边缘
  g(n)=D(n)-tc-tb   两环带间净间隙；g<0 即重叠，|g| 为径向像素偏差
"""
import math
import os

import numpy as np
from PIL import Image, ImageDraw, ImageFont

SS = 4
ICON = 40
CENTER = ICON / 2
R_DESIGN = 11.0
T_COOL = 2.0
T_BADGE = 1.0
DIGIT_H = 7.0
DIGIT_W = 4.0
DIGIT_GAP = 1.0
DIGITS = [1, 2, 3, 4]
OUT = os.path.join(os.path.dirname(__file__), "..", "screenshots")

COOL_RGB = (60, 96, 140)
BADGE_RGB = (200, 50, 50)
OVERLAP_RGB = (140, 40, 120)


def min_badge_radius(n: int) -> float:
    """n 位数字须整体落进圆内：最小内半径 = 文字包围盒半对角线。"""
    text_w = n * DIGIT_W + (n - 1) * DIGIT_GAP
    return 0.5 * math.hypot(text_w, DIGIT_H)


def annulus(size: int, r_in: float, r_out: float) -> np.ndarray:
    # 像素中心采样，边界不做外扩，避免把亚像素间隙算成重叠。
    c = size / 2
    yy, xx = np.mgrid[0:size, 0:size]
    dist = np.hypot(xx - c + 0.5, yy - c + 0.5)
    return (dist >= r_in * SS) & (dist <= r_out * SS)


def load_font():
    for path in (
        "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
        "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
    ):
        if os.path.exists(path):
            return ImageFont.truetype(path, DIGIT_H * SS)
    return ImageFont.load_default()


def render_one(n: int, r: float, g: float, font) -> None:
    size = ICON * SS
    cool = annulus(size, R_DESIGN - T_COOL, R_DESIGN)
    badge = annulus(size, r, r + T_BADGE)
    both = cool & badge

    rgb = np.full((size, size, 3), 245, dtype=np.uint8)
    rgb[cool] = COOL_RGB
    rgb[badge] = BADGE_RGB
    rgb[both] = OVERLAP_RGB
    img = Image.fromarray(rgb, "RGB")
    draw = ImageDraw.Draw(img)

    text = {1: "1", 2: "10", 3: "100", 4: "9999"}[n]
    bbox = draw.textbbox((0, 0), text, font=font)
    tw, th = bbox[2] - bbox[0], bbox[3] - bbox[1]
    c = size // 2
    draw.text((c - tw / 2 - bbox[0], c - th / 2 - bbox[1]),
              text, fill=(30, 30, 30), font=font)

    overlap_native = float(np.count_nonzero(both)) / (SS * SS)
    rho = ((R_DESIGN - T_COOL) + (r + T_BADGE)) / 2
    # 由采样面积按 A=2π·ρ·h 反推的等效厚度，与几何交集厚度、
    # verify_screenshots 的像素跨度是三个不同口径，仅作交叉参照。
    h_equiv = overlap_native / (2 * math.pi * rho) if overlap_native else 0.0

    tag = "overlap" if g < 0 else "clear"
    img.resize((ICON, ICON), Image.LANCZOS).save(
        os.path.join(OUT, f"n{n}_{tag}_40.png"))
    img.resize((ICON * 4, ICON * 4), Image.NEAREST).save(
        os.path.join(OUT, f"n{n}_{tag}_160.png"))
    print(f"[render] n={n} {tag:7s} g={g:7.3f}  40px重叠像素="
          f"{overlap_native:5.2f}  等效径向厚度={h_equiv:.3f}px")


def main() -> None:
    os.makedirs(OUT, exist_ok=True)
    rows = []
    for n in DIGITS:
        r = min_badge_radius(n)
        d = R_DESIGN - r
        g = d - T_COOL - T_BADGE
        rows.append((n, r, d, g))

    print(f"图标边长={ICON}px 圆心=({CENTER},{CENTER}) "
          f"R(冷却环外缘)={R_DESIGN} tc={T_COOL} tb={T_BADGE}")
    print(f"数字字面 {DIGIT_W}x{DIGIT_H}px 字距{DIGIT_GAP}；"
          "r_min(n)=0.5*sqrt((n*4+(n-1))^2+7^2)")
    print(f"{'n':>2}{'r_min':>9}{'D=R-r':>9}{'tc+tb':>7}"
          f"{'g=D-tc-tb':>11}{'冷却环内缘':>12}{'角标外缘':>10}  判定")
    for n, r, d, g in rows:
        verdict = "不重叠" if g >= 0 else f"重叠 {abs(g):.2f}px"
        print(f"{n:>2}{r:>9.3f}{d:>9.3f}{T_COOL + T_BADGE:>7.1f}"
              f"{g:>11.3f}{R_DESIGN - T_COOL:>12.2f}"
              f"{r + T_BADGE:>10.2f}  {verdict}")

    print("\n半径差可行下界集合 L = { D_min(n)=r_min(n)+tc+tb }：")
    for n, r, *_ in rows:
        print(f"  n={n}: D_min = {r + T_COOL + T_BADGE:.3f}px")
    print(f"图标约束 R<={CENTER:.0f}px；不重叠可行 ⇔ D_min(n)<={CENTER:.0f}")

    font = load_font()
    for n, r, d, g in rows:
        render_one(n, r, g, font)


if __name__ == "__main__":
    main()
