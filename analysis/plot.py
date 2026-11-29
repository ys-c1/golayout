#!/usr/bin/env python3 -I
"""根据 framesim 的 JSON 产物绘制四张图：
1. 正常场景帧 12-15 求解时序（含到达/求解窗口/逐迭代/提交时刻）
2. 对齐失败同步路径时序（跳变提前到第 12 帧）
3. 逐帧位移与 >3px 点名
4. 收敛曲线、ρ 实测与最小窗口反解
"""
import json
import os

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib.patches import Patch
from matplotlib import font_manager

# venv 隔离模式下显式注册用户目录里的 Noto CJK
_FONT_PATH = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"
if os.path.exists(_FONT_PATH):
    font_manager.fontManager.addfont(_FONT_PATH)
    _CJK = font_manager.FontProperties(fname=_FONT_PATH).get_name()
else:
    _CJK = "sans-serif"
matplotlib.rcParams["font.family"] = [_CJK, "sans-serif"]
matplotlib.rcParams["axes.unicode_minus"] = False

DATA = os.path.join(os.path.dirname(__file__), "data")
OUT = os.path.join(os.path.dirname(__file__), "figures")
os.makedirs(OUT, exist_ok=True)

# dataviz 校验通过的角色色
BLUE, ORANGE, AQUA, YELLOW, RED = "#2a78d6", "#eb6834", "#1baf7a", "#eda100", "#e34948"
INK, MUTED, GRID, SURF = "#0b0b0b", "#898781", "#e1e0d9", "#fcfcfb"
VIOLET = "#6250d6"

FRAME_LEN = 16.67
SOLVE_B, SOLVE_E, COMMIT = 2.0, 14.0, 15.0


def load(name):
    with open(os.path.join(DATA, name)) as f:
        return json.load(f)


def frame_abs(ev):
    """事件绝对时间（ms）。"""
    return ev["t"]


