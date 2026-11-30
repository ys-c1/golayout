"""数值实验：全网格残差扫描、周期对齐角计数（反比验证）、四组角度分级表。

运行：python3 -I analysis.py <out_dir>
"""

from __future__ import annotations

import csv
import math
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import numpy as np

from common import (
    BLUE, GRID, GROUP_ANGLES_DEG, GROUP_NAMES, INK, INK2, MARKERS_160, MAX_RESIDUAL,
    MUTED, ORANGE, STATUS, SURFACE, YELLOW, blur_level, frac_dist, grid_points,
    marker_stats, residual, rotate_point,
)
from pilplot import Canvas, Plot, legend, font

TAU = 0.25  # “可视为对齐”的残差阈值（px）：小于 1/4 像素
DTHETA_DEG = 0.1       # 残差曲线 / 最坏角扫描步长
DTHETA_FINE_DEG = 0.01  # 对齐角计数用细栅格步长
PERIOD_DEG = 90.0  # 正方形地图 90° 旋转对称，即一个周期


def _grid_xy(n: int) -> tuple[np.ndarray, np.ndarray]:
    r = n // 2
    us, vs = np.meshgrid(np.arange(-r, r), np.arange(-r, r), indexing="ij")
    return us.astype(np.float64), vs.astype(np.float64)


def _max_residual_series(n: int, step_deg: float) -> tuple[np.ndarray, np.ndarray]:
    """返回 (角度数组(度), 每个角度上全网格最大残差数组)，向量化实现。"""
    us, vs = _grid_xy(n)
    k = int(round(PERIOD_DEG / step_deg)) + 1
    thetas = np.deg2rad(np.arange(k) * step_deg)
    c, s = np.cos(thetas), np.sin(thetas)
    out = np.empty(k)
    for i in range(k):
        x = us * c[i] - vs * s[i]
        y = us * s[i] + vs * c[i]
        d = np.hypot(x - np.rint(x), y - np.rint(y))
        out[i] = d.max()
    return np.rad2deg(thetas), out


def worst_angle_scan(n: int) -> tuple[float, float, list[tuple[float, float]]]:
    """以 0.1° 步进扫描全网格最大残差，找最坏角。"""
    tdeg, dmax = _max_residual_series(n, DTHETA_DEG)
    i = int(dmax.argmax())
    curve = list(zip(tdeg.tolist(), dmax.tolist()))
    return float(tdeg[i]), float(dmax[i]), curve


def count_aligned_angles(n: int, tau: float = TAU) -> tuple[int, list[float]]:
    """一个周期内、细栅格 (0.01°) 上全网格最大残差 ≤ τ 的角度个数。"""
    tdeg, dmax = _max_residual_series(n, DTHETA_FINE_DEG)
    aligned = tdeg[dmax <= tau + 1e-12].tolist()
    return len(aligned), aligned


def part_b_edge_exact(n: int) -> list[tuple[float, int, int]]:
    """连续枚举：边缘点 (R,0) 旋转后落到整数格点的全部角度（勾股角）。

    条件 R(cosθ,sinθ)=(a,b) 为整数，即 a²+b²=R²；不依赖角度栅格，
    避免 36.87° 这类不落在 0.1° 栅格上的角度被漏检。
    """
    r = n // 2
    found = []
    for a in range(r + 1):
        b2 = r * r - a * a
        b = int(round(math.sqrt(b2)))
        if b * b == b2:
            tdeg = math.degrees(math.atan2(b, a))
            if 0.0 - 1e-12 <= tdeg <= 90.0 + 1e-12:
                found.append((tdeg, a, b))
    return sorted(set(found))


