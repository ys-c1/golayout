# -*- coding: utf-8 -*-
"""
描边 r=1px、阴影偏移 s=2px（不同方向）时，合成可见轮廓对内白（counter）的
吞噬模型与像素级核对。

两条独立验证路线：
  A. 解析模型：把最窄内白抽象为宽度 c 的一维通道，推导合成墨迹 U = D_r(S) ∪ T_v(D_r(S))
     对通道的侵占量、闭合条件与字号阈值，并对阴影方向做最优化网格搜索。
  B. 实测核对：用 PIL 对真实字体（DejaVu Sans / Noto Sans CJK）做 8 倍超采样渲染，
     对合成结果做距离变换与背景连通域（flood fill）测量，核对解析阈值。

只依赖 numpy / scipy / PIL / matplotlib；以 -I 方式运行。
"""
import json
import math
import os

import numpy as np
from PIL import Image, ImageDraw, ImageFont
from scipy import ndimage as ndi

SS = 8  # 超采样倍数
R = 1.0   # 描边半径 px
S = 2.0   # 阴影偏移量 px
SIZES = [12, 16, 20, 24]

# 基准字体比例常数：t = βF（笔画宽），c_min = γt（最窄内白宽）
BETA = 1.0 / 8.0
GAMMA = 2.0

OUT = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "artifacts")
os.makedirs(OUT, exist_ok=True)


# ---------------------------------------------------------------- 路线 A：解析模型
def analytic_row(F, beta=BETA, gamma=GAMMA, r=R, s=S, s_n=None):
    """一维内白通道在合成后的残余白宽。

    t   笔画宽 = βF
    c   通道原始净宽 = γt
    描边对两侧各侵占 r；阴影在最劣法向上的分量 s_n（缺省取 s，即正对通道）。
    残余白宽 g = c - 2r - s_n。
    """
    t = beta * F
    c = gamma * t
    if s_n is None:
        s_n = s
    g = c - 2 * r - s_n
    return {
        "F": F, "t": t, "c": c, "r": r, "s": s,
        "overlap_encroachment": 2 * r + s_n,
        "gap": g,
        "fill_fraction": min(1.0, max(0.0, (2 * r + s_n) / c)) if c > 0 else 1.0,
        "closed": g <= 0,
    }


def best_direction(r=R, s=S, beta=BETA, gamma=GAMMA):
    """同时存在水平、垂直两类内白时，搜索让最劣法向投影最小的阴影方向。"""
    angles = np.linspace(0, math.pi / 2, 1801)
    proj = np.maximum(np.abs(np.cos(angles)), np.abs(np.sin(angles))) * s
    i = int(np.argmin(proj))
    s_n = float(proj[i])
    F_star = (2 * r + s_n) / (gamma * beta)
    return {
        "angle_deg": float(angles[i] * 180 / math.pi),
        "min_worst_projection": s_n,
        "threshold_F_star": F_star,
        "gap_at_12": gamma * beta * 12 - 2 * r - s_n,
    }


# ---------------------------------------------------------------- 路线 B：真实字体实测
FONT_CANDIDATES = [
    "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
    "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf",
]


