#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
冷却结束闪烁(B) 与 点击反馈(F) 的帧级时间窗重叠分析
=====================================================
时间轴约定: t=0 为冷却结束(按钮重新可用)时刻。
  闪烁可见窗   W_B = [0, B]
  点击反馈窗   W_F = [c, c+F]   (c 为点击时刻; 反馈在点击当帧立即渲染)
帧率 f, 帧周期 h=1000/f ms; 帧 k 覆盖 [k h, (k+1) h)。
渲染时长只能取整帧: n=ceil(d/h), 实现值 d_q = n h —— 临界时长落在相邻两帧
之间时, 只能上取整。

玩家在冷却边界附近的两类点击群体(有界相位, 反应时间下限排除了闪烁进行中的点击):
  E 预点群体  c ~ Uniform(-L_PRE-j, -L_PRE+j), 代表相位 c_E=-L_PRE (缓冲输入)
  R 反应群体  c ~ Uniform(RT-j, RT+j),         代表相位 c_R=RT (简单反应时)
零重叠的代表相位条件(确定性):
  E: c_E + F_q <= 0  <=>  F_q <= L_PRE  <=> nF <= floor(L_PRE/h)
  R: B_q <= RT       <=> nB <= floor(RT/h)

输出 (artifacts/):
  results.json          全部数值结果
  overlap_matrix.csv    四组帧率 × 时长配置的重叠帧数与录屏统计
  u_curve.png           最优比 U 形曲线
  safe_region.png       零重叠区间随帧率收窄
  overlap_heatmap.png   重叠帧热图(帧率 × 比值)
