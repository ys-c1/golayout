"""按真实可用区掩膜 1:1 渲染顶部条带并放大，带整数像素网格，肉眼核对几何。

颜色：可用=深绿，刘海=红，圆角外缺口=橙，屏外=黑。
直接复用 usable_area 的掩膜定义，保证与数值统计同一套几何。
"""
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import numpy as np
from PIL import Image

from usable_area import _usable_mask, NOTCH_H

OUT = os.path.dirname(os.path.abspath(__file__))
SHOTS = os.path.join(OUT, "shots")

PALETTE = np.array([
    (16, 18, 22),       # 0 屏外/黑
    (46, 125, 80),      # 1 可用区/绿
    (225, 84, 74),      # 2 刘海/红
    (240, 160, 48),     # 3 圆角外缺口/橙
], dtype=np.uint8)


def mask_labels(W, H, r, nw, nh=NOTCH_H):
    xs = np.arange(W) + 0.5
    ys = np.arange(H) + 0.5
    x, y = np.meshgrid(xs, ys)
    usable = _usable_mask(dict(W=W, H=H, r=r, notch_w=nw, x=x, y=y))
    lab = np.zeros((H, W), dtype=np.uint8)
    lab[usable] = 1
    nx0 = int(round((W - nw) / 2.0))
    # 刘海（其内部若与角部方块相交，优先显示圆角外；本题不相交）
    notch = np.zeros((H, W), bool)
    notch[0:nh, nx0:nx0 + nw] = True
    lab[notch & ~usable.astype(bool)] = 2
    # 圆角外：在四个 r×r 方块内、非可用、且非刘海的像素
    rc = r * r
    cut = np.zeros((H, W), bool)
    m = (x < r) & (y < r) & (((x - r) ** 2 + (y - r) ** 2) > rc)
    m |= (x >= W - r) & (y < r) & (((x - (W - r)) ** 2 + (y - r) ** 2) > rc)
    m |= (x < r) & (y >= H - r) & (((x - r) ** 2 + (y - (H - r)) ** 2) > rc)
    m |= (x >= W - r) & (y >= H - r) & (((x - (W - r)) ** 2 + (y - (H - r)) ** 2) > rc)
    cut = m
    lab[cut & ~usable.astype(bool)] = 3
    return lab


def zoom_top(W, r, nw, strip=110, mag=4, grid=24, name="zoom"):
    H = strip
    lab = mask_labels(W, H, r, nw)
    img = Image.fromarray(PALETTE[lab]).resize((W * mag, H * mag), Image.NEAREST)
    # 画整数网格（每 grid 物理像素一条细线）
    from PIL import ImageDraw
    d = ImageDraw.Draw(img)
    for gx in range(0, W + 1, grid):
        d.line([(gx * mag, 0), (gx * mag, H * mag)], fill=(255, 255, 255, 40), width=1)
    for gy in range(0, H + 1, grid):
        d.line([(0, gy * mag), (W * mag, gy * mag)], fill=(255, 255, 255, 40), width=1)
    # r 与刘海高的刻度线（黄）
    d.line([(r * mag, 0), (r * mag, r * mag)], fill=(255, 230, 0), width=2)
    d.line([(0, NOTCH_H * mag), (W * mag, NOTCH_H * mag)], fill=(255, 230, 0), width=2)
    p = os.path.join(SHOTS, name)
    img.save(p)
    return p


def full_thumb(W, H, r, nw, name):
    lab = mask_labels(W, H, r, nw)
    img = Image.fromarray(PALETTE[lab])
    target_w = 360
    scale = max(1, target_w // W)
    img = img.resize((W * scale, H * scale), Image.NEAREST)
    p = os.path.join(SHOTS, name)
    img.save(p)
    return p


if __name__ == "__main__":
    os.makedirs(SHOTS, exist_ok=True)
    for r in (24, 32):
        p = zoom_top(720, r, 160, name=f"zoom_top_M1_r{r}.png")
        print("wrote", p)
    for r in (24, 32):
        p = full_thumb(720, 1280, r, 160, f"mask_M1_r{r}.png")
        print("wrote", p)
    # 小屏 T1 顶部放大（r 相对屏幕更显著）
    p = zoom_top(360, 24, 160, strip=90, mag=8, grid=24, name="zoom_top_T1_r24.png")
    print("wrote", p)
