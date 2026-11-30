"""成像验证：PIL 光栅化“旋转地图 + 补偿后水平文字”，量化亚像素定位模糊。

管线刻意采用 1× 原生分辨率 + 浮点仿射（BILINEAR），等价于支持亚像素定位的
普通 2D 渲染管线；这样标记锚点的半像素偏移会真实地转化为笔画灰度混合。
另提供 NEAREST 整数量化管线作对照（偏移被吸附到整数格点，定位模糊消失但
标记位置发生至多 0.5 px 的系统性错位）。

模糊度量（水平文字墨迹区域）：
  lapVar     拉普拉斯方差，焦点度量，越小越糊；
  soft_ratio 中间灰阶 (64..191) 像素占比，越大越糊。

运行：python3 -I render.py <out_dir>
"""

from __future__ import annotations

import csv
import math
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import numpy as np
from PIL import Image, ImageDraw, ImageFont

from common import (GROUP_ANGLES_DEG, GROUP_NAMES, INK, INK2, MARKERS_160,
                    MAX_RESIDUAL, ORANGE, STATUS, SURFACE, marker_stats, rotate_point)

FONT_PATH = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"
MAP_N = 160
LABEL = "据点"
FONT_PX = 15
PANEL = 340
HALF = PANEL // 2
TILE_W, TILE_H = 52, 24
MAP_FILL = (238, 242, 246, 255)


def _font(size_px: int) -> ImageFont.FreeTypeFont:
    return ImageFont.truetype(FONT_PATH, size_px)


def _map_base() -> Image.Image:
    img = Image.new("RGBA", (MAP_N, MAP_N), (238, 242, 246, 255))
    d = ImageDraw.Draw(img)
    for i in range(0, MAP_N + 1, 16):
        d.line([(i, 0), (i, MAP_N)], fill=(215, 221, 228, 255))
        d.line([(0, i), (MAP_N, i)], fill=(215, 221, 228, 255))
    d.rectangle([0, 0, MAP_N - 1, MAP_N - 1], outline=(154, 166, 178, 255))
    f = _font(9)
    for gx in range(1, 10):
        d.text((gx * 16, 1), f"{gx}", fill=(182, 192, 202, 255), font=f)
    return img


def _anchor_screen(u: int, v: int, theta: float) -> tuple[float, float]:
    x, y = rotate_point(u, v, theta)
    return HALF + x, HALF - y


