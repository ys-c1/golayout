#!/usr/bin/env python3
"""暴击特效遮挡伤害数字：可见性模型与“层级 × 透出区”可行集合。

仅用标准库；以 `python3 -I analysis/crit_vfx_visibility.py` 运行。
复算 docs/crit-vfx-visibility.md 的全部解析数值，并写出 model.json 供
`crit_vfx_measure.py` 做录像核对：

  1. 可见性 V = 层级透过率 rho × 透射量 (1 - a)，a = A(1-h) sin(pi t/T)；
  2. 峰值不透明度下任何层级都低于可读门限 Theta；
  3. 仅调层级只能挽回固定比例的时长，峰值中心盲区与时长无关；
  4. 透出区下限 h_min(rho,T)（闭式）与特效可辨上限 h_cap；
  5. 可行区间 [h_min, h_cap] 随时长收窄，次高层在 T_crit≈0.307 s 后为空；
  6. 四组 (时长, 层级) 的可见帧数、最长盲区与相对预算的偏差。
"""
import json
import math
import os

FPS = 60
THETA = 0.5          # 可读门限：字形与背景对比度至少保留一半
A_PEAK = 0.92        # 特效峰值不透明度（未留透出区时）
A_MIN = 0.32         # 特效至少保留的峰值不透明度，低于它特效不可辨
B_MAX = 12           # 单次盲区时长上限：12 帧 / 60 = 0.2 s
RHO = {"最高": 1.0, "次高": 0.6}   # 次高层隔着一层不透明底板

DURS = [0.3, 0.6]
H_CAP = 1 - A_MIN / A_PEAK

OUT = os.path.normpath(os.path.join(os.path.dirname(os.path.abspath(__file__)),
                                    "..", "artifacts", "crit_vfx"))


def envelope(u):
    """特效亮度包络：峰值 1，两端归零。"""
    if u <= 0.0 or u >= 1.0:
        return 0.0
    return math.sin(math.pi * u)


def opacity(h, T, t):
    return A_PEAK * (1.0 - h) * envelope(t / T)


def visibility(layer, h, T, t):
    return RHO[layer] * (1.0 - opacity(h, T, t))


def frames(T):
    return int(round(T * FPS))


def sequence(layer, h, T):
    """逐帧可见判定：第 k 帧取帧中心 (k+0.5)/f。"""
    n = frames(T)
    return [visibility(layer, h, T, (k + 0.5) / FPS) >= THETA for k in range(n)]


def blind_runs(seq):
    runs, start = [], None
    for i, v in enumerate(seq + [True]):
        if not v and start is None:
            start = i
        if v and start is not None:
            runs.append((start, i - 1))
            start = None
    return runs


def max_blind(layer, h, T):
    return max((b - a + 1 for a, b in blind_runs(sequence(layer, h, T))), default=0)


def a_visible_max(layer):
    """该层级仍可见时特效不透明度的上限：rho(1-a) >= Theta。"""
    return 1.0 - THETA / RHO[layer]


def h_full(layer):
    """峰值处刚好可见所需的透出区；更小的 h 在峰值附近必然盲。"""
    return max(0.0, 1.0 - a_visible_max(layer) / A_PEAK)


def blind_fraction(layer, h=0.0):
    """连续包络下不可见时长占比。"""
    w = a_visible_max(layer) / (A_PEAK * (1.0 - h))
    if w <= 0.0:
        return 1.0
    if w >= 1.0:
        return 0.0
    return 1.0 - 2.0 / math.pi * math.asin(w)


def promotion_band():
    """仅调层级能挽回的时长占比：两次层盲区占比之差，与时长无关。"""
    return blind_fraction("次高") - blind_fraction("最高")


def h_min(layer, T):
    """透出区下限：单次盲区占比 <= B_MAX/(f·T) 的闭式解。

    盲区占比 <= B/N ⇔ sin(pi u) >= cos(pi B/(2N))，即
        h >= 1 - (1 - Theta/rho) / (A·cos(pi B / (2N)))。
    """
    n = frames(T)
    if n <= B_MAX:
        return 0.0
    cos_term = math.cos(math.pi * B_MAX / (2 * n))
    return max(0.0, 1.0 - a_visible_max(layer) / (A_PEAK * cos_term))


def h_min_exact(layer, T):
    """逐帧精确下限（对 h 二分）。帧量化使它略小于闭式值。"""
    lo, hi = 0.0, 1.0
    if max_blind(layer, hi, T) > B_MAX:
        return None
    for _ in range(80):
        mid = (lo + hi) / 2
        if max_blind(layer, mid, T) <= B_MAX:
            hi = mid
        else:
            lo = mid
    return hi


def feasible(layer, T):
    lo = h_min(layer, T)
    return lo, H_CAP, lo <= H_CAP + 1e-12


def t_crit(layer):
    """连续包络下可行区间变空的临界时长；永不空返回 inf。"""
    if h_full(layer) <= H_CAP:
        return float("inf")
    phi = blind_fraction(layer, H_CAP)
    return B_MAX / (FPS * phi) if phi > 0 else float("inf")


def first_infeasible_frames(layer):
    for n in range(1, 400):
        if h_min(layer, n / FPS) > H_CAP + 1e-12:
            return n
    return None