def fig_residual_curve(curve_160: list[tuple[float, float]], out: str,
                       groups: list[float], worst: tuple[float, float]) -> None:
    xs = [p[0] for p in curve_160]
    ys = [p[1] for p in curve_160]
    cv = Canvas(1280, 720, "N = 160 地图：一个旋转周期内的亚像素残差扫描（0.1° 步进）")
    p = Plot(cv, (100, 110, 1230, 600), (0, 90), (0, MAX_RESIDUAL + 0.06))
    p.frame(list(range(0, 91, 10)), [0, 0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7],
            xlabel="地图旋转角 θ（度）", ylabel="最大锚点残差 δmax（px）",
            xfmt=lambda v: f"{v:.0f}", yfmt=lambda v: f"{v:.1f}")
    p.plot_line(xs, ys, BLUE, width=2)
    p.hline(TAU, STATUS["good"], width=2, dash=(7, 5))
    p.hline(0.5, MUTED, width=1, dash=(2, 4))
    cv.text((1234, p.px(0, 0.5)[1]), "0.5 px", fill=MUTED, size="small", anchor="lm")
    # 四组角度竖线：G1/G4 标在轴上方，G2/G3 标在轴下方，避免与刻度文字相撞
    for i, (g, name) in enumerate(zip(groups, GROUP_NAMES)):
        p.vline(g, ORANGE if name != "G4" else STATUS["critical"], width=1, dash=(4, 4))
        if name in ("G1", "G4"):
            qx, qy = p.px(g, MAX_RESIDUAL + 0.045)
            cv.text((qx, qy), name, fill=STATUS["critical"] if name == "G4" else INK2,
                    size="axis", anchor="mm")
        else:
            qx, _ = p.px(g, 0)
            cv.text((qx, 642), name, fill=INK2, size="small", anchor="ma")
    p.arrow(worst[0] - 22, worst[1] - 0.085, worst[0], worst[1], STATUS["critical"], width=2)
    tx, ty = p.px(worst[0] - 22, worst[1] - 0.085)
    cv.text((tx, ty - 8),
            f"全周期最坏角 {worst[0]:.1f}°\nδmax = {worst[1]:.3f} px",
            fill=STATUS["critical"], size="small")
    legend(cv.d, (120, 130),
           [(BLUE, "全网格最大锚点残差 δmax (px)"),
            (STATUS["good"], f"对齐阈值 τ = {TAU} px（虚线）"),
            (ORANGE, "G2/G3 展示角（点划线）"),
            (STATUS["critical"], "G4 展示角（点划线）")],
            font(13), row_h=22)
    cv.save(out)


def polyfit_slope(xs: list[float], ys: list[float]) -> tuple[float, float]:
    n = len(xs)
    mx, my = sum(xs) / n, sum(ys) / n
    sxx = sum((x - mx) ** 2 for x in xs)
    sxy = sum((x - mx) * (y - my) for x, y in zip(xs, ys))
    slope = sxy / sxx
    return slope, my - slope * mx


def fig_count_inverse(rows: list[dict], out: str) -> None:
    ns = [r["N"] for r in rows]
    ks = [r["K"] for r in rows]
    cv = Canvas(1400, 620, "对齐角个数随地图尺寸衰减（一个 90° 周期，τ = 0.25 px）")

    # 左图：K vs N，手工对数（底 2）坐标
    p1 = Plot(cv, (90, 100, 680, 520),
              (math.log2(min(ns)) - 0.3, math.log2(max(ns)) + 0.3),
              (0, max(ks) * 1.15))
    p1.frame([math.log2(n) for n in ns],
             [0, 25, 50, 75, 100, 125, 150, 175, 200],
             xlabel="地图边长 N（px，对数轴）", ylabel="一个周期内对齐角个数 K",
             xfmt=lambda v: f"{2 ** v:g}", yfmt=lambda v: f"{v:.0f}")
    logn = [math.log2(n) for n in ns]
    p1.plot_line(logn, ks, BLUE, width=2)
    for x, y in zip(logn, ks):
        p1.marker(x, y, BLUE, r=5)
    ref_n, ref_k = ns[0], ks[0]
    xlo, xhi = math.log2(min(ns)) - 0.3, math.log2(max(ns)) + 0.3
    p1.plot_line([xlo, xhi], [ref_k * ref_n / 2 ** xlo, ref_k * ref_n / 2 ** xhi],
                 ORANGE, width=2)
    legend(cv.d, (110, 112),
           [(BLUE, "实测对齐角个数 K"),
            (ORANGE, f"反比参考线 K·N = {ref_k * ref_n:.0f}")],
           font(13), row_h=22)

    # 右图：log2 坐标 + 拟合斜率
    logk = [math.log2(max(k, 0.5)) for k in ks]
    p2 = Plot(cv, (780, 100, 1360, 520),
              (min(logn) - 0.3, max(logn) + 0.3),
              (min(logk) - 0.4, max(logk) + 0.5))
    p2.frame(logn, [0, 1, 2, 3, 4, 5],
             xlabel="log₂ N", ylabel="log₂ K",
             xfmt=lambda v: f"{v:.1f}", yfmt=lambda v: f"{v:.0f}")
    slope, intercept = polyfit_slope(logn, logk)
    xx = [min(logn) - 0.3, max(logn) + 0.3]
    p2.plot_line(xx, [slope * x + intercept for x in xx], ORANGE, width=2)
    for x, y, n in zip(logn, logk, ns):
        p2.marker(x, y, BLUE, r=5)
        p2.annotate(x, y, f"N={n}", dx=8, dy=-8)
    cv.text((800, 118), f"拟合斜率 = {slope:.2f}（理论 −1.00）",
            fill=INK, size="axis")
    cv.save(out)


