#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
图标多倍率重采样误差实验 + 截图审计（自包含、确定性、无随机种子依赖）。

运行：python3 -I analysis/resample_audit.py
输出：analysis/out/ 下的 CSV / PNG / 模拟截图帧

方法：
  1. 在 SS=24 倍超采样画布上绘制"连续参考图"（24 可被 1/2/3/4 整除，
     整数桶的盒式降采样等价于精确面积积分，可作为各分辨率的理想真值）。
  2. 目标分辨率真值 = 超采样图盒式滤波到目标像素数。
  3. 引擎结果 = 最近可用倍率桶位图经 LANCZOS 重采样到目标像素数。
  4. 误差指标：RMSE(0-255)、PSNR(dB)、拉普拉斯方差保留率（模糊度）。
脚本不读取 artifacts/ 下任何数据。
"""
from __future__ import annotations

import csv
import math
import os
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont

# ---------------------------------------------------------------- 常量
SS = 24              # 超采样倍数，lcm(1,2,3,4) 的倍数 -> 整数桶盒式采样精确
LOGICAL = 48         # 图标逻辑尺寸 48 dp
REF = LOGICAL * SS   # 1152 px 超采样画布
OUT = Path(__file__).resolve().parent / "out"
FRAMES = OUT / "frames"
for d in (OUT, FRAMES):
    d.mkdir(parents=True, exist_ok=True)

LANCZOS = Image.Resampling.LANCZOS
BILINEAR = Image.Resampling.BILINEAR
NEAREST = Image.Resampling.NEAREST
BOX = Image.Resampling.BOX

BG = (24, 42, 71)        # 深蓝底
FG = (236, 240, 245)     # 近白
ACCENT = (255, 176, 64)  # 橙
CYAN = (88, 204, 222)


# ---------------------------------------------------------------- 参考图
def _canvas() -> Image.Image:
    img = Image.new("RGB", (REF, REF), BG)
    d = ImageDraw.Draw(img)
    m = int(REF * 0.08)
    d.rounded_rectangle([m, m, REF - m, REF - m], radius=int(REF * 0.18),
                        fill=(38, 66, 110))
    return img


def make_icon(density: str) -> Image.Image:
    """density: sparse / medium / dense，细节密度依次升高。"""
    img = _canvas()
    d = ImageDraw.Draw(img)
    W = REF
    c = W // 2

    if density == "sparse":
        # 大块低频形状：大圆 + 粗横条
        d.ellipse([c - W * 0.30, c - W * 0.30, c + W * 0.30, c + W * 0.30],
                  fill=FG)
        d.rounded_rectangle([c - W * 0.26, c + W * 0.16, c + W * 0.26,
                             c + W * 0.26], radius=int(W * 0.05), fill=ACCENT)

    elif density == "medium":
        # 中等细节：圆环 + 斜条 + 小棋盘
        d.ellipse([c - W * 0.28, c - W * 0.28, c + W * 0.28, c + W * 0.28],
                  outline=FG, width=int(W * 0.045))
        for i in range(-2, 3):
            x0 = c + i * W * 0.10
            d.line([(x0 - W * 0.20, c + W * 0.30),
                    (x0 + W * 0.20, c - W * 0.10)], fill=CYAN,
                   width=int(W * 0.022))
        cell = int(W / 16)
        ox, oy = int(W * 0.14), int(W * 0.14)
        for i in range(4):
            for j in range(4):
                if (i + j) % 2 == 0:
                    d.rectangle([ox + i * cell, oy + j * cell,
                                 ox + (i + 1) * cell - 1,
                                 oy + (j + 1) * cell - 1], fill=ACCENT)

    elif density == "dense":
        # 高密度：1dp 级细棋盘 + 发丝网格 + 点阵
        cell = max(2, int(W / 48))          # 逻辑 1px 级
        ox = oy = int(W * 0.12)
        span = int(W * 0.76)
        for i in range(span // cell):
            for j in range(span // cell):
                if (i + j) % 2 == 0:
                    d.rectangle([ox + i * cell, oy + j * cell,
                                 ox + (i + 1) * cell - 1,
                                 oy + (j + 1) * cell - 1], fill=FG)
        step = int(W / 32)
        for k in range(int(W * 0.12), int(W * 0.88), step):
            d.line([(k, int(W * 0.10)), (k, int(W * 0.90))],
                   fill=CYAN, width=1)
            d.line([(int(W * 0.10), k), (int(W * 0.90), k)],
                   fill=ACCENT, width=1)
        r = max(1, int(W / 96))
        for i in range(6):
            for j in range(6):
                d.ellipse([c - W * 0.24 + i * W * 0.095 - r,
                           c - W * 0.24 + j * W * 0.095 - r,
                           c - W * 0.24 + i * W * 0.095 + r,
                           c - W * 0.24 + j * W * 0.095 + r], fill=BG)
    else:
        raise ValueError(density)
    return img


# ---------------------------------------------------------------- 指标
def ideal_at(ref: Image.Image, px: int) -> Image.Image:
    """超采样参考图 -> 目标像素数的理想真值（盒式面积积分）。"""
    return ref.resize((px, px), BOX)


def arr(img: Image.Image) -> np.ndarray:
    return np.asarray(img, dtype=np.float64)


def rmse(a: Image.Image, b: Image.Image) -> float:
    e = arr(a) - arr(b)
    return float(np.sqrt(np.mean(e ** 2)))


def psnr(rmse_val: float) -> float:
    return float("inf") if rmse_val == 0 else 20.0 * math.log10(255.0 / rmse_val)


_LAP = np.array([[0, 1, 0], [1, -4, 1], [0, 1, 0]], dtype=np.float64)


def _lap_var(img: Image.Image) -> float:
    g = np.asarray(img.convert("L"), dtype=np.float64)
    lap = np.zeros_like(g)
    h, w = g.shape
    lap[1:h - 1, 1:w - 1] = (
        g[:-2, 1:-1] + g[2:, 1:-1] + g[1:-1, :-2] + g[1:-1, 2:]
        - 4.0 * g[1:-1, 1:-1]
    )
    return float(lap.var())


def hf_retention(result: Image.Image, ideal: Image.Image) -> float:
    """拉普拉斯方差比值：1=细节保留完整，越小越糊。"""
    v0 = _lap_var(ideal)
    return _lap_var(result) / v0 if v0 > 0 else float("nan")


def hf_energy_fraction(img: Image.Image) -> float:
    """频谱高频能量占比（归一化频率 > 0.5 奈奎斯特的部分），细节密度指标。"""
    g = np.asarray(img.convert("L"), dtype=np.float64)
    spec = np.fft.fftshift(np.fft.fft2(g - g.mean()))
    energy = np.abs(spec) ** 2
    n = g.shape[0]
    fy = np.fft.fftshift(np.fft.fftfreq(n)) * 2.0   # 奈奎斯特=1
    fx = fy[:, None]
    mask = (fx ** 2 + fy[None, :] ** 2) > 0.5 ** 2
    return float(energy[mask].sum() / energy.sum())


def engine_pick(bucket_px: int, target_px: int, filt=LANCZOS) -> Image.Image:
    """模拟引擎：从某倍率桶位图重采样到目标像素数。"""
    ref = ICONS["medium"]
    src = ideal_at(ref, bucket_px)
    return src.resize((target_px, target_px), filt)


def write_csv(name: str, header: list[str], rows: list[tuple]) -> Path:
    p = OUT / name
    with p.open("w", newline="", encoding="utf-8") as f:
        w = csv.writer(f)
        w.writerow(header)
        w.writerows(rows)
    return p


def fmt(x: float) -> str:
    if math.isinf(x):
        return "inf"
    return f"{x:.3f}" if isinstance(x, float) else str(x)


ICONS = {k: make_icon(k) for k in ("sparse", "medium", "dense")}


# ---------------------------------------------------------------- 实验 1：三方向缩放
def experiment_scenarios() -> list[tuple]:
    ref = ICONS["medium"]
    rows = []
    # (场景, 源桶k, 目标DPR r, 滤镜)
    cases = [
        ("I 1:1命中(整数桶齐备)",      3, 3.00, LANCZOS),
        ("II 非整数比放大 1x->2.5x",   1, 2.50, LANCZOS),
        ("II 非整数比放大 2x->2.75x",  2, 2.75, LANCZOS),
        ("II 非整数比放大 2x->3.5x",   2, 3.50, LANCZOS),
        ("III 非整数比缩小 4x->3x",    4, 3.00, LANCZOS),
        ("III 非整数比缩小 3x->2x",    3, 2.00, LANCZOS),
        ("III 非整数比缩小 4x->2.5x",  4, 2.50, LANCZOS),
        ("对照 整数比缩小 4x->2x",     4, 2.00, LANCZOS),
        ("对照 整数比缩小 4x->2x(box)", 4, 2.00, BOX),
        ("对照 整数比缩小 2x->1x(box)", 2, 1.00, BOX),
        ("对照 非整数比缩小 3x->2x(box)", 3, 2.00, BOX),
        ("对照 非整数比放大 2x->2.75x(box)", 2, 2.75, BOX),
        ("对照 非整数比缩小 4x->2.5x(box)", 4, 2.50, BOX),
    ]
    for name, k, r, filt in cases:
        t = round(LOGICAL * r)
        src = ideal_at(ref, LOGICAL * k)
        out = src.resize((t, t), filt)
        ideal = ideal_at(ref, t)
        e = rmse(out, ideal)
        rows.append((name, f"{k}x", f"{r:g}x", round(r / k, 4),
                     filt.name, round(e, 3), round(psnr(e), 2),
                     round(hf_retention(out, ideal), 4)))
    write_csv("exp1_scenarios.csv",
              ["场景", "源桶", "目标倍率", "重采样比s=r/k", "滤镜",
               "RMSE(0-255)", "PSNR(dB)", "高频保留率"], rows)
    return rows


# ---------------------------------------------------------------- 实验 2：滤镜对照
def experiment_filters() -> list[tuple]:
    rows = []
    for label, k, r in [("非整数放大 2x->2.75x", 2, 2.75),
                        ("非整数缩小 3x->2x", 3, 2.0)]:
        t = round(LOGICAL * r)
        ideal = ideal_at(ICONS["medium"], t)
        src = ideal_at(ICONS["medium"], LOGICAL * k)
        for filt in (NEAREST, BILINEAR, LANCZOS):
            out = src.resize((t, t), filt)
            e = rmse(out, ideal)
            rows.append((label, filt.name, round(e, 3), round(psnr(e), 2),
                         round(hf_retention(out, ideal), 4)))
    write_csv("exp2_filters.csv",
              ["缩放", "滤镜", "RMSE(0-255)", "PSNR(dB)", "高频保留率"], rows)
    return rows


# ---------------------------------------------------------------- 实验 3：细节密度
def experiment_density() -> list[tuple]:
    rows = []
    for label, k, r in [("非整数缩小 3x->2x", 3, 2.0),
                        ("非整数放大 2x->2.75x", 2, 2.75)]:
        for dens in ("sparse", "medium", "dense"):
            ref = ICONS[dens]
            t = round(LOGICAL * r)
            src = ideal_at(ref, LOGICAL * k)
            out = src.resize((t, t), LANCZOS)
            ideal = ideal_at(ref, t)
            e = rmse(out, ideal)
            dens_idx = hf_energy_fraction(ideal_at(ref, LOGICAL * 3))
            rows.append((label, dens, round(dens_idx, 4),
                         round(e, 3), round(psnr(e), 2),
                         round(hf_retention(out, ideal), 4)))
    write_csv("exp3_density.csv",
              ["缩放", "细节密度档", "高频能量占比(3x理想图)",
               "RMSE(0-255)", "PSNR(dB)", "高频保留率"], rows)
    return rows


# ---------------------------------------------------------------- 实验 4：设备截图审计
# 四组逻辑尺寸 × 每组 4 款常见物理尺寸（W/H 为短边/长边）
DEVICES = [
    # id, 组, 逻辑W, 逻辑H, 物理W, 物理H
    ("G1-1", "G1 小屏手机(360dp档)", 360, 640, 720, 1280),
    ("G1-2", "G1 小屏手机(360dp档)", 360, 800, 1080, 2400),
    ("G1-3", "G1 小屏手机(360dp档)", 360, 780, 1440, 3120),
    ("G1-4", "G1 小屏手机(360dp档)", 360, 760, 900, 1900),
    ("G2-1", "G2 主流手机(390-414dp)", 414, 896, 828, 1792),
    ("G2-2", "G2 主流手机(390-414dp)", 390, 844, 1170, 2532),
    ("G2-3", "G2 主流手机(390-414dp)", 412, 915, 1080, 2400),
    ("G2-4", "G2 主流手机(390-414dp)", 412, 892, 1440, 3120),
    ("G3-1", "G3 大屏/折叠外屏(430-480dp)", 430, 932, 1290, 2796),
    ("G3-2", "G3 大屏/折叠外屏(430-480dp)", 440, 956, 1320, 2868),
    ("G3-3", "G3 大屏/折叠外屏(430-480dp)", 480, 1066, 1080, 2400),
    ("G3-4", "G3 大屏/折叠外屏(430-480dp)", 480, 1053, 1440, 3160),
    ("G4-1", "G4 平板(768-834dp)", 768, 1024, 768, 1024),
    ("G4-2", "G4 平板(768-834dp)", 834, 1194, 1668, 2388),
    ("G4-3", "G4 平板(768-834dp)", 800, 1280, 1600, 2560),
    ("G4-4", "G4 平板(768-834dp)", 800, 1280, 2000, 3200),
]


def pick_bucket(r: float, library: set[int]) -> int:
    """资源库选桶：优先 >=r 的最小桶（宁缩勿放），否则取最接近的桶。"""
    ge = sorted(k for k in library if k >= r - 1e-9)
    if ge:
        return min(ge, key=lambda k: (k - r, k))
    return min(library, key=lambda k: abs(k - r))


def make_frame(dev: tuple, icon_result: Image.Image, r: float, k: int,
               missing: bool, path: Path) -> None:
    did, _grp, lw, lh, pw, ph = dev
    frame = Image.new("RGB", (pw, ph), (18, 22, 30))
    dr = ImageDraw.Draw(frame)
    fsize = max(18, round(16 * max(1.0, r)))
    try:
        font = ImageFont.truetype("DejaVuSans.ttf", fsize)
    except OSError:
        font = ImageFont.load_default()
    margin = round(16 * max(1.0, r))
    frame.paste(icon_result, (margin, margin + fsize + 8))
    # 右上角：4 倍像素放大窗（NEAREST 保留真实栅格），白框
    z = 4
    zoom = icon_result.resize((icon_result.width * z,
                               icon_result.height * z), NEAREST)
    bx = pw - zoom.width - margin
    by = margin + fsize + 8
    dr.rectangle([bx - 3, by - 3, bx + zoom.width + 3,
                  by + zoom.height + 3], outline=(255, 255, 255), width=3)
    frame.paste(zoom, (bx, by))
    caption = (f"{did}  DPR={r:g}  bucket={k}x  ratio={r/k:.4f}"
               + ("  MISSING" if missing else ""))
    dr.rectangle([0, 0, pw, fsize + 12], fill=(0, 0, 0))
    dr.text((margin, 6), caption,
            fill=(255, 90, 90) if missing else (120, 230, 140), font=font)
    dr.text((bx, by - fsize - 6), "4x pixel zoom",
            fill=(255, 255, 255), font=font)
    # 缩到可管理的预览宽度保存，避免超大 PNG
    scale = min(1.0, 540.0 / pw)
    if scale < 1.0:
        frame = frame.resize((round(pw * scale), round(ph * scale)), BOX)
    frame.save(path)


def audit(library: set[int], tag: str, save_frames: bool) -> list[tuple]:
    ref = ICONS["medium"]
    rows = []
    for dev in DEVICES:
        did, grp, lw, lh, pw, ph = dev
        r = pw / lw
        integer_dpr = abs(r - round(r)) < 1e-9
        required = int(round(r)) if integer_dpr else None
        t = round(LOGICAL * r)
        ideal = ideal_at(ref, t)
        k = pick_bucket(r, library)
        src = ideal_at(ref, LOGICAL * k)
        out = src.resize((t, t), LANCZOS)
        e = rmse(out, ideal)
        ratio = r / k
        missing = (required is not None) and (required not in library)
        rows.append((did, grp, f"{pw}x{ph}", f"{lw}x{lh}", round(r, 3),
                     "整数" if integer_dpr else "小数",
                     f"{required}x" if required else "-",
                     f"{k}x", round(ratio, 4),
                     "是" if ratio == 1.0 else "否",
                     "是" if missing else "否",
                     round(e, 3), round(psnr(e), 2),
                     round(hf_retention(out, ideal), 4)))
        if save_frames:
            make_frame(dev, out, r, k, missing,
                       FRAMES / f"{tag}_{did}.png")
    write_csv(f"exp4_audit_{tag}.csv",
              ["设备", "逻辑组", "物理尺寸px", "逻辑尺寸dp", "DPR",
               "DPR类型", "应命中整数桶", "实际用桶", "重采样比",
               "是否1:1", "是否缺倍率", "RMSE", "PSNR(dB)", "高频保留率"],
              rows)
    return rows


def audit_summary(rows: list[tuple], tag: str) -> list[tuple]:
    groups: dict[str, list[tuple]] = {}
    for row in rows:
        groups.setdefault(row[1], []).append(row)
    out_rows = []
    for grp, rs in sorted(groups.items()):
        miss = [r for r in rs if r[10] == "是"]
        rmses = [r[11] for r in rs]
        out_rows.append((grp, len(rs), len(miss),
                         ", ".join(r[0] for r in miss) or "-",
                         round(np.mean(rmses), 3),
                         round(max(rmses), 3)))
    write_csv(f"exp4_summary_{tag}.csv",
              ["逻辑组", "截图数", "缺倍率数", "缺倍率设备",
               "组内平均RMSE", "组内最大RMSE"], out_rows)
    return out_rows


# ---------------------------------------------------------------- 证据图
def _font() -> ImageFont.FreeTypeFont | ImageFont.ImageFont:
    try:
        return ImageFont.truetype("DejaVuSans.ttf", 18)
    except OSError:
        return ImageFont.load_default()


FONT = _font()


def labeled_tile(img: Image.Image, label: str, cell: int = 220) -> Image.Image:
    header = 42
    tile = Image.new("RGB", (cell, cell + header), (255, 255, 255))
    shown = img.resize((cell, cell), NEAREST)
    tile.paste(shown, (0, header))
    dr = ImageDraw.Draw(tile)
    lines = label.split("|")
    for i, line in enumerate(lines[:2]):
        dr.text((6, 4 + i * 18), line, fill=(0, 0, 0), font=FONT)
    return tile


def diff_img(out: Image.Image, ideal: Image.Image, gain: float = 4.0) -> Image.Image:
    d = np.clip(np.abs(arr(out) - arr(ideal)) * gain, 0, 255).astype(np.uint8)
    return Image.fromarray(d)


def figure_scenarios() -> None:
    ref = ICONS["medium"]
    specs = [
        ("I 1:1 3x->3x", 3, 3.0),
        ("II upscale 2x->2.75x", 2, 2.75),
        ("III downscale 3x->2x", 3, 2.0),
        ("control 4x->2x box", 4, 2.0),
    ]
    strips = []
    for label, k, r in specs:
        t = round(LOGICAL * r)
        filt = BOX if "box" in label else LANCZOS
        src = ideal_at(ref, LOGICAL * k)
        out = src.resize((t, t), filt)
        ideal = ideal_at(ref, t)
        e = rmse(out, ideal)
        strips.append([
            labeled_tile(ideal, f"ideal {t}px|"),
            labeled_tile(out, f"{label}|R={e:.2f}"),
            labeled_tile(diff_img(out, ideal), "diff|x4"),
        ])
    w = 3 * 220
    canvas = Image.new("RGB", (w, len(strips) * 262), (255, 255, 255))
    for i, strip in enumerate(strips):
        for j, tile in enumerate(strip):
            canvas.paste(tile, (j * 220, i * 262))
    canvas.save(OUT / "fig1_scenarios.png")


def figure_density() -> None:
    strips = []
    for dens in ("sparse", "medium", "dense"):
        ref = ICONS[dens]
        k, r = 3, 2.0
        t = round(LOGICAL * r)
        src = ideal_at(ref, LOGICAL * k)
        out = src.resize((t, t), LANCZOS)
        ideal = ideal_at(ref, t)
        e = rmse(out, ideal)
        strips.append([
            labeled_tile(ideal, f"{dens}|ideal 96px"),
            labeled_tile(out, f"{dens} 3x->2x|R={e:.2f}"),
            labeled_tile(diff_img(out, ideal), "diff|x4"),
        ])
    canvas = Image.new("RGB", (3 * 220, 3 * 262), (255, 255, 255))
    for i, strip in enumerate(strips):
        for j, tile in enumerate(strip):
            canvas.paste(tile, (j * 220, i * 262))
    canvas.save(OUT / "fig2_density.png")


# ---------------------------------------------------------------- main
def main() -> None:
    print("== exp1 scenarios ==")
    for r in experiment_scenarios():
        print(r)
    print("\n== exp2 filters ==")
    for r in experiment_filters():
        print(r)
    print("\n== exp3 density ==")
    for r in experiment_density():
        print(r)

    # 资源库 A：新人方案"只出一套 4x 大图"
    rows_a = audit({4}, "4x_only", save_frames=True)
    summ_a = audit_summary(rows_a, "4x_only")
    # 资源库 B：必供整数桶齐备 {1,2,3,4}
    rows_b = audit({1, 2, 3, 4}, "complete", save_frames=False)
    summ_b = audit_summary(rows_b, "complete")

    print("\n== audit A (4x only) summary ==")
    for r in summ_a:
        print(r)
    print("\n== audit B (complete) summary ==")
    for r in summ_b:
        print(r)

    figure_scenarios()
    figure_density()
    print("\noutputs ->", OUT)


if __name__ == "__main__":
    main()