def timeline(ax, sim, frames, title, failure=False):
    """画帧 12..15 的泳道时序。泳道：约束队列 / 求解迭代 / 渲染提交。"""
    t0 = (frames[0] - 1) * FRAME_LEN
    t1 = frames[-1] * FRAME_LEN
    lanes = {"约束队列": 2, "求解窗口": 1, "渲染提交": 0}

    # 帧分界与帧号
    for f in range(frames[0], frames[-1] + 2):
        x = (f - 1) * FRAME_LEN
        ax.axvline(x, color=GRID, lw=1, zorder=0)
        if f <= frames[-1]:
            ax.text(x + FRAME_LEN / 2, 2.62, f"第 {f} 帧", ha="center",
                    va="bottom", fontsize=10, color=INK)

    # 求解窗口块 + 逐迭代刻度
    for f in frames:
        base = (f - 1) * FRAME_LEN
        ax.broken_barh([(base + SOLVE_B, SOLVE_E - SOLVE_B)],
                       (lanes["求解窗口"] - 0.28, 0.56),
                       facecolors=BLUE, alpha=0.16, edgecolors=BLUE, lw=1.2)
        for k in range(8):
            xt = base + SOLVE_B + k * 1.5
            ax.plot(xt, lanes["求解窗口"], marker="o", ms=4.5, color=BLUE, zorder=3)

    # 事件
    for ev in sim["events"]:
        if not (frames[0] <= ev["frame"] <= frames[-1]):
            continue
        t = frame_abs(ev)
        k = ev["kind"]
        if k == "arrive":
            ax.plot(t, lanes["约束队列"], marker="v", ms=12, color=ORANGE, zorder=4)
            ax.annotate("6 条新约束到达\n（求解窗口已关闭）",
                        xy=(t, lanes["约束队列"]), xytext=(t - 3, 2.32),
                        fontsize=8.5, color=INK, ha="right",
                        arrowprops=dict(arrowstyle="-", color=MUTED, lw=0.8))
        elif k == "enqueue":
            ax.plot(t, lanes["约束队列"], marker="P", ms=10, color=AQUA, zorder=4)
            ax.annotate(ev["detail"], xy=(t, lanes["约束队列"]),
                        xytext=(t + 0.6, 2.28), fontsize=8, color=INK, ha="left")
        elif k == "validate":
            ax.plot(t, lanes["渲染提交"] + 0.34, marker="s", ms=8,
                    color=VIOLET, zorder=4)
            ax.annotate("同步校验", xy=(t, lanes["渲染提交"] + 0.34),
                        xytext=(t - 1.4, 0.82), fontsize=8, color=VIOLET,
                        ha="right")
        elif k == "conflict":
            ax.plot(t, lanes["渲染提交"] + 0.34, marker="X", ms=11, color=RED, zorder=5)
            ax.annotate("对齐失败 ErrConflict", xy=(t, lanes["渲染提交"] + 0.34),
                        xytext=(t - 1.0, 1.02), fontsize=8.3, color=RED, ha="right")
        elif k == "locate":
            ax.annotate("Minimal 定位 6 条", xy=(t, 0.66),
                        xytext=(t - 1.0, 0.66), fontsize=7.6, color=RED, ha="right")
        elif k == "drop":
            ax.annotate(ev["detail"], xy=(t, 0.5),
                        xytext=(t - 1.0, 0.44), fontsize=7.2, color=RED, ha="right")
        elif k == "resolve":
            # 紧急重解块：从 t 开始 12ms，内部 8 个红色迭代点，越过常规提交点
            x0 = t
            ax.broken_barh([(x0, 12)], (lanes["求解窗口"] - 0.34, 0.68),
                           facecolors=RED, alpha=0.2, edgecolors=RED, lw=1.4,
                           zorder=2.5)
            for kk in range(8):
                xt = x0 + 0.75 + kk * 1.5
                ax.plot(xt, lanes["求解窗口"] - 0.02, marker="o", ms=4.5,
                        color=RED, zorder=3.2)
            ax.annotate("紧急重解 8 次（阻塞渲染，提交推迟 11.5ms）",
                        xy=(x0 + 6, 1.42), fontsize=8.2, color=RED, ha="center")
        elif k == "commit_missed":
            ax.plot(t, lanes["渲染提交"], marker="D", ms=9,
                        markerfacecolor="white", markeredgecolor=RED,
                        markeredgewidth=1.6, zorder=4)
        elif k == "commit":
            ax.plot(t, lanes["渲染提交"], marker="D", ms=9,
                    color=INK if "门控" not in ev["detail"] else MUTED, zorder=4)
            if "推迟" in ev["detail"]:
                ax.annotate("推迟提交\n跳变在第 12 帧落地", xy=(t, 0.12),
                            xytext=(t - 2.5, -0.42), fontsize=8, color=RED,
                            ha="center", va="top",
                            arrowprops=dict(arrowstyle="-", color=RED, lw=0.8))

    # 提交时刻虚线贯穿（失败帧的实际提交点为推迟后的位置）
    commit_evs = [e for e in sim["events"] if e["kind"] == "commit"
                  and frames[0] <= e["frame"] <= frames[-1]]
    for e in commit_evs:
        x = e["t"]
        ax.axvline(x, color=RED if "推迟" in e["detail"] else MUTED,
                   lw=0.9, ls=(0, (4, 3)), zorder=1)

    # 窗口标注：到达 → 首次入队
    arr = next((e for e in sim["events"] if e["kind"] == "arrive"), None)
    enq = next((e for e in sim["events"] if e["kind"] == "enqueue"), None)
    if arr and enq:
        xa, xe = arr["t"], enq["t"]
        ax.annotate("", xy=(xe, 1.62), xytext=(xa, 1.62),
                    arrowprops=dict(arrowstyle="<->", color=ORANGE, lw=1.4))
        ax.text((xa + xe) / 2, 1.7, f"暴露窗口 W=0 次迭代\n({xe - xa:.1f}ms 空等)",
                ha="center", va="bottom", fontsize=8.2, color=ORANGE)

    ax.set_yticks(list(lanes.values()))
    ax.set_yticklabels(list(lanes.keys()), fontsize=10)
    ax.set_ylim(-0.78, 2.92)
    ax.set_xlim(t0 - 1.2, t1 + 1.2)
    ax.set_xlabel("绝对时间 (ms)，τ=1.5ms/次，帧长 16.67ms", fontsize=9, color=MUTED)
    ax.set_title(title, fontsize=12.5, color=INK, pad=26)
    for spine in ("top", "right"):
        ax.spines[spine].set_visible(False)
    for spine in ("left", "bottom"):
        ax.spines[spine].set_color("#c3c2b7")
    ax.tick_params(colors=MUTED, labelsize=8.5)

    legend_items = [
        plt.Line2D([0], [0], marker="v", color="w", markerfacecolor=ORANGE,
                   markersize=10, label="约束到达"),
        plt.Line2D([0], [0], marker="P", color="w", markerfacecolor=AQUA,
                   markersize=10, label="进入求解窗口"),
        plt.Line2D([0], [0], marker="o", color="w", markerfacecolor=BLUE,
                   markersize=8, label="投影迭代（每帧 8 次）"),
        plt.Line2D([0], [0], marker="D", color="w", markerfacecolor=INK,
                   markersize=9, label="渲染提交时刻"),
    ]
    if failure:
        legend_items.append(plt.Line2D([0], [0], marker="X", color="w",
                                       markerfacecolor=RED, markersize=10,
                                       label="对齐失败/紧急重解"))
        legend_items.append(plt.Line2D([0], [0], marker="D", color="w",
                                       markerfacecolor="white", markeredgecolor=RED,
                                       markeredgewidth=1.6, markersize=9,
                                       label="被错过的常规提交点"))
    ax.legend(handles=legend_items, loc="lower right", fontsize=8, frameon=False,
              ncol=2)


