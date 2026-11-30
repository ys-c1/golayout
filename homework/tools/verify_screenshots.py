#!/usr/bin/env python3
"""独立回读核对：只读取 screenshots/ 下的渲染图，按像素颜色实测重叠。

不引用 analyze_rings 的任何几何量，全部从图像反推：
  1) 全图统计紫色重叠像素（160px NEAREST 图保留原色），折算 40px 像素数；
  2) 过圆心水平扫描，量紫色带的径向跨度并折算，与几何 |g| 对照。
"""
import math
import os

import numpy as np
from PIL import Image

HERE = os.path.dirname(__file__)
SHOTS = os.path.join(HERE, "..", "screenshots")
PURPLE = np.array([140, 40, 120])
TOLL = 40          # LANCZOS 混色容差
SS = 4


def analyze(path: str) -> tuple[float, float]:
    img = np.asarray(Image.open(path).convert("RGB"), dtype=np.int16)
    near_purple = np.all(np.abs(img - PURPLE[None, None, :]) <= TOLL, axis=2)
    px160 = float(np.count_nonzero(near_purple))
    native_px = px160 / (SS * SS)

    # 对全部紫色像素取到圆心的距离，min/max 之差即重叠带径向跨度，
    # 不受角标文字在扫描线上打断的影响。
    h, w, _ = img.shape
    cy, cx = (h - 1) / 2, (w - 1) / 2
    yy, xx = np.nonzero(near_purple)
    radial = 0.0
    if xx.size:
        dist = np.hypot(xx - cx, yy - cy) / SS
        radial = float(dist.max() - dist.min()) + 1 / SS
    return native_px, radial


def main() -> None:
    print(f"{'图':>22}{'重叠像素(40px)':>15}{'径向跨度px':>12}")
    for n in (1, 2, 3, 4):
        tag = "overlap" if n == 4 else "clear"
        p = os.path.join(SHOTS, f"n{n}_{tag}_160.png")
        px, radial = analyze(p)
        print(f"{os.path.basename(p):>22}{px:>15.2f}{radial:>12.3f}")


if __name__ == "__main__":
    main()
