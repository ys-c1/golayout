#!/usr/bin/env python3
# -*- coding utf-8 -*-
"""
切分辨率时 HUD 缓动路径穿越安全区的数值核对。

模型（与 hud_easing_analysis.md 一致）：
  - 缓动时长 T = 0.2 s，按 60 FPS 采样，帧号 n = 0..12（共 13 个采样点）。
  - 安全区在分辨率事件中点 u = 0.5 由旧区 S0 整体切换为新区 S1：
      u < 0.5 生效 S0，u >= 0.5 生效 S1。
  - 直线缓动就是两端线性插值：P(u) = (1-u) P0 + u P1。
  - 折线在 u = 0.5 处加入拐点 Q，Q 必须落在 S0 ∩ S1 内，两段各自线性插值。
  - 越界量 v = HUD 锚点到当前生效安全区边界的距离（区内为 0，1D 取像素差，2D 取 L1）。

只依赖 numpy / matplotlib，可用 `python3 -I hud_easing_sim.py` 运行。
"""

from __future__ import annotations

import csv
import math
import os
import sys

import numpy as np

if hasattr(sys.stdout, "reconfigure"):
    sys.stdout.reconfigure(encoding="utf-8")

HERE = os.path.dirname(os.path.abspath(__file__))

T = 0.2          # 缓动时长（秒）
FPS = 60         # 录屏 / 采样帧率
FRAMES = 12      # T * FPS = 12，采样点 n = 0..12
SWITCH = 0.5     # 安全区在归一化时间 u = 0.5 切换
DELTAS = (12, 36)  # 题目给定的两组安全区差（像素）


def active_inset(u: float, delta: float) -> float:
    """当前生效安全区的内缩量：S0=0，S1=delta。"""
    return 0.0 if u < SWITCH else float(delta)


def straight_x(u: float, delta: float) -> float:
    """直线缓动：锚点从 0 线性走到 delta（1D，贴边锚定）。"""
    return u * delta


def folded_x(u: float, delta: float) -> float:
    """折线缓动：拐点 Q=delta（位于 S0∩S1），两段各占半程。"""
    q = delta  # 1D 交集 S*=[delta, +inf) 中离直线最近的点
    if u < SWITCH:
        return 2.0 * u * q
    return q + (2.0 * u - 1.0) * (delta - q)  # 1D 贴边情形第二段退化为原地


def violation(x: float, inset: float) -> float:
    """锚点相对当前生效安全区的越界像素（区内 0）。"""
    return max(0.0, inset - x)


def simulate_1d(delta: float) -> list[dict[str, float]]:
    rows = []
    for n in range(FRAMES + 1):
        u = n / FRAMES
        inset = active_inset(u, delta)
        xs, xf = straight_x(u, delta), folded_x(u, delta)
        rows.append(
            {
                "frame": n,
                "t_ms": round(1000 * T * u, 2),
                "u": round(u, 4),
                "regime": "S1" if u >= SWITCH else "S0",
                "straight_x": round(xs, 3),
                "folded_x": round(xf, 3),
                "straight_violation": violation(xs, inset),
                "folded_violation": violation(xf, inset),
            }
        )
    return rows


def envelope(delta: float) -> None:
    """一般切换时刻 tau 下，正/反向切换的峰值越界与中点最优性。"""
    print(f"\n[峰值包络] Δ={delta}px，切换时刻 tau 对峰值的影响")
    print("  tau   正向峰值 Δ(1-tau)   反向峰值 Δ*tau   双向最坏值 Δ*max(tau,1-tau)")
    for tau in (0.25, 1 / 3, 0.5, 2 / 3, 0.75):
        fwd, rev = delta * (1 - tau), delta * tau
        print(f"  {tau:.4f}      {fwd:6.2f}            {rev:6.2f}          {max(fwd, rev):6.2f}")
    print("  => tau=0.5 时双向最坏值唯一最小，等于 Δ/2 =", delta / 2)


