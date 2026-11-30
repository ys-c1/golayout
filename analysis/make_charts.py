#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""绘制三张分析图: U 形最优比 / 零重叠安全区 / 重叠帧热图。"""
import json
import os

import matplotlib
matplotlib.use("Agg")
import matplotlib.font_manager as fm
import matplotlib.pyplot as plt
import numpy as np
from matplotlib.patches import Rectangle

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(os.path.dirname(HERE), "artifacts")
RES = json.load(open(os.path.join(OUT, "results.json"), encoding="utf-8"))

# 中文字体
FONT_PATH = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"
fm.fontManager.addfont(FONT_PATH)
plt.rcParams.update({
    "font.family": "Noto Sans CJK SC",
    "font.size": 11,
    "axes.edgecolor": "#c9c8c2",
    "axes.labelcolor": "#52514e",
    "text.color": "#0b0b0b",
    "xtick.color": "#52514e",
    "ytick.color": "#52514e",
    "axes.grid": True,
    "grid.color": "#e8e7e2",
    "grid.linewidth": 0.8,
    "axes.spines.top": False,
    "axes.spines.right": False,
    "figure.dpi": 140,
})

BLUE, ORANGE, AQUA, VIOLET = "#2a78d6", "#eb6834", "#1baf7a", "#6250d6"
RATE_COLORS = {30: BLUE, 60: ORANGE, 90: AQUA, 120: VIOLET}
INK, MUTED = "#0b0b0b", "#52514e"

# ---------------------------------------------------------------
# 图 1: U 形代价曲线(连续 + 四帧率量化)
# ---------------------------------------------------------------
fig, ax = plt.subplots(figsize=(9, 5.2))
cont = np.array(RES["continuous_curve"])
ax.plot(cont[:, 0], cont[:, 1], color=INK, lw=2.2,
        label="连续时间代价 C(r)", zorder=5)
r_star = RES["r_star_continuous"]
r_star_cost = min(c for _, c in RES["continuous_curve"])
ax.axvline(r_star, color=MUTED, lw=1.2, ls="--", zorder=1)
ax.annotate(f"连续最优 r*={r_star:g}", xy=(r_star, r_star_cost),
            xytext=(r_star + 0.62, r_star_cost + 0.42), color=MUTED,
            arrowprops=dict(arrowstyle="->", color=MUTED, lw=1))

# 量化曲线点由主脚本导出至 quant_curves.json, 保持单一数据源
qc_path = os.path.join(OUT, "quant_curves.json")
qcurves = json.load(open(qc_path, encoding="utf-8"))
# 离散最优点的文字错位表, 避免标注重叠
LABEL_OFFSET = {
    30: (0.16, -0.24),
    60: (-0.62, -0.10),
    90: (0.16, 0.30),
    120: (-0.66, 0.26),
}
for qc in qcurves:
    rate = qc["rate"]
    pts = np.array(qc["points"])
    ax.plot(pts[:, 0], pts[:, 1], color=RATE_COLORS[rate], lw=1.6,
            alpha=0.85, label=f"帧量化 {rate} fps")
    m = next(m for m in RES["quantized_minima"] if m["rate"] == rate)
    ax.scatter([m["r_star"]], [m["cost"]], s=60, color=RATE_COLORS[rate],
               edgecolor="white", linewidth=1.4, zorder=6)
    dx, dy = LABEL_OFFSET[rate]
    ax.annotate(f"{rate}fps: r*={m['r_star']:.2f}",
                xy=(m["r_star"], m["cost"]),
                xytext=(m["r_star"] + dx, m["cost"] + dy),
                color=RATE_COLORS[rate], fontsize=9.5)

ax.set_xlabel("时长比 r = B / F（闪烁时长 / 点击反馈时长）")
ax.set_ylabel("归一化代价 C(r)（越低越好）")
ax.set_title("最优比存在性：比值过大或过小，代价都上升（U 形）", fontsize=13, color=INK)
ax.legend(frameon=False, fontsize=9.5, loc="upper center")
ax.set_xlim(0.25, 4)
fig.tight_layout()
fig.savefig(os.path.join(OUT, "u_curve.png"), bbox_inches="tight")
plt.close(fig)

# ---------------------------------------------------------------
# 图 2: 零重叠安全区随帧率收窄
# ---------------------------------------------------------------
fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(11.5, 5.0),
                               gridspec_kw={"width_ratios": [1.25, 1]})
rates = RES["constants"]["RATES"]
hmap = {f: RES["safe_region"][str(f)] for f in rates}

