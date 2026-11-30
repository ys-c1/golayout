#!/usr/bin/env python3
"""根据 results.json 画四组的 粘连对数-间距 曲线。"""
import json
import os

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib import font_manager

font_manager.fontManager.addfont(
    os.path.expanduser("~/.local/share/fonts/NotoSansCJKsc-Regular.ttf"))
plt.rcParams["font.family"] = "Noto Sans CJK SC"

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "out")
with open(os.path.join(OUT, "results.json")) as f:
    report = json.load(f)

fig, ax = plt.subplots(figsize=(8, 4.5))
for key, r in report.items():
    xs = [g for g, _ in r["sweep"]]
    ys = [n for _, n in r["sweep"]]
    t, s = r["stroke_px"], r["font_size"]
    ax.step(xs, ys, where="post", label=f"t={t}px, 字号{s} (2t={2*t})")
    ax.axvline(2 * t, ls=":", alpha=0.35)
ax.set_xlabel("边到边间距 d (px)")
ax.set_ylabel("粘连对数（共 8 对）")
ax.set_title("粘连对数随间距的变化：临界点 = 2t，与字号无关")
ax.legend()
ax.set_yticks(range(0, 9))
ax.grid(alpha=0.3)
fig.tight_layout()
fig.savefig(os.path.join(OUT, "stuck_vs_gap.png"), dpi=140)
print("saved stuck_vs_gap.png")
