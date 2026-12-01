#!/usr/bin/env python3
"""HUD 夜间模式对比度核算。

模型：感知亮度 = 发光亮度 + 地板亮度 F，F = 环境光附加 A + 背光泄漏 L0。
对比度 C = (HUD 感知亮度) / (背景感知亮度)。

注意：H/B/L0/CMIN/RHO 为示例参数；SAMPLE_FACTOR 是现场取样的占位数据，
正式核对时替换为实测值后重跑即可。
"""
import math

H, B, L0 = 500.0, 50.0, 2.0      # cd/m²：HUD 发光、背景发光、背光泄漏地板
CMIN, RHO = 4.5, 10.0            # 最低对比度、舒适上限（HUD 感知 ≤ RHO × F）
HMAX = 500.0                     # 硬件上限

GROUPS = [40.0, 10.0, 3.0, 0.5]  # 四组环境亮度（等效 cd/m²）
SAMPLE_FACTOR = [0.97, 1.02, 0.95, 1.03]  # 占位：取样值/计算值


def F(A):
    return A + L0


def contrast(hud, kb, A):
    """hud=HUD 发光亮度，kb=背景调光系数。"""
    return (hud + F(A)) / (kb * B + F(A))


def k_current(A):
    """现策略：HUD 与背景同系数 k 一起降，k 随环境线性、下限 0.02。"""
    return min(1.0, max(0.02, A / 100.0))


def f_lo(A, kb):
    """可读性下界：C >= CMIN 所需的最小 HUD 发光亮度。"""
    return CMIN * (kb * B + F(A)) - F(A)


def f_hi(A):
    """舒适性上界：HUD 感知亮度 <= RHO × F。"""
    return (RHO - 1.0) * F(A)


def g_ideal(A, kb):
    """可用区间内的理想补偿曲线：上下界的几何中值上移 5% 作安全裕量，
    且不超舒适性上界（非线性曲线）。"""
    return min(f_hi(A), 1.05 * math.sqrt(f_lo(A, kb) * f_hi(A)))


def piecewise(A, knots, vals):
    if A <= knots[0]:
        return vals[0]
    if A >= knots[-1]:
        return vals[-1]
    for i in range(len(knots) - 1):
        if knots[i] <= A <= knots[i + 1]:
            t = (A - knots[i]) / (knots[i + 1] - knots[i])
            return vals[i] + t * (vals[i + 1] - vals[i])
    return vals[-1]


print("=" * 72)
print("1) 现策略核对：HUD 与背景同系数一起降（四组环境亮度）")
print("=" * 72)
for A, s in zip(GROUPS, SAMPLE_FACTOR):
    k = k_current(A)
    c = contrast(k * H, k, A)
    cs = c * s
    ok = "达标" if cs >= CMIN else "不达标"
    print(f"A={A:>5}  k={k:.2f}  C计算={c:5.2f}  C取样={cs:5.2f}  "
          f"对比度偏差={cs - CMIN:+.2f}  {ok}")

print()
print("同一补偿 k=0.10，仅环境不同，比值变化不定：")
for A in [0.5, 3.0, 10.0, 40.0]:
    print(f"  A={A:>5}  C={contrast(0.1 * H, 0.1, A):5.2f}")

print()
print("=" * 72)
print("2) 只降背景、HUD 不降（A=3.0 示例）")
print("=" * 72)
A = 3.0
for kb in [1.0, 0.3, 0.1]:
    c = contrast(H, kb, A)
    print(f"kb={kb:.1f}  C={c:6.2f}  HUD 感知={H + F(A):6.1f}  "
          f"舒适上限={RHO * F(A):5.1f}  {'舒适' if H + F(A) <= RHO * F(A) else '刺眼'}")

print()
print("=" * 72)
print("3) 补偿曲线可用集合（背景 kb=0.1，即 kB=5）")
print("=" * 72)
for A in [40.0, 10.0, 3.0, 2.09, 0.5]:
    lo, hi = f_lo(A, 0.1), f_hi(A)
    w = hi - lo
    note = "" if w >= 0 else "  <- 空集，需把背景再降到 kB=2"
    print(f"A={A:>6}  可用区间=[{lo:7.2f}, {hi:7.2f}]  宽度={w:7.2f}{note}")
lo0, hi0 = f_lo(0.5, 0.04), f_hi(0.5)
print(f"A=  0.5  kB=2 时: 可用区间=[{lo0:7.2f}, {hi0:7.2f}]  宽度={hi0 - lo0:7.2f}")

print()
print("=" * 72)
print("4) 分段补偿曲线：段数 N 与拟合误差（对理想曲线 g，A in [2.5, 40]，kB=5）")
print("=" * 72)
A_LO, A_HI = 2.5, 40.0
for N in [1, 2, 3, 6]:
    knots = [A_LO * (A_HI / A_LO) ** (i / N) for i in range(N + 1)]
    vals = [g_ideal(a, 0.1) for a in knots]
    err = max(abs(piecewise(2.5 + i * 0.05, knots, vals) - g_ideal(2.5 + i * 0.05, 0.1))
              for i in range(int((A_HI - A_LO) / 0.05) + 1))
    print(f"N={N}  结点={[round(a, 2) for a in knots]}")
    print(f"     补偿值={[round(v, 1) for v in vals]}  最大偏差={err:.2f}  "
          f"调参量≈{N + 1} 个结点值 + {N} 段现场取样")

print()
print("=" * 72)
print("5) 新补偿策略核对（3 段 + 暗态段，四组环境亮度）")
print("=" * 72)
knots = [A_LO * (A_HI / A_LO) ** (i / 3) for i in range(4)]
vals = [g_ideal(a, 0.1) for a in knots]
for A, s in zip(GROUPS, SAMPLE_FACTOR):
    if A >= 2.09:
        kb, f = 0.1, piecewise(A, knots, vals)
    else:  # 暗态段：背景同步再降，否则可用集合为空
        kb, f = 0.04, g_ideal(A, 0.04)
    c = contrast(f, kb, A)
    cs = c * s
    ok = "达标" if cs >= CMIN else "不达标"
    print(f"A={A:>5}  kB={kb * B:>4.1f}  补偿 f={f:6.1f}  C计算={c:5.2f}  "
          f"C取样={cs:5.2f}  偏差={cs - CMIN:+.2f}  {ok}")