def fig_group_table(stats_by_group: dict[str, list], out: str) -> None:
    level_color = {"L0": STATUS["good"], "L1": STATUS["warn"],
                   "L2": STATUS["serious"], "L3": STATUS["critical"]}
    cv = Canvas(1420, 1030, "四组旋转角下 13 个标记的文字模糊度（N = 160）")
    boxes = [(115, 100, 690, 470), (790, 100, 1365, 470),
             (115, 530, 690, 900), (790, 530, 1365, 900)]
    for box, (gname, theta_deg) in zip(boxes, zip(GROUP_NAMES, GROUP_ANGLES_DEG)):
        stats = stats_by_group[gname]
        p = Plot(cv, box, (-0.6, len(stats) - 0.4), (0, MAX_RESIDUAL + 0.05))
        p.frame([], [0, 0.25, 0.45, 0.60, 0.7],
                ylabel="锚点残差 δ（px）", yfmt=lambda v: f"{v:.2f}")
        for bnd in (0.25, 0.45, 0.60):
            p.hline(bnd, MUTED, width=1, dash=(2, 4))
        bw = 0.62
        for i, s in enumerate(stats):
            x0, y0 = p.px(i - bw / 2, 0)
            x1, y1 = p.px(i + bw / 2, s.delta)
            cv.d.rectangle([x0, y1, x1, y0], fill=level_color[s.level],
                           outline=SURFACE, width=1)
            cv.d.text(((x0 + x1) / 2, box[3] + 6), s.label,
                      fill=INK2, font=cv.f_tick, anchor="ma")
        cv.text((box[0], box[1] - 12), f"{gname}：θ = {theta_deg:.4f}°",
                fill=INK, size="axis")
    items = [(STATUS["good"], "L0 对齐 δ≤0.25"),
             (STATUS["warn"], "L1 轻度 δ≤0.45"),
             (STATUS["serious"], "L2 中度 δ≤0.60"),
             (STATUS["critical"], f"L3 重度 δ≤{MAX_RESIDUAL:.3f}")]
    f_leg = font(14)
    widths = [cv.d.textlength(t, font=f_leg) for _, t in items]
    total = sum(w + 60 for w in widths) - 20
    x = (cv.w - total) // 2
    for (color, label), w in zip(items, widths):
        cv.d.rectangle([x, 956, x + 16, 972], fill=color)
        cv.d.text((x + 22, 964), label, fill=INK, font=f_leg, anchor="lm")
        x += 60 + w
    cv.save(out)


