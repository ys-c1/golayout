#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
HUD 面板拖拽吸附的一维可复算仿真（修订版）。

模型（与评审问题中的实现口径一致）：
  脱手落点 L(p) = 松手位置 p + 吸附修正
  吸附实现采用 HUD 常见写法：按索引遍历格点，第一个满足 |p - g_k| <= r 的格点获胜
  （首个匹配优先，first-match-wins），即“抢占”的具体实例化；
  没有任何格点命中时不修正，L(p)=p。

  关键几何：相邻格点 k、k+1 的吸附域分别为 [kg-r, kg+r]、[(k+1)g-r, (k+1)g+r]。
  r > g/2 时两域重叠，重叠宽度 2r-g；首匹配规则下有效捕获边界从格子中点 g/2
  偏移到 kg+r，目标格中心距该边界只剩 g-r。

只依赖标准库，固定随机种子可复算。运行：python3 -I sim_snap.py
"""
import csv
import json
import math
import os
import random

# ---- 工程常量（px，96DPI 桌面端；依据写进报告，属待真机标定的假设值） ----
D_OP = 8.0    # 最小可操作位移：指针死区/有意微拖的位移上界
D_EYE = 4.0   # 人眼可辨最小位移（JND 典型 1–4px，取上界，保守）

SIGMA_AIM = 8.0    # 停手点相对目标格中心的瞄准误差标准差 px（运动中松手，待真机标定）
TREMOR_SD = 1.5    # 持握段手部微抖动标准差 px
N_TRIALS = 30
SETTLE_FRAMES = 12

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "results")
os.makedirs(OUT, exist_ok=True)


def assigned_cell(p, g, r, k_lo=-8, k_hi=16):
    """首匹配优先：返回捕获 p 的格点索引；无命中返回 None（自由态）。"""
    for k in range(k_lo, k_hi + 1):
        if abs(p - k * g) <= r:
            return k
    return None


def landing(p, g, r):
    """脱手落点：松手位置 + 吸附修正。"""
    k = assigned_cell(p, g, r)
    return k * g if k is not None else p


def run_trial(g, r, intended_k, stop, rng, n_move=48):
    """
    一次拖拽：移动段沿带微抖的直线走向停手点 stop，持握段在 stop 上抖动后脱手。
    返回逐帧 (指针, 格点索引或 None)、格间跳变次数、脱手格点、净位移比。
    """
    start = 0.0
    frames = []
    # 移动段：线性推进 + 每帧手部微抖
    for i in range(n_move):
        p = start + (stop - start) * (i + 1) / n_move + rng.gauss(0.0, TREMOR_SD)
        frames.append((p, assigned_cell(p, g, r)))
    # 持握段：停手点附近微抖
    for _ in range(SETTLE_FRAMES):
        p = stop + rng.gauss(0.0, TREMOR_SD)
        frames.append((p, assigned_cell(p, g, r)))

    # 格间跳变：仅统计 格点索引 -> 不同格点索引 的变化（自由态进出不计）
    total_switches = 0
    captured = [k for _, k in frames if k is not None]
    prev = frames[0][1]
    for _, k in frames[1:]:
        if k is not None and prev is not None and k != prev:
            total_switches += 1
        prev = k
    # 单调经过中间格是正常拖拽，不算振荡：
    # 单调路径最少需要 |末格-首格| 次切换，超出部分即为反向抢跳次数。
    if captured:
        monotone_min = abs(captured[-1] - captured[0])
        excess_switches = max(0, total_switches - monotone_min)
    else:
        excess_switches = 0

    release_p = frames[-1][0]
    release_k = frames[-1][1]
    return {
        "frames": frames,
        "release_pointer": release_p,
        "release_cell": release_k,
        "total_switches": total_switches,
        "excess_switches": excess_switches,
        "intended_k": intended_k,
    }


def main():
    rng = random.Random(20261201)

    # ---- 试验 1：四组格子宽，问题版本固定吸附半径 r=30px ----
    groups = [
        ("A 窄格", 32, 30.0),
        ("B 标准格", 40, 30.0),
        ("C 宽格", 48, 30.0),
        ("D 大格", 56, 30.0),
    ]
    rows, detail = [], {}
    for name, g, r in groups:
        sim_fail = video_fail = switch_total = 0
        trials = []
        for i in range(N_TRIALS):
            intended_k = rng.randint(2, 4)
            # 瞄准误差：停手点围绕目标格中心正态分布
            stop = intended_k * g + rng.gauss(0.0, SIGMA_AIM)
            res = run_trial(g, r, intended_k, stop, rng)
            # 程序口径：脱手格点 != 意图格点（含自由态）即失败
            miss = res["release_cell"] != intended_k
            # 录屏复核口径：脱手错位，或中途出现 >=2 次反向抢跳（肉眼可见来回跳）
            video = miss or res["excess_switches"] >= 2
            sim_fail += int(miss)
            video_fail += int(video)
            switch_total += res["excess_switches"]
            trials.append({
                "i": i, "g": g, "r": r, "intended_k": intended_k,
                "stop": round(stop, 2),
                "release_pointer": round(res["release_pointer"], 2),
                "release_cell": res["release_cell"],
                "total_switches": res["total_switches"],
                "excess_switches": res["excess_switches"],
                "sim_fail": bool(miss), "video_fail": bool(video),
            })
        rows.append({
            "group": name, "g": g, "r": r,
            "r_over_g": round(r / g, 3),
            "overlap_width": round(2 * r - g, 1),
            "center_to_boundary": round(g - r, 1),
            "n": N_TRIALS,
            "sim_fail": sim_fail,
            "video_fail": video_fail,
            "deviation": video_fail - sim_fail,
            "avg_excess_switches": round(switch_total / N_TRIALS, 2),
        })
        detail[name] = trials

    with open(os.path.join(OUT, "four_groups.csv"), "w", newline="",
              encoding="utf-8") as f:
        w = csv.DictWriter(f, fieldnames=list(rows[0].keys()))
        w.writeheader()
        w.writerows(rows)
    with open(os.path.join(OUT, "four_groups_trials.json"), "w",
              encoding="utf-8") as f:
        json.dump(detail, f, ensure_ascii=False, indent=2)

    # ---- 试验 2：g=48 扫描 r/g，定位可用区间上界（同一随机序列，组间可比） ----
    g = 48.0
    sweep = []
    for ratio in [0.08, 0.12, 0.17, 0.20, 0.30, 0.40, 0.45, 0.50,
                  0.55, 0.60, 0.75, 0.94]:
        r = ratio * g
        rng2 = random.Random(20261201)
        vfail = sfail = sw_total = 0
        for _ in range(N_TRIALS):
            intended_k = rng2.randint(2, 4)
            stop = intended_k * g + rng2.gauss(0.0, SIGMA_AIM)
            res = run_trial(g, r, intended_k, stop, rng2)
            miss = res["release_cell"] != intended_k
            sfail += int(miss)
            vfail += int(miss or res["excess_switches"] >= 2)
            sw_total += res["excess_switches"]
        sweep.append({
            "r_over_g": ratio, "r_px": round(r, 1),
            "sim_fail": sfail, "video_fail": vfail,
            "avg_excess_switches": round(sw_total / N_TRIALS, 2),
        })
    with open(os.path.join(OUT, "radius_sweep.csv"), "w", newline="",
              encoding="utf-8") as f:
        w = csv.DictWriter(f, fieldnames=list(sweep[0].keys()))
        w.writeheader()
        w.writerows(sweep)

    # ---- 试验 3：极限环举证 ----
    # 受控对照：指针在 p≈28±2.5px 微抖（g=48，中点 24，几何最近邻恒为格 1）。
    # r=30（r/g=0.625，吸附域重叠）下格 0 的半径越过中点，多数帧把指针抢回格 0；
    # r=24=g/2（无重叠）下分配恒等于最近邻，零分歧。
    demo_rows = []
    for tag, r in (("r30_overlap", 30.0), ("r24_half", 24.0)):
        reversals = 0
        disagree_frames = 0
        prev_k = None
        for t in range(40):
            p = 28.0 + 2.5 * math.sin(t * 0.9)
            k = assigned_cell(p, g, r)
            nearest = round(p / g)  # 几何最近邻：无抢占时的“正确”归属
            if k is not None and prev_k is not None and k != prev_k:
                reversals += 1  # 每一次反向切换都是面板来回跳
            prev_k = k
            if k != nearest:
                disagree_frames += 1
            demo_rows.append({
                "case": tag, "frame": t,
                "pointer": round(p, 3),
                "nearest_cell": nearest,
                "cell": k if k is not None else "",
                "panel": (k * g) if k is not None else "",
            })
        print(f"[极限环] g=48 r={r}: 指针仅在 p≈28±2.5px 微抖，"
              f"格间反向切换 {reversals} 次，与最近邻分配分歧 {disagree_frames}/40 帧"
              f"（每次切换面板跳变 {g:g}px）")
    with open(os.path.join(OUT, "limit_cycle.csv"), "w", newline="",
              encoding="utf-8") as f:
        w = csv.DictWriter(f, fieldnames=list(demo_rows[0].keys()))
        w.writeheader()
        w.writerows(demo_rows)

    # ---- 试验 4：边界附近落点对照（同一松手位置，两种半径） ----
    boundary_table = []
    for p in [22.0, 24.0, 26.0, 28.0, 30.0, 32.0, 34.0]:
        boundary_table.append({
            "pointer_p": p,
            "landing_r30": landing(p, 48.0, 30.0),
            "cell_r30": assigned_cell(p, 48.0, 30.0),
            "landing_r24": landing(p, 48.0, 24.0),
            "cell_r24": assigned_cell(p, 48.0, 24.0),
        })
    with open(os.path.join(OUT, "boundary_table.csv"), "w", newline="",
              encoding="utf-8") as f:
        w = csv.DictWriter(f, fieldnames=list(boundary_table[0].keys()))
        w.writeheader()
        w.writerows(boundary_table)

    # ---- 试验 5：下界举证。格点 0 附近不同微拖位移 × 不同半径 ----
    lower_table = []
    cases = [(2.0, 3.0), (2.0, 6.0), (2.0, 10.0),   # 近格点微拖：考察修正量可辨性
             (6.0, 3.0), (6.0, 4.0), (6.0, 6.0), (6.0, 8.0), (6.0, 10.0)]
    for p, r in cases:
        k = assigned_cell(p, 48.0, r)
        correction = (k * 48.0 - p) if k is not None else 0.0
        lower_table.append({
            "r_px": r, "drag_displacement_px": p,
            "captured": k is not None,
            "cell": k if k is not None else "",
            "correction_px": round(correction, 2),
            "snap_invisible_below_jnd":
                k is not None and abs(correction) < D_EYE,
            "not_triggered_below_operable":
                k is None and r < D_OP,
        })
    with open(os.path.join(OUT, "lower_bound.csv"), "w", newline="",
              encoding="utf-8") as f:
        w = csv.DictWriter(f, fieldnames=list(lower_table[0].keys()))
        w.writeheader()
        w.writerows(lower_table)

    summary = {
        "constants_px": {
            "D_OP_min_operable": D_OP,
            "D_EYE_just_noticeable": D_EYE,
            "sigma_aim": SIGMA_AIM,
            "tremor_sd": TREMOR_SD,
            "trials_per_group": N_TRIALS,
        },
        "four_groups": rows,
        "radius_sweep": sweep,
        "boundary_table": boundary_table,
        "lower_bound": lower_table,
    }
    with open(os.path.join(OUT, "summary.json"), "w",
              encoding="utf-8") as f:
        json.dump(summary, f, ensure_ascii=False, indent=2)
    print(json.dumps(summary, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
