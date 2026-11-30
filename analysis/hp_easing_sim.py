#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
血条缓动读数：60 FPS 帧级仿真。
模型：
  指数缓动  d[k] = d[k-1] + alpha*(t[k]-d[k-1]),  alpha = 1 - exp(-h/tau)
  线性缓动  d[k] = d[k-1] + clamp(t[k]-d[k-1], -v*h, +v*h), v = 1/tau (全幅/秒)
  分段指数  按 |gap| 落区选 tau：gap 越小 tau 越大（压抖动），gap 越大 tau 越小（压滞后）
输出：终端表格、results.json 与 figs/ 下五张图。
本脚本只读取自身生成的合成信号，不读取任何外部不可信数据。
"""
import json
import math
import os

import numpy as np
import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib import font_manager

# ---------------------------------------------------------------- 全局样式
FONT = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"
font_manager.fontManager.addfont(FONT)
plt.rcParams["font.family"] = "Noto Sans CJK SC"
plt.rcParams["axes.unicode_minus"] = False
plt.rcParams["figure.dpi"] = 130
plt.rcParams["savefig.dpi"] = 150

SURFACE = "#fcfcfb"
GRID = "#e1e0d9"
INK = "#0b0b0b"
MUTED = "#898781"
BLUE = "#2a78d6"
ORANGE = "#eb6834"
AQUA = "#1baf7a"
YELLOW = "#eda100"
MAGENTA = "#e87ba4"
VIOLET = "#6250d6"
RED = "#e34948"
GREEN = "#008300"
# 有序等级（分段数 N）用蓝色阶：250/350/450/600
BLUE_RAMP = ["#86b6ef", "#5598e7", "#2a78d6", "#184f95"]
plt.rcParams.update({
    "axes.facecolor": SURFACE, "figure.facecolor": SURFACE,
    "axes.edgecolor": "#c3c2b7", "text.color": INK,
    "axes.labelcolor": "#52514e", "xtick.color": MUTED, "ytick.color": MUTED,
})

HERE = os.path.dirname(os.path.abspath(__file__))
FIGDIR = os.path.join(HERE, "figs")
os.makedirs(FIGDIR, exist_ok=True)

FPS = 60.0
H = 1.0 / FPS                       # 帧间隔 16.667 ms
TAUS = [16.7, 50.0, 83.3, 150.0]   # 四组时间常数 (ms)，约 1/3/5/9 帧
RNG = np.random.default_rng(20261201)


# ---------------------------------------------------------------- 两种缓动
def exp_alpha(tau_ms):
    return 1.0 - math.exp(-H / (tau_ms / 1000.0))


def filter_exp(target, tau_ms):
    a = exp_alpha(tau_ms)
    d = np.empty_like(target, dtype=float)
    d[0] = target[0]
    for k in range(1, len(target)):
        d[k] = d[k - 1] + a * (target[k] - d[k - 1])
    return d


def filter_lin(target, tau_ms, deadband=0.0):
    v = 1.0 / (tau_ms / 1000.0)      # 全幅/秒
    step = v * H                     # 每帧最大移动（归一化单位/帧）
    d = np.empty_like(target, dtype=float)
    d[0] = target[0]
    for k in range(1, len(target)):
        gap = target[k] - d[k - 1]
        if abs(gap) <= deadband:
            d[k] = d[k - 1]
        else:
            d[k] = d[k - 1] + np.clip(gap, -step, step)
    return d


def filter_piece_exp(target, taus_ms, gaps):
    """分段指数。gaps 为升序分界；gap<=gaps[0] 用 taus[0]（最大 tau），
    gap>gaps[-1] 用 taus[-1]（最小 tau）。"""
    bounds = list(gaps) + [np.inf]
    alphas = [exp_alpha(t) for t in taus_ms]
    d = np.empty_like(target, dtype=float)
    d[0] = target[0]
    for k in range(1, len(target)):
        gap = abs(target[k] - d[k - 1])
        seg = next(i for i, b in enumerate(bounds) if gap <= b)
        d[k] = d[k - 1] + alphas[seg] * (target[k] - d[k - 1])
    return d


# ---------------------------------------------------------------- 测试信号
def step_signal(n=240, level=1.0, step_at=30):
    t = np.zeros(n)
    t[step_at:] = level
    return t, step_at


def ramp_signal(n, rate_norm_per_s):
    return np.array([min(1.0, rate_norm_per_s * k * H) for k in range(n)])


def jitter_signal(n=600, sigma=0.01):
    base = 0.5 + 0.05 * np.sin(np.linspace(0, 4 * np.pi, n))
    return base + RNG.normal(0.0, sigma, n), base


def mixed_signal(n=900, sigma=0.01):
    """爆发掉血/回血 + 带噪声平台：15 秒实战波形。"""
    t = np.empty(n)
    level = 0.80
    bursts = {60: 0.45, 360: 0.70, 600: 0.55}   # 帧 -> 新真值
    for k in range(n):
        if k in bursts:
            level = bursts[k]
        t[k] = level
    noisy = t + RNG.normal(0.0, sigma, n)
    return noisy, t, bursts


def settling_frames(disp, target, step_at, frac=0.05):
    amp = target[-1] - target[step_at - 1]
    err = np.abs(target - disp)
    within = err <= frac * abs(amp)
    for k in range(step_at, len(disp)):
        if within[k:].all():
            return k - step_at
    return -1


def ramp_lag_ms(disp, target, rate_norm_per_s, lo=0.45, hi=0.8):
    n = len(target)
    seg = slice(int(lo * n), int(hi * n))
    err = float(np.mean(target[seg] - disp[seg]))
    return err / rate_norm_per_s * 1000.0


def flicker_rate(disp_float):
    hp = np.round(disp_float * 1000.0).astype(int)   # 全幅=1000 HP 取整
    return float(np.mean(np.diff(hp) != 0))


# ====================================================================
# 1) 四组 tau：指数缓动
# ====================================================================
print("=" * 86)
print("一、指数缓动：四组时间常数（60 FPS, h=%.3f ms）" % (H * 1000))
print("=" * 86)
step, step_at = step_signal()
ramp = ramp_signal(300, 0.2)                       # 200 HP/s 常规斜变
jit_sig, jit_base = jitter_signal()
rms_in = float(np.std(jit_sig - jit_base))

rows = []
for tau in TAUS:
    a = exp_alpha(tau)
    ds = filter_exp(step, tau)
    dr = filter_exp(ramp, tau)
    dj = filter_exp(jit_sig, tau)
    set5 = settling_frames(ds, step, step_at, 0.05)
    set1 = settling_frames(ds, step, step_at, 0.01)
    lag = ramp_lag_ms(dr, ramp, 0.2)
    lag_disc_pred = (1.0 / a - 1.0) * H * 1000.0     # 离散精确稳态滞后
    rms_out = float(np.std(dj - filter_exp(jit_base, tau)))
    rows.append(dict(tau_ms=tau, frames=tau / (H * 1000), alpha=a,
                     set5_ms=set5 * H * 1000, set1_ms=set1 * H * 1000,
                     lag_meas_ms=lag, lag_cont_pred_ms=tau,
                     lag_disc_pred_ms=lag_disc_pred,
                     dev_vs_tau_ms=lag - tau, dev_vs_disc_ms=lag - lag_disc_pred,
                     jitter_ratio=rms_out / rms_in, flicker=flicker_rate(dj)))
    print(f"τ={tau:6.1f}ms({tau/(H*1000):4.1f}帧) α={a:.4f} "
          f"5%稳定={set5*H*1000:6.1f}ms 1%稳定={set1*H*1000:6.1f}ms "
          f"斜变滞后实测={lag:7.2f}ms 连续预测=τ={tau:6.1f} 离散预测={lag_disc_pred:7.2f} "
          f"对τ偏差={lag-tau:+6.2f} 抖动比={rms_out/rms_in:.3f} 跳帧={flicker_rate(dj):.3f}")
print("离散展开: lag = (1/α−1)·h = τ − h/2 + h²/(12τ) − …，即滞后=τ，仅差半帧量化。")

# ====================================================================
# 2) 线性缓动
# ====================================================================
print()
print("=" * 86)
print("二、线性缓动：同四组时间常数（v=1/τ 全幅/秒）")
print("=" * 86)
slow = ramp_signal(600, 0.05)        # 50 HP/s
fast = ramp_signal(120, 10.0)        # 10 全幅/秒：6 帧（100ms）走完整条，大幅治疗
rise_end = int(math.ceil(1.0 / (10.0 * H)))   # 斜变触顶帧（上升段终点）
lin_rows = []
for tau in TAUS:
    v = 1.0 / (tau / 1000.0)
    ds = filter_lin(step, tau)
    set5 = settling_frames(ds, step, step_at, 0.05)
    set1 = settling_frames(ds, step, step_at, 0.01)
    dslow = filter_lin(slow, tau)
    dfast = filter_lin(fast, tau)
    lag_slow = ramp_lag_ms(dslow, slow, 0.05, lo=0.45, hi=0.8)
    # 上升段内最大掉队误差（触顶后平台再追平不算跟踪能力）
    rise_err = float(np.max(np.abs(fast[:rise_end] - dfast[:rise_end]))) if v < 10.0 else 0.0
    dj = filter_lin(jit_sig, tau)
    base_f = filter_lin(jit_base, tau)
    rms_out = float(np.std(dj - base_f))
    flick = flicker_rate(dj)
    flick_db = flicker_rate(filter_lin(jit_sig, tau, deadband=0.005))
    lin_rows.append(dict(tau_ms=tau, v=v, set5_ms=set5 * H * 1000,
                         set1_ms=set1 * H * 1000, slow_lag_ms=lag_slow,
                         fast_keeps_up=bool(v >= 10.0), fast_rise_max_err=rise_err,
                         jitter_ratio=rms_out / rms_in, flicker=flick,
                         flicker_deadband=flick_db))
    print(f"τ={tau:6.1f}ms v={v:6.2f}/s 5%稳定={set5*H*1000:6.1f}ms "
          f"慢斜变滞后={lag_slow:5.1f}ms 快斜变(10条/s)"
          + (f"上升段最大掉队={rise_err:.3f}全幅(误差发散)" if v < 15 else "跟得住,掉队=0")
          + f" 抖动比={rms_out/rms_in:.3f} 跳帧={flick:.3f} 加0.5%死区={flick_db:.3f}")

# ====================================================================
# 3) 分段指数：N 与滞后量搭配（终端 tau 固定 83.3ms）
# ====================================================================
print()
print("=" * 86)
print("三、分段指数：分段数 N 与滞后量搭配（小 gap 大 τ 压抖，大 gap 小 τ 追变）")
print("=" * 86)
configs = [
    dict(N=1, taus=[83.3],                       gaps=[]),
    dict(N=2, taus=[83.3, 16.7],                 gaps=[0.10]),
    dict(N=3, taus=[83.3, 33.3, 16.7],           gaps=[0.08, 0.20]),
    dict(N=4, taus=[83.3, 50.0, 25.0, 16.7],     gaps=[0.05, 0.12, 0.25]),
]
seg_rows = []
for c in configs:
    ds = filter_piece_exp(step, c["taus"], c["gaps"])
    dr = filter_piece_exp(ramp, c["taus"], c["gaps"])
    dj = filter_piece_exp(jit_sig, c["taus"], c["gaps"])
    set5 = settling_frames(ds, step, step_at, 0.05)
    set1 = settling_frames(ds, step, step_at, 0.01)
    lag = ramp_lag_ms(dr, ramp, 0.2)
    base_f = filter_piece_exp(jit_base, c["taus"], c["gaps"])
    rms_out = float(np.std(dj - base_f))
    seg_rows.append(dict(N=c["N"], taus=c["taus"], gaps=c["gaps"],
                         set5_ms=set5 * H * 1000, set1_ms=set1 * H * 1000,
                         ramp_lag_ms=lag, jitter_ratio=rms_out / rms_in,
                         flicker=flicker_rate(dj)))
    print(f"N={c['N']} τ表(小gap→大gap)={c['taus']} 分界={c['gaps']} "
          f"5%稳定={set5*H*1000:6.1f}ms 1%稳定={set1*H*1000:6.1f}ms "
          f"慢斜变滞后={lag:6.1f}ms 抖动比={rms_out/rms_in:.3f} 跳帧={flicker_rate(dj):.3f}")

# 不同跳变幅度 × 分段数：5% 稳定时间搭配表
print()
print("三(补)、跳变幅度 × 分段数 的 5% 稳定时间 (ms)，阈值带=max(5%幅值, 2%全幅)")
amps = [0.05, 0.10, 0.15, 0.25, 0.40, 1.00]
amp_table = {c["N"]: [] for c in configs}
for amp in amps:
    sg, sa = step_signal(n=240, level=amp, step_at=30)
    thr = max(0.05 * amp, 0.02)
    line = f"幅度 {amp*100:5.1f}%全幅  阈值 {thr*100:4.1f}% |"
    for c in configs:
        d = filter_piece_exp(sg, c["taus"], c["gaps"])
        f = settling_frames(d, sg, sa, frac=thr / amp)
        ms = f * H * 1000
        amp_table[c["N"]].append(ms)
        line += f" N={c['N']}:{ms:7.1f} |"
    print(line)

# ====================================================================
# 4) 混合实战波形：单段 vs 分段
# ====================================================================
print()
print("=" * 86)
print("四、混合波形（3 次爆发 + 噪声平台，15s）：单段与分段总误差对比")
print("=" * 86)
mix_noisy, mix_true, bursts = mixed_signal()
plateau = np.ones(len(mix_true), bool)
for b in bursts:
    plateau[b:b + 30] = False                    # 爆发后 500ms 不计入平台统计


def mixed_metrics(disp, hold_frames=30):
    mae_plateau = float(np.mean(np.abs(disp[plateau] - mix_true[plateau])))
    max_burst = 0.0
    set_list = []
    burst_frames = sorted(bursts.keys())
    for idx, b in enumerate(burst_frames):
        window_end = burst_frames[idx + 1] if idx + 1 < len(burst_frames) else len(disp)
        new_level = mix_true[b]
        amp = abs(new_level - mix_true[b - 1])
        max_burst = max(max_burst,
                        float(np.max(np.abs(mix_true[b:window_end] - disp[b:window_end]))))
        # 持续 hold 帧（500ms）保持在阈值带内视为稳定；
        # 阈值带取 max(5% 爆发幅值, 2% 全幅)，下限对应血条读数的实际可读精度
        thr = max(0.05 * amp, 0.02)
        for k in range(b, window_end):
            j = min(k + hold_frames, window_end)
            if np.all(np.abs(mix_true[k:j] - disp[k:j]) <= thr):
                set_list.append((k - b) * H * 1000)
                break
    return mae_plateau, max_burst, float(np.mean(set_list)), flicker_rate(disp)


candidates = [
    ("单段 τ=16.7ms", filter_exp(mix_noisy, 16.7)),
    ("单段 τ=83.3ms", filter_exp(mix_noisy, 83.3)),
    ("单段 τ=150ms",  filter_exp(mix_noisy, 150.0)),
    ("分段 N=2",      filter_piece_exp(mix_noisy, [83.3, 16.7], [0.10])),
    ("分段 N=3",      filter_piece_exp(mix_noisy, [83.3, 33.3, 16.7], [0.08, 0.20])),
    ("分段 N=4",      filter_piece_exp(mix_noisy, [83.3, 50.0, 25.0, 16.7], [0.05, 0.12, 0.25])),
]
mix_rows = []
for name, d in candidates:
    mae, mx, st, fl = mixed_metrics(d)
    mix_rows.append(dict(name=name, plateau_mae=mae, burst_max_err=mx,
                         burst_settle5_ms=st, flicker=fl))
    print(f"{name:14s} 平台MAE={mae:.4f}全幅 爆发期最大误差={mx:.3f}全幅 "
          f"爆发后5%稳定={st:6.1f}ms 跳帧={fl:.3f}")

# ====================================================================
# 5) 超 100ms 组的修复对照
# ====================================================================
print()
print("=" * 86)
print("五、滞后>100ms 组（τ=150ms, N=1）的分段修复")
print("=" * 86)
lag150 = next(r["lag_meas_ms"] for r in rows if r["tau_ms"] == 150.0)
fix3 = filter_piece_exp(step, [83.3, 33.3, 16.7], [0.08, 0.20])
fix3_ramp = filter_piece_exp(ramp, [83.3, 33.3, 16.7], [0.08, 0.20])
print(f"单段 N=1 τ=150ms：斜变滞后实测 {lag150:.1f}ms，对 τ 偏差 {lag150-150:+.1f}ms（半帧量化），"
      f"对离散预测偏差 {lag150-(1/exp_alpha(150)-1)*H*1000:+.2f}ms")
print(f"三段 N=3 修复  ：阶跃5%稳定 {settling_frames(fix3,step,step_at,.05)*H*1000:.0f}ms "
      f"（原 433ms），慢斜变滞后 {ramp_lag_ms(fix3_ramp,ramp,.2):.1f}ms")

with open(os.path.join(HERE, "results.json"), "w", encoding="utf-8") as f:
    json.dump(dict(fps=FPS, h_ms=H * 1000, exp_rows=rows, lin_rows=lin_rows,
                   seg_rows=seg_rows,
                   amp_sweep=dict(amplitudes=amps,
                                  settle5_ms={str(c["N"]): amp_table[c["N"]] for c in configs}),
                   mix_rows=mix_rows,
                   over100=dict(tau_ms=150.0, N=1, lag_meas_ms=lag150,
                                dev_vs_tau_ms=lag150 - 150.0,
                                dev_vs_discrete_ms=lag150 - (1 / exp_alpha(150) - 1) * H * 1000,
                                fix_N=3, fix_settle5_ms=settling_frames(fix3, step, step_at, .05) * H * 1000,
                                fix_ramp_lag_ms=ramp_lag_ms(fix3_ramp, ramp, .2))),
              f, ensure_ascii=False, indent=2)

# ==================================================================== 图1 阶跃
fig, ax = plt.subplots(figsize=(8.4, 4.8))
tt = np.arange(len(step)) * H * 1000
colors = [BLUE, AQUA, VIOLET, RED]
for tau, c in zip(TAUS, colors):
    ax.plot(tt, filter_exp(step, tau), color=c, lw=2,
            label=f"指数 τ={tau:.0f}ms（{tau/(H*1000):.0f} 帧）")
ax.plot(tt, filter_lin(step, 50.0), color=INK, lw=2, ls="--",
        label="线性 τ=50ms（匀速逼近，线型区分）")
ax.plot(tt, step, color=MUTED, lw=1.4, ls=":", label="实际值（阶跃）")
ax.set_xlabel("时间 (ms)")
ax.set_ylabel("归一化显示值（全幅=1.0）")
ax.set_title("图1  阶跃响应：逼近速度由时间常数 τ 决定（60 FPS）")
ax.grid(color=GRID, lw=0.8)
ax.legend(frameon=False, fontsize=9, ncol=2)
fig.tight_layout()
fig.savefig(os.path.join(FIGDIR, "fig1_step.png"))
plt.close(fig)

# ==================================================================== 图2 斜变
fig, axes = plt.subplots(1, 2, figsize=(11.8, 4.6), sharey=False)
tt2 = np.arange(len(ramp)) * H * 1000
ax = axes[0]
ax.plot(tt2, ramp, color=MUTED, lw=1.6, ls=":", label="实际值 200 HP/s")
for tau, c in zip(TAUS, colors):
    ax.plot(tt2, filter_exp(ramp, tau), color=c, lw=2,
            label=f"τ={tau:.0f}ms，实测滞后 {next(r['lag_meas_ms'] for r in rows if r['tau_ms']==tau):.0f}ms")
ax.set_title("指数缓动：稳态读数滞后 ≈ τ（恒定，不发散）")
ax.set_xlabel("时间 (ms)")
ax.set_ylabel("归一化显示值")
ax.grid(color=GRID, lw=0.8)
ax.legend(frameon=False, fontsize=9)
tt3 = np.arange(len(fast)) * H * 1000
ax = axes[1]
ax.plot(tt3, fast, color=MUTED, lw=1.6, ls=":", label="实际值 10 全幅/s（大幅治疗）")
for tau, c in zip(TAUS, colors):
    ax.plot(tt3, filter_lin(fast, tau), color=c, lw=2, ls="--",
            label=f"线性 τ={tau:.0f}ms，v={1/(tau/1000):.1f}/s")
ax.set_title("线性缓动：斜率超过 v=1/τ 即掉队，误差持续发散")
ax.set_xlabel("时间 (ms)")
ax.set_ylabel("归一化显示值")
ax.grid(color=GRID, lw=0.8)
ax.legend(frameon=False, fontsize=9)
fig.suptitle("图2  斜变跟踪：指数滞后恒为 τ；线性只有“零滞后”或“发散”两态", y=1.02)
fig.tight_layout()
fig.savefig(os.path.join(FIGDIR, "fig2_ramp.png"), bbox_inches="tight")
plt.close(fig)

# ==================================================================== 图3 抖动
taus_dense = np.linspace(8, 200, 400)
alphas = 1 - np.exp(-H / (taus_dense / 1000.0))
ratios = np.sqrt(alphas / (2 - alphas))
fig, ax = plt.subplots(figsize=(8.4, 4.6))
ax.plot(taus_dense, ratios, color=BLUE, lw=2, label="指数缓动抖动 RMS 比 √(α/(2−α))")
for tau, c in zip(TAUS, colors):
    a = exp_alpha(tau)
    y = math.sqrt(a / (2 - a))
    ax.scatter([tau], [y], color=c, s=60, zorder=5)
    ax.annotate(f"{tau:.0f}ms", (tau, y), textcoords="offset points",
                xytext=(7, 7), fontsize=9, color=INK)
ax.axhline(0.5, color=MUTED, lw=1.5, ls="--")
ax.annotate("抖动比 0.5 上限 → τ≥33ms", (96, 0.5), textcoords="offset points",
            xytext=(0, 7), fontsize=9, color=MUTED)
ax.axvspan(33, 100, color=AQUA, alpha=0.12)
ax.annotate("可接受窗口\n33–100ms（2–6 帧）", (66, 0.86), ha="center",
            fontsize=10, color=GREEN)
ax.axvline(100, color=MUTED, lw=1.3, ls=":")
ax.annotate("滞后 100ms 上限", (100, 0.18), textcoords="offset points",
            xytext=(-90, 0), fontsize=9, color=MUTED)
ax.set_xlabel("时间常数 τ (ms)")
ax.set_ylabel("输出/输入 高频抖动 RMS 比")
ax.set_title("图3  τ 太小抖动直通（比值→1），τ 越大压抖越强但滞后越大")
ax.grid(color=GRID, lw=0.8)
ax.legend(frameon=False, fontsize=9, loc="upper right")
fig.tight_layout()
fig.savefig(os.path.join(FIGDIR, "fig3_jitter.png"))
plt.close(fig)

# ==================================================================== 图4 分段阶跃
fig, ax = plt.subplots(figsize=(8.6, 4.8))
seg_colors = BLUE_RAMP   # N 为有序等级，用蓝色顺序阶（浅→深）
ax.plot(tt, step, color=INK, lw=1.4, ls=":", label="实际值（阶跃）")
for r, c in zip(seg_rows, seg_colors):
    d = filter_piece_exp(step, r["taus"], r["gaps"])
    ax.plot(tt, d, color=c, lw=2,
            label=f"N={r['N']}：5%稳定 {r['set5_ms']:.0f}ms，1%稳定 {r['set1_ms']:.0f}ms")
ax.set_xlabel("时间 (ms)")
ax.set_ylabel("归一化显示值")
ax.set_title("图4  分段缓动阶跃：N 越大远端逼近越快，终端 τ=83ms 不变（压抖能力不变）")
ax.grid(color=GRID, lw=0.8)
ax.legend(frameon=False, fontsize=9)
fig.tight_layout()
fig.savefig(os.path.join(FIGDIR, "fig4_piecewise.png"))
plt.close(fig)

# ==================================================================== 图5 混合波形
fig, axes = plt.subplots(2, 1, figsize=(10.5, 7.2), sharex=True)
tm = np.arange(len(mix_true)) * H * 1000 / 1000.0
ax = axes[0]
ax.plot(tm, mix_noisy, color=MUTED, lw=0.8, alpha=0.7, label="带噪声实际值")
ax.plot(tm, filter_exp(mix_noisy, 16.7), color=BLUE, lw=1.6,
        label="单段 τ=16.7ms：滞后小但抖动直通")
ax.plot(tm, filter_exp(mix_noisy, 150.0), color=RED, lw=1.6,
        label="单段 τ=150ms：平滑但爆发后严重滞后")
ax.set_ylabel("归一化显示值")
ax.set_title("图5  混合实战波形（爆发掉血/回血 + 平台噪声）：单段缓动顾此失彼")
ax.grid(color=GRID, lw=0.8)
ax.legend(frameon=False, fontsize=9, ncol=3)
ax = axes[1]
ax.plot(tm, mix_noisy, color=MUTED, lw=0.8, alpha=0.7, label="带噪声实际值")
d3 = filter_piece_exp(mix_noisy, [83.3, 33.3, 16.7], [0.08, 0.20])
n3_settle = next(r["burst_settle5_ms"] for r in mix_rows if r["name"] == "分段 N=3")
n3_mae = next(r["plateau_mae"] for r in mix_rows if r["name"] == "分段 N=3")
ax.plot(tm, d3, color=AQUA, lw=1.8,
        label=f"分段 N=3 [83/33/17ms]：平台 MAE={n3_mae:.4f}（与 τ=83 同级），爆发稳定 {n3_settle:.0f}ms")
ax.set_ylabel("归一化显示值")
ax.set_xlabel("时间 (s)")
ax.set_title("分段缓动：小 gap 走大 τ 压抖，大 gap 切小 τ 追变，两者兼得")
ax.grid(color=GRID, lw=0.8)
ax.legend(frameon=False, fontsize=9)
fig.tight_layout()
fig.savefig(os.path.join(FIGDIR, "fig5_mixed.png"))
plt.close(fig)

print()
print("已写出 results.json 与 figs/fig1..fig5.png")
