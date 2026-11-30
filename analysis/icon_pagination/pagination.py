# -*- coding: utf-8 -*-
"""图标集三页排版：每页容量取整、跨页切图计数与余量测量。

背景（机型适配表口径）：
  页宽 W、页高 H，正方形图标边长 a，行高 r（本实验 r=a，方形栅格）。
  图标按行优先在连续画布上排布，画布每过 H px 切成一页；
  图标中心在边界两侧且其纵向跨度越过边界 => 该图标被切两半。

仓库内没有适配表原文与四组边长的真机实测数据，本脚本按固定参数建立确定性的
"测量装置"（与 hpbar_drift 任务同口径）：公式列用 Fraction 精确推导，
仿真列逐图标做几何判定，两者之差即与实测同口径的偏差。真机数据到位后
只需替换常量 W/H/N 与边长列表，公式与判定不变。

运行：python3 -I analysis/icon_pagination/pagination.py
"""

import csv
import math
import os
from fractions import Fraction

# ---------------- 实验参数（适配表到位后只改这里） ----------------
W = 360          # 页宽 px
H = 720          # 页高 px
N = 150          # 图标总数（a=60 时 150/50=3 页整，正好"共三页"）
EDGES = [56, 60, 64, 72]   # 四组边长 px，r=a
A_LO, A_HI = 40, 100       # 边长取值区间，用于容量跳变集合枚举


def per_page(w, h, a, r):
    """公式 1：每页可容纳数 = floor(W/a) * floor(H/r)，先各自向下取整再相乘。"""
    nx, ny = w // a, h // r
    return nx, ny, nx * ny


def nominal(w, h, a, r):
    """不取整的名义容量（连续化）。"""
    return Fraction(w, a) * Fraction(h, r)


def page_count(n, cap):
    """正确排版（整图标换页）所需页数 = ceil(N / C)。"""
    return math.ceil(Fraction(n, cap))


