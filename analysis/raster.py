#!/usr/bin/env python3
"""斜切血条的像素级实测：切角台阶与高光带宽度。

角度约定（与题面两式自洽）：theta 为切边与水平方向的夹角。
  - 台阶高度（每列竖直跌落的均值）: s = p * tan(theta)，p 为像素宽
  - 高光带宽度（垂直于斜边）:       w = H * cos(theta)，H 为血条高度

渲染模型：覆盖栅格化。切边 y = x*tan(theta)，实体在其下方；
每列点亮像素数按切边高度取整，台阶 = 相邻列点亮行数之差（像素行 × p）。
"""
import math
import sys


def lit_rows_per_column(theta_deg, H, p=1.0):
    """每列点亮的像素行数（自底边起），长度为切边水平投影所占列数。"""
    th = math.radians(theta_deg)
    t = math.tan(th)
    n_rows = int(round(H / p))
    n_cols = max(1, math.ceil(H / t / p - 1e-9))
    ks = []
    for c in range(n_cols):
        h_edge = (c + 0.5) * p * t          # 该列中心处切边离底边的高度
        k = min(n_rows, max(0, round(h_edge / p)))
        ks.append(k)
    return n_rows, n_cols, ks


def step_report(theta_deg, H, p=1.0):
    n_rows, n_cols, ks = lit_rows_per_column(theta_deg, H, p)
    deltas = [ks[i + 1] - ks[i] for i in range(n_cols - 1)]
    steps_px = [d * p for d in deltas]
    hist = {d: deltas.count(d) for d in sorted(set(deltas))}
    avg = sum(steps_px) / len(steps_px) if steps_px else 0.0
    return {
        "n_rows": n_rows, "n_cols": n_cols, "ks": ks,
        "hist": hist, "avg": avg, "max": max(steps_px, default=0.0),
    }


def ascii_render(theta_deg, H, p=1.0):
    n_rows, n_cols, ks = lit_rows_per_column(theta_deg, H, p)
    lines = []
    for r in range(n_rows - 1, -1, -1):
        lines.append("".join("#" if r < ks[c] else "." for c in range(n_cols)))
    return "\n".join(lines)


def main():
    cases = [(16, 30), (16, 60), (24, 30), (24, 60)]
    hdr = (f"{'H':>3} {'θ':>3} {'p':>3} | {'理论s=p·tanθ':>11} | "
           f"{'实测均值':>8} {'实测最大台阶':>10} {'台阶(行)分布':>14} | "
           f"{'理论w=H·cosθ':>11} {'带竖直跨度':>10}")
    print(hdr)
    print("-" * len(hdr))
    for H, deg in cases:
        for p in (1.0, 2.0):
            r = step_report(deg, H, p)
            s_th = p * math.tan(math.radians(deg))
            w_th = H * math.cos(math.radians(deg))
            span = H  # 等宽斜带在竖直方向上的跨度恰为 H
            print(f"{H:>3} {deg:>3} {p:>3.0f} | {s_th:>11.4f} | "
                  f"{r['avg']:>8.4f} {r['max']:>10.1f} {str(r['hist']):>14} | "
                  f"{w_th:>11.4f} {span:>9.0f}px")
        print()

    print("== p=1 栅格形貌（# 为实体像素）==")
    for H, deg in ((16, 30), (16, 60)):
        print(f"H={H}px, θ={deg}°:")
        print(ascii_render(deg, H, 1.0))
        print()

    s0, w0 = 1.0, 8.0
    t_lo = math.tan(math.radians(30)); t_hi = math.tan(math.radians(60))
    c_lo = math.cos(math.radians(30))
    print("== 楔形区域（演示预算 s0=1px, w0=8px）==")
    print(f"像素宽上界: p(30°)=s0/tan30={s0/t_lo:.4f}px, "
          f"p(60°)=s0/tan60={s0/t_hi:.4f}px")
    print(f"空区临界高度 H* = w0/cos30 = {w0/c_lo:.4f}px")
    for H in (16, 24):
        th_c = math.degrees(math.acos(min(1.0, w0 / H)))
        print(f"H={H}: θc=arccos(w0/H)={th_c:.2f}°")


if __name__ == "__main__":
    sys.exit(main())