def render_glyph_mask(ch, font_path, F, angle_deg=90.0):
    """超采样渲染 ch 的合成掩码：U = D_r(S) ∪ T_v(D_r(S))，阴影方向 angle_deg。"""
    font = ImageFont.truetype(font_path, F * SS)
    pad = (F + 8) * SS
    img = Image.new("L", (F * SS + 2 * pad, F * SS + 2 * pad), 0)
    d = ImageDraw.Draw(img)
    x0, y0, x1, y1 = font.getbbox(ch)
    pen = (pad - x0, pad - y0)
    # 分层绘制：先阴影（原字形平移 + 描边），再描边字形本体
    vx = S * SS * math.cos(math.radians(angle_deg))
    vy = S * SS * math.sin(math.radians(angle_deg))
    d.text((pen[0] + vx, pen[1] + vy), ch, font=font, fill=255,
           stroke_width=int(round(R * SS)), stroke_fill=255)
    d.text(pen, ch, font=font, fill=255,
           stroke_width=int(round(R * SS)), stroke_fill=255)
    m = (np.asarray(img) > 127)
    # 缩回 1x 分辨率（覆盖率），阈值 0.5 视为墨迹
    h, w = m.shape
    m1 = m.reshape(h // SS, SS, w // SS, SS).mean(axis=(1, 3)) > 0.5
    return m1


def measure_glyph(mask):
    """返回背景连通分量数（1=内白全部被封死，>1=仍有独立 counter）与各项实测指标。"""
    bg = ~mask
    lab, n = ndi.label(bg)
    h, w = bg.shape
    border = set(np.r_[lab[0], lab[-1], lab[:, 0], lab[:, -1]].tolist())
    counter_ids = [i for i in range(1, n + 1) if i not in border]
    counters = []
    for cid in counter_ids:
        cm = lab == cid
        area = int(cm.sum())
        # counter 内切圆半径 = 到墨迹的距离最大值，宽度 ≈ 2r_in
        din = ndi.distance_transform_edt(cm)
        r_in = float(din.max())
        counters.append({"area_px": area, "inscribed_width_px": 2 * r_in})
    return {
        "background_components": int(n),
        "open_counters": len(counter_ids),
        "counter_sealed": len(counter_ids) == 0,
        "counters": counters,
        "ink_fraction": float(mask.mean()),
    }


def measure_native_metrics(font_path, ch, F=64):
    """无特效字形的实测笔画宽（墨迹区距离变换的一半中位数口径取众数附近）与内白宽。"""
    font = ImageFont.truetype(font_path, F * SS)
    pad = 4 * SS
    img = Image.new("L", (F * SS + 2 * pad, F * SS + 2 * pad), 0)
    d = ImageDraw.Draw(img)
    x0, y0, x1, y1 = font.getbbox(ch)
    d.text((pad - x0, pad - y0), ch, font=font, fill=255)
    m = (np.asarray(img) > 127)
    h, w = m.shape
    m1 = m.reshape(h // SS, SS, w // SS, SS).mean(axis=(1, 3)) > 0.5
    din_ink = ndi.distance_transform_edt(m1)
    # 笔画宽 ≈ 2 × 墨迹中轴处距离；取距离场的高位中位数作为代表笔画半宽
    stem_half = float(np.median(din_ink[din_ink > np.percentile(din_ink[m1], 80)]))
    bg = ~m1
    lab, n = ndi.label(bg)
    hh, ww = bg.shape
    border = set(np.r_[lab[0], lab[-1], lab[:, 0], lab[:, -1]].tolist())
    counter_widths = []
    for cid in range(1, n + 1):
        if cid in border:
            continue
        cm = lab == cid
        counter_widths.append(2.0 * float(ndi.distance_transform_edt(cm).max()))
    return {
        "stem_width_px": 2 * stem_half,
        "beta_measured": 2 * stem_half / F,
        "counter_widths_px": counter_widths,
        "gamma_measured": (min(counter_widths) / (2 * stem_half)) if counter_widths else None,
    }


# ---------------------------------------------------------------- 出图：一维通道示意
def make_channel_figure(rows):
    import matplotlib
    matplotlib.use("Agg")
    import matplotlib.pyplot as plt
    from matplotlib import font_manager

    font_manager.fontManager.addfont("/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf")
    plt.rcParams["font.family"] = "Noto Sans CJK SC"
    plt.rcParams["axes.unicode_minus"] = False

    fig, axes = plt.subplots(4, 1, figsize=(8, 7), sharex=True)
    for ax, row in zip(axes, rows):
        F, t, c, g = row["F"], row["t"], row["c"], row["gap"]
        left, right = -c / 2, c / 2
        # 描边侵占
        ax.add_patch(plt.Rectangle((left, 0), R, 1, color="#4477aa"))
        ax.add_patch(plt.Rectangle((right - R, 0), R, 1, color="#4477aa"))
        # 阴影最劣向侵占（紧贴一侧描边再深入 s）
        ax.add_patch(plt.Rectangle((right - R - S, 0), S, 1, color="#ee6677"))
        # 残余白
        if g > 0:
            ax.add_patch(plt.Rectangle((left + R, 0), g, 1, color="#ffffff", ec="#999"))
        ax.set_xlim(-3.2, 3.2)
        ax.set_ylim(0, 1)
        ax.set_yticks([])
        ax.set_ylabel(f"{F}px\n", fontsize=10)
        status = "闭合" if g <= 0 else f"余白 {g:.1f}px"
        ax.text(3.25, 0.5, f"t={t:.1f} c={c:.1f} 侵占=4 {status}",
                va="center", fontsize=9)
    axes[0].set_title("内白通道截面：蓝=描边(r=1，双侧) 红=阴影(s=2，最劣法向) 白=残余内白")
    fig.tight_layout(rect=(0, 0, 0.78, 1))
    p = os.path.join(OUT, "channel_section.png")
    fig.savefig(p, dpi=150)
    plt.close(fig)
    return p


def make_glyph_montage(font_path, ch, angle_deg=90.0):
    tiles = []
    TILE_W = 220
    for F in SIZES:
        mask = render_glyph_mask(ch, font_path, F, angle_deg)
        ys_, xs_ = np.where(mask)
        mask = mask[max(ys_.min() - 2, 0):ys_.max() + 3,
                    max(xs_.min() - 2, 0):xs_.max() + 3]
        img = Image.fromarray((~mask * 255).astype(np.uint8))
        k = max(1, TILE_W // img.width)
        img = img.resize((img.width * k, img.height * k), Image.NEAREST)
        tiles.append((F, img))
    w = max(im.width for _, im in tiles) + 20
    h = sum(im.height + 26 for _, im in tiles) + 10
    canvas = Image.new("L", (w, h), 255)
    d = ImageDraw.Draw(canvas)
    y = 5
    for F, im in tiles:
        d.text((5, y), f"{ch}  {F}px  r=1 s=2", fill=0)
        canvas.paste(im, (5, y + 14))
        y += im.height + 26
    p = os.path.join(OUT, f"glyph_montage_{ord(ch):x}.png")
    canvas.save(p)
    return p


def main():
    rows = [analytic_row(F) for F in SIZES]
    direction = best_direction()

    # 带 1px 可辨识白的工程阈值
    F_star_zero = (2 * R + S) / (GAMMA * BETA)
    F_star_g1 = (2 * R + S + 1) / (GAMMA * BETA)

    empirical = {}
    for fp in FONT_CANDIDATES:
        if not os.path.exists(fp):
            continue
        name = "dejavu" if "dejavu" in fp.lower() else "notocjk"
        empirical[name] = {
            "metrics_o": measure_native_metrics(fp, "o"),
            "per_size": {},
        }
        for F in SIZES:
            empirical[name]["per_size"][str(F)] = measure_glyph(
                render_glyph_mask("o", fp, F, angle_deg=90.0))
        make_glyph_montage(fp, "o", angle_deg=90.0)

    fig_path = make_channel_figure(rows)

    report = {
        "constants": {"r": R, "s": S, "beta": BETA, "gamma": GAMMA,
                      "model": "g = gamma*beta*F - 2r - s_n"},
        "analytic_rows": rows,
        "thresholds": {
            "F_star_zero_margin_px": F_star_zero,
            "F_star_1px_legible_margin_px": F_star_g1,
            "upper_bound_overlap_O_allow": "gamma*beta*F (无余白) / gamma*beta*F-1 (1px 余白)",
        },
        "direction_optimization": direction,
        "empirical": empirical,
        "figure": fig_path,
    }
    p = os.path.join(OUT, "stroke_shadow_report.json")
    with open(p, "w", encoding="utf-8") as f:
        json.dump(report, f, ensure_ascii=False, indent=2)
    print(json.dumps(report, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