# ---------------- 切图：解析公式（独立实现 A） ----------------
def cuts_formula(n, w, h, a, r):
    """跨页切图标数。

    内部页边界 b = kH (k=1,2,...)，行 j 的纵向跨度 [jr, jr+a)。
    边界切过行 j 当且仅当 jr < kH < jr+a；该行实际存在需 jr < 最后一行起点。
    每个被切行有 floor(W/a) 个图标（不足一行的尾行按实际个数计）。
    """
    nx = w // a
    rows = -((-n) // nx)                            # ceil(n/nx)，整数运算
    total = 0
    boundaries = []
    k = 1
    while k * h < rows * r:                    # 边界落在画布内才可能切到图标
        b = k * h
        # 被切行：j*r < b < j*r+a，且 j < rows
        j_lo = b // r                         # 候选行（jr <= b 的最大 j）
        for j in (j_lo - 1, j_lo, j_lo + 1):
            if j < 0 or j >= rows:
                continue
            if j * r < b < j * r + a:
                in_row = min(nx, n - j * nx)  # 尾行可能不足 nx 个
                total += in_row
                boundaries.append((k, b, j, in_row))
        k += 1
    return total, boundaries


# ---------------- 切图：逐图标几何仿真（独立实现 B，即"实测"列） ----------------
def cuts_sim(n, w, h, a, r):
    """逐图标放置并判定每个内部页边界是否切开其纵向跨度。"""
    nx = w // a
    total = 0
    detail = []
    for i in range(n):
        row, col = divmod(i, nx)
        y0, y1 = row * r, row * r + a
        x0 = col * a
        k = 1
        while k * h <= y1:
            b = k * h
            if y0 < b < y1:                   # 严格越过边界才算切两半
                total += 1
                detail.append((i, row, col, x0, y0, y1, b))
            k += 1
    return total, detail


def margin(w, h, a, r):
    """物理余量：右侧余 s px、底部余 t px，以及归一化余数 alpha/beta。"""
    nx, s = divmod(w, a)
    ny, t = divmod(h, r)
    return nx, ny, s, t, Fraction(s, a), Fraction(t, r)


def capacity_jump_set(w, h, lo, hi):
    """枚举边长 a 在 [lo,hi] 内每页容量 C(a) 的取值与跳变点（r=a 方形栅格）。

    nx=floor(W/a) 在 a 越过 W/k 时下跳；ny 同理（r=a）。
    全部阈值的并集把区间切成若干段，段内容量恒定，阈值处发生跳变。
    """
    thresholds = set()
    for k in range(1, w // lo + 2):
        x = Fraction(w, k)
        if lo <= x <= hi:
            thresholds.add(("nx", x))
    for k in range(1, h // lo + 2):
        y = Fraction(h, k)
        if lo <= y <= hi:
            thresholds.add(("ny", y))
    cuts = sorted({x for _, x in thresholds})
    table = []
    prev_c = None
    points = [Fraction(lo)] + cuts + [Fraction(hi)]
    for i in range(len(points) - 1):
        mid = (points[i] + points[i + 1]) / 2
        if mid < lo or mid > hi or mid == points[i + 1]:
            mid = points[i] + Fraction(1, 10 ** 6)
        nx, ny, c = per_page(w, h, mid, mid)
        if c != prev_c:
            table.append((points[i], points[i + 1], nx, ny, c))
            prev_c = c
    value_set = sorted({row[4] for row in table})
    return cuts, table, value_set


def main():
    here = os.path.dirname(os.path.abspath(__file__))
    rows = []
    print("=" * 78)
    print(f"页 {W}x{H}px，N={N} 个图标，行高 r=a；每页容量 C=floor(W/a)*floor(H/a)")
    print("=" * 78)

    for a in EDGES:
        nx, ny, cap = per_page(W, H, a, a)
        nom = nominal(W, H, a, a)
        delta = nom - cap                                   # 容量偏差（名义-可见）
        pages = page_count(N, cap)
        empty_last = pages * cap - N                        # 正确排版下末页空格
        nxx, nyy, s, t, alpha, beta = margin(W, H, a, a)
        c_formula, bnds = cuts_formula(N, W, H, a, a)
        c_sim, detail = cuts_sim(N, W, H, a, a)
        assert nxx == nx and nyy == ny
        assert c_formula == c_sim, (a, c_formula, c_sim)    # 两独立实现必须一致

        # 取整损失（归一化余数之和）与二维恒等式核对
        loss1 = alpha + beta
        delta_check = ny * alpha + nx * beta + alpha * beta
        assert abs(float(delta - delta_check)) < 1e-12

        cut_frac = {Fraction(1, 2): 0, Fraction(1): 0}
        for (_, b, j, in_row) in bnds:
            top = b - j * a
            frac_top = Fraction(top, a)                     # 上页保留比例
            if frac_top == Fraction(1, 2):
                cut_frac[Fraction(1, 2)] += in_row
            else:
                cut_frac[Fraction(1)] += in_row

        print(f"\n--- a={a}px ---")
        print(f"  nx=floor({W}/{a})={nx} 余{s}px (α={alpha})；"
              f"ny=floor({H}/{a})={ny} 余{t}px (β={beta})")
        print(f"  可见容量 C={nx}×{ny}={cap}；名义容量={float(nom):.4f}；"
              f"容量偏差 δ={float(delta):.4f} 格")
        print(f"  取整损失 α+β={float(loss1):.4f}（余数之和，零 ⇔ 两轴均整除）；"
              f"二维恒等式 δ=nyα+nxβ+αβ={float(delta_check):.4f}")
        print(f"  正确排版页数 ceil({N}/{cap})={pages}，末页空格 {empty_last}；"
              f"切图: 公式={c_formula} 仿真={c_sim} 一致")
        for (kk, b, j, in_row) in bnds:
            top = b - j * a
            print(f"    边界 k={kk} @y={b} 切行 j={j}（行跨度[{j*a},{j*a+a})，"
                  f"上页留 {top}/{a}）共 {in_row} 个图标")

        rows.append({
            "edge_a": a,
            "nx": nx, "ny": ny, "capacity_c": cap,
            "nominal": f"{float(nom):.6f}",
            "delta_slots": f"{float(delta):.6f}",
            "alpha_W_over_a_rem": f"{float(alpha):.6f}",
            "beta_H_over_a_rem": f"{float(beta):.6f}",
            "margin_right_px": s, "margin_bottom_px": t,
            "pages": pages, "empty_last": empty_last,
            "cuts_formula": c_formula, "cuts_sim": c_sim,
            "half_icons": cut_frac[Fraction(1, 2)],
            "non_half_icons": cut_frac[Fraction(1)],
            "agree": c_formula == c_sim,
        })

    # ---------------- 容量取值集合与跳变 ----------------
    cuts, table, value_set = capacity_jump_set(W, H, A_LO, A_HI)
    print("\n" + "=" * 78)
    print(f"边长 a∈[{A_LO},{A_HI}] 时 C(a) 的取值集合（去重升序）：{value_set}")
    print(f"跳变阈值（a 越过即下跳）：{[str(x) for x in cuts]}")
    print("-" * 78)
    print(f"{'区间起 a>':>10} {'区间止 a<=':>10} {'nx':>3} {'ny':>3} {'C':>4}")
    for lo, hi, nx, ny, c in table:
        print(f"{str(lo):>10} {str(hi):>10} {nx:>3} {ny:>3} {c:>4}")

    # ---------------- 余量随比例变化扫描 ----------------
    print("\n" + "=" * 78)
    print("余量扫描：ρx=W/a 接近整数时 α={ρx}→0；α+β 在整除点取最小 0")
    print("-" * 78)
    sweep = [a for a in range(40, 101, 4)]
    for a in sweep:
        _, _, _, _, alpha, beta = margin(W, H, a, a)
        flag = " <- 整除点，余量最小" if alpha == 0 and beta == 0 else ""
        print(f"  a={a:>3}  W/a={float(Fraction(W, a)):8.4f}  H/a="
              f"{float(Fraction(H, a)):8.4f}  α={float(alpha):.4f} β="
              f"{float(beta):.4f} α+β={float(alpha + beta):.4f}{flag}")

    # ---------------- 落盘 ----------------
    csv_path = os.path.join(here, "pagination_measurements.csv")
    with open(csv_path, "w", newline="", encoding="utf-8") as f:
        w = csv.DictWriter(f, fieldnames=list(rows[0].keys()))
        w.writeheader()
        w.writerows(rows)
    print(f"\n已写出 {csv_path}")


if __name__ == "__main__":
    main()