def fig_timelines():
    normal = load("normal.json")
    fail = load("failure_sync.json")
    fig, axes = plt.subplots(2, 1, figsize=(12.5, 10.4))
    fig.patch.set_facecolor(SURF)
    timeline(axes[0], normal, [12, 13, 14, 15],
             "图 1a  正常场景：第 12 帧加入 6 条约束，跳变在第 13 帧提交时落地")
    timeline(axes[1], fail, [12, 13, 14, 15],
             "图 1b  对齐失败（同步校验）：提交前试解冲突 → 紧急重解，跳变提前到第 12 帧",
             failure=True)
    fig.tight_layout(h_pad=3.2)
    fig.savefig(os.path.join(OUT, "fig1_timeline.png"), dpi=160,
                facecolor=SURF, bbox_inches="tight")
    plt.close(fig)


def fig_displacement():
    normal = load("normal.json")
    fail = load("failure_sync.json")
    frames = [s["frame"] for s in normal["snaps"] if 10 <= s["frame"] <= 18]
    dn = [s["maxDisp"] for s in normal["snaps"] if 10 <= s["frame"] <= 18]
    df = [s["maxDisp"] for s in fail["snaps"] if 10 <= s["frame"] <= 18]

    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(12.5, 4.6),
                                   gridspec_kw={"width_ratios": [1.15, 1]})
    fig.patch.set_facecolor(SURF)

    x = range(len(frames))
    w = 0.38
    b1 = ax1.bar([i - w / 2 for i in x], dn, width=w, color=BLUE,
                 label="正常晚到（跳变在第 13 帧）")
    b2 = ax1.bar([i + w / 2 for i in x], df, width=w, color=RED,
                 label="对齐失败同步（跳变提前到第 12 帧）")
    ax1.axhline(3, color=ORANGE, lw=1.4, ls="--")
    ax1.text(len(frames) - 0.5, 3.6, "3px 点名阈值", color=ORANGE,
             fontsize=9, ha="right")
    for bars in (b1, b2):
        for r in bars:
            if r.get_height() > 3:
                ax1.text(r.get_x() + r.get_width() / 2, r.get_height() + 1.2,
                         f"{r.get_height():.1f}", ha="center", fontsize=7.5,
                         color=INK)
    ax1.set_xticks(list(x))
    ax1.set_xticklabels([f"第 {f} 帧" for f in frames], fontsize=8.5)
    ax1.set_ylabel("帧间最大元素位移 (px)", fontsize=9.5)
    ax1.set_title("图 2a  逐帧跳变幅度（按元素位移最大值）", fontsize=12)
    ax1.legend(fontsize=8.5, frameon=False)
    ax1.set_facecolor(SURF)
    ax1.grid(axis="y", color=GRID, lw=0.8)
    ax1.set_axisbelow(True)
    for sp in ("top", "right"):
        ax1.spines[sp].set_visible(False)

    # 第 13 帧逐框点名（正常场景）
    s13 = next(s for s in normal["snaps"] if s["frame"] == 13)
    names = [o["name"] for o in s13["over3"]]
    vals = [o["displacement"] for o in s13["over3"]]
    colors = [RED if v > 50 else ORANGE for v in vals]
    bars = ax2.bar(names, vals, color=colors, width=0.62)
    ax2.axhline(3, color=VIOLET, lw=1.4, ls="--")
    ax2.text(len(names) - 0.5, 4.2, "3px", color=VIOLET, fontsize=9, ha="right")
    for r, v in zip(bars, vals):
        ax2.text(r.get_x() + r.get_width() / 2, v + 1.2, f"{v:.1f}px",
                 ha="center", fontsize=8.5, color=INK)
    ax2.set_ylabel("位移 (px)", fontsize=9.5)
    ax2.set_title("图 2b  第 13 帧 >3px 元素点名（正常场景，6/6 全部超标）",
                  fontsize=12)
    ax2.set_facecolor(SURF)
    ax2.grid(axis="y", color=GRID, lw=0.8)
    ax2.set_axisbelow(True)
    for sp in ("top", "right"):
        ax2.spines[sp].set_visible(False)
    ax2.legend(handles=[
        Patch(facecolor=RED, label="位移 >50px"),
        Patch(facecolor=ORANGE, label="3–50px"),
    ], fontsize=8.5, frameon=False)

    fig.tight_layout()
    fig.savefig(os.path.join(OUT, "fig2_displacement.png"), dpi=160,
                facecolor=SURF, bbox_inches="tight")
    plt.close(fig)


