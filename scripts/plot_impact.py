#!/usr/bin/env python3
"""绘制受影响元素数 N 与安全区变化量 Δp 的关系曲线。

数据来自 `go run ./cmd/impact curve` 的同一套模型（internal/impact），
这里只负责可视化：实测数是阶梯函数，静态分析给出恒定上界。
"""
import subprocess
import sys
from pathlib import Path

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib import font_manager

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "artifacts" / "impact_curve.png"

BLUE = "#2a78d6"   # 实测受影响元素数（categorical slot 1）
ORANGE = "#eb6834"  # 静态依赖分析上界（categorical slot 2）
SURFACE = "#fcfcfb"
INK = "#0b0b0b"
MUTED = "#52514e"
GRID = "#e3e2dd"

# 中文字体。
font_path = Path.home() / ".local/share/fonts/NotoSansCJKsc-Regular.ttf"
if font_path.exists():
    font_manager.fontManager.addfont(str(font_path))
    plt.rcParams["font.family"] = "Noto Sans CJK SC"
plt.rcParams["axes.unicode_minus"] = False


def load_curve():
    out = subprocess.run(
        ["go", "run", "./cmd/impact", "curve"],
        cwd=ROOT, check=True, capture_output=True, text=True,
    ).stdout.splitlines()[1:]
    xs, measured, predicted = [], [], []
    for line in out:
        a, b, c = line.split(",")
        xs.append(float(a))
        measured.append(float(b))
        predicted.append(float(c))
    return xs, measured, predicted


def main():
    xs, measured, predicted = load_curve()

    fig, ax = plt.subplots(figsize=(9.2, 5.4), dpi=160)
    fig.patch.set_facecolor(SURFACE)
    ax.set_facecolor(SURFACE)

    # 实测：阶梯函数（post：阈值处跳变，与 1[Δp≥Δp*] 定义一致）。
    ax.step(xs, measured, where="post", color=BLUE, linewidth=2.2,
            label="实测受影响元素数 N(Δp)")
    # 静态上界：水平线。
    ax.plot(xs, predicted, color=ORANGE, linewidth=2.0, linestyle="--",
            label="静态依赖分析上界（恒为 11）")

    # 三个激活阈值的垂直参考线；标签交替放在两个高度避免互相碰撞。
    thresholds = [(1.5, "SidePanel 激活 1.5%", 12.25),
                  (2.5, "BannerAd 激活 2.5%", 12.25),
                  (3.0, "QuestTracker 激活 3.0%", 11.55)]
    for tx, label, ty in thresholds:
        ax.axvline(tx, color=MUTED, linewidth=1.0, linestyle=":", alpha=0.8)
        ax.annotate(label, xy=(tx, 11.15), xytext=(tx, ty),
                    ha="center", va="bottom", fontsize=8.5, color=MUTED,
                    arrowprops=dict(arrowstyle="-", color=MUTED, lw=0.8))

    # 四组对比的实测点（与报告表一致）。
    groups = [(1.0, 8), (2.0, 9), (3.0, 10), (5.0, 11)]
    label_offset = {1.0: (0.12, -0.55), 2.0: (0.12, -0.55),
                    3.0: (0.12, -0.55), 5.0: (-0.12, -0.75)}
    for gx, gy in groups:
        ax.plot(gx, gy, "o", color=BLUE, markersize=8,
                markeredgecolor=SURFACE, markeredgewidth=1.5, zorder=5)
        dx, dy = label_offset[gx]
        ha = "left" if dx > 0 else "right"
        ax.annotate(f"Δp={gx:g}%→{gy}", xy=(gx, gy),
                    xytext=(gx + dx, gy + dy), fontsize=9, color=INK, ha=ha)

    # 题目场景 5%→8% 的高亮。
    ax.plot(3.0, 10, "o", color=BLUE, markersize=13,
            fillstyle="none", markeredgewidth=1.6, zorder=6)

    ax.set_xlabel("安全区留白变化量 Δp（百分点，基线 5%）", fontsize=11, color=INK)
    ax.set_ylabel("受影响元素数（共 14 个 HUD 元素）", fontsize=11, color=INK)
    ax.set_title("受影响元素数与安全区变化量的关系：实测阶梯 vs 静态上界",
                 fontsize=13, color=INK, pad=12)
    ax.set_xlim(0, 5.2)
    ax.set_ylim(7.4, 12.9)
    ax.set_yticks(range(8, 12))
    ax.grid(True, color=GRID, linewidth=0.8)
    ax.set_axisbelow(True)
    for spine in ("top", "right"):
        ax.spines[spine].set_visible(False)
    for spine in ("left", "bottom"):
        ax.spines[spine].set_color(GRID)
    ax.tick_params(colors=MUTED, labelsize=9.5)
    leg = ax.legend(loc="lower right", frameon=False, fontsize=10)
    for text in leg.get_texts():
        text.set_color(INK)

    fig.tight_layout()
    fig.savefig(OUT, facecolor=SURFACE)
    print(f"written {OUT}")


if __name__ == "__main__":
    sys.exit(main())
