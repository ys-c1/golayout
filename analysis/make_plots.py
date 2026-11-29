#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""绘制抖动分析的三张图。仅读取本仓库 artifacts/jitter/results.json（自有产物）。"""
import json
import os

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib import font_manager, ticker

# ---- 中文字体（系统已装 Noto Sans CJK SC）----
FONT_PATH = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"
if os.path.exists(FONT_PATH):
    font_manager.fontManager.addfont(FONT_PATH)
    plt.rcParams["font.family"] = font_manager.FontProperties(fname=FONT_PATH).get_name()
plt.rcParams["axes.unicode_minus"] = False

# ---- dataviz 调色板（已通过 validate_palette，light 模式前 3 槽）----
BLUE, ORANGE, AQUA = "#2a78d6", "#eb6834", "#1baf7a"
RED = "#d03b3b"            # 状态色，仅用于 1px 阈值线
INK, MUTED, GRID = "#0b0b0b", "#52514e", "#e1e0d9"
SURF = "#fcfcfb"
plt.rcParams.update({
    "figure.facecolor": SURF, "axes.facecolor": SURF,
    "axes.edgecolor": "#c3c2b7", "axes.labelcolor": INK,
    "text.color": INK, "xtick.color": MUTED, "ytick.color": MUTED,
    "axes.grid": True, "grid.color": GRID, "grid.linewidth": 0.8,
    "font.size": 11, "axes.titlesize": 13, "axes.titleweight": "bold",
    "axes.spines.top": False, "axes.spines.right": False,
})

HERE = os.path.dirname(__file__)
RES = json.load(open(os.path.abspath(os.path.join(
    HERE, "..", "artifacts", "jitter", "results.json"))))
OUT = os.path.abspath(os.path.join(HERE, "..", "artifacts", "jitter"))


def fig_linearity():
    """图1：抖动 RMS vs 坐标量级，双对数，f32/f64 + uX 参考线。"""
    mag = RES["magnitude"]
    fig, ax = plt.subplots(figsize=(8.2, 5.4), dpi=150)
    for prec, color, marker in (("f32", BLUE, "o"), ("f64", ORANGE, "s")):
        rows = [r for r in mag if r["prec"] == prec]
        X = [r["X"] for r in rows]
        J = [r["rms"] for r in rows]
        ax.plot(X, J, marker=marker, color=color, lw=2, ms=9,
                mfc=color, mec=SURF, mew=1.5,
                label=f"实测 RMS，{ '单精度 f32' if prec=='f32' else '双精度 f64'}")
        u = rows[0]["u"]
        ax.plot(X, [u * x for x in X], ls="--", color=color, lw=1.4,
                alpha=0.55, label=f"参考线 u·X（u={u:.1e}）")
    ax.axhline(1.0, color=RED, lw=1.8, ls=":")
    ax.text(ax.get_xlim()[0] * 1.3, 1.18, "1 像素阈值", color=RED, fontsize=10)
    ax.set_xscale("log"); ax.set_yscale("log")
    ax.set_xlabel("元素坐标量级 X（像素）")
    ax.set_ylabel("逐帧抖动 RMS（像素）")
    ax.set_title("抖动幅度 = 系数精度 × 坐标量级：双对数下斜率≈1（线性放大）")
    ax.legend(frameon=False, fontsize=9.5, loc="upper left")
    fig.tight_layout(); fig.savefig(f"{OUT}/fig1_linearity.png", bbox_inches="tight")
    plt.close(fig)


def fig_left_right():
    """图2：长链各框 x 抖动 RMS 随位置（左→右）单调上升。"""
    lr = RES["left_right"]
    fig, ax = plt.subplots(figsize=(8.2, 5.0), dpi=150)
    x = lr["box_x"]; y = lr["box_rms"]
    colors = [BLUE if xi < x[len(x)//3] else ORANGE if xi < x[2*len(x)//3]
              else AQUA for xi in x]
    ax.bar(range(len(x)), y, color=colors, width=0.72,
           edgecolor=SURF, linewidth=1.2, zorder=3)
    ax.plot(range(len(x)), y, color=INK, lw=1.2, alpha=0.45,
            marker="o", ms=5, zorder=4)
    ax.set_xlabel("框在 HUD 中的位置（左 → 右），编号")
    ax.set_ylabel("f32 逐帧抖动 RMS（像素）")
    ax.set_title(f"右侧元素比左侧更容易抖：右/左 RMS = {lr['ratio']:.1f}×")
    # 直接标注三段（青色对面对比度不足的 relief 规则）
    t = len(x) // 3
    for lo, hi, name, c in ((0, t, "左段", BLUE), (t, 2*t, "中段", ORANGE),
                            (2*t, len(x), "右段", AQUA)):
        ax.text((lo + hi - 1) / 2, max(y) * 1.03, name, ha="center",
                color=c, fontweight="bold", fontsize=11)
    ax.set_ylim(0, max(y) * 1.15)
    ax.xaxis.set_major_locator(ticker.MultipleLocator(1))
    fig.tight_layout(); fig.savefig(f"{OUT}/fig2_left_right.png", bbox_inches="tight")
    plt.close(fig)


def fig_rerand():
    """图3：R.x 前 60 帧的逐帧偏差，展示零均值、无记忆的持续抖动。"""
    series = RES["rerand"]["series"]["R.x"]
    n = min(60, len(series))
    frames = range(n)
    fig, ax = plt.subplots(figsize=(8.2, 4.8), dpi=150)
    ax.axhline(0, color="#c3c2b7", lw=1.2, zorder=1)
    ax.bar(frames, series[:n], color=BLUE, width=0.78,
           edgecolor=SURF, linewidth=0.6, zorder=3,
           label="R.x 相对 f32 固定点的逐帧偏差")
    rms = RES["rerand"]["soft"]["R.x"]["rms"]
    ax.axhline(rms, color=RED, lw=1.5, ls="--", zorder=4)
    ax.axhline(-rms, color=RED, lw=1.5, ls="--", zorder=4)
    ax.text(n - 1, rms * 1.1, f"+RMS={rms:.2f}px", color=RED,
            ha="right", fontsize=9.5)
    ax.set_xlabel("帧编号")
    ax.set_ylabel("坐标偏差（像素）")
    ax.set_title("每帧求解后重新随机：零均值、lag-1≈0 的白噪声式持续抖动")
    ax.legend(frameon=False, fontsize=9.5, loc="upper right")
    fig.tight_layout(); fig.savefig(f"{OUT}/fig3_rerandomization.png",
                                    bbox_inches="tight")
    plt.close(fig)


if __name__ == "__main__":
    fig_linearity(); fig_left_right(); fig_rerand()
    print("saved:", sorted(f for f in os.listdir(OUT) if f.endswith(".png")))
