#!/usr/bin/env python3
"""技能图标换色板：饱和度增益的溢出判定与实测取色核对。

任务：技能图标按增益 g 换色板，饱和度写成 S' = min(1, g*S)，可见增益
g_vis = min(g, 1/S)。g > 1 时高饱和区域被截到 S = 1（溢出）。本文从渲染图
逐像素独立复算：

1. 模型：溢出集合 O(g) = {S > 1/g}，g <= 1 时为空；偏差 delta = g*S - 1。
2. 阈值结构：O(g) 是原饱和度的上水平集；溢出像素与非溢出像素的 S0 被
   1/g 严格分开 ⇒ 只有高饱和区域受影响，色相/明度不变 ⇒ 不是整图偏色。
3. 安全区间：P(S > 1/g) <= 10%  <=>  g <= 1/t，t 为 90% 分位阈值；
   区间 [1, 1/t] 的宽 (1-t)/t 随 t 单调下降 ⇒ 原图饱和上升，区间收窄。
4. 四组核对：2 档原图饱和 × 2 个增益，模型与渲染图逐像素比对；
   占比超过一成的写增益、占比与溢出偏差。
"""

import json
import math
import os

import numpy as np
from PIL import Image

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ART = os.path.join(ROOT, "artifacts", "palette_gain")
with open(os.path.join(ART, "data", "data.json"), encoding="utf-8") as f:
    DATA = json.load(f)

GAINS = (1.1, 1.3)
LEVELS = ("medium", "high")
LIMIT = 0.10


# ---------------------------------------------------------------- HSV helpers

def rgb_to_hsv(rgb):
    """rgb: uint8 ...x3 -> (h in [0,1), s in [0,1], v in [0,1])."""
    x = rgb.astype(np.float64) / 255.0
    r, g, b = x[..., 0], x[..., 1], x[..., 2]
    mx = x.max(-1)
    mn = x.min(-1)
    d = mx - mn
    s = np.zeros_like(mx)
    np.divide(d, mx, out=s, where=mx > 0)
    h = np.zeros_like(mx)
    with np.errstate(divide="ignore", invalid="ignore"):
        hr = ((g - b) / d) % 6.0
        hg = (b - r) / d + 2.0
        hb = (r - g) / d + 4.0
    h = np.where(mx == r, hr, np.where(mx == g, hg, hb))
    h = np.where(d > 0, (h / 6.0) % 1.0, 0.0)
    return h, s, mx


def hsv_to_rgb(h, s, v):
    i = np.floor(h * 6.0).astype(np.int32) % 6
    f = h * 6.0 - np.floor(h * 6.0)
    p = v * (1 - s)
    q = v * (1 - f * s)
    t = v * (1 - (1 - f) * s)
    r = np.select([i == 0, i == 1, i == 2, i == 3, i == 4, i == 5], [v, q, p, p, t, v])
    g = np.select([i == 0, i == 1, i == 2, i == 3, i == 4, i == 5], [t, v, v, q, p, p])
    b = np.select([i == 0, i == 1, i == 2, i == 3, i == 4, i == 5], [p, p, t, v, v, q])
    return np.stack([r, g, b], -1)


def load(path):
    return np.asarray(Image.open(path).convert("RGBA"))


def nearest_rank(sorted_vals, p):
    """Nearest-rank percentile: 1-indexed rank ceil(p*n)（与数据文件口径一致）。"""
    return float(sorted_vals[int(math.ceil(p * len(sorted_vals))) - 1])


def render_gain(h, s, v, gain):
    """按模型在 8 位 RGB 上重渲染，返回新图与 S'。"""
    rgb = np.clip(np.rint(hsv_to_rgb(h, np.minimum(1.0, gain * s), v) * 255), 0, 255)
    return rgb.astype(np.uint8)


# ------------------------------------------------------------------ analysis