def demo_2d() -> dict[str, object]:
    """2D 角点情形：x、y 两轴安全区差分别为 12、36，终点留 8px 余量避免零长腿。"""
    dx, dy, m = 12.0, 36.0, 8.0
    p0 = np.array([0.0, 0.0])
    p1 = np.array([dx + m, dy + m])
    q = np.array([dx, dy])          # 投影到交集 S*=[dx,∞)×[dy,∞) 的最近拐点
    mid = 0.5 * (p0 + p1)           # 直线缓动的中点
    s1 = np.array([dx, dy])

    def l1_gap(p: np.ndarray) -> float:
        return float(np.maximum(s1 - p, 0.0).sum())

    def l2_gap(p: np.ndarray) -> float:
        g = np.maximum(s1 - p, 0.0)
        return float(np.linalg.norm(g))

    def linf_gap(p: np.ndarray) -> float:
        return float(np.maximum(s1 - p, 0.0).max())

    # 折线拐角：第一段方向 (12,36)，第二段方向 (8,8)
    a1 = math.degrees(math.atan2(q[1] - p0[1], q[0] - p0[0]))
    a2 = math.degrees(math.atan2(p1[1] - q[1], p1[0] - q[0]))
    turn = abs(a1 - a2)

    # 逐帧核对两条路径在两个 regime 下是否零越界
    worst = {"straight": 0.0, "folded": 0.0}
    for n in range(FRAMES + 1):
        u = n / FRAMES
        ps = (1 - u) * p0 + u * p1
        if u < SWITCH:
            pf = 2 * u * q
            limit = np.zeros(2)          # S0: x>=0, y>=0
        else:
            pf = q + (2 * u - 1) * (p1 - q)
            limit = s1
        worst["straight"] = max(worst["straight"], float(np.maximum(limit - ps, 0).sum()))
        worst["folded"] = max(worst["folded"], float(np.maximum(limit - pf, 0).sum()))

    return {
        "p0": p0, "p1": p1, "q": q, "mid": mid,
        "straight_mid_l1": l1_gap(mid),
        "straight_mid_l2": l2_gap(mid),
        "straight_mid_linf": linf_gap(mid),
        "turn_deg": turn,
        "worst": worst,
    }


def smoothness_table() -> list[tuple[int, int, float, float, float]]:
    """拐点数 k 与顺畅度：腿数 k+1、每腿帧数、每腿时长、拐角率。"""
    out = []
    for k in range(0, 12):
        legs = k + 1
        frames_per_leg = FRAMES / legs
        leg_ms = 1000 * T / legs
        corner_rate = legs / T
        out.append((k, legs, frames_per_leg, leg_ms, corner_rate))
    return out


def write_csv(per_delta: dict[int, list[dict[str, float]]]) -> str:
    path = os.path.join(HERE, "measured_60fps.csv")
    fields = [
        "frame", "t_ms", "u", "regime",
        "straight_x_d12", "folded_x_d12", "straight_v_d12", "folded_v_d12",
        "straight_x_d36", "folded_x_d36", "straight_v_d36", "folded_v_d36",
    ]
    with open(path, "w", newline="", encoding="utf-8") as f:
        w = csv.writer(f)
        w.writerow(fields)
        r12, r36 = per_delta[12], per_delta[36]
        for a, b in zip(r12, r36):
            w.writerow([
                a["frame"], a["t_ms"], a["u"], a["regime"],
                a["straight_x"], a["folded_x"], a["straight_violation"], a["folded_violation"],
                b["straight_x"], b["folded_x"], b["straight_violation"], b["folded_violation"],
            ])
    return path


