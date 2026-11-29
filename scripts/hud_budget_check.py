#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
HUD 血条重排预算：每帧（每个重排周期）最多改 B 次宽度。
本脚本用离散事件模拟核对解析公式：
  - 截断方案：超出预算的改宽请求直接丢弃（丢帧）
  - 累积方案：超出预算的请求进入待办队列 backlog，后续周期补做（滞后）
只做数值核对，不依赖仓库内任何模块。
"""

import math


def simulate(rate_pct_per_s, T, B, step_pct, mode, total_pct=100.0):
    """
    rate_pct_per_s: 血量变化速率 v，单位 %/s（取掉血为正）
    T            : 刷新（重排）间隔，单位 s
    B            : 每周期改宽预算（次）
    step_pct     : 每次改宽对应 1 个刻度，血条满->空共 100 个刻度 => step_pct=1
    mode         : 'truncate' 截断 / 'accumulate' 累积
    total_pct    : 本次掉血事件总量，默认从 100% 掉到 0
    返回逐周期记录与汇总。
    """
    true_level = 100.0          # 真实血量（显示的“应有值”）
    shown_level = 100.0         # 血条当前显示值
    backlog = 0                 # 累积方案的待办刻度数
    rows = []
    cycle = 0
    dropped_total = 0
    max_dropped_one_cycle = 0
    max_lag_steps = 0

    while True:
        cycle += 1
        # 本周期真实血量继续掉，直到事件结束（不掉到 0 以下）
        drop = min(rate_pct_per_s * T, max(0.0, true_level))
        true_level -= drop
        arrivals = round(drop / step_pct)  # 本周期到达的改宽请求数（刻度数）

        if mode == "truncate":
            served = min(arrivals, B)
            dropped = arrivals - served
            dropped_total += dropped
            max_dropped_one_cycle = max(max_dropped_one_cycle, dropped)
            backlog = 0
        else:  # accumulate：未服务的进队列，下周期优先补
            backlog += arrivals
            served = min(backlog, B)
            backlog -= served
            dropped = 0

        shown_level -= served * step_pct
        lag_steps = round((100.0 - true_level) - (100.0 - shown_level))
        max_lag_steps = max(max_lag_steps, lag_steps)
        rows.append((cycle, arrivals, served, dropped, backlog, lag_steps))

        # 事件结束且（截断方案队列恒空 / 累积方案队列清空）后停止
        if true_level <= 1e-9 and (mode == "truncate" or backlog == 0):
            break

    return {
        "rows": rows,
        "cycles": cycle,
        "dropped_total": dropped_total,
        "max_dropped_one_cycle": max_dropped_one_cycle,
        "max_lag_steps": max_lag_steps,
        "final_backlog": backlog,
        "shown_level": shown_level,
    }


def main():
    T = 1.0          # 刷新间隔 1s（一个重排周期 = 一帧预算窗口）
    B = 3            # 每周期最多改 3 次宽度
    step = 1.0       # 每次改宽 = 1% 刻度，满条 100 个刻度
    rates = [5, 10, 15, 20]

    print("=" * 78)
    print(f"参数: T={T}s  B={B} 次/周期  刻度={step}%/次  事件=100%->0")
    print("解析临界速率 v* = B·s/T =", B * step / T, "%/s")
    print("=" * 78)

    for v in rates:
        arr = v * T / step                       # 每周期到达请求数
        tr = simulate(v, T, B, step, "truncate")
        ac = simulate(v, T, B, step, "accumulate")
        # 解析值
        event_cycles = math.ceil(100.0 / (v * T))
        per_cycle_drop = max(0, arr - B)
        # 有限事件累积滞后上界: ceil((总到达 - 总服务能力在事件期内)/...)
        total_arrivals = 100
        served_during_event = min(B, arr) * event_cycles
        peak_backlog_theory = max(0, total_arrivals - B * event_cycles)

        print(f"\n--- 速率 v = {v} %/s  (每周期到达 {arr:g} 次请求) ---")
        print(f"  截断方案: 总丢 {tr['dropped_total']:>3} 次, "
              f"单周期最多丢 {tr['max_dropped_one_cycle']:g} 次, "
              f"事件结束显示停在 {tr['shown_level']:.0f}% (永久缺口 "
              f"{tr['shown_level']:.0f} 刻度)")
        print(f"  累积方案: 丢 {ac['dropped_total']} 次, "
              f"峰值滞后 {ac['max_lag_steps']} 刻度, "
              f"收尾清空 backlog 用时共 {ac['cycles']} 周期, "
              f"最终显示 {ac['shown_level']:.0f}%")
        print(f"  解析核对: 单周期丢={per_cycle_drop:g}, "
              f"事件持续={event_cycles} 周期, "
              f"峰值 backlog 理论={peak_backlog_theory:g}, "
              f"恒定速率滞后上界/周期=({arr:g}-{B})={arr - B:g} 刻度")

    # 60fps 逐帧口径的补充核对（预算仍是每帧 3 次）
    print("\n" + "=" * 78)
    print("补充：60fps 逐帧口径 T=1/60 s，预算 3 次/帧")
    for v in [5, 20]:
        Tf = 1 / 60
        arr = v * Tf / step
        print(f"  v={v}%/s: 每帧到达 {arr:.4f} 次 => "
              f"平均 {arr:.4f} 次/帧，远小于预算 3，无丢帧；"
              f"临界 v* = B·s/Tf = {B * step / Tf:.0f} %/s")


if __name__ == "__main__":
    main()