def analyse_level(name, meta):
    base = load(os.path.join(ROOT, meta["sheet"]))
    opaque = base[..., 3] == 255
    h0, s0, v0 = rgb_to_hsv(base[..., :3])
    S0 = s0[opaque]
    H0 = h0[opaque]
    V0 = v0[opaque]
    n = S0.size

    order = np.sort(S0)
    t90 = nearest_rank(order, 0.90)
    stats = {
        "name": name,
        "base": meta["base"],
        "n": int(n),
        "mean": float(S0.mean()),
        "median": float(np.median(S0)),
        "max": float(S0.max()),
        "quantiles": {f"{p:.2f}": float(np.quantile(S0, p))
                      for p in (0.5, 0.75, 0.80, 0.90, 0.95, 0.99)},
        "t90": t90,
        "G_star": 1.0 / t90,
        "width": 1.0 / t90 - 1.0,
    }
    vals, counts = np.unique(S0, return_counts=True)
    stats["count_gt_t90"] = int(counts[vals > t90].sum())
    stats["frac_gt_t90"] = stats["count_gt_t90"] / n
    # 第一个被排除的增益：下一个更低的离散饱和度
    lower = float(vals[vals < t90][-1])
    stats["next_value"] = lower
    stats["next_gain"] = 1.0 / lower
    stats["next_frac"] = float(counts[vals > lower].sum()) / n
    # 8 位渲染口径下的实测上界（S 恰好回到 1 的首个增益）
    lo, hi = 1.0, 2.0
    for _ in range(60):
        mid = 0.5 * (lo + hi)
        rgb = render_gain(h0, s0, v0, mid)
        _, sm, _ = rgb_to_hsv(rgb)
        frac = float((sm[opaque] >= 1.0 - 1e-12).mean())
        if frac <= LIMIT:
            lo = mid
        else:
            hi = mid
    stats["measured_G_star"] = lo
    stats["measured_width"] = lo - 1.0

    groups = {}
    for g in GAINS:
        act = load(os.path.join(ART, "sheets", f"{name}_g{g}.png"))
        assert np.array_equal(act[..., 3], base[..., 3]), "alpha mask differs between sheets"
        h1, s1, v1 = rgb_to_hsv(act[..., :3])
        S1, H1, V1 = s1[opaque], h1[opaque], v1[opaque]

        pred = g * S0 > 1.0
        over = g * S0 - 1.0
        meas = S1 >= 1.0 - 1e-12
        extra = meas & ~pred          # 8 位舍入导致“提前”截断的毛边
        miss = pred & ~meas

        sim_rgb = render_gain(h0, s0, v0, g)
        sim = np.dstack([sim_rgb, base[..., 3]])
        sim_eq = float((sim[opaque] == act[opaque]).all(1).mean())
        sim_maxdiff = int(np.abs(sim.astype(int)[opaque] - act.astype(int)[opaque]).max())
        _, ssim, _ = rgb_to_hsv(sim[..., :3])
        sim_meas = ssim[opaque] >= 1.0 - 1e-12

        dh = np.abs(((H1 - H0 + 0.5) % 1.0) - 0.5) * 360.0
        dev = np.abs(S1 - g * S0)

        key = f"g{g}"
        groups[key] = {
            "g": g,
            "threshold": 1.0 / g,
            "pred": int(pred.sum()),
            "pred_frac": float(pred.mean()),
            "meas": int(meas.sum()),
            "meas_frac": float(meas.mean()),
            "extra": int(extra.sum()),
            "miss": int(miss.sum()),
            "agree": float((pred == meas).mean()),
            "over_max": float(over[pred].max()) if pred.any() else 0.0,
            "over_mean": float(over[pred].mean()) if pred.any() else 0.0,
            "over_median": float(np.median(over[pred])) if pred.any() else 0.0,
            "over_p95": float(np.quantile(over[pred], 0.95)) if pred.any() else 0.0,
            "min_S0_clip": float(S0[pred].min()) if pred.any() else None,
            "max_S0_nonclip": float(S0[~pred].max()),
            "meas_min_S0_clip": float(S0[meas].min()) if meas.any() else None,
            "meas_max_S0_nonclip": float(S0[~meas].max()),
            "worst_S0": float(S0[pred].max()) if pred.any() else None,
            "worst_requested": float(g * S0[pred].max()) if pred.any() else None,
            "worst_gvis": float(1.0 / S0[pred].max()) if pred.any() else 1.0,
            "hue_median_deg": float(np.median(dh)),
            "hue_p99_deg": float(np.quantile(dh, 0.99)),
            "hue_max_deg": float(dh.max()),
            "value_max_dev": float(np.abs(V1 - V0).max()),
            "dev_nonover_max": float(dev[~pred].max()),
            "dev_nonover_mean": float(dev[~pred].mean()),
            "fringe_max_deficit": float((1.0 - g * S0[extra]).max()) if extra.any() else 0.0,
            "sim_eq_pct": sim_eq * 100.0,
            "sim_maxdiff": sim_maxdiff,
            "sim_setdiff": int((sim_meas ^ meas).sum()),
        }
    stats["groups"] = groups

    # 命名色板条目：能从渲染色里逐值抽出的 64 个（base 色阶仅以渐变存在）
    entries = []
    for e in DATA["palette_entries"][name]:
        target = np.array([int(e["hex"][i:i + 2], 16) for i in (1, 3, 5)])
        m = (base[..., :3] == target).all(-1) & opaque
        row = {"icon": e["icon"], "tone": e["tone"], "hex": e["hex"], "nominal_s": e["s"],
               "npx": int(m.sum()), "s0_measured": float(s0[m][0]) if m.any() else None}
        entries.append(row)
    stats["entries_missing"] = int(sum(r["s0_measured"] is None for r in entries))
    stats["entries_total"] = len(entries)
    stats["entries"] = entries
    return stats, opaque, S0, h0, s0, v0, base