def main(out_dir: str) -> None:
    fig_dir = os.path.join(out_dir, "figs")
    data_dir = os.path.join(out_dir, "data")
    os.makedirs(fig_dir, exist_ok=True)
    os.makedirs(data_dir, exist_ok=True)

    # ---- 全周期最坏角扫描（N=160），用于图1标注 ----
    worst_theta, worst_d, curve = worst_angle_scan(160)
    print(f"[scan] N=160 全网格最坏角 θ*={worst_theta:.1f}° δmax={worst_d:.4f} px")

    with open(os.path.join(data_dir, "residual_curve_160.csv"), "w", newline="") as f:
        w = csv.writer(f)
        w.writerow(["theta_deg", "delta_max_px"])
        w.writerows(curve)

    # ---- Part B：边缘点整数对齐的勾股角（连续枚举，不走角度栅格）----
    pyth = part_b_edge_exact(160)
    print("[partB] R=80 边缘整数对齐角（0..90°，连续枚举）: "
          + ", ".join(f"{t:.4f}°->({a},{b})" for t, a, b in pyth))
    with open(os.path.join(data_dir, "pythagorean_angles_R80.csv"), "w", newline="") as f:
        w = csv.writer(f)
        w.writerow(["theta_deg", "screen_a", "screen_b", "check_a2+b2=R2"])
        for t, a, b in pyth:
            w.writerow([f"{t:.6f}", a, b, a * a + b * b])

    # ---- Part C：对齐角计数 vs 尺寸（0.01° 细栅格）----
    sizes = [20, 40, 80, 160, 320, 640]
    rows = []
    for n in sizes:
        k, angles = count_aligned_angles(n)
        rows.append({"N": n, "K": k, "KN": k * n, "angles": angles})
        show = angles if len(angles) <= 12 else angles[:6] + ["…"] + angles[-6:]
        print(f"[partC] N={n:4d}  K={k:3d}  K·N={k * n:6d}  角度={show}")
    with open(os.path.join(data_dir, "aligned_counts.csv"), "w", newline="") as f:
        w = csv.writer(f)
        w.writerow(["N", "K_aligned_per_90deg", "K_times_N",
                    f"grid_step_deg={DTHETA_FINE_DEG}", "aligned_angles_deg"])
        for r in rows:
            w.writerow([r["N"], r["K"], r["KN"], "",
                        " ".join(f"{a:.2f}" for a in r["angles"])])
    # 解析参考：近 0° 的容差带半宽 Δθ ≈ τ/(R√2)（弧度），整周期两端各一带，
    # 换算到细栅格上的角度个数 K_theory
    theory = [(n, 2 * TAU / ((n / 2) * math.sqrt(2))
               / math.radians(DTHETA_FINE_DEG) + 1)
              for n in sizes]
    with open(os.path.join(data_dir, "aligned_counts_theory.csv"), "w", newline="") as f:
        w = csv.writer(f)
        w.writerow(["N", "K_theory_continuous_plus1"])
        for n, kth in theory:
            w.writerow([n, f"{kth:.2f}"])

    # ---- Part D：四组角度 × 13 标记 ----
    stats_by_group: dict[str, list] = {}
    detail_rows = []
    for gname, tdeg in zip(GROUP_NAMES, GROUP_ANGLES_DEG):
        stats = marker_stats(160, tdeg, MARKERS_160)
        stats_by_group[gname] = stats
        for s in stats:
            detail_rows.append([gname, f"{tdeg:.6f}", s.label, s.u, s.v,
                                f"{s.x:.4f}", f"{s.y:.4f}", f"{s.delta:.4f}", s.level])
        dmax = max(s.delta for s in stats)
        dmean = sum(s.delta for s in stats) / len(stats)
        print(f"[partD] {gname} θ={tdeg:.4f}° δmax={dmax:.4f} δmean={dmean:.4f} "
              f"分级分布=" +
              ", ".join(f"{lv}:{sum(1 for s in stats if s.level == lv)}"
                        for lv in ("L0", "L1", "L2", "L3")))
    with open(os.path.join(data_dir, "group_marker_detail.csv"), "w", newline="") as f:
        w = csv.writer(f)
        w.writerow(["group", "theta_deg", "marker", "u", "v", "screen_x",
                    "screen_y", "delta_px", "blur_level"])
        w.writerows(detail_rows)

    # ---- 图表 ----
    fig_residual_curve(curve, os.path.join(fig_dir, "fig1_residual_curve.png"),
                       GROUP_ANGLES_DEG, (worst_theta, worst_d))
    fig_count_inverse(rows, os.path.join(fig_dir, "fig2_count_inverse.png"))
    fig_group_table(stats_by_group, os.path.join(fig_dir, "fig3_group_blur_bars.png"))
    print("[figs] written to", fig_dir)


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else ".")
