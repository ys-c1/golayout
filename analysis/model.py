"""角标侵占模型（修正版）。

两种几何必须分开：

模型 1 — 骑角式（角标锚定图标自身右上角）：
  图标 [0,W]×[0,W]，角标右缘 x=W、顶缘 y=0，宽 B(n)=nw+p，高 H=s+p。
  重叠宽 a=min(B,W)，重叠高 h=min(H,W)。
  宽度口径 rw=a/W；面积口径 ra=a·h/W²。B<W、H<W 时二者对 n 严格线性。
  此几何下缩小图标（B,H 不变）只会使 ra 上升，缩图标不是缓解手段。

模型 2 — 槽位锚定式（槽位固定 S=32，角标锚定槽位右上角，图标在槽内收缩为 W）：
  角标左缘 x=S-B，图标右缘 x=W，水平重叠宽 a=max(0, W-(S-B))=max(0, W+B-S)。
  侵占比（宽度口径）r=a/W=1-(S-B)/W，随 W 单调下降 —— 缩图标确实缓解侵占。
  面积口径 ra=a·h/W²。
  路径一可行区间：解 r<=cap 得 W <= (S-B)/(1-cap)，再与 W>=W_min 取交。
  路径二（外移）：图标保持 32，槽位扩到 S+B，零重叠。

临界值：
  路径一代价取图标面积损失 cA=1-W²/S²；路径二代价取槽位宽度增量 cB=B/S。
  令二者相等解出临界角标宽 B*，再由 B*=nw+p 反解临界位数 n#。
"""
import json
import os

W_DIGIT = {10: 6.953, 14: 9.734}
W_DIGIT_FALLBACK = {10: 5.562, 14: 7.781}
S = 32.0          # 槽位/基准图标宽
RATIO_CAP = 0.20
W_MIN = 24.0      # 图标收缩下限（最多缩 25%）


def B_of(n, w, p):
    return n * w + p


def H_of(s, p):
    return s + p


def model1(n, s, w, p, W):
    B, H = B_of(n, w, p), H_of(s, p)
    a, h = min(B, W), min(H, W)
    return {"B": round(B, 3), "H": round(H, 3), "a": round(a, 3), "h": round(h, 3),
            "rw": round(a / W, 4), "ra": round(a * h / W ** 2, 4),
            "overlap_px": round(a * h, 2)}


def model2_width_cap(n, w, p, cap=RATIO_CAP):
    """路径一（槽位锚定，宽度口径）：可行 W 区间。"""
    B = B_of(n, w, p)
    if B <= 0:
        return None
    W_hi = (S - B) / (1 - cap)   # r<=cap 的解
    W_lo = max(W_MIN, S - B)     # 保证 a>=0 且不低于收缩下限
    feasible = W_lo <= W_hi and W_hi <= S
    return {"B": round(B, 3), "W_lo": round(W_lo, 2), "W_hi": round(W_hi, 2),
            "feasible": feasible,
            "shrink_pct_at_W_hi": round(100 * (1 - W_hi / S), 1)}


def model2_area_cap(n, s, w, p, cap=RATIO_CAP):
    """路径一（槽位锚定，面积口径）：ra=a·h/W²<=cap，a=max(0,W+B-S)，h=min(H,W)。
    H<W 区间为二次不等式 cap·W²-H·W-H(B-S)>=0，开口向上，取【大根】外侧。"""
    B, H = B_of(n, w, p), H_of(s, p)
    a0, b0, c0 = cap, -H, -H * (B - S)   # a0 W² + b0 W + c0 >= 0
    disc = b0 * b0 - 4 * a0 * c0
    if disc < 0:
        root_hi = float("-inf")  # 二次式恒正：整个定义域都满足
    else:
        root_hi = (-b0 + disc ** 0.5) / (2 * a0)  # 开口向上，大根外侧可行
    W_low = max(W_MIN, S - B, H)          # a>=0、h=H、收缩下限
    # 逐点扫描做独立核对（0.01px 网格）
    scan_ok = None
    W = W_low
    while W <= S + 1e-9:
        a = max(0.0, W + B - S)
        if a * min(H, W) / W ** 2 <= cap + 1e-12:
            scan_ok = round(W, 2)
            break
        W += 0.01
    feasible = W_low <= S and root_hi <= S and W_low >= root_hi - 1e-9
    return {"B": round(B, 3), "H": round(H, 3), "W_root_hi": round(root_hi, 2),
            "W_feasible_lo": round(W_low, 2), "feasible": feasible,
            "scan_first_feasible_W": scan_ok}


