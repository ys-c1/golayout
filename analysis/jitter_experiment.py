#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
低精度浮点下 HUD 投影求解器的抖动实验（正式版）。

逐算子移植 Go 版 internal/solve/solve.go 的投影迭代：
  r   = b + sum(c_i * x_i)
  nrm = sum(c_i * c_i)
  lam = -r / nrm
  x_i = x_i + lam * c_i
每个中间量按目标 dtype 舍入（numpy float32 每步都舍入，与 Go 用
float32 变量逐步计算的舍入路径一致）。

抖动来源建模：真实 HUD 每帧重新求解，上游输入（右缘目标、测量值）在
低精度管线里逐帧有 ULP 量级的量化抖动。实验令该输入常量每帧加
N(0, u·X) 的扰动（X 为坐标量级），再统计投影后各元素坐标的逐帧抖动。
静态偏移（零扰动下 f32 固定点相对 f64 解的偏差）单独统计，不计入抖动。
"""
from __future__ import annotations

import json
import os

import numpy as np

U32 = np.float32(np.finfo(np.float32).eps / 2.0)   # 5.9605e-08
U64 = np.float64(np.finfo(np.float64).eps / 2.0)   # 1.1102e-16
ITERS = 64          # 与 api.DefaultOptions().Iterations 对齐
CMAX = 100.0        # 题目给定系数范围 |c| <= 100


# ---------------------------------------------------------------- 约束系统
def hud3(scale: float, right_jitter: float = 0.0):
    """三框软链 HUD（L/M/R），仅左缘硬锚定，右缘目标逐帧可抖。

    系数覆盖 +-1 / +-10 / +-100；几何常量随 scale 放大，系数不放大。
    f64 名义解：L.x=10s, M.x=160s, R.x=2800s；L.w=40s,M.w=40s,R.w=60s。
    """
    s = float(scale)
    rj = float(right_jitter)
    raw = [
        ([(0, 1.0)], -10.0 * s, 0, 2),                          # L.x=10s
        ([(2, 1.0)], -40.0 * s, 0, 2),                          # L.w=40s
        ([(4, 1.0), (0, -1.0)], -150.0 * s, 0, 1),              # M.x-L.x=150s
        ([(8, 1.0), (4, -10.0)], 1200.0 * s, 0, 1),             # R.x-10M.x=-1200s
        ([(8, 100.0), (0, -100.0)],                             # 100(R-L)=279000s
         -279000.0 * s - 100.0 * rj, 0, 0),
        ([(6, 1.0), (2, -1.0)], 0.0, 0, 1),                     # M.w=L.w
        ([(10, 1.0), (6, -1.0)], -20.0 * s, 0, 1),              # R.w-M.w=20s
    ]
    return raw, 12


def long_chain(n_boxes: int, width: float, right_jitter: float = 0.0):
    """n 框长链：左缘硬锚 + +-1 链约束 + +-100 右缘约束（右缘逐帧可抖）。"""
    nvar = n_boxes * 4
    gap, box_w = 8.0, 40.0
    raw = [([(0, 1.0)], -10.0, 0, 2)]
    for k in range(n_boxes - 1):
        raw.append(([(4 * (k + 1), 1.0), (4 * k, -1.0)],
                    -(box_w + gap), 0, 1))
    raw.append(([(4 * (n_boxes - 1), 100.0)],
                -100.0 * (width - box_w + right_jitter), 0, 0))
    return raw, nvar


# ---------------------------------------------------------------- 求解器
def _quant(raw, dtype):
    return [([(v, dtype(c)) for v, c in t], dtype(b), k, p)
            for t, b, k, p in raw]


def solve_once(raw, nvar, dtype, iters: int = ITERS):
    q = _quant(raw, dtype)
    x = np.zeros(nvar, dtype=dtype)
    prios = sorted({p for _, _, _, p in q}, reverse=True)
    for _ in range(iters):
        for prio in prios:
            for terms, b, kind, cp in q:
                if cp != prio:
                    continue
                r = dtype(b)
                for v, c in terms:
                    r = dtype(r + dtype(c * x[v]))
                if kind == 1 and r <= 0:
                    continue
                if kind == 2 and r >= 0:
                    continue
                nrm = dtype(0.0)
                for v, c in terms:
                    nrm = dtype(nrm + dtype(c * c))
                if nrm == 0:
                    continue
                lam = dtype(-r / nrm)
                for v, c in terms:
                    x[v] = dtype(x[v] + dtype(lam * c))
    return x


def nominal(builder, nvar):
    return solve_once(builder, nvar, np.float64)


# ---------------------------------------------------------------- 实验
def magnitude_groups(frames: int = 400, seed: int = 20261130):
    scales = [1e1, 1e3, 1e5, 1e7]
    rows, rng = [], np.random.default_rng(seed)
    for s in scales:
        base, nvar = hud3(s)
        ref = nominal(base, nvar)
        X = float(np.max(np.abs(ref)))
        for label, dtype, u in (("f32", np.float32, U32),
                                ("f64", np.float64, U64)):
            sig = float(u) * X
            fixed = solve_once(hud3(s, 0.0)[0], nvar, dtype)  # 静态固定点
            outs = np.empty((frames, nvar))
            for f in range(frames):
                rj = rng.normal(0.0, sig)
                outs[f] = solve_once(hud3(s, rj)[0], nvar, dtype)
            jit = outs - fixed                                  # 纯逐帧抖动
            err = outs - ref                                    # 抖动+静态
            rows.append(dict(
                scale=s, X=X, prec=label, u=float(u),
                rms=float(np.sqrt((jit ** 2).mean())),
                rms_softx=float(np.sqrt((jit[:, [4, 8]] ** 2).mean())),
                p99=float(np.percentile(np.abs(jit), 99)),
                jmax=float(np.max(np.abs(jit))),
                static_max=float(np.max(np.abs(fixed - ref))),
                total_max=float(np.max(np.abs(err))),
                k_rms=float(np.sqrt((jit ** 2).mean()) / (float(u) * X))))
    return rows


def left_vs_right(frames: int = 400, n_boxes: int = 16,
                  width: float = 1920.0, seed: int = 7):
    base, nvar = long_chain(n_boxes, width)
    ref = nominal(base, nvar)
    fixed = solve_once(long_chain(n_boxes, width, 0.0)[0], nvar, np.float32)
    X = float(np.max(np.abs(ref)))
    rng = np.random.default_rng(seed)
    sig = float(U32) * X
    outs = np.empty((frames, nvar))
    for f in range(frames):
        rj = rng.normal(0.0, sig)
        outs[f] = solve_once(long_chain(n_boxes, width, rj)[0],
                             nvar, np.float32)
    jit = outs - fixed
    rms = np.sqrt(np.mean(jit[:, 0::4] ** 2, axis=0))
    t = n_boxes // 3
    return dict(X=X, sigma_input=sig, box_x=ref[0::4].tolist(),
                box_rms=rms.tolist(),
                left=float(rms[:t].mean()), mid=float(rms[t:2 * t].mean()),
                right=float(rms[2 * t:].mean()),
                ratio=float(rms[2 * t:].mean() / rms[:t].mean()))


def rerandomization(frames: int = 400, s: float = 1e3, seed: int = 11):
    base, nvar = hud3(s)
    ref = nominal(base, nvar)
    fixed = solve_once(hud3(s, 0.0)[0], nvar, np.float32)
    X = float(np.max(np.abs(ref)))
    rng = np.random.default_rng(seed)
    sig = float(U32) * X

    # 冻结输入：同一约束（rj=0）两次 f32 求解必须逐位相同
    a = solve_once(hud3(s, 0.0)[0], nvar, np.float32)
    b = solve_once(hud3(s, 0.0)[0], nvar, np.float32)
    bit_identical = bool(np.array_equal(a.view(np.int32), b.view(np.int32)))

    # 活动输入：每帧重抽，软链 x 变量 M.x(4)、R.x(8)
    outs = np.empty((frames, nvar))
    rjs = np.empty(frames)
    for f in range(frames):
        rjs[f] = rng.normal(0.0, sig)
        outs[f] = solve_once(hud3(s, rjs[f])[0], nvar, np.float32)
    jit = outs - fixed
    soft = {}
    for vi, nm in ((4, "M.x"), (8, "R.x")):
        nz = jit[:, vi]
        nz_c = nz - nz.mean()
        denom = float(np.mean(nz_c ** 2))
        l1 = float(np.mean(nz_c[:-1] * nz_c[1:]) / denom) if denom > 0 else 0.0
        soft[nm] = dict(
            rms=float(np.sqrt(denom)),
            lag1=l1,
            sign_flip=float(np.mean(np.diff(np.sign(nz_c)) != 0)),
            series=nz.tolist())
    return dict(bit_identical=bit_identical,
                static_offset_max=float(np.max(np.abs(fixed - ref))),
                input_sigma=sig, soft=soft)


def precision_req(rows):
    out = []
    for r in rows:
        if r["prec"] != "f32":
            continue
        X, k = r["X"], r["k_rms"]
        u_one = 1.0 / (CMAX * X)
        u_rms = 1.0 / (k * X)
        out.append(dict(
            X=X,
            u_bound_single=u_one, mantissa_bits_single=int(np.ceil(np.log2(CMAX * X))),
            u_bound_rms=u_rms, mantissa_bits_rms=int(np.ceil(np.log2(k * X))),
            f32_pass_single=bool(U32 <= u_one), f64_pass_single=bool(U64 <= u_one),
            f32_pass_rms=bool(U32 <= u_rms), f64_pass_rms=bool(U64 <= u_rms)))
    return out


def main():
    out_dir = os.path.abspath(os.path.join(
        os.path.dirname(__file__), "..", "artifacts", "jitter"))
    os.makedirs(out_dir, exist_ok=True)

    mag = magnitude_groups()
    lr = left_vs_right()
    rr = rerandomization()
    req = precision_req(mag)

    with open(os.path.join(out_dir, "results.json"), "w") as f:
        json.dump(dict(u32=float(U32), u64=float(U64), iters=ITERS,
                       cmax=CMAX, magnitude=mag, left_right=lr,
                       rerand=dict(bit_identical=rr["bit_identical"],
                                   static_offset_max=rr["static_offset_max"],
                                   input_sigma=rr["input_sigma"],
                                   soft={k: {kk: vv for kk, vv in v.items()
                                             if kk != "series"}
                                         for k, v in rr["soft"].items()},
                                   series={k: v["series"]
                                           for k, v in rr["soft"].items()}),
                       precision_req=req),
                  f, indent=2, ensure_ascii=False)

    print(f"u32={U32:.4e} u64={U64:.4e} iters={ITERS} cmax={CMAX:.0f}\n")
    print("=== 四组坐标量级（jitter=扣掉静态固定点后的逐帧 RMS，px）===")
    print(f"{'X':>11} {'prec':>4} {'RMS':>11} {'RMS软x':>11} {'P99':>11} "
          f"{'max':>11} {'static':>9} {'k=RMS/uX':>9} {'>1px':>5}")
    for r in mag:
        print(f"{r['X']:>11.4g} {r['prec']:>4} {r['rms']:>11.4g} "
              f"{r['rms_softx']:>11.4g} {r['p99']:>11.4g} {r['jmax']:>11.4g} "
              f"{r['static_max']:>9.4g} {r['k_rms']:>9.3f} "
              f"{'YES' if r['rms'] > 1 else '':>5}")
    print("\n=== 长链左/中/右 f32 逐帧 RMS（px）===")
    print(f"X={lr['X']:.0f} 输入σ={lr['sigma_input']:.3g} "
          f"left={lr['left']:.3g} mid={lr['mid']:.3g} right={lr['right']:.3g} "
          f"右/左={lr['ratio']:.2f}x")
    print("\n=== 逐帧重随机 ===")
    print(f"冻结输入两次 f32 求解逐位相同: {rr['bit_identical']}")
    for nm, v in rr["soft"].items():
        print(f"{nm}: RMS={v['rms']:.4g} lag-1={v['lag1']:+.4f} "
              f"符号翻转率={v['sign_flip']:.3f}")
    print(f"系数一次性量化的静态偏移(max)={rr['static_offset_max']:.4g} px")
    print("\n=== |j|<=1px 精度反求（f32 各组）===")
    for q in req:
        print(f"X={q['X']:.3g}: 一次上界 u<={q['u_bound_single']:.2e} "
              f"(尾数>={q['mantissa_bits_single']}b, f32达标={q['f32_pass_single']}); "
              f"RMS u<={q['u_bound_rms']:.2e} (尾数>={q['mantissa_bits_rms']}b, "
              f"f32达标={q['f32_pass_rms']}); f64 均达标")
    print(f"\n结果 -> {out_dir}/results.json")


if __name__ == "__main__":
    main()
