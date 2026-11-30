#!/usr/bin/env python3
"""HUD 全屏/窗口化切换过渡帧预算核验。

仅用标准库；以 python3 -I scripts/transition_budget.py 运行。
核验 docs/hud-transition-budget.md 中的全部数值：
  1. 望远镜求和：任意单调缓动的总位移恒等于差量 d；
  2. 单帧 <=2 px 等价于 d <= 2N，可摊平上限随时长线性增长；
  3. 节奏上限 0.3 s 内单段最大差量 36 px，超限必须分段；
  4. 段数下界 m_min = ceil(d / 36)；
  5. 四组差量 (24/96 px × 瞬切/过渡) 的逐帧位移与偏差。
"""
import math

FPS = 60
VMAX = 2.0          # px/帧
TMAX = 0.3          # s
NMAX = round(FPS * TMAX)
DMAX_SEG = VMAX * NMAX  # 单段可摊平差量上限 = 36 px

failures = []


def check(name, got, want):
    ok = got == want
    print(f"[{'PASS' if ok else 'FAIL'}] {name}: got={got!r} want={want!r}")
    if not ok:
        failures.append(name)


def ceil_div(a, b):
    return -((-a) // b)


def largest_remainder_schedule(d, n):
    """把整数差量 d 摊到 n 帧，余数均布（与文档逐帧表一致），返回每帧位移。"""
    base, rem = divmod(d, n)
    # +1 均布：0 基下标 floor((k+0.5)*n/rem)，n=18,rem=6 时落在帧 2,5,8,11,14,17
    extra = {math.floor((k + 0.5) * n / rem) for k in range(rem)}
    return [base + (1 if i in extra else 0) for i in range(n)]


def positions(steps):
    p, out = 0, [0]
    for s in steps:
        p += s
        out.append(p)
    return out


def monotonic_easing_schedule(d, n, kind):
    """连续缓动的解析帧位移（不取整），用于验证总位移不变性。"""
    frames = []
    for k in range(1, n + 1):
        if kind == "linear":
            s_prev, s = (k - 1) / n, k / n
        elif kind == "smoothstep":
            s = lambda t: 3 * t * t - 2 * t ** 3
            s_prev, s = s((k - 1) / n), s(k / n)
        else:
            raise ValueError(kind)
        frames.append(d * (s - s_prev))
    return frames


print("== 1. 可摊平上限随帧数/时长线性增长 ==")
for t in (0.1, 0.2, 0.3):
    n = round(FPS * t)
    check(f"d*({t:.1f}s) == 2N", VMAX * n, {0.1: 12.0, 0.2: 24.0, 0.3: 36.0}[t])
check("Nmax = f*Tmax", NMAX, 18)
check("单段最大差量 d*_max", DMAX_SEG, 36.0)

print("\n== 2. 望远镜求和：总位移与缓动、帧数无关 ==")
for d in (24, 96):
    for n in (1, 12, 18, 48):
        for kind in ("linear", "smoothstep"):
            total = sum(monotonic_easing_schedule(d, n, kind))
            check(f"d={d} N={n} {kind} 总位移", round(total, 9), float(d))

print("\n== 3. 匀速摊分极小化峰值帧位移 ==")
for d, n in ((24, 12), (96, 48)):
    lin = monotonic_easing_schedule(d, n, "linear")
    sm = monotonic_easing_schedule(d, n, "smoothstep")
    check(f"d={d} 匀速峰值={d / n:.2f} 不大于 smoothstep 峰值",
          max(lin) <= max(sm) + 1e-12, True)
    check(f"d={d} 匀速各帧 <=2px", max(lin) <= VMAX + 1e-12, True)

print("\n== 4. 反解：最少帧数/最短时长/段数下界 ==")
for d, want_n, want_t, want_m in ((24, 12, 0.20, 1), (96, 48, 0.80, 3)):
    n_min = ceil_div(d, int(VMAX))
    check(f"d={d} N_min=ceil(d/2)", n_min, want_n)
    check(f"d={d} T_min=N_min/60", round(n_min / FPS, 4), want_t)
    check(f"d={d} 单段可行(d<=36)", d <= DMAX_SEG, d <= 36)
    m_min = math.ceil(d / DMAX_SEG)
    check(f"d={d} m_min=ceil(d/36)", m_min, want_m)

print("\n== 5. 四组差量逐帧位移（与录屏相扣）==")
groups = {
    "A 24px 瞬切":       (24, [24]),
    "B 24px 单段12帧":   (24, [2] * 12),
    "C 96px 瞬切":       (96, [96]),
    "D 96px 单段18帧":   (96, largest_remainder_schedule(96, 18)),
}
for name, (d, steps) in groups.items():
    pos = positions(steps)
    check(f"{name}: 末位==差量", pos[-1], d)
    over = [s - VMAX for s in steps if s > VMAX]
    print(f"    帧数={len(steps)} 时长={len(steps) / FPS:.4f}s "
          f"帧位移集合={sorted(set(steps))} 最大帧位移={max(steps)} "
          f"超限帧={len(over)} 累计超量={sum(over):g}px 位置序列={pos}")

check("A 组单帧偏差", 24 - VMAX, 22.0)
check("C 组单帧偏差", 96 - VMAX, 94.0)
d_steps = groups["D 96px 单段18帧"][1]
check("D 组 +6px 帧数", d_steps.count(6), 6)
check("D 组 +5px 帧数", d_steps.count(5), 12)
check("D 组累计超量 == 96-36", sum(s - VMAX for s in d_steps), 60.0)
check("D 组均值偏差", abs(96 / 18 - VMAX - 10 / 3) < 1e-12, True)

print("\n== 6. D 组补救：96px 分 3 段，每段 <=18 帧且每帧 <=2px ==")
# 方案一：均分 32+32+32，每段 16 帧
segments = [(32, 16), (32, 16), (32, 16)]
remedy = []
for sd, sn in segments:
    seg = largest_remainder_schedule(sd, sn)
    check(f"段差量{sd} 帧数{sn} <=18", sn <= NMAX, True)
    check(f"段差量{sd} 每帧<=2px", max(seg) <= VMAX, True)
    remedy.extend(seg)
check("3段总帧数", len(remedy), 48)
check("3段总时长(s)", round(len(remedy) / FPS, 4), 0.8)
check("3段总位移", sum(remedy), 96)
check("3段每帧位移", set(remedy), {2})
# 方案二：按上限 36+36+24
alt = largest_remainder_schedule(36, 18) + largest_remainder_schedule(36, 18) \
    + largest_remainder_schedule(24, 12)
check("36+36+24 切分总位移", sum(alt), 96)
check("36+36+24 切分每帧<=2px", max(alt) <= VMAX, True)

print()
if failures:
    print(f"核验失败 {len(failures)} 项: {failures}")
    raise SystemExit(1)
print("全部核验通过。")