def make_figure(per_delta: dict[int, list[dict[str, float]]], d2: dict[str, object]) -> str:
    import site
    for extra in (site.getusersitepackages(), "/home/ys/.local/lib/python3.14/site-packages"):
        if extra not in sys.path and os.path.isdir(extra):
            sys.path.append(extra)  # -I 下用户站点默认被排除，显式补回可信目录
    import matplotlib
    matplotlib.use("Agg")
    import matplotlib.pyplot as plt
    from matplotlib import font_manager
    from matplotlib.patches import Rectangle

    cjk = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"
    if os.path.exists(cjk):
        font_manager.fontManager.addfont(cjk)
        cjk_name = font_manager.FontProperties(fname=cjk).get_name()
    else:
        cjk_name = "DejaVu Sans"

    blue, orange, aqua, red = "#2a78d6", "#eb6834", "#1baf7a", "#e34948"
    ink, muted, grid, surface = "#0b0b0b", "#52514e", "#e1e0d9", "#fcfcfb"
    plt.rcParams.update({
        "font.family": [cjk_name, "DejaVu Sans"],
        "axes.unicode_minus": False,
        "font.size": 10,
        "text.color": ink,
        "axes.edgecolor": "#c3c2b7",
        "axes.labelcolor": muted,
        "xtick.color": muted,
        "ytick.color": muted,
        "axes.facecolor": surface,
        "figure.facecolor": surface,
        "savefig.facecolor": surface,
    })

    fig, (ax_a, ax_b) = plt.subplots(1, 2, figsize=(12, 4.6), gridspec_kw={"width_ratios": [1.15, 1.0]})

    # --- Panel A：四组逐帧越界曲线 ---
    frames = [r["frame"] for r in per_delta[12]]
    series = [
        ("直线 Δ=12", [r["straight_violation"] for r in per_delta[12]], blue, "-", "o"),
        ("直线 Δ=36", [r["straight_violation"] for r in per_delta[36]], orange, "-", "s"),
        ("折线 Δ=12（1 拐点）", [r["folded_violation"] for r in per_delta[12]], aqua, "--", "^"),
        ("折线 Δ=36（1 拐点）", [r["folded_violation"] for r in per_delta[36]], red, ":", "D"),
    ]
    for label, ys, color, ls, marker in series:
        ax_a.plot(frames, ys, linestyle=ls, marker=marker, color=color, lw=2, ms=6, label=label,
                  markerfacecolor=surface, markeredgecolor=color)
    # 直接标注（不依赖颜色单独传意）
    ax_a.annotate("峰值 18px @帧6", xy=(6, 18), xytext=(2.4, 20.1), color=orange,
                  arrowprops={"arrowstyle": "->", "color": orange, "lw": 1.2})
    ax_a.annotate("峰值 6px @帧6", xy=(6, 6), xytext=(7.6, 9.4), color=blue,
                  arrowprops={"arrowstyle": "->", "color": blue, "lw": 1.2})
    ax_a.annotate("折线两组全程 0px", xy=(9, 0), xytext=(2.2, 13.4), color=muted)
    ax_a.axvline(6, color=grid, lw=1.5, zorder=0)
    ax_a.text(6.12, 0.35, "u=0.5 安全区切换", color=muted, fontsize=9)
    ax_a.set_xlabel("帧号（60 FPS，t = 帧号/60 s）")
    ax_a.set_ylabel("越界量（px）")
    ax_a.set_title("A. 直线缓动越界 vs 折线零越界", color=ink, fontsize=11)
    ax_a.set_xticks(range(0, 13))
    ax_a.grid(axis="y", color=grid, lw=0.8)
    ax_a.legend(frameon=False, fontsize=9, loc="upper right",
                bbox_to_anchor=(1.0, 0.94))
    ax_a.set_ylim(-0.8, 22)

    # --- Panel B：2D 几何（Δx=12, Δy=36，余量 8） ---
    p0, p1, q, mid = d2["p0"], d2["p1"], d2["q"], d2["mid"]
    ax_b.add_patch(Rectangle((12, 36), 20, 16, facecolor=blue, alpha=0.10, zorder=0))
    ax_b.text(22, 50.5, "S1 = S0∩S1", color=blue, ha="center", fontsize=9)
    ax_b.text(3.5, 8, "S0（旧安全区）", color=muted, fontsize=9)
    # 直线
    ax_b.plot([p0[0], p1[0]], [p0[1], p1[1]], "-o", color=orange, lw=2, ms=6,
              markerfacecolor=surface, markeredgecolor=orange, label="直线缓动")
    # 折线
    ax_b.plot([p0[0], q[0], p1[0]], [p0[1], q[1], p1[1]], "--D", color=aqua, lw=2, ms=6,
              markerfacecolor=surface, markeredgecolor=aqua, label="折线（拐点 Q∈交集）")
    for pt, name, off in [
        (p0, "P0", (-7, -3)), (p1, "P1", (4, 1)), (q, "Q=(12,36)", (3.5, -3.5)),
        (mid, "中点 M", (-12, 4)),
    ]:
        ax_b.annotate(name, xy=pt, xytext=(pt[0] + off[0], pt[1] + off[1]),
                      color=ink, fontsize=9,
                      arrowprops={"arrowstyle": "-", "color": muted, "lw": 0.8})
    ax_b.annotate("", xy=(12, 22), xytext=(10, 22),
                  arrowprops={"arrowstyle": "<->", "color": red, "lw": 1.2})
    ax_b.text(12.6, 19.6, f"M 越界 L1={d2['straight_mid_l1']:.0f}px", color=red, fontsize=9)
    ax_b.set_xlim(-1, 32)
    ax_b.set_ylim(-2, 54)
    ax_b.set_xlabel("x（px）")
    ax_b.set_ylabel("y（px）")
    ax_b.set_title(f"B. 2D 路径几何，折线拐角 {d2['turn_deg']:.1f}°", color=ink, fontsize=11)
    ax_b.grid(color=grid, lw=0.8)
    ax_b.legend(frameon=False, fontsize=9, loc="lower right")

    fig.tight_layout(w_pad=3)
    path = os.path.join(HERE, "fig_violation_and_path.png")
    fig.savefig(path, dpi=150)
    return path