def fig_convergence():
    sw = load("sweep.json")
    resid = sw["residuals"]
    dist = sw["distToFinal"]
    tau = sw["tauMs"]
    n = list(range(1, len(resid) + 1))

    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(12.5, 4.5))
    fig.patch.set_facecolor(SURF)

    ax1.semilogy(n, resid, color=BLUE, lw=2, label="最大残差 r(n)")
    ax1.axhline(1e-6, color=ORANGE, ls="--", lw=1.4)
    ax1.text(1.5, 1.4e-6, "收敛容差 ε=1e-6", color=ORANGE, fontsize=9)
    # ρ 渐近线（从 n>=12 拟合外推到 1e-6）
    rho = 0.93301
    nstar = 255
    ax1.axvline(8, color=MUTED, ls=":", lw=1.2)
    ax1.text(8.4, 30, "一帧预算 8 次", color=MUTED, fontsize=8.5, rotation=90,
             va="top")
    ax1.axvline(nstar, color=RED, ls=":", lw=1.4)
    ax1.text(nstar - 3, 30, f"n*={nstar}\nW*={nstar*tau:.0f}ms",
             color=RED, fontsize=9, ha="right", va="top")
    # 外推段
    nw = list(range(12, nstar + 1))
    ax1.semilogy(nw, [resid[11] * rho ** (k - 12) for k in nw],
                 color=BLUE, lw=1.4, ls="--", alpha=0.6,
                 label=f"渐近外推 ρ={rho}（实测）")
    ax1.set_xlabel("投影迭代次数 n", fontsize=9.5)
    ax1.set_ylabel("最大残差（对数轴）", fontsize=9.5)
    ax1.set_title("图 3a  收敛动力学：线性收敛，ρ=0.933", fontsize=12)
    ax1.legend(fontsize=8.5, frameon=False)
    ax1.set_facecolor(SURF)
    ax1.grid(color=GRID, lw=0.7)
    ax1.set_axisbelow(True)
    for sp in ("top", "right"):
        ax1.spines[sp].set_visible(False)

    ax2.plot(n, dist, color=AQUA, lw=2, label="距最终解位移 ‖x(n)−x*‖∞")
    ax2.axhline(3, color=ORANGE, ls="--", lw=1.4)
    ax2.text(1.5, 3.8, "3px 阈值", color=ORANGE, fontsize=9)
    n3 = next(k for k, v in enumerate(dist, 1) if v < 3)
    ax2.axvline(n3, color=RED, ls=":", lw=1.4)
    ax2.text(n3 + 1, 120, f"n₃={n3}\nW₃={n3*tau:.1f}ms",
             color=RED, fontsize=9, va="top")
    ax2.set_xlabel("投影迭代次数 n", fontsize=9.5)
    ax2.set_ylabel("距最终布局位移 (px)", fontsize=9.5)
    ax2.set_title("图 3b  位移收敛：57 次迭代（85.5ms）才进入 3px 带",
                  fontsize=12)
    ax2.legend(fontsize=8.5, frameon=False)
    ax2.set_facecolor(SURF)
    ax2.grid(color=GRID, lw=0.7)
    ax2.set_axisbelow(True)
    for sp in ("top", "right"):
        ax2.spines[sp].set_visible(False)

    fig.tight_layout()
    fig.savefig(os.path.join(OUT, "fig3_convergence.png"), dpi=160,
                facecolor=SURF, bbox_inches="tight")
    plt.close(fig)


if __name__ == "__main__":
    fig_timelines()
    fig_displacement()
    fig_convergence()
    print("figures written to", OUT)