def _text_tile(angle_rad: float) -> Image.Image:
    """生成文字瓦片；angle_rad 为屏幕朝向（补偿后恒为 0）。"""
    tile = Image.new("RGBA", (TILE_W, TILE_H), (255, 255, 255, 0))
    ImageDraw.Draw(tile).text((TILE_W // 2, TILE_H // 2), LABEL,
                              fill=INK, font=_font(FONT_PX), anchor="mm")
    if abs(angle_rad) > 1e-12:
        tile = tile.rotate(math.degrees(angle_rad), resample=Image.BILINEAR,
                           expand=True, center=(TILE_W / 2, TILE_H / 2))
    return tile


def _place_tile(canvas: Image.Image, tile: Image.Image,
                cx: float, cy: float, subpixel: bool) -> None:
    """把瓦片中心放到浮点锚点 (cx,cy)；PIL AFFINE 用输出→源逆映射。"""
    tmp = Image.new("RGBA", canvas.size, (0, 0, 0, 0))
    inv = (1, 0, -(cx - tile.width / 2), 0, 1, -(cy - tile.height / 2))
    warped = tile.transform(canvas.size, Image.AFFINE, inv,
                            resample=Image.BILINEAR if subpixel else Image.NEAREST)
    tmp.alpha_composite(warped)
    canvas.alpha_composite(tmp)


def render_panel(theta_deg: float, compensate: bool, subpixel: bool = True) -> Image.Image:
    theta = math.radians(theta_deg)
    canvas = Image.new("RGBA", (PANEL, PANEL), (252, 252, 251, 255))
    base = _map_base().rotate(theta_deg, resample=Image.BILINEAR, expand=False,
                              center=(MAP_N / 2, MAP_N / 2))
    canvas.alpha_composite(base, ((PANEL - MAP_N) // 2, (PANEL - MAP_N) // 2))
    d = ImageDraw.Draw(canvas)
    for label, u, v in MARKERS_160:
        ax, ay = _anchor_screen(u, v, theta)
        r = 3
        d.ellipse([ax - r, ay - r, ax + r, ay + r], fill=ORANGE, outline=(252, 252, 251, 255))
        screen_angle = 0.0 if compensate else theta  # 不补偿时文字与地图同转
        tile = _text_tile(screen_angle)
        _place_tile(canvas, tile, ax + 7, ay - 2, subpixel)
    return canvas.convert("RGB")


def _lap_var(a: np.ndarray) -> float:
    k = np.array([[0, 1, 0], [1, -4, 1], [0, 1, 0]])
    p = np.pad(a, 1)
    lap = sum(k[i, j] * p[i:i + a.shape[0], j:j + a.shape[1]]
              for i in range(3) for j in range(3))
    return float(lap.var())


def ink_metrics(theta_deg: float, subpixel: bool = True) -> dict:
    """白底单独渲染全部标记的水平文字，度量定位导致的笔画模糊。"""
    canvas = Image.new("L", (PANEL, PANEL), 255)
    theta = math.radians(theta_deg)
    for label, u, v in MARKERS_160:
        ax, ay = _anchor_screen(u, v, theta)
        tile = Image.new("L", (TILE_W, TILE_H), 255)
        ImageDraw.Draw(tile).text((TILE_W // 2, TILE_H // 2), LABEL,
                                  fill=0, font=_font(FONT_PX), anchor="mm")
        inv = (1, 0, -(ax + 7 - TILE_W / 2), 0, 1, -(ay - 2 - TILE_H / 2))
        warped = tile.transform(canvas.size, Image.AFFINE, inv,
                                resample=Image.BILINEAR if subpixel else Image.NEAREST,
                                fillcolor=255)
        # warped 为灰度图：255 底、黑色文字；直接取较暗值合成
        canvas = Image.fromarray(np.minimum(np.asarray(canvas), np.asarray(warped)),
                                 mode="L")
    a = np.asarray(canvas, dtype=np.float64)
    ink = a[a < 250]
    return {
        "lapVar": _lap_var(a),
        "soft_ratio": float(np.mean((ink >= 64) & (ink <= 191))) if ink.size else 0.0,
        "ink_mean": float(ink.mean()) if ink.size else 255.0,
        "ink_px": int(ink.size),
    }


def composite_four(shots: dict[str, Image.Image], title: str, out: str) -> None:
    pad, cap_h = 18, 64
    w = 2 * PANEL + 3 * pad
    h = 2 * PANEL + 3 * pad + cap_h * 2 + 24
    sheet = Image.new("RGB", (w, h), SURFACE)
    d = ImageDraw.Draw(sheet)
    f_title, f_cap = _font(19), _font(13)
    d.text((w // 2, 10), title, fill=INK, font=f_title, anchor="ma")
    for idx, gname in enumerate(GROUP_NAMES):
        r, c = divmod(idx, 2)
        x = pad + c * (PANEL + pad)
        y = 38 + r * (PANEL + cap_h + pad)
        sheet.paste(shots[gname], (x, y))
        d.rectangle([x, y, x + PANEL - 1, y + PANEL - 1], outline="#c3c2b7")
        cap = shots[gname].info["caption"]
        line1, line2 = cap.split(" | ")
        d.text((x, y + PANEL + 6), line1, fill=INK2, font=f_cap)
        d.text((x, y + PANEL + 26), line2, fill=INK2, font=f_cap)
    sheet.save(out)


def zoom_crop(panel: Image.Image, u: int, v: int, theta_deg: float,
              win: int = 44, scale: int = 4) -> Image.Image:
    """以标记锚点为中心裁小窗并最近邻放大，让亚像素模糊肉眼可见。"""
    ax, ay = _anchor_screen(u, v, math.radians(theta_deg))
    box = (round(ax - win / 2), round(ay - win / 2),
           round(ax + win / 2), round(ay + win / 2))
    crop = panel.crop(box)
    return crop.resize((win * scale, win * scale), Image.Resampling.NEAREST)


def main(out_dir: str) -> None:
    shot_dir = os.path.join(out_dir, "shots")
    data_dir = os.path.join(out_dir, "data")
    os.makedirs(shot_dir, exist_ok=True)
    os.makedirs(data_dir, exist_ok=True)

    detail_rows, summary_rows = [], []
    comp_shots = {}
    base = ink_metrics(0.0)
    for gname, tdeg in zip(GROUP_NAMES, GROUP_ANGLES_DEG):
        comp = render_panel(tdeg, compensate=True, subpixel=True)
        wrong = render_panel(tdeg, compensate=False, subpixel=True)
        quant = render_panel(tdeg, compensate=True, subpixel=False)
        stats = marker_stats(MAP_N, tdeg, MARKERS_160)
        dmax = max(s.delta for s in stats)
        dmean = sum(s.delta for s in stats) / len(stats)
        m = ink_metrics(tdeg, subpixel=True)
        mq = ink_metrics(tdeg, subpixel=False)
        cap = (f"{gname} θ={tdeg:.4f}°  锚点 δmax={dmax:.3f}px δmean={dmean:.3f}px | "
               f"模糊度量 lapVar={m['lapVar']:.0f}（越低越糊） 中间灰阶占比={m['soft_ratio']:.3f}")
        comp.info["caption"] = cap
        comp_shots[gname] = comp
        comp.save(os.path.join(shot_dir, f"{gname}_compensated.png"))
        wrong.save(os.path.join(shot_dir, f"{gname}_rotated_raw.png"))
        quant.save(os.path.join(shot_dir, f"{gname}_quantized.png"))
        # 角点 A 的 4× 局部放大：亚像素模糊在放大图上直接可见
        zoom_crop(comp, 79, 79, tdeg).save(
            os.path.join(shot_dir, f"{gname}_zoom_A.png"))
        print(f"[render] {gname} lapVar={m['lapVar']:.0f} soft={m['soft_ratio']:.3f} "
              f"| 量化对照 lapVar={mq['lapVar']:.0f} soft={mq['soft_ratio']:.3f}")
        for s in stats:
            detail_rows.append([gname, f"{tdeg:.4f}", s.label, s.u, s.v,
                                f"{s.delta:.4f}", s.level])
        summary_rows.append([gname, f"{tdeg:.4f}", f"{dmax:.4f}", f"{dmean:.4f}",
                             f"{m['lapVar']:.1f}", f"{base['lapVar'] / m['lapVar']:.3f}",
                             f"{m['soft_ratio']:.4f}", f"{mq['lapVar']:.1f}",
                             f"{mq['soft_ratio']:.4f}"])

    composite_four(comp_shots,
                   "补偿后水平文字实测渲染（N=160，1× 浮点仿射，保留亚像素定位）",
                   os.path.join(shot_dir, "sheet_compensated.png"))
    raw_shots = {}
    for g in GROUP_NAMES:
        img = Image.open(os.path.join(shot_dir, f"{g}_rotated_raw.png"))
        img.info["caption"] = comp_shots[g].info["caption"]
        raw_shots[g] = img
    composite_four(raw_shots,
                   "对照：不做朝向补偿，文字随地图旋转（复现报障截图的歪字）",
                   os.path.join(shot_dir, "sheet_raw.png"))

    # 角点 A 的四组放大拼图
    win, scale, pad = 44, 4, 18
    zw = win * scale
    zsheet = Image.new("RGB", (4 * zw + 5 * pad, zw + 90), SURFACE)
    zd = ImageDraw.Draw(zsheet)
    zd.text((zsheet.width // 2, 8),
            "角点 A (79,79) 文字 4× 最近邻放大：半像素灰阶随角度加重",
            fill=INK, font=_font(18), anchor="ma")
    for i, gname in enumerate(GROUP_NAMES):
        z = Image.open(os.path.join(shot_dir, f"{gname}_zoom_A.png"))
        x = pad + i * (zw + pad)
        zsheet.paste(z, (x, 44))
        zd.rectangle([x, 44, x + zw - 1, 44 + zw - 1], outline="#c3c2b7")
        st = next(s for s in marker_stats(MAP_N, GROUP_ANGLES_DEG[i], MARKERS_160)
                  if s.label == "A")
        zd.text((x + zw // 2, 52 + zw),
                f"{gname} θ={GROUP_ANGLES_DEG[i]:.2f}°\nδ={st.delta:.3f}px {st.level}",
                fill=INK2, font=_font(13), anchor="ma")
    zsheet.save(os.path.join(shot_dir, "sheet_zoom_A.png"))

    with open(os.path.join(data_dir, "render_marker_detail.csv"), "w", newline="") as fp:
        w = csv.writer(fp)
        w.writerow(["group", "theta_deg", "marker", "u", "v", "delta_px", "blur_level"])
        w.writerows(detail_rows)
    with open(os.path.join(data_dir, "render_group_summary.csv"), "w", newline="") as fp:
        w = csv.writer(fp)
        w.writerow(["group", "theta_deg", "delta_max", "delta_mean",
                    "lapVar_subpixel", "lapVar_loss_vs_theta0", "soft_ratio_subpixel",
                    "lapVar_quantized", "soft_ratio_quantized"])
        w.writerows(summary_rows)


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else ".")
