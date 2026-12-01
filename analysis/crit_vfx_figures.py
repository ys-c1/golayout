#!/usr/bin/env python3
"""生成报告的示意图（matplotlib，`python3 -I analysis/crit_vfx_figures.py`）。

三张图：
  fig1_visibility_curves.png —— 可见性随时间的变化，标出门限与盲区；
  fig2_feasible_band.png     —— 透出区可行区间随时长收窄（最高/次高两层）；
  fig3_blind_zone_timeline.png —— 四组录像的逐帧可见/不可见条带。

配色取 dataviz 参考调色板前两个分类槽（蓝 #2a78d6、橙 #eb6834），
两层分别直接标注，不只靠颜色区分。
"""
import json
import math
import os
import site
import sys

# `python3 -I` 会关掉用户 site-packages；matplotlib 装在本机用户目录下，手动补回。
_user_site = site.getusersitepackages()
if isinstance(_user_site, str):
    _user_site = [_user_site]
for _p in _user_site:
    if _p and os.path.isdir(_p) and _p not in sys.path:
        sys.path.append(_p)

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib import font_manager

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.normpath(os.path.join(HERE, "..", "artifacts", "crit_vfx"))
FPS = 60.0
THETA = 0.5
A = 0.92
RHO = {"最高": 1.0, "次高": 0.6}
H_CAP = 1 - 0.32 / A

SERIES = {"最高": "#2a78d6", "次高": "#eb6834"}
INK = "#0b0b0b"
INK2 = "#52514e"
MUTED = "#898781"
GRID = "#e1e0d9"
SURFACE = "#fcfcfb"
BAND = "#f0efec"


def setup_fonts():
    for path in ("/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf",
                 "/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc"):
        if os.path.exists(path):
            font_manager.fontManager.addfont(path)
    names = {f.name for f in font_manager.fontManager.ttflist}
    for cand in ("Noto Sans CJK SC", "Noto Sans CJK JP", "Noto Sans CJK"):
        if cand in names:
            plt.rcParams["font.family"] = cand
            break
    plt.rcParams.update({
        "axes.edgecolor": "#c3c2b7", "axes.linewidth": 0.8,
        "axes.labelcolor": INK2, "xtick.color": MUTED, "ytick.color": MUTED,
        "axes.facecolor": SURFACE, "figure.facecolor": SURFACE,
        "text.color": INK, "font.size": 10,
        "axes.unicode_minus": False,
    })


def vis(layer, h, T, t):
    u = t / T
    if u <= 0 or u >= 1:
        e = 0.0
    else:
        e = math.sin(math.pi * u)
    return RHO[layer] * (1 - A * (1 - h) * e)


def fig1():
    fig, axes = plt.subplots(1, 2, figsize=(9.2, 3.6), sharey=True)
    for ax, T in zip(axes, (0.3, 0.6)):
        n = int(round(T * FPS))
        ts = [k / FPS for k in range(n + 1)]
        for layer in ("最高", "次高"):
            ax.plot(ts, [vis(layer, 0, T, t) for t in ts], color=SERIES[layer],
                    lw=2, label=f"{layer}层（透过率 {RHO[layer]:.1f}）")
        ax.axhline(THETA, color=INK2, lw=1, ls="--")
        ax.text(T * 0.5, THETA - 0.045, "可读门限 Θ=0.5", color=INK2,
                fontsize=8.5, ha="center", va="top")
        # 标出最高层在 h=0 时的盲区
        seq = [vis("最高", 0, T, (k + 0.5) / FPS) >= THETA for k in range(n)]
        start = next(i for i, v in enumerate(seq) if not v)
        end = max(i for i, v in enumerate(seq) if not v)
        ax.axvspan((start) / FPS, (end + 1) / FPS, color=BAND, zorder=0)
        ax.text(((start + end + 1) / 2) / FPS, 0.90,
                f"最高层盲区\n{(end - start + 1)} 帧\n（次高层更宽）",
                ha="center", va="top", fontsize=8.5, color=INK2)
        ax.set_xlim(0, T)
        ax.set_ylim(0, 1.04)
        ax.set_title(f"特效时长 T = {T:.1f} s（{n} 帧）", fontsize=10.5, color=INK)
        ax.set_xlabel("时间 t（s）")
        ax.grid(axis="y", color=GRID, lw=0.7)
        for s in ("top", "right"):
            ax.spines[s].set_visible(False)
    axes[0].set_ylabel("可见性 V = ρ·(1−a)")
    fig.legend(*axes[0].get_legend_handles_labels(), loc="lower center",
               ncol=2, frameon=False, fontsize=8.5)
    fig.tight_layout(rect=(0, 0.09, 1, 1))
    p = os.path.join(OUT, "fig1_visibility_curves.png")
    fig.savefig(p, dpi=170)
    plt.close(fig)
    print("写出", p)


def hmin(layer, T):
    n = int(round(T * FPS))
    if n <= 12:
        return 0.0
    c = math.cos(math.pi * 12 / (2 * n))
    return max(0.0, 1 - (1 - THETA / RHO[layer]) / (A * c))