# 安全区轮廓(毫秒时间域): 帧格映射为 ms 矩形并集, 逐档嵌套收缩
rate_names = {30: "30 fps", 60: "60 fps", 90: "90 fps", 120: "120 fps"}
# 坐标范围按 30fps 最大帧格确定
h30 = hmap[30]["h_ms"]
xmax_ms = max(nf for _, nf in hmap[30]["cells"]) * h30 + h30
ymax_ms = max(nb for nb, _ in hmap[30]["cells"]) * h30 + h30
for f in rates:
    v = hmap[f]
    h = v["h_ms"]
    cellset = set(map(tuple, v["cells"]))
    edges = []
    for (nb, nf) in cellset:
        x0f, x1f = (nf - 1) * h, nf * h
        y0f, y1f = (nb - 1) * h, nb * h
        for (x0, y0, x1, y1, nx, ny) in [
            (x0f, y0f, x1f, y0f, 0, -1),
            (x0f, y1f, x1f, y1f, 0, +1),
            (x0f, y0f, x0f, y1f, -1, 0),
            (x1f, y0f, x1f, y1f, +1, 0),
        ]:
            if (nb + ny, nf + nx) not in cellset:
                edges.append((x0, y0, x1, y1))
    for (x0, y0, x1, y1) in edges:
        ax1.plot([x0, x1], [y0, y1], color=RATE_COLORS[f],
                 lw=2.0, alpha=0.95, solid_capstyle="butt")
    ax1.plot([], [], color=RATE_COLORS[f], lw=2.4,
             label=f"{rate_names[f]}（{v['cell_count']} 格 / {v['area_ms2']:,.0f} ms²）")
ax1.set_xlim(0, xmax_ms)
ax1.set_ylim(0, ymax_ms)
ax1.set_xlabel("点击反馈时长 F（ms，帧格上取整）")
ax1.set_ylabel("闪烁时长 B（ms，帧格上取整）")
ax1.set_title("零重叠时长搭配区间（ms 域轮廓逐档向内收缩）",
              fontsize=12.5)
ax1.legend(frameon=False, fontsize=9.0, loc="upper right")

areas = [hmap[f]["area_ms2"] for f in rates]
bars = ax2.bar([str(f) for f in rates], areas,
               color=[RATE_COLORS[f] for f in rates], width=0.62,
               edgecolor="white", linewidth=1.5)
for b, a in zip(bars, areas):
    ax2.text(b.get_x() + b.get_width() / 2, a + 180, f"{a:,.0f}",
             ha="center", fontsize=10, color=INK)
ax2.set_xlabel("帧率（fps）")
ax2.set_ylabel("安全区面积（ms²）")
ax2.set_title("安全区面积随帧率上升单调收窄", fontsize=12.5)
ax2.set_ylim(0, max(areas) * 1.16)
fig.tight_layout()
fig.savefig(os.path.join(OUT, "safe_region.png"), bbox_inches="tight")
plt.close(fig)

# ---------------------------------------------------------------
# 图 3: 重叠帧热图(帧率 × 配置)
# ---------------------------------------------------------------
configs = []
for m in RES["matrix"]:
    if m["config"] not in configs:
        configs.append(m["config"])
RATIO_LABEL = {"r=0.333333": "r=1/3", "r=0.5": "r=1/2", "r=0.75": "r=3/4",
               "r=1": "r=1", "r=1.5": "r=3/2", "r=2": "r=2", "r=3": "r=3"}
config_labels = [RATIO_LABEL.get(c, c) for c in configs]
mat = np.full((len(rates), len(configs)), np.nan)
dev = np.full_like(mat, np.nan)
for m in RES["matrix"]:
    i = rates.index(m["rate"])
    j = configs.index(m["config"])
    mat[i, j] = m["model_max_overlap_frames"]
    dev[i, j] = m["frame_bias_mean"]

fig, (ax1, ax2) = plt.subplots(2, 1, figsize=(11, 6.8), sharex=True)
im1 = ax1.imshow(mat, cmap="Oranges", aspect="auto", vmin=0)
ax1.set_yticks(range(len(rates)), [f"{f} fps" for f in rates])
ax1.set_title("模型最大重叠帧数（帧量化后）", fontsize=12.5, loc="left")
for i in range(len(rates)):
    for j in range(len(configs)):
        v = mat[i, j]
        ax1.text(j, i, f"{int(v)}", ha="center", va="center",
                 color="white" if v > mat.max() * 0.55 else INK, fontsize=10)
cb1 = fig.colorbar(im1, ax=ax1, fraction=0.035, pad=0.02)
cb1.set_label("重叠帧", color=MUTED)

im2 = ax2.imshow(dev, cmap="RdBu_r", aspect="auto",
                 vmin=-np.abs(dev).max(), vmax=np.abs(dev).max())
ax2.set_yticks(range(len(rates)), [f"{f} fps" for f in rates])
ax2.set_xticks(range(len(configs)), config_labels, rotation=20, ha="right", fontsize=9.5)
ax2.set_title("录屏统计的帧数偏差均值（测量值 − 模型值，帧）", fontsize=12.5, loc="left")
for i in range(len(rates)):
    for j in range(len(configs)):
        ax2.text(j, i, f"{dev[i, j]:+.2f}", ha="center", va="center",
                 color=INK, fontsize=9)
cb2 = fig.colorbar(im2, ax=ax2, fraction=0.035, pad=0.02)
cb2.set_label("帧偏差", color=MUTED)
fig.tight_layout()
fig.savefig(os.path.join(OUT, "overlap_heatmap.png"), bbox_inches="tight")
plt.close(fig)

print("图表已生成:", [f for f in os.listdir(OUT) if f.endswith(".png")])