def dominance(med, high):
    """高饱和档逐像素不低于中等档（两档使用同一 alpha 掩码）。"""
    assert np.array_equal(med[0], high[0]), "alpha masks differ across levels"
    diff = high[1] - med[1]
    return {"n": int(diff.size), "min": float(diff.min()), "median": float(np.median(diff)),
            "max": float(diff.max()), "num_lower": int((diff < 0).sum())}

def lift_scan(base_S, t0, deltas):
    rows = []
    for d in deltas:
        t = min(1.0, t0 + d)
        g = 1.0 / t if t > 0 else float("inf")
        frac = float((base_S + d > t).mean()) if t < 1.0 else 0.0
        rows.append({"delta": d, "t": t, "G_star": g, "width": g - 1.0, "frac_at_G": frac})
    return rows


def sweep_check():
    rows = []
    for r in DATA["sweep"]:
        rows.append({
            "base": r["base"], "q90": r["q90"], "G_star": r["G_star"], "width": r["half_width"],
            "G_star_consistency": abs(r["G_star"] - (1.0 / r["q90"]) if r["q90"] < 1.0 else r["G_star"] - 1.0),
            "clipped": r["q90"] >= 1.0,
        })
    mono_q = all(b["q90"] >= a["q90"] for a, b in zip(rows, rows[1:]))
    mono_G = all(b["G_star"] <= a["G_star"] for a, b in zip(rows, rows[1:]))
    mono_w = all(b["width"] <= a["width"] for a, b in zip(rows, rows[1:]))
    return {"rows": rows, "monotone_q90": mono_q, "monotone_G": mono_G,
            "monotone_width": mono_w, "clipped": [r["base"] for r in rows if r["clipped"]]}


