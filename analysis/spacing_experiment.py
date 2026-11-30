#!/usr/bin/env python3
"""伤害数字可辨间距实验：渲染数字对，扫间距，检测粘连。

模型（间距 d 定义为两数字**未描边墨迹边缘**之间的距离，px）：
  t  = 描边宽 (px)，描边使墨迹向字廓外各凸出 t
  可见净距 g = d - 2t；g <= 0 时两边描边相触 -> 粘连
  临界间距 d_c = 2t（与字号无关）
  可辨间距下限 = 字宽 w + t（净距 g >= w - t 时人眼可稳定分隔）
"""
import json
import os

import numpy as np
from PIL import Image, ImageDraw, ImageFont
from scipy import ndimage

FONT_PATH = "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"
LABEL_FONT_PATH = os.path.expanduser(
    "~/.local/share/fonts/NotoSansCJKsc-Regular.ttf")
OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "out")

# 暴击连发场景里常见的相邻伤害数字对（含 4 位大数字与短数字）
PAIRS = [
    ("128", "96"),
    ("1042", "387"),
    ("8765", "999"),
    ("64", "2311"),
    ("520", "88"),
    ("3390", "441"),
    ("77", "1502"),
    ("986", "654"),
]

GROUPS = [  # (描边宽 t, 字号 s)
    (1, 18),
    (1, 24),
    (3, 18),
    (3, 24),
]

INK = (255, 255, 255)        # 字芯
STROKE = (20, 20, 20)        # 描边


def tight_bbox(mask):
    ys, xs = np.nonzero(mask)
    return xs.min(), ys.min(), xs.max(), ys.max()


def measure(text, font, t):
    """渲染单个数字。返回 (描边后墨迹mask, 未描边墨迹紧盒左, 未描边墨迹紧盒右,
    画布宽, 渲染原点x)。所有渲染共用同一原点，便于按未描边墨迹边缘对齐间距。"""
    layout_w = int(np.ceil(font.getlength(text)))
    asc, desc = font.getmetrics()
    pad = t + 4
    w, h = layout_w + 2 * pad, asc + desc + 2 * pad
    origin = pad
    # 未描边：定紧盒
    img0 = Image.new("L", (w, h), 0)
    ImageDraw.Draw(img0).text((origin, pad), text, font=font, fill=255)
    m0 = np.array(img0) > 0
    l0, _, r0, _ = tight_bbox(m0)
    # 描边后：实际墨迹
    img1 = Image.new("L", (w, h), 0)
    ImageDraw.Draw(img1).text((origin, pad), text, font=font, fill=255,
                              stroke_width=t, stroke_fill=255)
    m1 = np.array(img1) > 0
    return m1, l0, r0, w


def stuck_count(pair_texts, font, t, gap):
    """边到边（未描边墨迹）间距 gap 下，粘连的数字对数。

    粘连判定：两数字描边后墨迹并集做 8 连通域标记，
    某连通域同时含两边的墨 -> 该对粘连。
    """
    n_stuck = 0
    for a, b in pair_texts:
        ma, la, ra, wa = measure(a, font, t)
        mb, lb, rb, wb = measure(b, font, t)
        h = max(ma.shape[0], mb.shape[0])
        # B 的未描边墨迹左缘放在 A 的未描边墨迹右缘 + gap 处
        x_b = (ra + 1 + gap) - lb
        W = x_b + wb + 2
        ca = np.zeros((h, W), bool)
        cb = np.zeros((h, W), bool)
        ca[: ma.shape[0], : wa] = ma
        cb[: mb.shape[0], x_b: x_b + wb] = mb
        lab, n = ndimage.label(ca | cb, structure=np.ones((3, 3)))
        for k in range(1, n + 1):
            region = lab == k
            if (region & ca).any() and (region & cb).any():
                n_stuck += 1
                break
    return n_stuck


def render_sheet(pair_texts, font, t, gaps, path):
    """把若干间距下的数字对渲染成一张对照截图（间距语义与检测一致）。"""
    asc, desc = font.getmetrics()
    row_h = asc + desc + 2 * t + 12
    pad = 8
    label_w = 150
    small = ImageFont.truetype(LABEL_FONT_PATH, 13)
    # 预测量，确定画布宽
    meas = [{a: measure(a, font, t) for a in pair} for pair in pair_texts]
    max_row_w = 0
    for pair, mm in zip(pair_texts, meas):
        ma, la, ra, wa = mm[pair[0]]
        mb, lb, rb, wb = mm[pair[1]]
        max_row_w = max(max_row_w, (ra + 1 + max(gaps)) - la + (rb - lb) + 1)
    W = label_w + max_row_w + 2 * t + pad * 2 + 30
    H = (row_h * len(pair_texts) + 26) * len(gaps) + pad * 2
    img = Image.new("RGB", (W, H), (32, 32, 36))
    d = ImageDraw.Draw(img)
    y = pad
    for gap in gaps:
        tag = "粘连" if gap <= 2 * t else ("临界+1" if gap == 2 * t + 1 else "可辨")
        d.text((pad, y), f"d={gap}px  2t={2*t}  [{tag}]",
               font=small, fill=(180, 180, 190))
        y += 20
        for pair, mm in zip(pair_texts, meas):
            a, b = pair
            ma, la, ra, wa = mm[a]
            mb, lb, rb, wb = mm[b]
            x_a = label_w - la          # 让 A 的墨迹左缘对齐 label_w
            x_b = x_a + (ra + 1 + gap) - lb
            d.text((x_a, y), a, font=font, fill=INK,
                   stroke_width=t, stroke_fill=STROKE)
            d.text((x_b, y), b, font=font, fill=INK,
                   stroke_width=t, stroke_fill=STROKE)
            y += row_h
        y += 6
    img.save(path)


def main():
    os.makedirs(OUT, exist_ok=True)
    report = {}
    for t, s in GROUPS:
        font = ImageFont.truetype(FONT_PATH, s)
        digit_w = font.getlength("0")  # 字宽 w（数字等宽，取 "0"）
        max_gap = int(np.ceil(digit_w + t)) + 4
        rows = [(gap, stuck_count(PAIRS, font, t, gap))
                for gap in range(0, max_gap + 1)]
        # 实测临界间距：粘连对数降为 0 的最小间距
        d_c_emp = next(g for g, n in rows if n == 0)
        key = f"t{t}_s{s}"
        report[key] = {
            "stroke_px": t,
            "font_size": s,
            "digit_width_px": round(digit_w, 2),
            "theory_critical_2t": 2 * t,
            "theory_legible_min_w_plus_t": round(digit_w + t, 2),
            "empirical_critical_gap": d_c_emp,
            "sweep": rows,
        }
        marks = sorted({0, t, max(2 * t - 1, 0), 2 * t, 2 * t + 1,
                        int(np.ceil(digit_w + t))})
        render_sheet(PAIRS, font, t, marks,
                     os.path.join(OUT, f"sheet_{key}.png"))
        print(f"[{key}] w={digit_w:.1f}px  2t={2*t}  "
              f"w+t={digit_w + t:.1f}  实测临界 d={d_c_emp}")
        stuck_str = " ".join(f"d={g}:{n}对" for g, n in rows if n > 0)
        print(f"    粘连对数: {stuck_str or '无'}")

    with open(os.path.join(OUT, "results.json"), "w") as f:
        json.dump(report, f, ensure_ascii=False, indent=2)


if __name__ == "__main__":
    main()
