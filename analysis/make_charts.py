#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
由 results/ 下的仿真数据出图。运行：python3 -I make_charts.py
配色经 dataviz validate_palette 校验通过（蓝 #2a78d6 / 橙 #eb6834）。
"""
import csv
import json
import os

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib import font_manager
from matplotlib.patches import Rectangle

HERE = os.path.dirname(os.path.abspath(__file__))
RES = os.path.join(HERE, "results")

# ---- 字体 ----
FONT_PATH = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"
font_manager.fontManager.addfont(FONT_PATH)
plt.rcParams["font.family"] = "Noto Sans CJK SC"
plt.rcParams["axes.unicode_minus"] = False

# ---- 设计令牌（dataviz 参考调色板，light） ----
SURFACE = "#fcfcfb"
INK = "#0b0b0b"
INK2 = "#52514e"
MUTED = "#898781"
GRID = "#e1e0d9"
BLUE = "#2a78d6"
ORANGE = "#eb6834"
plt.rcParams.update({
    "figure.facecolor": SURFACE, "axes.facecolor": SURFACE,
    "savefig.facecolor": SURFACE,
    "text.color": INK, "axes.labelcolor": INK2,
    "xtick.color": INK2, "ytick.color": INK2,
    "axes.edgecolor": "#c3c2b7",
    "font.size": 11, "axes.titlesize": 13,
})


def style_ax(ax):
    ax.grid(True, color=GRID, linewidth=0.8, zorder=0)
    for s in ("top", "right"):
        ax.spines[s].set_visible(False)
    ax.tick_params(length=0)


def load_csv(name):
    with open(os.path.join(RES, name), encoding="utf-8") as f:
        return list(csv.DictReader(f))


# ============ 图 1：吸附域重叠与有效捕获边界 ============
def fig_domains():
    g = 48.0
    fig, axes = plt.subplots(2, 1, figsize=(9, 4.6), sharex=True)
    for ax, (r, tag) in zip(axes, ((24.0, "r = 24px = g/2（无重叠，安全）"),
                                   (30.0, "r = 30px > g/2（重叠 12px，抢占）"))):
        # 格点 0、1 的吸附域
        for k, x0 in enumerate((0.0, g)):
            ax.add_patch(Rectangle((x0 - r, 0.18), 2 * r, 0.28,
                                   facecolor=BLUE if k == 0 else ORANGE,
                                   alpha=0.25, zorder=2))
            ax.plot([x0, x0], [0.12, 0.52], color=INK, lw=1.2, zorder=3)
            ax.text(x0, 0.56, f"格点 {k}", ha="center", color=INK, fontsize=10)
        # 格点中心标记
        ax.scatter([0, g], [0.32, 0.32], color=INK, s=18, zorder=4)
        # 中点与有效边界
        ax.axvline(g / 2, color=MUTED, ls="--", lw=1.4, zorder=1)
        if r <= g / 2:
            ax.text(g / 2, 0.86, "格子中点 g/2=24\n（两吸附域恰在此相接）",
                    ha="center", color=MUTED, fontsize=9.5)
        else:
            ax.text(g / 2, 0.64, "格子中点 g/2=24", ha="center",
                    color=MUTED, fontsize=9.5)
        if r > g / 2:
            ax.axvline(r, color=ORANGE, ls="-", lw=1.8, zorder=1)
            ax.text(r, 0.88, f"有效捕获边界={r:g}（偏离中点 {r-g/2:g}px）",
                    ha="center", color=ORANGE, fontsize=9.5)
            # 重叠区
            ax.add_patch(Rectangle((g - r, 0.0), 2 * r - g, 0.12,
                                   facecolor=ORANGE, alpha=0.55, zorder=2))
            ax.text(g / 2, 0.06, "重叠区：首匹配永远判给格点 0",
                    ha="center", va="center", color=INK, fontsize=9,
                    bbox=dict(facecolor=SURFACE, edgecolor=ORANGE,
                              lw=0.8, pad=2.5), zorder=5)
        ax.set_xlim(-38, 86)
        ax.set_ylim(-0.06, 0.98)
        ax.set_yticks([])
        ax.set_title(tag, loc="left", color=INK)
        for s in ("top", "right", "left"):
            ax.spines[s].set_visible(False)
        ax.tick_params(length=0)
    axes[-1].set_xlabel("指针位置 p（px，g=48px）")
    fig.tight_layout()
    fig.savefig(os.path.join(RES, "fig1_domains.png"), dpi=160)
    plt.close(fig)


# ============ 图 2：极限环轨迹对照 ============
def fig_limit_cycle():
    rows = load_csv("limit_cycle.csv")
    fig, axes = plt.subplots(2, 1, figsize=(9, 5.2), sharex=True)
    for ax, tag, title in zip(
            axes, ("r30_overlap", "r24_half"),
            ("r=30px（r/g=0.625）：指针微抖 ±2.5px，面板反向切换 12 次",
             "r=24px=g/2：同一指针轨迹，面板零切换、与最近邻零分歧")):
        sub = [r for r in rows if r["case"] == tag]
        t = [int(r["frame"]) for r in sub]
        p = [float(r["pointer"]) for r in sub]
        panel = [float(r["panel"]) if r["panel"] != "" else None for r in sub]
        ax.plot(t, p, color=MUTED, lw=1.6, label="指针位置（输入）", zorder=3)
        ax.step(t, panel, where="mid", color=ORANGE if tag == "r30_overlap"
                else BLUE, lw=2, label="面板落点（输出，跳变 48px/次）", zorder=2)
        ax.axhline(24, color=INK2, ls=":", lw=1.2)
        ax.text(0.2, 25.2, "格子中点 24", color=INK2, fontsize=9)
        style_ax(ax)
        ax.set_ylim(-8, 60)
        ax.set_title(title, loc="left", fontsize=11.5)
        ax.legend(loc="upper right", frameon=False, fontsize=9.5)
        ax.set_ylabel("位置 px")
    axes[-1].set_xlabel("帧")
    fig.tight_layout()
    fig.savefig(os.path.join(RES, "fig2_limit_cycle.png"), dpi=160)
    plt.close(fig)


# ============ 图 3：四组格子宽的失败次数（程序口径 vs 录屏口径） ============
def fig_four_groups():
    rows = load_csv("four_groups.csv")
    labels = [f"{r['group']}\ng={r['g']}px\nr/g={r['r_over_g']}" for r in rows]
    sim = [int(r["sim_fail"]) for r in rows]
    vid = [int(r["video_fail"]) for r in rows]
    dev = [int(r["deviation"]) for r in rows]
    x = range(len(rows))
    w = 0.36
    fig, ax = plt.subplots(figsize=(9, 4.8))
    b1 = ax.bar([i - w / 2 for i in x], sim, width=w, color=BLUE,
                label="程序口径失败（脱手格点≠意图格点）", zorder=3)
    b2 = ax.bar([i + w / 2 for i in x], vid, width=w, color=ORANGE,
                label="录屏复核失败（含反向抢跳≥2次）", zorder=3)
    for bars, vals in ((b1, sim), (b2, vid)):
        for bar, v in zip(bars, vals):
            ax.text(bar.get_x() + bar.get_width() / 2, v + 0.4,
                    str(v), ha="center", color=INK, fontsize=10)
    # 偏差标注（失败超两次的组必须写出偏差）
    for i, d in enumerate(dev):
        if vid[i] > 2:
            ax.annotate(f"偏差 +{d}", xy=(i + w / 2, vid[i]),
                        xytext=(i + 0.95, vid[i] + 3.2),
                        color=ORANGE, fontsize=10,
                        arrowprops=dict(arrowstyle="->", color=ORANGE, lw=1.2))
    ax.axhline(2, color=MUTED, ls="--", lw=1.2)
    ax.text(3.45, 2.25, "2 次阈值线", color=MUTED, fontsize=9, ha="right")
    ax.set_xticks(list(x))
    ax.set_xticklabels(labels)
    ax.set_ylabel("失败次数（每组 30 次拖拽）")
    ax.set_ylim(0, 22)
    ax.set_title("固定 r=30px：格子越窄，r/g 越大，抢占失败越多",
                 loc="left")
    ax.legend(loc="upper right", frameon=False, fontsize=9.5)
    style_ax(ax)
    fig.tight_layout()
    fig.savefig(os.path.join(RES, "fig3_four_groups.png"), dpi=160)
    plt.close(fig)


# ============ 图 4：半径扫描 U 形曲线与可用区间 ============
def fig_sweep():
    rows = load_csv("radius_sweep.csv")
    ratio = [float(r["r_over_g"]) for r in rows]
    rpx = [float(r["r_px"]) for r in rows]
    vid = [int(r["video_fail"]) for r in rows]
    simf = [int(r["sim_fail"]) for r in rows]
    fig, ax = plt.subplots(figsize=(9, 4.8))
    # 安全窗 0.40–0.50
    ax.axvspan(0.40, 0.50, color=BLUE, alpha=0.10, zorder=1)
    ax.annotate("零失败安全窗\n0.40g ≤ r ≤ 0.50g",
                xy=(0.45, 0.6), xycoords=("data", "axes fraction"),
                ha="center", color=BLUE, fontsize=9.5,
                bbox=dict(facecolor=SURFACE, edgecolor=BLUE, lw=0.8,
                          pad=2.5))
    ax.axvline(0.5, color=ORANGE, lw=1.8, ls="-", zorder=2)
    ax.annotate("上界 r=g/2：再大即吸附域重叠",
                xy=(0.5, 2.1), xytext=(0.60, 10.6),
                color=ORANGE, fontsize=9.5, ha="left",
                arrowprops=dict(arrowstyle="->", color=ORANGE, lw=1.2))
    ax.axvline(8.0 / 48.0, color=MUTED, lw=1.6, ls="--", zorder=2)
    ax.annotate("下界 r≥D_op=8px（g=48 时≈0.17g）",
                xy=(8.0 / 48.0, 9.2), xytext=(0.005, 10.6),
                color=INK2, fontsize=9.5, ha="left",
                arrowprops=dict(arrowstyle="->", color=MUTED, lw=1.2))
    ax.plot(ratio, vid, "-o", color=ORANGE, lw=2, ms=7,
            label="录屏复核失败次数", zorder=4)
    ax.plot(ratio, simf, "-s", color=BLUE, lw=2, ms=6,
            label="程序口径失败次数", zorder=4)
    for x_, y_ in zip(ratio, vid):
        ax.text(x_, y_ + 0.5, str(y_), ha="center", color=INK, fontsize=9)
    ax.set_xlabel("吸附半径比 r/g（g=48px，括号内为像素值）")
    ax.set_ylabel("失败次数（30 次拖拽）")
    ax.set_xticks(ratio)
    ax.set_xticklabels([f"{rv:g}（{px:g}px）" for rv, px in zip(ratio, rpx)],
                       fontsize=9, rotation=35, ha="right")
    ax.set_ylim(0, 18)
    ax.set_title("吸附半径可用区间：下界由最小可操作位移决定，上界=半个格子",
                 loc="left")
    ax.legend(loc="upper left", frameon=True, framealpha=0.92,
              edgecolor="#e1e0d9", fontsize=9.5,
              bbox_to_anchor=(0.27, 0.995))
    style_ax(ax)
    fig.tight_layout()
    fig.savefig(os.path.join(RES, "fig4_sweep.png"), dpi=160)
    plt.close(fig)


if __name__ == "__main__":
    fig_domains()
    fig_limit_cycle()
    fig_four_groups()
    fig_sweep()
    print("图表已写入", RES)