def palette_rows(stats, name):
    """命名色板条目的溢出核对（取自 data.json，可与渲染色 S0 对照）。"""
    out = {}
    for g in GAINS:
        blk = DATA["palette_overflow"][name][str(g)]
        rows = [r for r in blk["rows"] if r["over"] > 0]
        out[str(g)] = {
            "total": blk["total"], "overflow": blk["overflow"], "max_over": blk["max_over"],
            "worst": max(blk["rows"], key=lambda r: r["over"]) if blk["rows"] else None,
            "tones": {},
            "rows": rows,
        }
        for r in rows:
            out[str(g)]["tones"][r["tone"]] = out[str(g)]["tones"].get(r["tone"], 0) + 1
    return out


def main():
    stats = {}
    packs = {}
    for name in LEVELS:
        s, *pack = analyse_level(name, DATA["levels"][name])
        stats[name] = s
        packs[name] = pack

    dom = dominance(packs["medium"], packs["high"])
    t0 = stats["medium"]["t90"]
    deltas = [-0.14, -0.12, -0.10, -0.08, -0.06, -0.04, -0.02, 0.0,
              0.02, 0.04, 0.06, 0.08, 0.10, 0.12,
              stats["high"]["t90"] - t0, 0.16, 0.18, 0.20, 0.22, 0.223, 0.24]
    lift = lift_scan(packs["medium"][2], t0, deltas)
    sweep = sweep_check()

    out = {"levels": stats, "dominance": dom, "lift_scan": lift, "sweep": sweep,
           "palette": {name: palette_rows(stats[name], name) for name in LEVELS}}

    # ------------------------------------------------------------ console
    print("=" * 80)
    print("模型：S' = min(1, g*S)；溢出 O(g) = {S > 1/g}；可见增益 g_vis = min(g, 1/S)")
    print(f"判据：溢出像素占比 P(S > 1/g) <= {LIMIT:.0%}；不透明像素统计（alpha=255）")
    print("=" * 80)

    for name in LEVELS:
        L = stats[name]
        print(f"\n## 原图饱和档 {name}（基础饱和度 {L['base']}，不透明像素 {L['n']}）")
        print(f"   S0 均值 {L['mean']:.6f}，中位 {L['median']:.6f}，最大 {L['max']:.6f}")
        print(f"   90% 分位 t={L['t90']:.9f}  ->  G*=1/t={L['G_star']:.9f}，"
              f"安全区间 [1, {L['G_star']:.9f}]，宽 {L['width']:.9f}")
        print(f"   下一个离散值 {L['next_value']:.9f}（g={L['next_gain']:.9f}）时占比 "
              f"{L['next_frac']*100:.5f}%，已越线；8 位实测上界 {L['measured_G_star']:.9f}"
              f"（宽 {L['measured_width']:.9f}）")
        print(f"   命名色缺口：{L['entries_missing']}/{L['entries_total']} 个 base 色阶无法逐值抽出")
        for g in GAINS:
            G = L["groups"][f"g{g}"]
            print(f"\n   --- g={g}（阈值 1/g={G['threshold']:.9f}）---")
            print(f"   模型 {G['pred']} 像素 = {G['pred_frac']*100:.5f}%；"
                  f"实测 S=1 的 {G['meas']} 像素 = {G['meas_frac']*100:.5f}%")
            print(f"   集合差：实测多 {G['extra']}（8 位毛边，最深 {G['fringe_max_deficit']:.7f}），"
                  f"模型多 {G['miss']}；逐像素一致率 {G['agree']*100:.5f}%")
            if G["pred"]:
                print(f"   溢出像素原 S0 ∈ [{G['min_S0_clip']:.9f}, {G['worst_S0']:.9f}]；"
                      f"非溢出 S0 <= {G['max_S0_nonclip']:.9f}（阈值分层，间隙 "
                      f"{G['min_S0_clip']-G['max_S0_nonclip']:.9f}）")
                print(f"   实测口径：截断像素最小 S0={G['meas_min_S0_clip']:.9f}，"
                      f"未截断最大 S0={G['meas_max_S0_nonclip']:.9f}")
                print(f"   偏差 δ=g*S0-1：最大 {G['over_max']:.7f}（对应 S0={G['worst_S0']:.9f}，"
                      f"请求 {G['worst_requested']:.9f}，可见增益仅 {G['worst_gvis']:.9f}）")
                print(f"                     中位 {G['over_median']:.7f}，均值 {G['over_mean']:.7f}，"
                      f"p95 {G['over_p95']:.7f}")
            else:
                print(f"   无溢出；非溢出 S0 <= {G['max_S0_nonclip']:.9f}")
            print(f"   色相：中位 {G['hue_median_deg']:.4f}°，p99 {G['hue_p99_deg']:.4f}°，"
                  f"最大 {G['hue_max_deg']:.4f}°；明度最大偏差 {G['value_max_dev']:.7f}")
            print(f"   非溢出像素 |S'-g*S|：最大 {G['dev_nonover_max']:.7f}，"
                  f"均值 {G['dev_nonover_mean']:.7f}")
            print(f"   8 位自洽重渲染：逐像素全等 {G['sim_eq_pct']:.3f}%，最大通道差 "
                  f"{G['sim_maxdiff']}，溢出集合差 {G['sim_setdiff']}")

    print("\n## 两档原图逐像素比较（高饱和档支配中等档）")
    print(f"   S(high)-S(medium)：min {dom['min']:.9f}，中位 {dom['median']:.9f}，"
          f"max {dom['max']:.9f}；更低像素数 {dom['num_lower']}")

    print("\n## 安全区间随原图饱和收窄（以 medium 分布整体 +δ 为例）")
    print("   δ          t           G*=1/t      区间宽")
    for r in lift:
        print(f"   {r['delta']:+.6f}  {r['t']:.9f}  {r['G_star']:.9f}  {r['width']:.9f}")

    print(f"\n## 基础饱和度扫描（数据文件 sweep，20 档）：单调 q90={sweep['monotone_q90']}，"
          f"G*={sweep['monotone_G']}，宽={sweep['monotone_width']}；q90 触顶的档位 {sweep['clipped']}")
    for r in sweep["rows"]:
        print(f"   base {r['base']:.2f}: q90 {r['q90']:.6f}  G* {r['G_star']:.6f}  "
              f"宽 {r['width']:.6f}  一致性 {r['G_star_consistency']:.2e}")

    print("\n## 命名色板条目级核对（80 色/档）")
    for name in LEVELS:
        for g in GAINS:
            p = out["palette"][name][str(g)]
            worst = p["worst"]
            print(f"   {name:6s} g={g}: 溢出 {p['overflow']}/{p['total']} "
                  f"= {p['overflow']/p['total']*100:.2f}%，最大 δ {p['max_over']:.7f}，"
                  f"按色阶 {p['tones']}"
                  + (f"，最坏 icon{worst['icon']} {worst['tone']} s0={worst['s0']:.4f} "
                     f"请求 {worst['requested']:.6f} 偏差 {worst['over']:.6f}" if worst else ""))

    print("\n## 四组核对（模型占比 vs 实测占比）")
    print("   档位    增益   阈值      模型占比      实测占比      差(实测-模型)  最大 δ")
    for name in LEVELS:
        for g in GAINS:
            G = stats[name]["groups"][f"g{g}"]
            print(f"   {name:6s}  {g:<5} {G['threshold']:.5f}  {G['pred_frac']*100:9.5f}%  "
                  f"{G['meas_frac']*100:9.5f}%  {(G['meas_frac']-G['pred_frac'])*100:+9.5f}%  "
                  f"{G['over_max']:.7f}")

    out_path = os.path.join(ROOT, "analysis", "verify_from_render.json")
    with open(out_path, "w", encoding="utf-8") as f:
        json.dump(out, f, ensure_ascii=False, indent=1)
    print(f"\n复核数据已写入 {os.path.relpath(out_path, ROOT)}")


if __name__ == "__main__":
    main()