def critical_values(s, w, p):
    """缩图标 vs 改排布 的代价临界点。"""
    # cA(W)=1-W²/S²，路径一在临界可行时取 W=W_min（最省收缩）；
    # 与 cB=B/S 相等：1-W_min²/S² = B*/S
    B_star = S * (1 - W_MIN ** 2 / S ** 2)
    n_hash = (B_star - p) / w
    # 同时给“红线自身”的临界：W_min 下 r<=cap 能容纳的最大 B
    B_cap = S - W_MIN * (1 - RATIO_CAP)
    n_cap = (B_cap - p) / w
    return {"B_star_cost": round(B_star, 3), "n_hash_cost": round(n_hash, 3),
            "B_star_cap": round(B_cap, 3), "n_hash_cap": round(n_cap, 3)}


def main():
    out = {"params": {"S": S, "cap": RATIO_CAP, "W_min": W_MIN,
                      "w": W_DIGIT, "w_fallback": W_DIGIT_FALLBACK}, "cases": {}}
    for s in (10, 14):
        w = W_DIGIT[s]
        p = 0.4 * s
        key = f"s{s}"
        case = {"s": s, "w": w, "p": round(p, 2), "H": round(H_of(s, p), 2),
                "model1": [], "pathA_width": [], "pathA_area": [],
                "critical": critical_values(s, w, p)}
        # 模型1 上界
        for n in range(1, 6):
            case["model1"].append({"n": n, **model1(n, s, w, p, S)})
        m1w = max([d["n"] for d in case["model1"] if d["rw"] <= RATIO_CAP], default=0)
        m1a = max([d["n"] for d in case["model1"] if d["ra"] <= RATIO_CAP], default=0)
        case["m1_nmax_width"], case["m1_nmax_area"] = m1w, m1a
        # 模型2 两条路径
        for n in range(1, 6):
            case["pathA_width"].append({"n": n, **model2_width_cap(n, w, p)})
            case["pathA_area"].append({"n": n, **model2_area_cap(n, s, w, p)})
        case["pathB_slot"] = {str(n): round(B_of(n, w, p) + S, 2) for n in range(1, 6)}
        out["cases"][key] = case

    with open(os.path.join(os.path.dirname(__file__), "model.json"), "w",
              encoding="utf-8") as fp:
        json.dump(out, fp, ensure_ascii=False, indent=2)

    for key, c in out["cases"].items():
        print(f"\n===== 字号 {c['s']}px  w={c['w']} p={c['p']} H={c['H']} =====")
        print("[模型1 骑角式 W=32]")
        for d in c["model1"]:
            flag = "OK " if d["ra"] <= RATIO_CAP else "超限"
            print(f" n={d['n']} B={d['B']:6.2f} a={d['a']:6.2f} h={d['h']:5.2f} "
                  f"rw={d['rw']:.3f} ra={d['ra']:.3f} 重叠={d['overlap_px']:6.1f}px² {flag}")
        print(f" 上界(宽度口径)={c['m1_nmax_width']}  上界(面积口径)={c['m1_nmax_area']}")
        print("[路径一 槽位锚定·宽度口径]")
        for d in c["pathA_width"]:
            print(f" n={d['n']} B={d['B']:6.2f} 可行 W∈[{d['W_lo']},{d['W_hi']}] "
                  f"可行={d['feasible']} 取W_hi收缩{d['shrink_pct_at_W_hi']}%")
        print("[路径一 槽位锚定·面积口径]")
        for d in c["pathA_area"]:
            print(f" n={d['n']} 大根W={d.get('W_root_hi')} 可行下界={d.get('W_feasible_lo')} "
                  f"可行={d['feasible']} 扫描={d.get('scan_first_feasible_W')}")
        print(f"[临界] {c['critical']}")
        print(f"[路径二] 扩槽后槽宽 {c['pathB_slot']}")


if __name__ == "__main__":
    main()
