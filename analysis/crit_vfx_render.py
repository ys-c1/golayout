#!/usr/bin/env python3
"""生成“暴击特效遮挡伤害数字”的现场录像夹具（逐帧 PNG）。

使用 numpy + Pillow：`python3 -I analysis/crit_vfx_render.py`。

这是**生成侧**：按场景常量（画布、字形、层级透过率、特效峰值不透明度）渲染
四组 (特效时长, 数字层级) 的逐帧画面。测量侧 `crit_vfx_measure.py` 只读这些
PNG，不导入本文件，也不读取这里使用的 h/T 参数。

每个特效帧都在 1/f 快门窗内对特效亮度积分（运动模糊），帧 k 覆盖
[k/f, (k+1)/f)；前后各加若干预卷/后置帧，特效未开始或已结束，供测量侧取
“无特效底色”。

输出：
  artifacts/crit_vfx/recordings/group_{A,B,C,D}_frame_{k:+03d}.png
  artifacts/crit_vfx/recordings/manifest.json
"""
import glob
import json
import math
import os

import numpy as np
from PIL import Image

W, H = 320, 180
FPS = 60.0
A_PEAK = 0.92
RHO = {"最高": 1.0, "次高": 0.6}
SUB = 64             # 每帧快门积分子采样数
PRE_ROLL = 2
POST_ROLL = 1
HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.normpath(os.path.join(HERE, "..", "artifacts", "crit_vfx"))
REC = os.path.join(OUT, "recordings")

GROUPS = {"A": (0.3, "最高"), "B": (0.3, "次高"), "C": (0.6, "最高"), "D": (0.6, "次高")}

EFF = np.array((200, 235, 255), float)      # 暴击特效色（冷白）
BG0 = np.array((26, 28, 36), float)         # 战场底色上端
BG1 = np.array((34, 37, 50), float)         # 战场底色下端
GOLD = np.array((250, 206, 64), float)      # 最高层数字的本色


def s2l(c):
    c = np.asarray(c, float) / 255.0
    return np.where(c <= 0.04045, c / 12.92, ((c + 0.055) / 1.055) ** 2.4)


def l2s(c):
    c = np.clip(c, 0, 1)
    return np.where(c <= 0.0031308, c * 12.92, 1.055 * c ** (1 / 2.4) - 0.055)


def background():
    y = np.linspace(0, 1, H)[:, None, None]
    return BG0[None, None, :] * (1 - y) + BG1[None, None, :] * y + np.zeros((H, W, 3))


BGIMG = np.broadcast_to(background(), (H, W, 3)).copy()
YY, XX = np.mgrid[0:H, 0:W]
RAD = np.hypot(XX - W / 2, YY - H / 2)

# 数字字形：用 4×7 点阵在画面中心放大绘制“1287”，保证生成侧与测量侧都不依赖字体
GLYPHS = {
    "1": ["..#..", ".##..", "..#..", "..#..", "..#..", "..#..", ".###."],
    "2": [".###.", "#...#", "....#", "...#.", "..#..", ".#...", "#####"],
    "7": ["#####", "....#", "...#.", "..#..", ".#...", ".#...", ".#..."],
    "8": [".###.", "#...#", "#...#", ".###.", "#...#", "#...#", ".###."],
}
CELL = 12
TEXT = "1287"


def build_mask():
    mask = np.zeros((H, W), bool)
    total = len(TEXT) * 5 * CELL + (len(TEXT) - 1) * CELL
    x0 = (W - total) // 2
    y0 = (H - 7 * CELL) // 2
    for n, ch in enumerate(TEXT):
        gx = x0 + n * 6 * CELL
        for r, line in enumerate(GLYPHS[ch]):
            for c, bit in enumerate(line):
                if bit == "#":
                    mask[y0 + r * CELL:y0 + (r + 1) * CELL,
                         gx + c * CELL:gx + (c + 1) * CELL] = True
    return mask


MASK = build_mask()


def digit_color(layer):
    """层级透过率把数字本色压向底板：次高层隔着一层不透明底板，线性光下
    显示色 = plate + rho·(gold - plate)，故对比度恰为 rho 倍。"""
    plate = s2l(BGIMG)
    gold = s2l(GOLD)
    return plate + RHO[layer] * (gold - plate)


LAYER_IMG = {}
for _layer in RHO:
    _img = s2l(BGIMG).copy()
    _img[MASK] = digit_color(_layer)[MASK]
    LAYER_IMG[_layer] = l2s(_img) * 255.0


def glow_alpha(u):
    """特效不透明度：亮度包络 sin(pi u) 乘以峰值 A。

    画面中部为均匀全屏闪光（数字与测量环带都落在均匀区），仅四角轻微淡出。
    """
    a = A_PEAK * (math.sin(math.pi * u) if 0.0 <= u <= 1.0 else 0.0)
    fall = np.clip((190 - RAD) / 25, 0, 1)
    fall = fall * fall * (3 - 2 * fall)
    return a * fall


def render_frame(T, layer, k):
    """渲一帧：帧 k 覆盖 [k/f, (k+1)/f)；k<0 或 k>=N 表示特效未开始/已结束。"""
    n = int(round(T * FPS))
    acc = np.zeros((H, W))
    if 0 <= k < n:
        t0 = k / FPS
        t1 = (k + 1) / FPS
        for j in range(SUB):
            t = t0 + (j + 0.5) * (t1 - t0) / SUB
            acc += glow_alpha(t / T)
        acc /= SUB
    base = s2l(LAYER_IMG[layer])
    col = s2l(EFF)
    out = base * (1 - acc[..., None]) + col * acc[..., None]
    return np.round(np.clip(l2s(out), 0, 1) * 255).astype(np.uint8)


def main():
    os.makedirs(REC, exist_ok=True)
    manifest = {"fps": FPS, "width": W, "height": H,
                "effectColor": [float(v) for v in EFF],
                "preRoll": PRE_ROLL, "postRoll": POST_ROLL,
                "timing": "特效帧 k 覆盖 [k/f, (k+1)/f)；前置帧特效未开始，后置帧已结束",
                "groups": {}}
    for key, (T, layer) in GROUPS.items():
        n = int(round(T * FPS))
        files = []
        for k in range(-PRE_ROLL, n + POST_ROLL):
            name = f"group_{key}_frame_{k:+03d}.png"
            Image.fromarray(render_frame(T, layer, k)).save(os.path.join(REC, name))
            files.append(name)
        manifest["groups"][key] = {"duration": T, "layer": layer,
                                  "effectFrames": n, "files": files}
        print(f"{key}: T={T}s 层级={layer} 写出 {len(files)} 帧（含预卷/后置）")
    with open(os.path.join(REC, "manifest.json"), "w", encoding="utf-8") as f:
        json.dump(manifest, f, ensure_ascii=False, indent=2)
    print("清单", os.path.join(REC, "manifest.json"))


if __name__ == "__main__":
    main()