def fig2():
    # 以 1 帧为步长画 h_min(T)：它随帧数单调上升，台阶很细
    Ns = list(range(12, 97))
    Ts = [n / FPS for n in Ns]
    fig, axes = plt.subplots(1, 2, figsize=(9.2, 3.9), sharey=True)
    for ax, layer in zip(axes, ("最高", "次高")):
        lo = [hmin(layer, T) for T in Ts]
        ax.axhline(H_CAP, color=INK2, lw=1, ls="--")
        ax.plot(Ts, lo, color=SERIES[layer], lw=2, label="h_min(T)")
        ok = [(T, v) for T, v in zip(Ts, lo) if v <= H_CAP + 1e-12]
        if ok:
            ax.fill_between([t for t, _ in ok], [v for _, v in ok], H_CAP,
                            color=SERIES[layer], alpha=0.18, lw=0)
        # 空区间区域：h_min 高出 h_cap 的部分
        ax.fill_between(Ts, [H_CAP] * len(Ts), [min(v, 1.0) for v in lo],
                        where=[v > H_CAP + 1e-12 for v in lo],
                        color=SERIES[layer], alpha=0.10, hatch="///", lw=0,
                        edgecolor=SERIES[layer])
        ax.set_xlim(Ts[0], Ts[-1])
        ax.set_ylim(0, 1.0)
        ax.set_xlabel("特效时长 T（s）")
        ax.grid(color=GRID, lw=0.7)
        for sp in ("top", "right"):
            ax.spines[sp].set_visible(False)
        ax.set_title(f"{layer}层（透过率 {RHO[layer]:.1f}）", fontsize=10)
        # 示例时长处打点，数值放进左下角的说明块
        lines = []
        for Tmark in (0.3, 0.6):
            v = hmin(layer, Tmark)
            if v <= H_CAP + 1e-12:
                ax.plot([Tmark], [v], "o", color=SERIES[layer], ms=6,
                        mec="white", mew=1.2, zorder=5)
                lines.append(f"T={Tmark:.1f}s  h_min={v:.3f}  宽 {H_CAP - v:.3f}")
            else:
                ax.plot([Tmark], [min(v, 1.0)], "x", color=SERIES[layer], ms=7,
                        mew=1.8, zorder=5)
                lines.append(f"T={Tmark:.1f}s  h_min={v:.3f} > h_cap ⇒ 空")
        ax.text(0.03, 0.97, "\n".join(lines), transform=ax.transAxes,
                fontsize=8.2, color=SERIES[layer], va="top",
                bbox=dict(boxstyle="round,pad=0.35", fc=SURFACE, ec=GRID, lw=0.8))
        if len(ok) < len(Ts):
            ax.annotate(f"T≥{Ts[len(ok)]:.2f}s\n起区间为空",
                        xy=(0.75, 0.73),
                        xytext=(0.55, 0.30),
                        fontsize=8.5, color=SERIES[layer],
                        arrowprops=dict(arrowstyle="-", color=SERIES[layer], lw=0.8))
    axes[0].set_ylabel("透出区 h")
    axes[1].text(Ts[-1] - 0.03, H_CAP + 0.02, f"h_cap={H_CAP:.3f}", ha="right",
                 fontsize=8.5, color=INK2)
    fig.suptitle("“层级 × 透出区”的可行搭配集合随时长收窄（阴影 = 可行 h 区间，斜纹 = 空集）",
                 fontsize=10.5)
    fig.tight_layout(rect=(0, 0, 1, 0.94))
    p = os.path.join(OUT, "fig2_feasible_band.png")
    fig.savefig(p, dpi=170)
    plt.close(fig)
    print("写出", p)


def fig3():
    with open(os.path.join(OUT, "measurements.json"), encoding="utf-8") as f:
        meas = json.load(f)
    keys = ["A", "B", "C", "D"]
    fig, axes = plt.subplots(len(keys), 1, figsize=(9.0, 4.2), sharex=False)
    for ax, key in zip(axes, keys):
        g = meas["groups"][key]
        rows = [r for r in g["rows"] if 0 <= r["frame"] < g["frames"]]
        n = g["frames"]
        for r in rows:
            ax.add_patch(plt.Rectangle((r["frame"], 0), 0.92, 1,
                                       color=SERIES[g["layer"]] if r["visible"] else BAND,
                                       lw=0))
        runs = []
        cur = None
        for r in rows:
            if not r["visible"]:
                cur = (r["frame"], r["frame"]) if cur is None else (cur[0], r["frame"])
            elif cur:
                runs.append(cur)
                cur = None
        if cur:
            runs.append(cur)
        for a, b in runs:
            ax.text((a + b + 1) / 2, 1.45, f"盲区 {b - a + 1} 帧", ha="center",
                    fontsize=8, color=INK2)
        ax.set_xlim(0, n)
        ax.set_ylim(0, 1.9)
        ax.set_yticks([])
        ax.set_ylabel(f"{key}  {g['duration']}s\n{g['layer']}层", rotation=0,
                      ha="right", va="center", fontsize=8.5, labelpad=14)
        ax.set_title(f"{key}  {g['duration']:.1f} s / {g['layer']}层："
                     f"可见 {g['visibleMeasured']}/{n} 帧（预算 {n - 12} 帧，"
                     f"偏差 {g['visibleMeasured'] - (n - 12):+d}）",
                     fontsize=9.5, loc="left")
        for s in ("top", "right", "left"):
            ax.spines[s].set_visible(False)
    axes[-1].set_xlabel("帧号（每格 1 帧，按录像逐帧实测）")
    from matplotlib.patches import Patch
    fig.legend(handles=[Patch(color=SERIES["最高"], label="可见（最高层）"),
                        Patch(color=SERIES["次高"], label="可见（次高层）"),
                        Patch(color=BAND, label="不可见")],
               loc="lower center", ncol=3, frameon=False, fontsize=8.5)
    fig.tight_layout(rect=(0, 0.05, 1, 1))
    p = os.path.join(OUT, "fig3_blind_zone_timeline.png")
    fig.savefig(p, dpi=170)
    plt.close(fig)
    print("写出", p)


if __name__ == "__main__":
    setup_fonts()
    fig1()
    fig2()
    fig3()
