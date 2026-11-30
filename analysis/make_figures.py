"""Figures for the insertion-line dead-zone report. Reads sim_results.json."""
from __future__ import annotations

import json
import os

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt

HERE = os.path.dirname(os.path.abspath(__file__))
FIG_DIR = os.path.normpath(os.path.join(HERE, os.pardir, "artifacts", "figures"))
with open(os.path.join(FIG_DIR, "sim_results.json"), encoding="utf-8") as fh:
    R = json.load(fh)

BLUE, ORANGE, AQUA, INK, MUTED = ("#2a78d6", "#eb6834", "#1baf7a",
                                  "#0b0b0b", "#52514e")
plt.rcParams.update({
    "font.family": "DejaVu Sans", "font.size": 10,
    "axes.edgecolor": "#c9c8c2", "axes.labelcolor": INK,
    "axes.titlecolor": INK, "xtick.color": MUTED, "ytick.color": MUTED,
    "axes.grid": True, "grid.color": "#e6e4de", "grid.linewidth": 0.8,
    "axes.spines.top": False, "axes.spines.right": False,
})

h_lo, h_hi = R["part3"]["no_jitter_interval_theory"]
speeds = [r["v"] for r in R["part1"]]
d_vals = [r["d"] for r in R["part1"]]
ratios = [r["ratio_of_cell"] * 100 for r in R["part1"]]

fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(11.5, 4.6))

# --- Panel 1: dead zone vs speed, acceptable band + eye upper bound ---------
vs = [v / 60.0 for v in range(0, 901, 5)]          # v/f curve
ax1.plot(vs, vs, color=BLUE, lw=2,
         label="One-sided dead zone D = v/f (60 Hz)")
ax1.axhspan(h_lo, h_hi, color=AQUA, alpha=0.15,
            label=f"Jitter-free band [{h_lo:.2f}, {h_hi:.1f}] px")
ax1.axhline(h_hi, color=AQUA, lw=1.4, ls="--")
ax1.axhline(R["part3"]["visual_upper_bound_strict"], color=ORANGE,
            lw=1.4, ls=":", label="Strict eye JND = 1 px")
for v, d, p in zip(speeds, d_vals, ratios):
    ax1.scatter([v], [d], s=42, color=BLUE, zorder=5,
                edgecolor="white", linewidth=1.2)
    ax1.annotate(f"{v:g} px/s\n{d:.2f} px ({p:.1f}%)", (v, d),
                 textcoords="offset points", xytext=(8, -4),
                 fontsize=8.5, color=INK)
ax1.set_xlabel("Drag speed v (px/s)")
ax1.set_ylabel("One-sided dead-zone width (px)")
ax1.set_title("Dead zone grows linearly with drag speed  (w = 48 px, f = 60 Hz)")
ax1.set_xlim(0, 720)
ax1.set_ylim(0, 11.5)
ax1.legend(loc="upper left", frameon=False, fontsize=8.5)

# --- Panel 2: hysteresis sweep -> jitter flips ------------------------------
rows = R["part3"]["rows"]
hs = [r["h"] for r in rows]
means = [r["mean_flips"] for r in rows]
p95 = [r["p95_flips"] for r in rows]
ax2.plot(hs, means, "-o", color=BLUE, lw=2, ms=7,
         markeredgecolor="white", markeredgewidth=1.2,
         label="Mean extra flips per 2.5 s dwell")
ax2.plot(hs, p95, "-s", color=ORANGE, lw=2, ms=7,
         markeredgecolor="white", markeredgewidth=1.2,
         label="95th-percentile flips")
ax2.axhline(3, color=MUTED, lw=1.3, ls="--")
ax2.annotate("jitter budget = 3 flips", (2.02, 3.15),
             fontsize=8.5, color=MUTED, ha="right")
ax2.axvspan(h_lo, h_hi, color=AQUA, alpha=0.15)
ax2.axvline(h_lo, color=AQUA, lw=1.4, ls="--")
ax2.annotate(f"lower bound\nA + 2σ = {h_lo:.2f} px", (h_lo, 42),
             xytext=(h_lo - 0.08, 42), ha="right", fontsize=8.5, color=INK)
ax2.annotate(f"eye-JND upper bound = {h_hi:.1f} px", (h_hi, 30),
             xytext=(h_hi - 0.05, 30), ha="right", fontsize=8.5, color=INK)
for h, m in zip(hs, means):
    if h in (0.0, 0.75, 1.25):
        ax2.annotate(f"{m:.1f}", (h, m), textcoords="offset points",
                     xytext=(0, 8), ha="center", fontsize=8.5, color=INK)
ax2.set_xlabel("One-sided hysteresis width h (px)")
ax2.set_ylabel("Extra insertion-line flips per dwell")
ax2.set_title("Hysteresis width that removes the jitter")
ax2.set_ylim(0, 55)
ax2.legend(loc="upper right", frameon=False, fontsize=8.5)

fig.tight_layout(w_pad=2.5)
out = os.path.join(FIG_DIR, "deadzone_analysis.png")
fig.savefig(out, dpi=170, bbox_inches="tight", facecolor="white")
print("wrote", out)
