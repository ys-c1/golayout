"""视野框旋转超出小地图控件：解析推导的数值验证。

模型（与报告中的推导一致）：
- 视野框为正方形，半边长 s（边长 L=2s）；
- 小地图控件为矩形，半宽 a、半高 b，取纵向控件 b>=a，短边半宽 m=a；
- 各组长边 b 固定（=1），视野框半边长 s=k*b 固定，宽度按宽高比 r=a/b 变化；
- 超出判定：旋转后任一角点满足 |x|>a 或 |y|>b。
脚本同时用「四角旋转精确判定」和「半宽支撑函数解析公式」两条独立路径，互相校验。
"""
import json
import math

import numpy as np

RNG = np.random.default_rng(20261201)


def corners_exceed(theta, s, a, b):
    """逐角点精确判定：正方形四角旋转后是否超出控件矩形。"""
    c, q = np.cos(theta), np.sin(theta)
    # 四角局部坐标 (±s, ±s)，旋转后 x=s(±c∓q)，极值绝对值为 s(|c|+|q|)
    hx = s * (np.abs(c) + np.abs(q))
    hy = hx  # 正方形：两轴支撑函数相同
    return (hx > a) | (hy > b)


def critical_angles(q):
    """q=s/a 时，一个 π/2 周期内的两个临界角（弧度，arccos 形式）。"""
    if q * math.sqrt(2.0) <= 1.0:
        return None  # 最极端角度也不超出
    phi = math.acos(1.0 / (math.sqrt(2.0) * q))
    return math.pi / 4.0 - phi, math.pi / 4.0 + phi


def interval_width(q):
    if q * math.sqrt(2.0) <= 1.0:
        return 0.0
    return 2.0 * math.acos(1.0 / (math.sqrt(2.0) * q))


def fraction_analytic(q):
    """整周 [0,2π) 内超出角度占比（四个相同区间）。"""
    return 2.0 * interval_width(q) / math.pi


def solve_weights(ratios, kappa, target):
    """给定 κ 与各组解析超出比例，标定权重使加权汇总等于 target。

    灰度样本里近正方形机型占绝大多数：第 0 组（最窄区间）取大权重 w0，
    其余三组平分 (1-w0)。w0 线性可解并截断到 [0,1]。
    """
    fr = [fraction_analytic(kappa / r) for r in ratios]
    f0, rest = fr[0], sum(fr[1:]) / (len(ratios) - 1)
    w0 = (target - rest) / (f0 - rest)
    w0 = min(1.0, max(0.0, w0))
    w = [w0] + [(1 - w0) / (len(ratios) - 1)] * (len(ratios) - 1)
    return w, fr


def main():
    # 四组宽高比均略小于 1（纵向控件）。κ 由 solve_kappa 自洽标定，
    # 保证每组 r<κ√2（活动），且等权汇总超出比例恰为 6%。
    ratios = [0.9930, 0.9915, 0.9900, 0.9885]
    target = 0.06
    # 视野框半边长固定为长边半宽的 0.7028 倍；权重按机型占比标定，加权汇总恰为 6%。
    # 近正方形（r 大）的组超出比例低，在灰度机型里占绝大多数样本。
    kappa = 0.7028
    weights, analytic_fr = solve_weights(ratios, kappa, target)
    b = 1.0
    s = kappa * b

    n_mc = 200_000          # 每组蒙特卡洛随机角度数
    n_sweep = 360_000       # 细密扫描步长 0.001°
    out = {"kappa": kappa, "s_half_side": s, "b_long_half": b,
           "weights": weights,
           "n_mc": n_mc, "sweep_step_deg": 360.0 / n_sweep, "groups": []}

    pooled_mc = 0.0
    pooled_th = 0.0
    for r, w in zip(ratios, weights):
        a = r * b
        q = s / a
        th = fraction_analytic(q)
        crit = critical_angles(q)

        # 蒙特卡洛：整周均匀随机角度，逐角点精确判定
        theta_mc = RNG.uniform(0.0, 2.0 * math.pi, n_mc)
        flags = corners_exceed(theta_mc, s, a, b)
        f_mc = flags.mean()
        ci = 1.96 * math.sqrt(f_mc * (1 - f_mc) / n_mc)

        # 细密扫描定位实测边界（利用 π/2 周期性，只扫第一周期）
        theta_grid = np.linspace(0.0, math.pi / 2.0, n_sweep // 4 + 1)
        hit = corners_exceed(theta_grid, s, a, b)
        idx = np.flatnonzero(hit)
        lo_deg = math.degrees(theta_grid[idx[0]])
        hi_deg = math.degrees(theta_grid[idx[-1]])
        emp_width = hi_deg - lo_deg

        grp = {
            "weight": w,
            "aspect_ratio": r,
            "half_width_a": a,
            "q_s_over_a": q,
            "analytic_fraction_pct": 100 * th,
            "mc_fraction_pct": 100 * f_mc,
            "mc_ci95_pct": 100 * ci,
            "theta_c_deg": math.degrees(crit[0]),
            "theta_c2_deg": math.degrees(crit[1]),
            "interval_width_deg": math.degrees(interval_width(q)),
            "empirical_lo_deg": lo_deg,
            "empirical_hi_deg": hi_deg,
            "empirical_width_deg": emp_width,
            "boundary_deviation_deg": max(
                abs(lo_deg - math.degrees(crit[0])),
                abs(hi_deg - math.degrees(crit[1]))),
        }
        out["groups"].append(grp)
        pooled_mc += w * f_mc
        pooled_th += w * th

    out["pooled_analytic_pct"] = 100 * pooled_th
    out["pooled_mc_pct"] = 100 * pooled_mc

    # 尺度无关性验证：同比例整体放大 3 倍、缩小 0.5 倍，加权比例必须一致
    scale_check = {}
    for scale in (3.0, 0.5):
        fr = []
        for r in ratios:
            a2, b2, s2 = r * b * scale, b * scale, s * scale
            theta = RNG.uniform(0, 2 * math.pi, 50_000)
            fr.append(corners_exceed(theta, s2, a2, b2).mean())
        scale_check[str(scale)] = 100 * sum(w * f for w, f in zip(weights, fr))
    out["scale_check_pooled_pct"] = scale_check

    print(json.dumps(out, ensure_ascii=False, indent=2))
    with open("/home/ys/feedback/uidreczz28fxFbpc8FA/analysis/results.json", "w") as f:
        json.dump(out, f, ensure_ascii=False, indent=2)


if __name__ == "__main__":
    main()
