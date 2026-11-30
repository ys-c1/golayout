# -*- coding: utf-8 -*-
"""
小地图标记滞后问题：延迟采样建模、可行域收缩与阈值分析。
输出：
  figures/fig1_feasible_region.png   延迟-更新频率平面上的可行域及其随 v_max 收缩
  figures/fig2_lag_bars.png          四组 (v, T) 的错位格数
  figures/fig3_staircase.png         零阶保持延迟采样的时域阶梯（半格错位的来源）
  figures/values.csv                 全部数值结果
参数（示例取值，报告中同时给符号公式，换参可复算）：
  g = 20 px/格 底图格宽；q = 5 px 标记位置量化步长；v_min = 60 px/s 低速拖动
"""
import csv
import os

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

BLUE, ORANGE, GREEN, YELLOW, RED, INK, MUTED = (
    "#2a78d6", "#eb6834", "#1baf7a", "#eda100", "#e34948", "#0b0b0b", "#52514e",
)
SURFACE, GRID = "#fcfcfb", "#e3e1da"

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "figures")
os.makedirs(OUT, exist_ok=True)

# ---------- 参数（符号公式始终给出，数值仅为便于核对的示例标定） ----------
G = 20.0          # 底图格宽 px/格
Q = 2.0           # 标记每步最小可见位移 px（低于此值采样更新表现为抖动/原地踏步）
V_MIN = 50.0      # 低速拖动速度 px/s
SPEEDS = [120.0, 400.0]
PERIODS = [0.016, 0.033]                 # s
COMBOS = [(v, T) for v in SPEEDS for T in PERIODS]
G_SMALL = 10.0    # 另一套更细底图分辨率，用于越界对照

# ---------- 核心公式 ----------
def lag_px(v, T):
    """匀速拖动下零阶保持的最大可见错位（像素）= 一个更新周期内的底图位移。"""
    return v * T

def lag_cells(v, T, g=G):
    return lag_px(v, T) / g

def T_lag_bound(v, g=G):
    """错位约束: vT <= g  =>  T <= g/v。"""
    return g / v

def T_jitter_bound(q=Q, vmin=V_MIN):
    """抖动约束: 单周期位移 >= 一个量化步长 v_min*T >= q  =>  T >= q/v_min。"""
    return q / vmin

def v_critical(g=G, q=Q, vmin=V_MIN):
    """可行域为空的速度阈值: v_c = (g/q) v_min。"""
    return (g / q) * vmin

VC = v_critical()
T_JIT = T_jitter_bound()

# ---------- 数值表 ----------
rows = []
for v, T in COMBOS:
    d = lag_px(v, T)
    rows.append({
        "v_px_s": v, "T_ms": T * 1000, "f_Hz": round(1 / T, 1),
        "lag_px": round(d, 2), "lag_cells": round(d / G, 3),
        "over_one_cell": d > G,
        "overshoot_px_vs_1cell": round(max(0.0, d - G), 2),
    })
with open(os.path.join(OUT, "values.csv"), "w", newline="", encoding="utf-8") as fh:
    w = csv.DictWriter(fh, fieldnames=list(rows[0].keys()))
    w.writeheader()
    w.writerows(rows)

# 阈值表：四组配置下“错位达 1 格”的临界速度，以及越界示例
thr_rows = []
for T in PERIODS:
    v_thr = G / T
    thr_rows.append((T * 1000, v_thr))
# 超一格示例（与实测核对用：若录像中出现 >1 格，必落在 v > g/T 一侧）
over_examples = []
for T in PERIODS:
    for factor in (1.25, 1.5):
        v = (G / T) * factor
        d = lag_px(v, T)
        over_examples.append((v, T * 1000, d, d - G, d / G))

# ============================================================
# 图 1：延迟-更新频率平面上的可行域，随 v_max 上升而收缩
# x 轴更新频率 f = 1/T，y 轴可见延迟 L（格）
# 错位约束 L = v_max/(g f) <= 1  =>  f >= v_max/g
# 抖动约束 f <= v_min/q
# ============================================================
fig, ax = plt.subplots(figsize=(9.2, 6.0), facecolor=SURFACE)
ax.set_facecolor(SURFACE)
f = np.linspace(5, 160, 600)

# 抖动约束的频率上限（竖线 f_jit）
f_jit = 1 / T_JIT
ax.axvline(f_jit, color=MUTED, lw=1.6, ls="--")
ax.text(f_jit + 1.2, 2.55, f"抖动约束  f ≤ v_min/q = {f_jit:.0f} Hz",
        color=MUTED, fontsize=10.5, rotation=90, va="top")

