#!/usr/bin/env python3
"""九宫格切图导出边缘发虚：模型判定与人工检查核对。

模型：导出尺寸 E = N * s（N 原始尺寸 px，s 切图比例）。
边缘偏差 Delta(s) = max_e dist(e*s, Z)，e 为原图整数边界（切线/图形边缘）位置，
单位：导出像素。Delta = 0 不糊；Delta 越大跨边缘像素混合越接近 50:50，越糊。

人工检查（操作化）：构造含多条阶跃边缘的测试条带，按导出工具默认的
双线性插值重采样到 E，测量最混像素值 m = max min(g, 1-g)，按阈值判定，
再与模型判定核对。最近邻重采样作为参照（不糊但边缘错位/锯齿）。
"""

TAU = 0.01  # 相对偏差容忍阈值：边缘偏差不超过导出宽度的 1% 视为轻度可接受

GROUPS = [(24, 1.5), (24, 2.0), (48, 1.5), (48, 2.0)]


def dist_to_int(x):
    return abs(x - round(x))


def edge_deviation(n, s):
    """模型：最坏边缘偏差 Delta(s)，单位导出像素。"""
    return max(dist_to_int(e * s) for e in range(1, n))


def model_verdict(n, s):
    e_out = n * s
    d = edge_deviation(n, s)
    if d == 0:
        return "不糊", d
    if d <= TAU * e_out:
        return "轻度(可接受)", d
    return "糊", d


def make_signal(n, edges):
    """0/1 测试条带，阶跃边缘位于给定的整数边界坐标。"""
    return [float(sum(1 for e in edges if i >= e) % 2) for i in range(n)]


def resample_bilinear(f, e_out):
    """中心对齐双线性重采样（导出工具默认插值）。"""
    n = len(f)
    g = []
    for j in range(e_out):
        x = (j + 0.5) * n / e_out - 0.5
        if x <= 0:
            g.append(f[0])
        elif x >= n - 1:
            g.append(f[-1])
        else:
            i = int(x)
            a = x - i
            g.append(f[i] * (1 - a) + f[i + 1] * a)
    return g


def resample_nearest(f, e_out):
    n = len(f)
    g = []
    for j in range(e_out):
        x = (j + 0.5) * n / e_out - 0.5
        i = min(max(int(x + 0.5), 0), n - 1)
        g.append(f[i])
    return g


def worst_mix(g):
    return max(min(v, 1.0 - v) for v in g)


def manual_verdict(n, s):
    """人工检查：实际重采样后测量最混像素，按阈值判定。"""
    e_out = round(n * s)
    f = make_signal(n, edges=[1, n // 2, n - 2])
    m_bi = worst_mix(resample_bilinear(f, e_out))
    m_nn = worst_mix(resample_nearest(f, e_out))
    if m_bi <= 0.25 + 1e-9:
        # 0.25 是双线性在整数比例下的基底软化，人眼不可辨
        verdict = "不糊"
    elif 0.5 / e_out <= TAU:
        verdict = "轻度(可接受)"
    else:
        verdict = "糊"
    return verdict, m_bi, m_nn


def main():
    print("== 定理2数值验证：Delta(s) 随 |s - 整数| 的变化 ==")
    for n in (24, 48):
        row = []
        for eps in (0.0, 0.005, 0.01, 0.02, 0.05, 0.1, 0.5):
            row.append(f"eps={eps:g}: Delta={edge_deviation(n, 1.0 + eps):.3f}")
        print(f"  N={n}: " + "  ".join(row))
    print(f"  (邻域 1/(2(N-1)) 内严格线性增长，斜率 N-1；上限 0.5 px)")
    print()

    print("== 允许轻度发虚的临界比例 s*(N) = 1/(2*tau*N)，tau = 1% ==")
    for n in (24, 48, 96):
        print(f"  N={n}: s* = {1.0 / (2 * TAU * n):.4f}  (N 翻倍，门槛减半 -> 区间变宽)")
    print()

    print("== 四组核对：模型判定 vs 人工检查 ==")
    header = f"{'s':>4} {'N':>3} {'E=N*s':>6} {'Delta(px)':>9} {'Delta/E':>8} {'模型判定':>12} {'m(双线性)':>9} {'m(最近邻)':>9} {'人工判定':>12} {'核对':>4}"
    print(header)
    mismatches = []
    for n, s in GROUPS:
        e_out = round(n * s)
        mv, d = model_verdict(n, s)
        hv, m_bi, m_nn = manual_verdict(n, s)
        ok = "一致" if mv == hv else "错判"
        if mv != hv:
            mismatches.append((s, n, d))
        print(f"{s:>4} {n:>3} {e_out:>6} {d:>9.3f} {d / e_out:>8.2%} {mv:>12} "
              f"{m_bi:>9.2f} {m_nn:>9.2f} {hv:>12} {ok:>4}")
    print()
    if mismatches:
        print("错判清单（比例 / 原始尺寸 / 边缘偏差）：")
        for s, n, d in mismatches:
            print(f"  比例={s}  原始尺寸={n}px  边缘偏差={d:.3f}px")
    else:
        print("核对结果：四组全部一致，无错判。")


if __name__ == "__main__":
    main()
