#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""切分辨率时提示动画「卡在半途」：绘图脚本。

读 results/summary.json 与 expected_60fps.csv，输出两张图：
    fig1_jump_theory.png   理论跳变量曲线 + 四组测点（对照公式）
    fig2_four_groups.png  四组跳变次数与最大进度偏差 + 输入投递对比

配色使用 dataviz 参考调色板 light 模式前三个分类槽（蓝 #2a78d6 / 橙 #eb6834 /
青 #1baf7a），已用 validate_palette.js 校验通过（adjacent CVD ΔE 9.2，
normal 27.6）；青色在浅底对比度 2.74:1 < 3:1，按 relief 规则所有柱子都带
直接数值标签，并有配套 CSV 表可读原始数值。
"""

import csv
import json
import os

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib import font_manager

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "results")

CJK = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"
if os.path.exists(CJK):
    font_manager.fontManager.addfont(CJK)
    plt.rcParams["font.family"] = [font_manager.FontProperties(fname=CJK).get_name(), "DejaVu Sans"]
plt.rcParams["axes.unicode_minus"] = False

# dataviz 参考调色板（light）
BLUE = "#2a78d6"
ORANGE = "#eb6834"
AQUA = "#1baf7a"
INK = "#0b0b0b"
INK2 = "#52514e"
MUTED = "#8a8984"
GRID = "#e6e5e0"
SURFACE = "#fcfcfb"

def load():
    with open(os.path.join(OUT, "summary.json"), encoding="utf-8") as f:
        s = json.load(f)
    curve = []
    with open(os.path.join(OUT, "jump_curve.csv"), encoding="utf-8") as f:
        for r in csv.DictReader(f):
            curve.append({k: float(v) for k, v in r.items()})
    return s, curve


def style(ax):
    ax.set_facecolor(SURFACE)
    ax.grid(True, color=GRID, linewidth=0.8, linestyle="-", zorder=0)
    ax.set_axisbelow(True)
    for side in ("top", "right"):
        ax.spines[side].set_visible(False)
    for side in ("left", "bottom"):
        ax.spines[side].set_color(GRID)
    ax.tick_params(colors=INK2, labelsize=9)


def fig1(s, curve):
    fig, (axl, axr) = plt.subplots(1, 2, figsize=(10.6, 4.6), dpi=160,
                                   sharey=True)
    fig.patch.set_facecolor(SURFACE)
    for ax in (axl, axr):
        style(ax)

    events = s["events"]

    def draw(ax, d_old, d_new, color, label):
        pts = [(c["u"], c["delta_p"]) for c in curve
               if abs(c["d_old"] - d_old) < 1e-9 and abs(c["d_new"] - d_new) < 1e-9]
        ax.plot([p[0] for p in pts], [p[1] for p in pts], color=color,
                linewidth=2.0, zorder=3, solid_capstyle="round", label=label)
        ev = [e for e in events
              if abs(e["d_old"] - d_old) < 1e-9 and abs(e["d_new"] - d_new) < 1e-9]
        ax.scatter([e["u"] for e in ev], [e["dlt_actual"] for e in ev],
                   s=36, color=color, edgecolor=SURFACE, linewidth=1.2,
                   zorder=4, label=None)
        # 夹取点单独标出（实际进度停在 1）
        for e in ev:
            if e["clamped"]:
                ax.annotate("夹取到 1.0", xy=(e["u"], e["dlt_actual"]),
                            xytext=(e["u"] - 0.30, e["dlt_actual"] - 0.045),
                            color=INK2, fontsize=8.2,
                            arrowprops=dict(arrowstyle="-", color=MUTED, lw=0.8))

    draw(axl, 0.30, 0.45, BLUE, "提示_进入  D: 0.30→0.45s")
    draw(axl, 0.80, 1.00, ORANGE, "高光_呼吸  D: 0.80→1.00s")
    draw(axr, 0.45, 0.30, BLUE, "提示_进入  D: 0.45→0.30s")
    draw(axr, 1.00, 0.80, ORANGE, "高光_呼吸  D: 1.00→0.80s")

    for ax, title in ((axl, "A. 低→高分辨率：时长拉长，进度回跳"),
                      (axr, "B. 高→低分辨率：时长缩短，进度前跳")):
        ax.axhline(0, color=INK2, linewidth=0.8, zorder=2)
        ax.set_xlim(0, 1)
        ax.set_xlabel("切换时的已播比例 u", color=INK, fontsize=10)
        ax.set_title(title, color=INK, fontsize=11, loc="left")
        leg = ax.legend(frameon=False, fontsize=8.4, loc="upper left")
        for t in leg.get_texts():
            t.set_color(INK2)
    axl.set_ylabel("进度跳变量 Δp（新进度 − 旧进度）", color=INK, fontsize=10)
    axl.set_ylim(-0.33, 0.40)
    # 时长不变的组 B/D 的 16 个测点：全部落在 Δp=0 的轴上（两档时长相等，
    # 与面板方向无关）。用绿色实心点标出。
    for gid in ("B", "D"):
        for ax in (axl, axr):
            ev = [e for e in events if e["group"] == gid]
            ax.scatter([e["u"] for e in ev], [e["dlt_actual"] for e in ev],
                       s=26, color=AQUA, edgecolor=SURFACE, linewidth=1.0,
                       zorder=5)
    axl.annotate("绿点 = 组 B/D，两档时长相等、Δp≡0",
                 xy=(0.62, 0.0), xytext=(0.38, 0.055), color=INK2,
                 fontsize=8.2,
                 arrowprops=dict(arrowstyle="-", color=MUTED, lw=0.8))
    fig.suptitle("Δp = u·(D_old−D_new)/D_new：四组测点全部落在直线上",
                 color=INK, fontsize=12, x=0.02, ha="left", y=0.99)
    fig.tight_layout(rect=(0, 0, 1, 0.95))
    fig.savefig(os.path.join(OUT, "fig1_jump_theory.png"), facecolor=SURFACE)
    plt.close(fig)


def fig2(s):
    rows = s["four_groups"]
    replay = [r for r in s["replay"] if r["needs_replay"]]
    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(10.4, 4.6), dpi=160,
                                   gridspec_kw={"width_ratios": [1.35, 1.0]})
    fig.patch.set_facecolor(SURFACE)
    style(ax1)
    style(ax2)

    names = [f"{r['group']}\n{r['anim']}" for r in rows]
    # 左：每组 8 次切换中有几次可见跳变 + 最大进度偏差标注
    colors = [BLUE if r["duration_changes"] else MUTED for r in rows]
    vals = [r["n_jump"] for r in rows]
    bars = ax1.bar(names, vals, color=colors, width=0.56, zorder=3)
    for b, r in zip(bars, rows):
        y = b.get_height()
        cx = b.get_x() + b.get_width() / 2
        if y > 0:
            ax1.text(cx, y + 0.15,
                     f"{r['n_jump']}/{r['n_events']}", ha="center", va="bottom",
                     color=INK, fontsize=9)
            ax1.text(cx, y + 0.85, f"最大 |Δp|={r['max_abs_dlt']:.3f}",
                     ha="center", va="bottom", color=INK2, fontsize=8.4)
        else:
            ax1.text(b.get_x() + b.get_width() / 2, 0.25,
                     "0/8\nΔp≡0", ha="center", va="bottom", color=INK2,
                     fontsize=8.6)
    ax1.set_ylim(0, 10.8)
    ax1.set_ylabel("可见跳变次数（共 8 次切换）", color=INK, fontsize=10)
    ax1.set_title("A. 跳变只发生在时长随分辨率变化的动画", color=INK,
                  fontsize=11, loc="left", pad=22)
    ax1.text(0.0, 1.02, "蓝 = 时长变化；灰 = 时长不变", transform=ax1.transAxes,
             color=INK2, fontsize=8.6)

    # 右：重放窗口内的输入投递（三策略，两组）
    labels, gated, passed, aligned = [], [], [], []
    for gid in ("A", "C"):
        sub = {r["policy"]: r for r in replay if r["group"] == gid}
        labels.append(f"组 {gid} {sub['gated']['anim']}\n重放窗口 {sub['gated']['window_frames']} 帧")
        gated.append(sub["gated"]["swallowed_tap"])
        passed.append(sub["pass"]["duplicated_tap"])
        aligned.append(sub["aligned"]["swallowed_tap"] + sub["aligned"]["duplicated_tap"])
    x0 = list(range(len(labels)))
    w = 0.26
    gap = 0.01
    b1 = ax2.bar([x - w - gap for x in x0], gated, width=w, color=BLUE,
                 zorder=3, label="门控重放：吞掉按键帧")
    b2 = ax2.bar(x0, passed, width=w, color=ORANGE, zorder=3,
                 label="直通重放：重复消费输入帧")
    b3 = ax2.bar([x + w + gap for x in x0], aligned, width=w, color=AQUA,
                 zorder=3, label="对齐重放：异常帧数")
    for bars in (b1, b2, b3):
        for b in bars:
            v = b.get_height()
            ax2.text(b.get_x() + b.get_width() / 2, v + 0.15,
                     f"{int(round(v))}", ha="center", va="bottom",
                     color=INK, fontsize=8.6)
    ax2.set_xticks(x0)
    ax2.set_xticklabels(labels, fontsize=9, color=INK)
    ax2.set_ylabel("异常输入帧数（60fps，点按 8 帧）", color=INK, fontsize=10)
    ax2.set_ylim(0, 13.0)
    ax2.set_title("B. 重放只有与输入状态对齐才不吞不重", color=INK,
                  fontsize=11, loc="left", pad=22)
    leg = ax2.legend(frameon=False, fontsize=8.2, loc="upper right")
    for t in leg.get_texts():
        t.set_color(INK2)
    fig.tight_layout()
    fig.savefig(os.path.join(OUT, "fig2_four_groups.png"), facecolor=SURFACE)
    plt.close(fig)


def main():
    s, curve = load()
    fig1(s, curve)
    fig2(s)
    print("写入 results/fig1_jump_theory.png、results/fig2_four_groups.png")


if __name__ == "__main__":
    main()
