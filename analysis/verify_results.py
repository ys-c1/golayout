#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""独立校验: 用标准库重算关键结论, 与 results.json / overlap_matrix.csv 交叉核对。"""
import csv
import json
import math
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(os.path.dirname(HERE), "artifacts")
R = json.load(open(os.path.join(OUT, "results.json"), encoding="utf-8"))
ROWS = list(csv.DictReader(open(os.path.join(OUT, "overlap_matrix.csv"), encoding="utf-8")))
fails = []

def check(name, got, want, tol=1e-9):
    ok = abs(got - want) <= tol if isinstance(want, float) else got == want
    print(f"[{'PASS' if ok else 'FAIL'}] {name}: {got}" + ("" if ok else f" != {want}"))
    if not ok:
        fails.append(name)

# 1. 连续最优比与 U 形
check("连续 r*", R["r_star_continuous"], 1.0)
curve = R["continuous_curve"]
cmin = min(c for _, c in curve)
check("C(1) 为全局最小", min(c for r, c in curve if abs(r - 1.0) < 1e-9), cmin)
check("左端代价高于最小", curve[0][1] > cmin, True)
check("右端代价高于最小", curve[-1][1] > cmin, True)

# 2. 帧周期
for f, want_h in [(30, 1000/30), (60, 1000/60), (90, 1000/90), (120, 1000/120)]:
    check(f"h({f})", R["constants"]["H_MS"][str(f)], want_h, tol=1e-10)

# 3. 安全区面积 = 格子数 × h², 且严格单调
areas = []
for f in [30, 60, 90, 120]:
    v = R["safe_region"][str(f)]
    check(f"安全区面积 {f}fps", v["area_ms2"], v["cell_count"] * v["h_ms"] ** 2, tol=1e-8)
    check(f"P={math.floor(96/v['h_ms'])} {f}fps", v["P_frames"],
          math.floor(96 / v["h_ms"] + 1e-12))
    check(f"Q={math.floor(200/v['h_ms'])} {f}fps", v["Q_frames"],
          math.floor(200 / v["h_ms"] + 1e-12))
    # 每个格子都满足零重叠代表相位条件
    for nb, nf in v["cells"]:
        assert nf <= v["P_frames"] and nb <= v["Q_frames"] and nb + nf <= R["constants"]["K_frames"]
    areas.append(v["area_ms2"])
check("面积严格递减", all(a > b for a, b in zip(areas, areas[1:])), True)
check("面积比 120/30 ≈ 0.1042", areas[-1] / areas[0], 0.1041666667, tol=1e-6)

# 4. 惩罚带宽 ∈ (0,h] 且 = T*-(n_fail-1)h, 严格递减
widths = []
for t in R["rounding_table"]:
    expect = t["critical_ms"] - (t["first_failing_frame_count"] - 1) * t["h_ms"]
    check(f"惩罚带宽 {t['rate']}fps", t["penalty_width_ms"], expect, tol=1e-9)
    assert 0 < t["penalty_width_ms"] <= t["h_ms"] + 1e-12
    widths.append(t["penalty_width_ms"])
check("惩罚带严格递减", all(a > b for a, b in zip(widths, widths[1:])), True)
check("30fps 惩罚带 29.33", widths[0], 29.3333333333, tol=1e-6)
check("120fps 惩罚带 4.33", widths[-1], 4.3333333333, tol=1e-6)

# 5. CSV 36 行, 每行独立重算最坏帧闭式公式与录屏偏差范围
check("矩阵行数", len(ROWS), 36)
for r in ROWS:
    nb, nf = int(r["B_frames"]), int(r["F_frames"])
    formula = min(nb, nf) + (1 if nb > nf else 0)
    check(f"应力最坏帧 {r['config']}@{r['rate']}", int(r["stress_worst_frames"]), formula)
    lo, hi = int(r["frame_bias_min"]), int(r["frame_bias_max"])
    assert lo >= -1 and hi <= 2, r
    assert float(r["frame_bias_mean"]) == float(r["frame_bias_mean"])  # 非 NaN

# 6. 报告 4.1 引用的零重叠行与假阳性率
zero = {(r["config"], r["rate"]): r for r in ROWS if int(r["model_max_overlap_frames"]) == 0}
check("零重叠行数", len(zero), 13)
for cfg, f, pct in [("r=2", "60", 1.4), ("r=2", "120", 0.2), ("r=3", "60", 0.2),
                    ("r=3", "90", 1.8), ("r=3", "120", 0.0),
                    ("B=30,F=60", "30", 0.0), ("B=110,F=60", "120", 0.0)]:
    check(f"假阳性 {cfg}@{f}", float(zero[(cfg, f)]["rec_overlap_event_pct"]), pct)

# 7. 报告 4.2 抽查三行原始数字
pick = {("r=0.333333", "120"): (8, 4.25, 0.246),
        ("r=1", "60"): (3, 1.37, 0.022),
        ("r=3", "30"): (1, 0.37, 0.108)}
for (cfg, f), (mmax, rmean, bias) in pick.items():
    r = next(x for x in ROWS if x["config"] == cfg and x["rate"] == f)
    check(f"{cfg}@{f} 模型最大", int(r["model_max_overlap_frames"]), mmax)
    # 报告录屏均值保留两位小数, 按四舍五入容差 ±0.005 核对
    check(f"{cfg}@{f} 录屏均值", float(r["rec_mean_overlap_frames"]), rmean, tol=5e-3)
    check(f"{cfg}@{f} 帧偏差", float(r["frame_bias_mean"]), bias, tol=1e-6)

print("\n" + ("全部校验通过 ✅" if not fails else f"{len(fails)} 项失败: {fails}"))
sys.exit(1 if fails else 0)
