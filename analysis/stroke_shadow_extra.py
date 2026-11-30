# -*- coding: utf-8 -*-
"""补充验证：
1) 合成环形字（已知 β=1/8、γ=2 的最紧内白），直接核对解析阈值 F*=16。
2) 密集 CJK 字形（日/目/田）实测 β、γ 与各字号封死情况。
从 /tmp 以绝对路径运行，避免接触 artifacts 中的非信任数据。
"""
import json
import math
import os

import numpy as np
from PIL import Image, ImageDraw, ImageFont
from scipy import ndimage as ndi

SS = 8
R, S = 1.0, 2.0
SIZES = [12, 16, 20, 24]
OUT = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "artifacts")
NOTO = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"
DEJAVU = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"


def synthetic_ring_mask(F, beta=1 / 8, gamma=2.0, angle_deg=90.0):
    """构造环：外半径 Ro，笔画宽 t=βF，内白宽 c=γt（直径口径，与一维通道一致）。

    取 Ro = t + c/2；内白直径 2Ri = c。
    描边 = 半径膨胀 r；阴影 = 平移向量 v（|v|=s）后的同形膨胀环。
    """
    t = beta * F
    c = gamma * t
    Ro = t + c / 2
    Ri = c / 2
    pad = int((F + 6) * SS)
    side = 2 * (int(Ro * SS) + 2 * SS + pad)
    m0 = np.zeros((side, side), dtype=bool)
    cy = cx = side // 2
    yy, xx = np.mgrid[0:side, 0:side]
    dist = np.hypot(yy - cy, xx - cx)
    ring = (dist <= Ro * SS) & (dist >= Ri * SS)
    ring_stroked = ndi.binary_dilation(ring, iterations=int(round(R * SS)))
    vx = S * SS * math.cos(math.radians(angle_deg))
    vy = S * SS * math.sin(math.radians(angle_deg))
    shadow = ndi.shift(ring_stroked.astype(np.uint8), (vy, vx), order=0).astype(bool)
    m = ring_stroked | shadow
    h, w = m.shape
    return m.reshape(h // SS, SS, w // SS, SS).mean(axis=(1, 3)) > 0.5


def real_mask(ch, font_path, F, angle_deg=90.0):
    font = ImageFont.truetype(font_path, F * SS)
    pad = (F + 8) * SS
    img = Image.new("L", (F * SS + 2 * pad, F * SS + 2 * pad), 0)
    d = ImageDraw.Draw(img)
    x0, y0, x1, y1 = font.getbbox(ch)
    pen = (pad - x0, pad - y0)
    vx = S * SS * math.cos(math.radians(angle_deg))
    vy = S * SS * math.sin(math.radians(angle_deg))
    d.text((pen[0] + vx, pen[1] + vy), ch, font=font, fill=255,
           stroke_width=int(round(R * SS)), stroke_fill=255)
    d.text(pen, ch, font=font, fill=255,
           stroke_width=int(round(R * SS)), stroke_fill=255)
    a = np.asarray(img) > 127
    h, w = a.shape
    return a.reshape(h // SS, SS, w // SS, SS).mean(axis=(1, 3)) > 0.5


def native_metrics(ch, font_path, F=64):
    font = ImageFont.truetype(font_path, F * SS)
    pad = 4 * SS
    img = Image.new("L", (F * SS + 2 * pad, F * SS + 2 * pad), 0)
    d = ImageDraw.Draw(img)
    x0, y0, _, _ = font.getbbox(ch)
    d.text((pad - x0, pad - y0), ch, font=font, fill=255)
    m = np.asarray(img) > 127
    h, w = m.shape
    m1 = m.reshape(h // SS, SS, w // SS, SS).mean(axis=(1, 3)) > 0.5
    din = ndi.distance_transform_edt(m1)
    stem_half = float(np.median(din[din > np.percentile(din[m1], 80)]))
    lab, n = ndi.label(~m1)
    border = set(np.r_[lab[0], lab[-1], lab[:, 0], lab[:, -1]].tolist())
    cw = []
    for cid in range(1, n + 1):
        if cid in border:
            continue
        cw.append(2.0 * float(ndi.distance_transform_edt(lab == cid).max()))
    return {
        "stem_width_px": round(2 * stem_half, 2),
        "beta": round(2 * stem_half / F, 4),
        "counter_widths_px": [round(x, 2) for x in cw],
        "gamma_min": round(min(cw) / (2 * stem_half), 2) if cw else None,
    }


def measure(mask):
    lab, n = ndi.label(~mask)
    border = set(np.r_[lab[0], lab[-1], lab[:, 0], lab[:, -1]].tolist())
    ids = [i for i in range(1, n + 1) if i not in border]
    out = []
    for cid in ids:
        cm = lab == cid
        out.append({"area": int(cm.sum()),
                    "inscribed_width": round(2 * float(ndi.distance_transform_edt(cm).max()), 2)})
    return {"sealed": len(ids) == 0, "counters": out}


def main():
    report = {"synthetic_ring_gamma2": {}, "cjk": {}}
    for F in SIZES:
        for ang in (90.0, 45.0):
            report["synthetic_ring_gamma2"].setdefault(str(F), {})[f"angle{ang:g}"] = \
                measure(synthetic_ring_mask(F, angle_deg=ang))

    for ch in ["日", "目", "田", "口"]:
        entry = {"native": native_metrics(ch, NOTO), "per_size": {}}
        for F in SIZES:
            entry["per_size"][str(F)] = measure(real_mask(ch, NOTO, F, 90.0))
        report["cjk"][ch] = entry

    # 合成环 montage：统一裁出环的包围盒，再放大到固定宽度
    tiles = []
    TILE_W = 220
    for F in SIZES:
        m = synthetic_ring_mask(F)
        ys_, xs_ = np.where(m)
        m = m[max(ys_.min() - 2, 0):ys_.max() + 3, max(xs_.min() - 2, 0):xs_.max() + 3]
        im = Image.fromarray((~m * 255).astype(np.uint8))
        k = max(1, TILE_W // im.width)
        tiles.append((F, im.resize((im.width * k, im.height * k), Image.NEAREST)))
    w = max(i.width for _, i in tiles) + 10
    h = sum(i.height + 22 for _, i in tiles) + 5
    canvas = Image.new("L", (w, h), 255)
    dd = ImageDraw.Draw(canvas)
    y = 5
    for F, im in tiles:
        dd.text((4, y), f"synthetic ring beta=1/8 gamma=2  {F}px", fill=0)
        canvas.paste(im, (4, y + 12))
        y += im.height + 22
    canvas.save(os.path.join(OUT, "synthetic_ring_montage.png"))

    # CJK 密集字形 montage（目）
    tiles = []
    TILE_W = 220
    for F in SIZES:
        m = real_mask("目", NOTO, F, 90.0)
        yy_, xx_ = np.where(m)
        m = m[max(yy_.min() - 2, 0):yy_.max() + 3, max(xx_.min() - 2, 0):xx_.max() + 3]
        im = Image.fromarray((~m * 255).astype(np.uint8))
        k = max(1, TILE_W // im.width)
        tiles.append((F, im.resize((im.width * k, im.height * k), Image.NEAREST)))
    w = max(i.width for _, i in tiles) + 10
    h = sum(i.height + 22 for _, i in tiles) + 5
    canvas = Image.new("L", (w, h), 255)
    dd = ImageDraw.Draw(canvas)
    y = 5
    for F, im in tiles:
        dd.text((4, y), f"Noto CJK  mu (gamma=1.67)  {F}px  r=1 s=2", fill=0)
        canvas.paste(im, (4, y + 12))
        y += im.height + 22
    canvas.save(os.path.join(OUT, "cjk_mu_montage.png"))

    p = os.path.join(OUT, "stroke_shadow_extra.json")
    with open(p, "w", encoding="utf-8") as f:
        json.dump(report, f, ensure_ascii=False, indent=2)
    print(json.dumps(report, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