# 三条 v_max 下的错位边界 L = v_max/(g f)
vmax_list = [120.0, 300.0, VC]
colors_v = [GREEN, YELLOW, RED]
for vm, c in zip(vmax_list, colors_v):
    L = vm / (G * f)
    ax.plot(f, L, color=c, lw=2.2,
            label=f"错位边界 v_max={vm:.0f} px/s（f ≥ {vm/G:.1f} Hz）")
    # 可行段（f 在 [v_max/g, f_jit] 内、L<=1）加粗
    f_lo = vm / G
    seg = np.linspace(max(f_lo, f.min()), min(f_jit, f.max()), 100)
    ax.plot(seg, vm / (G * seg), color=c, lw=5, alpha=0.35, solid_capstyle="round")

# L = 1 格红线
ax.axhline(1.0, color=RED, lw=1.4, ls=":")
ax.text(6.5, 1.04, "1 格错位上限", color=RED, fontsize=10.5)

# 可行域底色（取最宽松 v_max=120 时的楔形）
f_feas = np.linspace(120 / G, f_jit, 200)
ax.fill_between(f_feas, 120 / (G * f_feas), 1.0, color=BLUE, alpha=0.10)
ax.text(15.5, 0.72, f"可行域\n(L≤1 且 f≤{f_jit:.0f}Hz)", color=BLUE,
        fontsize=10.5, ha="center")

# 四组配置落点
for v, T in COMBOS:
    ff = 1 / T
    L = lag_cells(v, T)
    ax.scatter(ff, L, s=70, color=BLUE if T < 0.02 else ORANGE,
               edgecolor="white", linewidth=1.2, zorder=5)
    ax.annotate(f"v={v:.0f}, T={T*1000:.0f}ms\nL={L:.2f}格",
                (ff, L), textcoords="offset points", xytext=(8, 8),
                fontsize=9.5, color=INK)

# 收缩示意：两个 v_max 下可行频率区间宽度
for vm, c, yy, ty in [(120, GREEN, 0.22, 0.255), (300, YELLOW, 0.13, 0.165)]:
    fl, fh = vm / G, f_jit
    ax.annotate("", xy=(fh, yy), xytext=(fl, yy),
                arrowprops=dict(arrowstyle="<->", color=c, lw=1.6))
    ax.text((fl + fh) / 2, ty, f"宽度 {max(0,fh-fl):.1f} Hz", color=c,
            fontsize=9.5, ha="center")
ax.annotate("", xy=(f_jit, 0.03), xytext=(VC / G, 0.03),
            arrowprops=dict(arrowstyle="<->", color=RED, lw=1.6))
ax.text((f_jit + VC / G) / 2, 0.068, "宽度 0：v_max 达 v_c 时区域消失",
        color=RED, fontsize=9.5, ha="center")

ax.set_xlim(5, 55)
ax.set_ylim(0, 2.75)
ax.set_xlabel("底图更新频率 f = 1/T（Hz）")
ax.set_ylabel("可见错位 L（格）")
ax.set_title(f"延迟—更新频率平面上的可行域：随拖动速度上限 v_max 上升而收缩\n"
             f"（g={G:.0f} px/格，q={Q:.0f} px，v_min={V_MIN:.0f} px/s，"
             f"v_c=(g/q)v_min={VC:.0f} px/s）", fontsize=12)
ax.grid(color=GRID, lw=0.8)
ax.legend(loc="upper right", fontsize=9.5, framealpha=0.95)
for spine in ("top", "right"):
    ax.spines[spine].set_visible(False)
fig.tight_layout()
fig.savefig(os.path.join(OUT, "fig1_feasible_region.png"), dpi=160)
plt.close(fig)

# ============================================================
# 图 2：四组 (v, T) 的错位格数
# ============================================================
fig, ax = plt.subplots(figsize=(9.2, 5.4), facecolor=SURFACE)
ax.set_facecolor(SURFACE)
labels = [f"v={v:.0f} px/s\nT={T*1000:.0f} ms" for v, T in COMBOS]
cell_vals = [lag_cells(v, T) for v, T in COMBOS]
px_vals = [lag_px(v, T) for v, T in COMBOS]
bar_colors = [BLUE if T < 0.02 else ORANGE for _, T in COMBOS]
x = np.arange(len(COMBOS))
bars = ax.bar(x, cell_vals, width=0.62, color=bar_colors,
              edgecolor="white", linewidth=2, zorder=3)
for xi, cv, pv in zip(x, cell_vals, px_vals):
    ax.text(xi, cv + 0.02, f"{cv:.2f} 格\n({pv:.1f} px)",
            ha="center", va="bottom", fontsize=10.5, color=INK)
