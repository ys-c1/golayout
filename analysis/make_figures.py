# -*- coding: utf-8 -*-
"""小地图地形缓存：四台机型的标记偏移图。

输出：
  figures/fig1_device_offset.png   四台机型的标记偏移（停住的标出缺失字段）
  figures/fig2_per_marker.png      八个标记逐个的偏移（两台停住的机型）
  figures/values.csv               全部数值结果

数值来自 `go run ./cmd/minimapbench -json`，脚本只做绘图。
参数（格宽 g=20 px/格、八个标记、拖动 120 px、60 帧）见 internal/minimap/scene.go。
"""
import csv
import json
import os
import subprocess

import matplotlib
matplotlib.use("Agg")
import matplotlib.font_manager as fm
import matplotlib.pyplot as plt
import numpy as np

# ---------- 全局样式 ----------
FONT_PATH = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"
fm.fontManager.addfont(FONT_PATH)
CJK = fm.FontProperties(fname=FONT_PATH)
plt.rcParams["font.family"] = CJK.get_name()
plt.rcParams["axes.unicode_minus"] = False
plt.rcParams["font.size"] = 11

# 参考调色板：蓝/橙为类别槽 1/2；其余为表面与文字 token。
BLUE, ORANGE = "#2a78d6", "#eb6834"
INK, MUTED, SURFACE, GRID = "#0b0b0b", "#52514e", "#fcfcfb", "#e3e1da"

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "figures")
ROOT = os.path.dirname(HERE)
os.makedirs(OUT, exist_ok=True)

# ---------- 取数 ----------
raw = subprocess.run(
    ["go", "run", "./cmd/minimapbench", "-json"],
    cwd=ROOT, capture_output=True, text=True, check=True,
).stdout
data = json.loads(raw)
rows = data["rows"]

with open(os.path.join(OUT, "values.csv"), "w", newline="", encoding="utf-8") as fh:
    w = csv.writer(fh)
    w.writerow(["device", "key_fields", "missing_fields", "terrain_refreshed",
                "marker_stuck", "predicted_px", "measured_px", "deviation_px",
                "offset_cells", "stuck_marker", "last_marker_update_frame",
                "fixed_offset_px", "fixed_marker_stuck"])
    for r in rows:
        w.writerow([r["device"], r["key_fields"], "|".join(r["missing_fields"]),
                    r["terrain_refreshed"], r["marker_stuck"], r["predicted_offset_px"],
                    r["measured_offset_px"], r["deviation_px"], r["offset_cells"],
                    r["stuck_marker"], r["last_marker_update_frame"],
                    r["fixed_offset_px"], r["fixed_marker_stuck"]])

names = [r["device"] for r in rows]
meas = np.array([r["measured_offset_px"] for r in rows])
pred = np.array([r["predicted_offset_px"] for r in rows])
stuck = [r["marker_stuck"] for r in rows]

# ============================================================
# 图 1：四台机型的标记偏移（横向条形，单一量值 → 单色；停住的直接标注缺失字段）
# ============================================================
fig, ax = plt.subplots(figsize=(9.4, 4.6), facecolor=SURFACE)
ax.set_facecolor(SURFACE)

y = np.arange(len(rows))
bars = ax.barh(y, meas, height=0.5, color=BLUE, zorder=3)

for i, r in enumerate(rows):
    label = f'{r["measured_offset_px"]:.1f} px（{r["offset_cells"]:.2f} 格）'
    if r["marker_stuck"]:
        miss = "、".join(r["missing_fields"])
        label += "\n停住：缺 " + miss
    else:
        label += "\n跟上：键里有位置字段"
    ax.text(meas[i] + 2.5, i, label, va="center", ha="left",
            color=INK, fontsize=10)

ax.set_yticks(y)
ax.set_yticklabels(names, color=INK)
ax.invert_yaxis()
ax.set_xlabel("八个标记的最大偏移（px，拖动 120 px 后的末帧）", color=MUTED)
ax.set_xlim(0, max(meas) * 2.35)
ax.grid(axis="x", color=GRID, linewidth=0.8, zorder=0)
for s in ("top", "right", "left"):
    ax.spines[s].set_visible(False)
ax.spines["bottom"].set_color(GRID)
ax.tick_params(colors=MUTED, length=0)
ax.set_title("地形已刷新时，标记停住的机型与偏移", loc="left",
             color=INK, fontsize=13, pad=14)
ax.text(0, 1.015, "满键 7 字段 = 地形 3 + 标记 4；缺失字段即停住原因",
        transform=ax.transAxes, color=MUTED, fontsize=9.5)
fig.tight_layout()
fig.savefig(os.path.join(OUT, "fig1_device_offset.png"), dpi=160, facecolor=SURFACE)
plt.close(fig)

# ============================================================
# 图 2：八个标记的量化偏差 = 实测偏移 - 连续量预测
# 共同的大偏移在八标记间相同，去掉后只剩各图标量化步长带来的差异。
# ============================================================
stuck_rows = [r for r in rows if r["marker_stuck"]]
fig, ax = plt.subplots(figsize=(9.4, 4.6), facecolor=SURFACE)
ax.set_facecolor(SURFACE)

x = np.arange(8)
width = 0.36
colors = [BLUE, ORANGE]
for j, r in enumerate(stuck_rows):
    dev = [v - r["predicted_offset_px"] for v in r["per_marker_px"]]
    ax.bar(x + (j - (len(stuck_rows) - 1) / 2) * (width + 0.02),
           dev, width=width, color=colors[j % 2],
           label=r["device"], zorder=3)

ax.axhline(0, color=MUTED, linewidth=0.8, zorder=4)
ax.set_xticks(x)
ax.set_xticklabels([f"#{i}" for i in range(8)], color=MUTED)
ax.set_ylabel("实测偏移 − 连续量预测（px）", color=MUTED)
ax.set_xlabel("八个标记（同一锚点，各自固定偏移与不同量化步长 q_i）", color=MUTED)
ax.grid(axis="y", color=GRID, linewidth=0.8, zorder=0)
for s in ("top", "right"):
    ax.spines[s].set_visible(False)
for s in ("left", "bottom"):
    ax.spines[s].set_color(GRID)
ax.tick_params(colors=MUTED, length=0)
ax.legend(frameon=False, loc="upper left", labelcolor=INK)
ax.set_ylim(-1.1, 3.6)
ax.set_title("停住的整层标记：共同偏移相同，剩下的差异只来自各图标量化步长",
             loc="left", color=INK, fontsize=13, pad=12)
fig.tight_layout()
fig.savefig(os.path.join(OUT, "fig2_per_marker.png"), dpi=160, facecolor=SURFACE)
plt.close(fig)

print("figures written to", OUT)
