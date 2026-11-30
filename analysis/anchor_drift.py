#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
竖屏 HUD -> 超宽屏：中心相对锚点迁移的数值核对。

模型约定
--------
1. 锚点位置写成屏幕宽乘锚点比例:  x = a * W,  a in [0,1]。
2. 竖屏设计稿宽高比 r0 = H0/W0 = 16/9。竖屏元素的锚点比例为 a0,
   其相对屏幕中心的物理偏移是 d0 = (a0 - 1/2) * W0。
3. 迁移方案要求“锚点相对屏幕中心”，且偏移按短边(=高 H)归一化保存:
        d/H = d0/H0  (同一归一化偏移)
   新屏宽 W、高 H、宽高比 r = H/W 时:
        a(r) = 1/2 + d/W = 1/2 + (a0 - 1/2) * W0/H0 * H/W
             = 1/2 + (a0 - 1/2) * k(r),   其中 k(r) = r/r0 = 9r/16。
4. 漂移量(单位: 百分点 pp) = (a(r) - a0) * 100。
"""

import csv
import os

R0 = 16 / 9  # 竖屏设计稿 H/W

# (名称, 宽高比 W:H 标签, r = H/W, 展示标签)
ASPECTS = [
    ("9:16", 16 / 9, "竖屏基线"),    # W:H = 9:16
    ("16:9", 9 / 16, "常规横屏"),    # W:H = 16:9
    ("21:9", 9 / 21, "超宽"),        # W:H = 21:9
    ("32:9", 9 / 32, "双倍超宽"),    # W:H = 32:9
]

# 10 个 HUD 元素及其竖屏锚点比例（x 方向，0=左边缘 1=右边缘）
ELEMENTS = [
    ("准星", 0.50),
    ("血条", 0.42),
    ("蓝条", 0.58),
    ("技能图标", 1 / 3),
    ("小地图", 0.92),
    ("任务追踪", 0.86),
    ("聊天窗", 0.08),
    ("队友面板", 0.14),
    ("设置按钮", 0.96),
    ("伤害统计", 0.04),
]

DRIFT_FLAG_PP = 10.0


def k(r: float) -> float:
    """中心相对偏移在宽度方向上的压缩系数。"""
    return r / R0


def migrated_anchor(a0: float, r: float) -> float:
    """迁移后的锚点比例。"""
    return 0.5 + (a0 - 0.5) * k(r)


def drift_pp(a0: float, r: float) -> float:
    """漂移量，百分点（带符号：正=向右，负=向左，均向中心收敛）。"""
    return (migrated_anchor(a0, r) - a0) * 100.0


def pct(x: float) -> str:
    return f"{x * 100:.2f}%"


def main() -> None:
    print("=" * 78)
    print("核对 1：锚点比例 0.5 必然居中")
    print("=" * 78)
    for tag, r, _ in ASPECTS:
        a = migrated_anchor(0.5, r)
        x_frac = a  # x = a*W, 归一化位置就是 a
        print(f"  {tag:>5}: k={k(r):.6f}  a(0.5)={a:.6f}  x/W={x_frac:.6f}  "
              f"中心偏移={(a - 0.5):+.2e}")
    assert all(abs(migrated_anchor(0.5, r) - 0.5) < 1e-15 for _, r, _ in ASPECTS)
    print("  -> 恒等式 a(1/2) = 1/2 + 0*k = 1/2，与宽高比无关，元素必然居中。\n")

    print("=" * 78)
    print("核对 2：失效集合 = 竖屏锚点比例落在两侧三分位之外  a0 ∉ [1/3, 2/3]")
    print("=" * 78)
    r_threshold = 16 / 27  # r=H/W；等价于 W:H ≥ 27:16
    print(f"  边界条件 r ≤ 16/27 = {r_threshold:.4f}（即 W:H ≥ 27:16）")
    for tag, r, _ in ASPECTS[1:]:
        kr = k(r)
        # 右侧三分位外 a0∈(2/3,1] 的映射结果
        hi_a0 = 1.0
        hi = migrated_anchor(hi_a0, r)
        lo = migrated_anchor(0.0, r)
        print(f"  {tag:>5}: r={r:.6f} k={kr:.6f}  a0=1.0 -> a={hi:.6f} "
              f"(< 2/3={2/3:.6f}? {hi < 2/3})  a0=0 -> a={lo:.6f} "
              f"(> 1/3? {lo > 1/3})")
        assert r <= r_threshold
        assert hi < 2 / 3 and lo > 1 / 3
    # 三分位内的锚点永不离开三分位
    for tag, r, _ in ASPECTS[1:]:
        for a0 in (1 / 3, 0.42, 0.5, 0.58, 2 / 3):
            a = migrated_anchor(a0, r)
            assert 1 / 3 - 1e-15 <= a <= 2 / 3 + 1e-15, (tag, a0, a)
    print("  -> 所有横屏/超宽屏 r 下，a0∈[1/3,2/3] 的映射结果仍在 [1/3,2/3] 内；")
    print("     a0∉[1/3,2/3] 的元素全部被压进中段三分位，分区语义失效。\n")

    print("=" * 78)
    print("核对 3：超宽屏可用锚点比例集合 U(r) 及其大小随宽高比收缩")
    print("=" * 78)
    sizes = []
    for tag, r, _ in ASPECTS[1:]:
        kr = k(r)
        lo, hi = (1 - kr) / 2, (1 + kr) / 2
        sizes.append((tag, r, kr, lo, hi))
        print(f"  {tag:>5}: U = [{lo:.6f}, {hi:.6f}] = [{pct(lo)}, {pct(hi)}]  "
              f"集合大小 |U| = k = {kr:.6f} ({kr * 100:.2f}% 屏宽)")
    for (t1, r1, s1, _, _), (t2, r2, s2, _, _) in zip(sizes, sizes[1:]):
        assert r2 < r1 and s2 < s1
    print("  -> |U| = k(r) = 9r/16，对 r 严格递增 (d|U|/dr = 9/16 > 0)；")
    print("     而宽高比 W:H 增大时 r=H/W 减小，故 |U| 随宽高比增大而收缩，")
    print("     r→0（无限宽）时 |U|→0，集合退化为单点 {1/2}。\n")

    print("=" * 78)
    print("核对 4：四组宽高比 × 10 个元素的锚点漂移量")
    print("=" * 78)
    rows = []
    header = f"{'元素':<8}{'竖屏 a0':>9}"
    for tag, _, label in ASPECTS:
        header += f" | {tag} a(r){'':>4} 漂移pp"
    print(header)
    print("-" * 78)
    for name, a0 in ELEMENTS:
        line = f"{name:<8}{pct(a0):>9}"
        for tag, r, _ in ASPECTS:
            a = migrated_anchor(a0, r)
            d = drift_pp(a0, r)
            line += f" | {pct(a):>8} {d:+7.2f}"
            rows.append((name, a0, tag, r, a, d))
        print(line)

    print("\n漂移绝对值 > 10 个百分点的记录：")
    flagged = [row for row in rows if abs(row[5]) > DRIFT_FLAG_PP and row[2] != "9:16"]
    print(f"{'元素':<8}{'宽高比':>7}{'竖屏锚点比例':>14}{'迁移后比例':>12}{'漂移差值(pp)':>14}")
    for name, a0, tag, r, a, d in flagged:
        print(f"{name:<8}{tag:>7}{pct(a0):>14}{pct(a):>12}{d:>+14.2f}")
    print(f"\n共 {len(flagged)} 条（基线 9:16 漂移恒为 0，不参与统计）。")

    print("\n交叉核对：迁移结果 ∈ 可用集合 U(r)；三分位外元素必超 10pp 且被压入中段")
    n_outside = n_outside_flagged = 0
    for tag, r, _ in ASPECTS[1:]:
        kr = k(r)
        u_lo, u_hi = (1 - kr) / 2, (1 + kr) / 2
        for name, a0 in ELEMENTS:
            a = migrated_anchor(a0, r)
            d = abs(drift_pp(a0, r))
            assert u_lo - 1e-15 <= a <= u_hi + 1e-15     # 迁移结果必在 U(r) 内
            if a0 < 1 / 3 or a0 > 2 / 3:                 # 竖屏失效集合
                n_outside += 1
                assert 1 / 3 <= a <= 2 / 3               # 必被压进中段三分位
                assert d > DRIFT_FLAG_PP                 # 且漂移必超 10pp
                n_outside_flagged += 1
    print(f"  全部通过：30 条迁移结果均落在对应 U(r) 内；{n_outside} 条三分位外")
    print(f"  记录全部超 10pp（其中 {n_outside_flagged} 条）。注：超 10pp 集合更大——")
    print("  技能图标 a0=1/3 恰在三分位边界，漂移 11~14pp 但未离开中段三分位。")

    out_dir = os.path.dirname(os.path.abspath(__file__))
    csv_path = os.path.join(out_dir, "anchor_drift.csv")
    with open(csv_path, "w", newline="", encoding="utf-8") as f:
        w = csv.writer(f)
        w.writerow(["element", "portrait_anchor_a0", "aspect_ratio",
                    "r_H_over_W", "migrated_anchor_a", "drift_pp",
                    "exceeds_10pp"])
        for name, a0, tag, r, a, d in rows:
            w.writerow([name, f"{a0:.6f}", tag, f"{r:.6f}", f"{a:.6f}",
                        f"{d:.4f}", int(abs(d) > DRIFT_FLAG_PP and tag != "9:16")])
    print(f"\n明细已写出: {csv_path}")


if __name__ == "__main__":
    main()
