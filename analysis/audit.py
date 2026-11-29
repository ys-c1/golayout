"""四组上限值方案审计：2 字号 × 2 路径，与实测/求解器核对。

方案编号：
  S10-A / S10-B：字号 10，路径 A 缩图标 / 路径 B 改排布
  S14-A / S14-B：字号 14，路径 A 缩图标 / 路径 B 改排布
每个方案给出：声称的位数上限、核对结论；选反（A 在不可行域仍被采用）时
写出临界位数 n# 与该点侵占面积。
"""
import json
import os

W_DIGIT = {10: 6.953, 14: 9.734}
S, CAP, W_MIN = 32.0, 0.20, 24.0


def B(n, s):
    return n * W_DIGIT[s] + 0.4 * s


def H(s):
    return s + 0.4 * s


def ride_area(n, s, W=S):
    """骑角式面积侵占（矩形口径，与渲染矩形遮罩一致）。"""
    a, h = min(B(n, s), W), min(H(s), W)
    return a * h, a * h / W ** 2, a, h


def pathA_feasible(n, s):
    """槽位锚定宽度口径：W_hi=(S-B)/0.8，与 [W_min, S] 取交。"""
    b = B(n, s)
    W_hi = (S - b) / (1 - CAP)
    W_lo = max(W_MIN, S - b)
    return W_lo <= W_hi <= S, W_lo, W_hi


def audit():
    rows = []
    for s in (10, 14):
        # 骑角式直接上界（面积口径，主验收）
        n_cap_ride = 0
        for n in range(1, 6):
            _, ra, _, _ = ride_area(n, s)
            if ra <= CAP:
                n_cap_ride = n
        for path in ("A", "B"):
            claim = 2 if path == "A" else 3  # 故意给两个“声称值”用于演示选反
            if path == "A":
                ok, lo, hi = pathA_feasible(claim, s)
                area, ra, a, h = ride_area(claim, s)
                # 临界值：代价口径 n#=(B*-p)/w，B*=S(1-(Wmin/S)^2)=14
                B_star = S * (1 - (W_MIN / S) ** 2)
                n_hash = (B_star - 0.4 * s) / W_DIGIT[s]
                # 红线口径临界
                B_cap = S - W_MIN * (1 - CAP)
                n_cap = (B_cap - 0.4 * s) / W_DIGIT[s]
                rows.append({
                    "scheme": f"s{s}-A", "claim_n": claim, "feasible": ok,
                    "W_interval": [round(lo, 2), round(hi, 2)],
                    "ride_overlap_area_px": round(area, 2), "ride_ra": round(ra, 4),
                    "n_hash_cost": round(n_hash, 3), "n_hash_cap": round(n_cap, 3),
                    "B_star_cost_px": round(B_star, 2),
                    "ride_nmax_area": n_cap_ride,
                })
            else:
                slot = S + B(claim, s)
                rows.append({
                    "scheme": f"s{s}-B", "claim_n": claim, "feasible": True,
                    "relocated_slot_px": round(slot, 2),
                    "overlap_after_relocate_px": 0.0,
                    "ride_nmax_area": n_cap_ride,
                })
    return rows


def main():
    rows = audit()
    with open(os.path.join(os.path.dirname(__file__), "audit.json"), "w",
              encoding="utf-8") as fp:
        json.dump(rows, fp, ensure_ascii=False, indent=2)
    for r in rows:
        print(json.dumps(r, ensure_ascii=False))


if __name__ == "__main__":
    main()