ax.axhline(1.0, color=RED, lw=1.5, ls=":", zorder=2)
ax.text(3.46, 1.02, "1 格上限", color=RED, fontsize=10, ha="right")
ax.axhline(0.5, color=MUTED, lw=1.2, ls="--", zorder=2)
ax.text(3.46, 0.52, "半格（外场观测）", color=MUTED, fontsize=10, ha="right")
ax.set_xticks(x)
ax.set_xticklabels(labels)
ax.set_ylabel("最大可见错位（格）")
ax.set_ylim(0, 1.15)
ax.set_title("四组拖动速度/更新周期组合的错位格数（蓝=16ms/62.5Hz，橙=33ms/30.3Hz）",
             fontsize=12)
ax.grid(axis="y", color=GRID, lw=0.8, zorder=0)
for spine in ("top", "right"):
    ax.spines[spine].set_visible(False)
fig.tight_layout()
fig.savefig(os.path.join(OUT, "fig2_lag_bars.png"), dpi=160)
plt.close(fig)

# ============================================================
# 图 3：时域阶梯——零阶保持延迟采样（半格错位来源）
# ============================================================
fig, axes = plt.subplots(2, 2, figsize=(11, 6.6), facecolor=SURFACE, sharex=False)
for ax, (v, T) in zip(axes.flat, COMBOS):
    ax.set_facecolor(SURFACE)
    t_end = 0.10
    t = np.linspace(0, t_end, 1000)
    # 底图连续位置（相对格宽归一化）
    xb = v * t / G
    # 标记：最近一次采样的零阶保持
    xm = v * np.floor(t / T) * T / G
    ax.plot(t * 1000, xb, color=BLUE, lw=2, label="底图位置（连续）")
    ax.step(t * 1000, xm, where="post", color=ORANGE, lw=2,
            label="标记位置（周期 T 延迟采样）")
    # 格线
    cmax = np.ceil(v * t_end / G)
    for c in np.arange(0, cmax + 1):
        ax.axhline(c, color=GRID, lw=0.8, zorder=0)
    # 阴影标出滞后量
    ax.fill_between(t * 1000, xm, xb, color=RED, alpha=0.12)
    L = lag_cells(v, T)
    ax.set_title(f"v={v:.0f} px/s，T={T*1000:.0f} ms，最大滞后 {L:.2f} 格",
                 fontsize=11)
    ax.set_xlabel("t（ms）")
    ax.set_ylabel("位置（格）")
    ax.grid(color=GRID, lw=0.6)
    for spine in ("top", "right"):
        ax.spines[spine].set_visible(False)
axes.flat[0].legend(loc="upper left", fontsize=9, framealpha=0.95)
fig.suptitle("松手前标记是底图位置的零阶保持延迟采样：滞后在 0 与 vT/g 格之间锯齿变化，"
             "松手（停止采样更新）后二者对齐", fontsize=12.5)
fig.tight_layout(rect=(0, 0, 1, 0.95))
fig.savefig(os.path.join(OUT, "fig3_staircase.png"), dpi=160)
plt.close(fig)

# ---------- 控制台输出关键数值 ----------
print(f"v_c = {VC:.1f} px/s ; T_jitter_min = {T_JIT*1000:.1f} ms ; f_jit_max = {f_jit:.1f} Hz")
for r in rows:
    print(r)
print("临界速度（错位=1格）:", [(f"{t:.0f}ms", f"{vt:.1f}px/s") for t, vt in thr_rows])
print("超一格示例 (v, T_ms, lag_px, overshoot_px, cells):")
for e in over_examples:
    print(tuple(round(x, 2) for x in e))
# 可行域随 v_max 收缩
print("可行域随 v_max 收缩:")
for vm in (120, 300, 400, VC):
    flo, fhi = vm / G, f_jit
    print(f"v_max={vm:6.1f}: T∈[{T_JIT*1000:5.1f},{G/vm*1000:6.1f}]ms  "
          f"f∈[{flo:5.1f},{fhi:5.1f}]Hz  宽度={max(0,fhi-flo):5.1f}Hz")

# 细分辨率底图 g=10 下的同四组配置：用于超一格核对
print(f"\n细底图 g={G_SMALL:.0f} px/格 下的错位格数与越界差:")
small_rows = []
for v, T in COMBOS:
    d = lag_px(v, T)
    L = d / G_SMALL
    small_rows.append((v, T * 1000, d, L, max(0.0, d - G_SMALL)))
    print(f"v={v:5.0f} T={T*1000:4.0f}ms  lag={d:5.1f}px  {L:.2f}格  "
          f"超1格={d > G_SMALL}  越界差={max(0,d-G_SMALL):.1f}px")
with open(os.path.join(OUT, "values_g10.csv"), "w", newline="",
          encoding="utf-8") as fh:
    w = csv.writer(fh)
    w.writerow(["v_px_s", "T_ms", "lag_px", "lag_cells_g10", "overshoot_px_vs_1cell"])
    w.writerows(small_rows)