def model_rows():
    rows = []
    for T in DURS:
        n = frames(T)
        for layer in ("最高", "次高"):
            lo, hi, ok = feasible(layer, T)
            seq = sequence(layer, 0.0, T)
            runs = blind_runs(seq)
            rows.append({
                "duration": T,
                "layer": layer,
                "frames": n,
                "visible": sum(seq),
                "blindMax": max((b - a + 1 for a, b in runs), default=0),
                "blindRuns": [[a, b] for a, b in runs],
                "budget": n - B_MAX,
                "deviation": sum(seq) - (n - B_MAX),
                "hMin": lo,
                "hMinExact": h_min_exact(layer, T),
                "designVisible": sum(sequence(layer, lo, T)) if ok else None,
                "designBlindMax": max_blind(layer, lo, T) if ok else None,
                "hCap": hi,
                "feasible": ok,
                "sequence": "".join("1" if v else "0" for v in seq),
            })
    return rows


def main():
    os.makedirs(OUT, exist_ok=True)
    data = {
        "constants": {"fps": FPS, "theta": THETA, "aPeak": A_PEAK,
                      "aMin": A_MIN, "bMax": B_MAX, "hCap": H_CAP},
        "layers": {
            layer: {
                "rho": RHO[layer],
                "aVisibleMax": a_visible_max(layer),
                "hFull": h_full(layer),
                "blindFractionAtH0": blind_fraction(layer),
                "tCrit": t_crit(layer),
                "firstInfeasibleFrames": first_infeasible_frames(layer),
            }
            for layer in RHO
        },
        "promotion": {
            "bandFraction": promotion_band(),
            "fixedFramesAtH0": {
                str(T): sum(1 for a, b in zip(sequence("次高", 0.0, T), sequence("最高", 0.0, T))
                            if b and not a)
                for T in DURS
            },
        },
        "rows": model_rows(),
        "scan": [
            {
                "duration": round(n / FPS, 4),
                "fpsFrames": n,
                "layers": {
                    layer: {
                        "hMin": h_min(layer, n / FPS),
                        "hMinExact": h_min_exact(layer, n / FPS),
                        "width": H_CAP - h_min(layer, n / FPS),
                        "feasible": h_min(layer, n / FPS) <= H_CAP + 1e-12,
                    }
                    for layer in RHO
                },
            }
            for n in range(12, 61, 6)
        ],
    }
    path = os.path.join(OUT, "model.json")
    with open(path, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2)

    print(f"常量: Theta={THETA} A={A_PEAK} aMin={A_MIN} B={B_MAX} "
          f"hCap=1-aMin/A={H_CAP:.6f}")
    for layer in ("最高", "次高"):
        d = data["layers"][layer]
        print(f"{layer}: rho={RHO[layer]} 可见峰值上限 a<={d['aVisibleMax']:.4f} "
              f"hFull={d['hFull']:.6f} h=0 盲区占比={d['blindFractionAtH0']:.4f} "
              f"T_crit={d['tCrit']:.4f}s 首个空区间帧数={d['firstInfeasibleFrames']}")
    print(f"层级带占比={promotion_band():.6f}  "
          f"0.3s 挽回 {data['promotion']['fixedFramesAtH0']['0.3']} 帧，"
          f"0.6s 挽回 {data['promotion']['fixedFramesAtH0']['0.6']} 帧")
    print()
    print(f"{'时长':>4} {'层级':>3} {'帧':>3} {'可见':>4} {'预算':>4} {'偏差':>4} "
          f"{'盲区':>3} {'h_min':>7} {'精确':>7} {'可行':>4}  逐帧序列")
    for r in data["rows"]:
        ex = "inf" if r["hMinExact"] is None else f"{r['hMinExact']:.4f}"
        print(f"{r['duration']:>4.1f} {r['layer']:>3} {r['frames']:>3} {r['visible']:>4} "
              f"{r['budget']:>4} {r['deviation']:>+4} {r['blindMax']:>3} "
              f"{r['hMin']:>7.4f} {ex:>7} {str(r['feasible']):>4}  {r['sequence']}")
    print()
    print("可行透出区 [h_min, h_cap] 随时长收窄：")
    for s in data["scan"]:
        parts = [f"T={s['duration']:.2f}s"]
        for layer in ("最高", "次高"):
            x = s["layers"][layer]
            parts.append(f"{layer}[{x['hMin']:.3f},{H_CAP:.3f}] 宽{x['width']:.3f}"
                         + ("" if x["feasible"] else " 空"))
        print("  " + "  ".join(parts))
    print()
    print("闭式 h_min 的逐帧复核（时长 0.2~2.0 s，只看可行组合）：")
    over, checked = 0, 0
    for n in range(12, 121):
        T = n / FPS
        for layer in RHO:
            h = h_min(layer, T)
            if h > H_CAP + 1e-12:
                continue
            checked += 1
            if max_blind(layer, h, T) > B_MAX + 1:
                over += 1
    print(f"  {checked} 个组合，盲区超过 {B_MAX + 1} 帧的 {over} 个"
          "（盲区边界与帧中心对齐可跨 13 帧，但时长仍 <= 0.2 s）")
    print(f"\n写出 {path}")


if __name__ == "__main__":
    main()