def main() -> None:
    per_delta = {d: simulate_1d(d) for d in DELTAS}

    print("=" * 78)
    print("一、逐帧核对（T=0.2s，60FPS，u<0.5 生效 S0，u>=0.5 生效 S1）")
    print("=" * 78)
    for d in DELTAS:
        print(f"\n--- 安全区差 Δ={d}px ---")
        print("帧  t(ms)  u     区   直线x  折线x  直线越界  折线越界")
        for r in per_delta[d]:
            print(f"{r['frame']:>2}  {r['t_ms']:>5.1f}  {r['u']:.3f}  {r['regime']}  "
                  f"{r['straight_x']:>5.1f}  {r['folded_x']:>5.1f}  "
                  f"{r['straight_violation']:>6.1f}    {r['folded_violation']:>6.1f}")
        peak_straight = max(r["straight_violation"] for r in per_delta[d])
        peak_folded = max(r["folded_violation"] for r in per_delta[d])
        peak_frame = next(r["frame"] for r in per_delta[d]
                          if r["straight_violation"] == peak_straight)
        print(f" => 直线峰值 {peak_straight:.1f}px @帧{peak_frame}（=Δ/2={d/2}）；"
              f"折线峰值 {peak_folded:.1f}px，越界差 {peak_straight - peak_folded:.1f}px")
        envelope(d)

    print("\n" + "=" * 78)
    print("二、2D 角点情形（Δx=12, Δy=36，终点余量 8px）")
    print("=" * 78)
    d2 = demo_2d()
    def tup(v: np.ndarray) -> tuple[float, float]:
        return float(v[0]), float(v[1])

    print(f"P0={tup(d2['p0'])}  P1={tup(d2['p1'])}  Q={tup(d2['q'])}  中点 M={tup(d2['mid'])}")
    print(f"直线中点越界：L1={d2['straight_mid_l1']:.2f}px  "
          f"L2={d2['straight_mid_l2']:.2f}px  L∞={d2['straight_mid_linf']:.2f}px")
    print(f"折线拐角 {d2['turn_deg']:.2f}°；全程最坏越界：直线 {d2['worst']['straight']:.1f}px，"
          f"折线 {d2['worst']['folded']:.1f}px")

    print("\n" + "=" * 78)
    print("三、拐点数 k 与顺畅度（T=0.2s，12 帧）")
    print("=" * 78)
    print(" k   腿数  每腿帧数  每腿(ms)  拐角率(Hz)  评价")
    for k, legs, fpl, leg_ms, rate in smoothness_table():
        if fpl < 1:
            note = "硬上限之外：单腿不足 1 帧"
        elif fpl < 2:
            note = "硬上限：每腿仅 1 帧，逐帧跳变"
        elif fpl < 3:
            note = "明显一顿（腿长 <2 帧）"
        elif k == 0:
            note = "零拐点：最顺滑但越界 Δ/2，不满足安全"
        elif k == 1:
            note = "推荐：同时达到安全下界 k_min=1 与顺畅度最优点"
        elif k <= 2:
            note = "可接受上限"
        else:
            note = "拐角偏多"
        print(f"{k:>2}  {legs:>4}  {fpl:>7.1f}  {leg_ms:>7.1f}  {rate:>8.1f}   {note}")

    csv_path = write_csv(per_delta)
    fig_path = make_figure(per_delta, d2)
    print("\n产物：")
    print(" -", csv_path)
    print(" -", fig_path)


if __name__ == "__main__":
    main()