"""
import csv
import json
import math
import os

import numpy as np

RNG = np.random.default_rng(20261201)
HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(os.path.dirname(HERE), "artifacts")
os.makedirs(OUT, exist_ok=True)

RATES = [30, 60, 90, 120]                       # 四组帧率 Hz
H_MS = {f: 1000.0 / f for f in RATES}           # 帧周期 ms
L_PRE = 96.0                                    # 预点代表相位: 冷却结束前 96 ms
RT = 200.0                                      # 反应点击代表相位: 冷却结束后 200 ms
JITTER = 10.0                                   # 群体相位半宽 ms
SIGMA_FACTOR = 1.0 / 6.0                        # 录屏时间戳抖动 σ = h/6
S_MS = 240.0                                    # 固定总动画预算 B+F
N_TRIALS = 500                                  # 每档录屏模拟试验数(两类各半)
K = 6                                           # 安全区帧预算 nB+nF <= K

# ---------------------------------------------------------------
# 0. 基础原语
# ---------------------------------------------------------------
def ceil_frame(d_ms, h):
    """上取整到整帧: (帧数, 实现时长ms)。"""
    n = max(1, math.ceil(d_ms / h - 1e-12))
    return n, n * h


def frames_of(a, b, h):
    """与半开区间 [a,b) 相交的帧编号集合大小; b<=a 时为 0。"""
    if b <= a:
        return 0
    return math.ceil(b / h - 1e-12) - math.floor(a / h + 1e-12)


def overlap_frames(c, b_q, f_q, h):
    """给定点击相位 c 与量化后时长, 两可见窗共占的重叠帧数。"""
    return frames_of(max(0.0, c), min(b_q, c + f_q), h)


def stress_worst_formula(n_b, n_f):
    """任意相位(含闪烁进行中的点击)理论最坏重叠帧。
    输入锁不存在时两窗均可亚帧滑动: 等长/左钉边界情形为 min(nB,nF);
    nB>nF 时短窗在右侧可多跨一个帧索引。"""
    return min(n_b, n_f) + (1 if n_b > n_f else 0)


# ---------------------------------------------------------------
# 1. 时间窗定义与正重叠窗口(连续时间)
# ---------------------------------------------------------------
window_demo = []
for c in (-60.0, -10.0, 0.0, 40.0, 130.0):
    b = f_ = 120.0
    lo = max(0.0, c)
    hi = min(b, c + f_)
    window_demo.append({"c_ms": c,
                        "W_B": "[0, 120]",
                        "W_F": f"[{c:g}, {c + f_:g}]",
                        "overlap_window": f"[{lo:g}, {hi:g})" if hi > lo else "空",
                        "overlap_ms": max(0.0, hi - lo)})

# ---------------------------------------------------------------
# 2. 最优比 r=B/F: 连续时间 U 形代价 + 帧量化
#    x=B/S ∈(0,1): C(x)=λS·x(1-x) + τ_B/x + τ_F/(1-x)
#    重叠风险项(二次, 居中最大) + 两项可感知性失效(两端发散) → 唯一内点最优
# ---------------------------------------------------------------
LAM = 0.002
TAU_B = TAU_F = 1.0
r_grid = np.linspace(0.25, 4.0, 301)


def cost_continuous(r):
    x = r / (1.0 + r)
    return LAM * S_MS * x * (1.0 - x) + TAU_B / x + TAU_F / (1.0 - x)


cont_curve = [(float(r), float(cost_continuous(r))) for r in r_grid]
r_star_cont = math.sqrt(TAU_B / TAU_F)          # 对称权重闭式解 r*=1


def population_phases(h):
    """两类点击群体的细网格相位(确定性模型, 无测量抖动)。"""
    early = np.linspace(-L_PRE - JITTER, -L_PRE + JITTER, 401)
    reactive = np.linspace(RT - JITTER, RT + JITTER, 401)
    return np.concatenate([early, reactive])


def population_overlap_stats(n_b, n_f, h):
    """群体相位上的 (平均重叠帧, 最大重叠帧, 重叠事件占比)。"""
    b_q, f_q = n_b * h, n_f * h
    vals = np.array([overlap_frames(c, b_q, f_q, h) for c in population_phases(h)])
    return (float(vals.mean()), int(vals.max()),
            float((vals > 0).mean()))


quant_curves, quant_minima = [], []
for f in RATES:
    h = H_MS[f]
    pts, best = [], None
    for r in r_grid:
        b = S_MS * r / (1.0 + r)
        fdur = S_MS / (1.0 + r)
        n_b, b_q = ceil_frame(b, h)
        n_f, f_q = ceil_frame(fdur, h)
        mean_n, _, p_ov = population_overlap_stats(n_b, n_f, h)
        c = LAM * mean_n * h + TAU_B * (S_MS / b_q) + TAU_F * (S_MS / f_q)
        pts.append((float(r), float(c), n_b, n_f))
        if best is None or c < best[1]:
            best = (float(r), float(c), n_b, n_f)
    quant_curves.append({"rate": f, "points": pts})
    quant_minima.append({"rate": f, "r_star": best[0],
                         "n_b": best[2], "n_f": best[3],
                         "Bq_ms": best[2] * h, "Fq_ms": best[3] * h,
                         "cost": best[1]})

# ---------------------------------------------------------------
# 3. 零重叠区间: 代表相位条件给出的安全帧格 + 临界时长上取整
# ---------------------------------------------------------------
safe_cells = {}
for f in RATES:
    h = H_MS[f]
    p_frames = int(math.floor(L_PRE / h + 1e-12))     # nF 上限
    q_frames = int(math.floor(RT / h + 1e-12))        # nB 上限
    cells = [(nb, nf) for nf in range(1, min(p_frames, K - 1) + 1)
             for nb in range(1, min(q_frames, K - nf) + 1)]
    safe_cells[f] = {
        "h_ms": h, "P_frames": p_frames, "Q_frames": q_frames,
        "cells": cells, "cell_count": len(cells),
        "area_ms2": len(cells) * h * h,
        "max_total_ms": max((a + b) for a, b in cells) * h,
        "B_band_ms": [min(a for a, _ in cells) * h, max(a for a, _ in cells) * h],
        "F_band_ms": [min(b for _, b in cells) * h, max(b for _, b in cells) * h],
    }

# 临界时长 T*=L_PRE: n_fail=ceil(T*/h) 是首个越界帧, 安全上限=(n_fail-1)h,
# 惩罚带=(安全上限, T*] —— 带内时长上取整后必被推过临界线。
critical = L_PRE
rounding_table = []
for f in RATES:
    h = H_MS[f]
    n_fail = math.ceil(critical / h - 1e-12)
    safe_ceil_ms = (n_fail - 1) * h
    rounding_table.append({
        "rate": f, "h_ms": h, "critical_ms": critical,
        "first_failing_frame_count": n_fail,
        "max_safe_after_ceil_ms": safe_ceil_ms,
        "penalty_band_ms": [safe_ceil_ms, critical],
        "penalty_width_ms": critical - safe_ceil_ms,
    })

# ---------------------------------------------------------------
# 4. 四组帧率 × 时长配置: 模型重叠帧 + 录屏模拟统计
# ---------------------------------------------------------------
r_configs = [1/3, 0.5, 0.75, 1.0, 1.5, 2.0, 3.0]
extra_configs = [(30.0, 60.0), (110.0, 60.0)]           # 安全区/取整惩罚演示
configs = [(S_MS * r / (1 + r), S_MS / (1 + r), f"r={r:g}") for r in r_configs]
configs += [(b, fd, f"B={b:g},F={fd:g}") for b, fd in extra_configs]

matrix = []
for b_nom, f_nom, label in configs:
    for f in RATES:
        h = H_MS[f]
        n_b, b_q = ceil_frame(b_nom, h)
        n_f, f_q = ceil_frame(f_nom, h)
        mean_n, max_n, p_ov = population_overlap_stats(n_b, n_f, h)
        stress = stress_worst_formula(n_b, n_f)

        # 录屏模拟: 两类群体各 250 次, 时间戳与窗端点带 σ=h/6 的测量抖动
        early = RNG.uniform(-L_PRE - JITTER, -L_PRE + JITTER, N_TRIALS // 2)
        reactive = RNG.uniform(RT - JITTER, RT + JITTER, N_TRIALS // 2)
        clicks = np.concatenate([early, reactive])
        sigma = h * SIGMA_FACTOR
        c_meas = clicks + RNG.normal(0.0, sigma, N_TRIALS)
        b_meas = b_q + RNG.normal(0.0, sigma, N_TRIALS)
        f_meas = f_q + RNG.normal(0.0, sigma, N_TRIALS)
        model_n = np.array([overlap_frames(c, b_q, f_q, h) for c in clicks])
        meas_n = np.array([overlap_frames(c, bm, fm, h)
                           for c, bm, fm in zip(c_meas, b_meas, f_meas)])
        dev = meas_n - model_n
        matrix.append({
            "config": label, "rate": f,
            "B_nom_ms": round(b_nom, 2), "F_nom_ms": round(f_nom, 2),
            "B_frames": n_b, "F_frames": n_f,
            "Bq_ms": round(b_q, 2), "Fq_ms": round(f_q, 3),
            "model_mean_overlap_frames": round(mean_n, 3),
            "model_max_overlap_frames": max_n,
            "model_overlap_event_pct": round(100.0 * p_ov, 1),
            "stress_worst_frames": stress,
            "rec_mean_overlap_frames": round(float(meas_n.mean()), 3),
            "rec_max_overlap_frames": int(meas_n.max()),
            "rec_overlap_event_pct": round(100.0 * float((meas_n > 0).mean()), 1),
            "frame_bias_mean": round(float(dev.mean()), 3),
            "frame_bias_min": int(dev.min()), "frame_bias_max": int(dev.max()),
            "trials_with_deviation_pct": round(100.0 * float((dev != 0).mean()), 1),
        })

with open(os.path.join(OUT, "overlap_matrix.csv"), "w", newline="", encoding="utf-8") as fh:
    writer = csv.DictWriter(fh, fieldnames=list(matrix[0].keys()))
    writer.writeheader()
    writer.writerows(matrix)

results = {
    "constants": {"RATES": RATES, "H_MS": H_MS, "L_PRE_MS": L_PRE, "RT_MS": RT,
                  "jitter_ms": JITTER, "sigma_over_h": SIGMA_FACTOR,
                  "S_MS": S_MS, "N_TRIALS": N_TRIALS, "K_frames": K,
                  "lambda": LAM, "tau_B": TAU_B, "tau_F": TAU_F, "seed": 20261201},
    "window_demo": window_demo,
    "r_star_continuous": r_star_cont,
    "continuous_curve": cont_curve,
    "quantized_minima": quant_minima,
    "safe_region": safe_cells,
    "rounding_table": rounding_table,
    "matrix": matrix,
}
with open(os.path.join(OUT, "results.json"), "w", encoding="utf-8") as fh:
    json.dump(results, fh, ensure_ascii=False, indent=2)
with open(os.path.join(OUT, "quant_curves.json"), "w", encoding="utf-8") as fh:
    json.dump(quant_curves, fh, ensure_ascii=False, indent=2)

# ---------- 控制台摘要 ----------
c_end_lo, c_end_hi = cost_continuous(r_grid[0]), cost_continuous(r_grid[-1])
c_min = min(c for _, c in cont_curve)
assert c_end_lo > c_min and c_end_hi > c_min
print(f"== U 形校验: C({r_grid[0]:g})={c_end_lo:.1f} > 最小 {c_min:.1f} < C({r_grid[-1]:g})={c_end_hi:.1f}")
print("== 连续时间最优比 r* =", r_star_cont)
print("== 帧量化离散最优点 ==")
for m in quant_minima:
    print(f"  {m['rate']:>3}fps  r*={m['r_star']:.3f}  nB={m['n_b']} nF={m['n_f']} "
          f"Bq={m['Bq_ms']:.1f}ms Fq={m['Fq_ms']:.1f}ms")
print("== 零重叠安全区(代表相位) ==")
for f, v in safe_cells.items():
    print(f"  {f:>3}fps  P={v['P_frames']} Q={v['Q_frames']} 格子={v['cell_count']:>2}  "
          f"面积={v['area_ms2']:8.2f} ms²  最大总时长={v['max_total_ms']:6.1f} ms")
print(f"== 临界 T*={critical:g}ms 上取整惩罚带 ==")
for r in rounding_table:
    print(f"  {r['rate']:>3}fps  首个越界帧={r['first_failing_frame_count']}  "
          f"安全上限={r['max_safe_after_ceil_ms']:7.2f}ms  惩罚带宽={r['penalty_width_ms']:6.2f}ms")
print("== 录屏矩阵: 零重叠行 ==")
for m in matrix:
    if m["model_max_overlap_frames"] == 0:
        print(f"  {m['config']:>10} @{m['rate']:>3}fps  Bq={m['Bq_ms']:6.1f}({m['B_frames']}帧) "
              f"Fq={m['Fq_ms']:6.1f}({m['F_frames']}帧) 录屏重叠事件={m['rec_overlap_event_pct']}%")
print("== 录屏矩阵: 有重叠行(帧率/时长/帧偏差) ==")
for m in matrix:
    if m["model_max_overlap_frames"] > 0:
        print(f"  {m['config']:>10} @{m['rate']:>3}fps  Bq={m['Bq_ms']:6.1f}({m['B_frames']}帧) "
              f"Fq={m['Fq_ms']:6.1f}({m['F_frames']}帧) 模型最大={m['model_max_overlap_frames']} "
              f"录屏均值={m['rec_mean_overlap_frames']:.2f} 帧偏差={m['frame_bias_mean']:+.3f}"
              f"[{m['frame_bias_min']},{m['frame_bias_max']}] 异常试验={m['trials_with_deviation_pct']}%")
print("\n输出目录:", OUT)
