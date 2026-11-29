# -*- coding: utf-8 -*-
"""
渲染可容许带 / 等密度曲线 / 实测点图 -> artifacts/spacing_band.png
数据来自 artifacts/spacing_data.json（由 spacing_band.py 生成）。
运行：python3 -I analysis/render_chart.py
"""
import json
import os
import site

# -I 隔离模式不含用户 site-packages；显式加入受信任目录（cwd 注入仍被屏蔽）
import sys
import site

_USER_SITE = site.getusersitepackages()
if _USER_SITE not in sys.path:
    sys.path.append(_USER_SITE)

import matplotlib

matplotlib.use("Agg")
import matplotlib.font_manager as fm
import matplotlib.pyplot as plt
import numpy as np
from matplotlib.patches import Patch
from matplotlib.lines import Line2D

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.join(HERE, os.pardir)
DATA = os.path.join(ROOT, "artifacts", "spacing_data.json")
OUT = os.path.join(ROOT, "artifacts", "spacing_band.png")

# ---- 已通过 validate_palette 的色板（light 面）----
SURFACE = "#fcfcfb"
GRID = "#e1e0d9"
AXIS = "#c3c2b7"
INK = "#0b0b0b"
INK_2 = "#52514e"
MUTED = "#898781"
BLUE = "#2a78d6"     # 下界（粘连阈值）
ORANGE = "#eb6834"   # 上界（浪费阈值）
AQUA = "#1baf7a"     # 等密度曲线
RED = "#d03b3b"      # 状态色：越界（带形状+文字次级编码）
BAND_FILL = "#cde2fb"  # 蓝色阶 100

FONT_PATH = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"
fm.fontManager.addfont(FONT_PATH)
font_name = fm.FontProperties(fname=FONT_PATH).get_name()
plt.rcParams["font.family"] = font_name
plt.rcParams["axes.unicode_minus"] = False

with open(DATA, encoding="utf-8") as f:
    d = json.load(f)

r = d["params"]["r_px"]
alpha = d["params"]["alpha"]
Wb = d["params"]["W_break"]
k = d["slope_interval"]["k_pick"]
rows = d["measured"]

fig, ax = plt.subplots(figsize=(10.5, 6.4), dpi=150)
fig.patch.set_facecolor(SURFACE)
ax.set_facecolor(SURFACE)

# 绘图域：从断点左侧一点到 2700，覆盖全部实测点
W = np.linspace(200, 2700, 500)
g_lo = np.full_like(W, r)
g_hi = alpha * W
g_curve = k * W

# 可容许带（W >= W* 处填充）
Wf = np.linspace(Wb, 2700, 300)
ax.fill_between(Wf, r, alpha * Wf, color=BAND_FILL, alpha=0.55, zorder=1,
                label="可容许带 r ≤ g ≤ 0.03W")

# 两条判据边界
ax.plot(W, g_lo, color=BLUE, lw=2, zorder=3, label="粘连判据下界 g = r = 8 px")
ax.plot(W, g_hi, color=ORANGE, lw=2, zorder=3, label="浪费判据上界 g = 0.03W")

# 等视觉密度曲线
ax.plot(W, g_curve, color=AQUA, lw=2, ls="--", zorder=4,
        label=f"等视觉密度曲线 g = kW，k = {k:g}（1.80% 屏宽）")

# 断点
ax.plot([Wb], [r], marker="o", ms=8, color=INK_2, zorder=5)
ax.annotate(f"断点 W* ≈ {Wb:.1f} px\n带宽 = 0（最窄）",
            xy=(Wb, r), xytext=(330, 26),
            fontsize=9, color=INK_2,
            arrowprops=dict(arrowstyle="->", color=MUTED, lw=1))

# 实测点：带内圆、带外菱形（次级编码，不依赖红色）
label_offsets = {
    1366.0: (-120, -13),   # 点下方，配合扩大后的下边距
    1600.0: (25, 14),
    1920.0: (-165, 12),
    2560.0: (-105, 12),
}
for row in rows:
    Wm, gm, dev = row["W"], row["g_meas"], row["deviation_px"]
    out_of_band = dev > 0
    if out_of_band:
        ax.scatter([Wm], [gm], marker="D", s=90, color=RED,
                   edgecolor="white", linewidth=1.5, zorder=6)
        if gm < r:
            # 下界外：偏差标注放左上，避免压 x 轴
            ax.annotate(f"偏差 {dev:g} px",
                        xy=(Wm, gm), xytext=(Wm - 210, gm + 10),
                        fontsize=9.5, color=RED,
                        arrowprops=dict(arrowstyle="->", color=RED, lw=1.2))
        else:
            ax.annotate(f"偏差 {dev:g} px",
                        xy=(Wm, gm), xytext=(Wm + 45, gm + 11),
                        fontsize=9.5, color=RED,
                        arrowprops=dict(arrowstyle="->", color=RED, lw=1.2))
    else:
        ax.scatter([Wm], [gm], marker="o", s=80, color=INK,
                   edgecolor="white", linewidth=1.5, zorder=6)
    dx, dy = label_offsets[Wm]
    ax.annotate(f"W={Wm:g} g={gm:g}", xy=(Wm, gm),
                xytext=(Wm + dx, gm + dy), fontsize=8.5, color=MUTED)

# 端点直接标注（边界线名称）
ax.text(2680, r + 1.2, "g = r = 8（粘连下界）", color=BLUE,
        fontsize=9.5, ha="right", va="bottom")
ax.text(2680, alpha * 2700 + 1.5, "g = 0.03W（浪费上界）", color=ORANGE,
        fontsize=9.5, ha="right", va="bottom")
ax.text(2150, k * 2150 - 3.2, "g = 0.018W（等密度）", color=AQUA,
        fontsize=9.5, ha="left", va="top")

# 轴与网格
ax.set_xlim(200, 2700)
ax.set_ylim(-8, 90)
ax.set_xlabel("屏宽 W（px）", fontsize=11, color=INK)
ax.set_ylabel("血条—技能图标间距 g（px）", fontsize=11, color=INK)
ax.set_title("血条与技能图标间距的可容许带与等视觉密度曲线（r = 8 px，α = 3%）",
             fontsize=13, color=INK, pad=12)
ax.grid(True, color=GRID, lw=0.8, zorder=0)
for spine in ax.spines.values():
    spine.set_color(AXIS)
ax.tick_params(colors=INK_2, labelsize=9.5)

# 图例：越界状态单独列
handles, labels = ax.get_legend_handles_labels()
handles += [
    Line2D([0], [0], marker="D", color="none", markerfacecolor=RED,
           markersize=9, markeredgecolor="white", label="实测·带外（偏差已标注）"),
    Line2D([0], [0], marker="o", color="none", markerfacecolor=INK,
           markersize=9, markeredgecolor="white", label="实测·带内"),
]
leg = ax.legend(handles=handles, loc="upper left", fontsize=9, frameon=True,
                framealpha=0.95, edgecolor=AXIS, facecolor=SURFACE)
for t in leg.get_texts():
    t.set_color(INK_2)

fig.tight_layout()
fig.savefig(OUT, facecolor=SURFACE, bbox_inches="tight")
print(f"写出 {os.path.normpath(OUT)}")
