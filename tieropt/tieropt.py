#!/usr/bin/env python3
"""技能简版素材分档优化。

流程：
1. 反解每个技能在小尺寸下的缩放下限 L（由细节数 d 经渲染标定关系得到）；
2. 把下限排序后做一维聚类（动态规划求 K 段最优划分），组数即简版档数，
   组内取最严（最大）下限作为该档切换点；
3. 写出总误差 E(K) 与份数 N(K)=K 关于档数 K 的函数，在份数上限 KAP 内
   取误差最小（并列取档数少者）的 K*；
4. 用渲染实测（固定随机种子的标定抖动）核对设计误差，并与暴力枚举核对
   DP 最优性；实测残差占单档基线超过一成的组，写出其档数与切换点。

只用标准库，python3 -I tieropt/tieropt.py 运行。
"""
from __future__ import annotations

import itertools
import json
import random
from pathlib import Path

# ---- 模型参数 -------------------------------------------------------------
S0 = 8.0          # 原图基准栅格（px）：图标原生尺寸对应的栅格边长
KAP = 3           # 份数上限（最多打 3 份简版素材）
NOISE = 0.08      # 实测相对下限相对设计值的抖动幅度 ±8%
PENALTY = 2.0     # 晚切换（低于真实下限，图标糊掉）的惩罚权重
SEED = 20261201   # 实测模拟随机种子，保证可复现
FLAG_RATIO = 0.10 # 残差超一成的判定阈值

# 四组技能，每组 3 个、共 12 个；细节数 d ∈ {1,2,3}
GROUPS: dict[str, list[int]] = {
    "G1": [1, 2, 3],   # 三个不同下限 → 预期 3 档
    "G2": [1, 1, 2],   # 两个下限簇   → 预期 2 档
    "G3": [1, 1, 1],   # 一个下限簇   → 预期 1 档
    "G4": [3, 3, 2],   # 两个下限簇   → 预期 2 档
}


# ---- 1. 反解缩放下限 -------------------------------------------------------
def design_lower(d: int) -> float:
    """细节数 d → 设计缩放下限。

    渲染标定：基准栅格 S0 px 上，基底轮廓加 d 个细节特征共 d+1 个可辨识
    特征，每个特征至少占 1 个栅格像素才不糊，故最小可辨识尺寸为 d+1 px，
    归一化缩放下限 L = (d+1)/S0。
    """
    return (d + 1) / S0


def measure_lower(rng: random.Random, l_design: float) -> float:
    """模拟一次渲染实测：真实下限在设计值附近 ±NOISE 抖动。"""
    return l_design * (1.0 + rng.uniform(-NOISE, NOISE))


# ---- 2. 一维聚类：DP 求 K 段最优划分 ---------------------------------------
def segment_cost(vals: list[float]) -> float:
    """一段的误差：切换点取段内最严下限 max，各技能误差为 T - L_i。"""
    t = vals[-1]
    return sum(t - v for v in vals)


def dp_partition(vals: list[float], k: int) -> tuple[float, list[list[float]], list[float]]:
    """排序下限 vals 划成 k 个连续段，返回 (最小误差, 分段, 各段切换点)。"""
    n = len(vals)
    # C[i][j]：vals[i:j] 单独成段的代价
    c = [[0.0] * (n + 1) for _ in range(n)]
    for i in range(n):
        for j in range(i + 1, n + 1):
            c[i][j] = segment_cost(vals[i:j])
    inf = float("inf")
    dp = [[inf] * (n + 1) for _ in range(k + 1)]
    pre = [[-1] * (n + 1) for _ in range(k + 1)]
    dp[0][0] = 0.0
    for kk in range(1, k + 1):
        for j in range(kk, n + 1):
            for i in range(kk - 1, j):
                cand = dp[kk - 1][i] + c[i][j]
                if cand < dp[kk][j] - 1e-15:
                    dp[kk][j], pre[kk][j] = cand, i
    # 回溯切点
    segs: list[list[float]] = []
    j = n
    for kk in range(k, 0, -1):
        i = pre[kk][j]
        segs.append(vals[i:j])
        j = i
    segs.reverse()
    thresholds = [seg[-1] for seg in segs]
    return dp[k][n], segs, thresholds


def brute_partition(vals: list[float], k: int) -> float:
    """暴力枚举所有连续 K 段划分，供核对 DP 最优性。"""
    n = len(vals)
    best = float("inf")
    for cuts in itertools.combinations(range(1, n), k - 1):
        bounds = (0,) + cuts + (n,)
        cost = 0.0
        for r in range(k):
            cost += segment_cost(vals[bounds[r]:bounds[r + 1]])
        best = min(best, cost)
    return best


# ---- 3. 实测误差 -----------------------------------------------------------
def deployed_error(threshold_of_skill: list[float], lower_meas: list[float]) -> float:
    """按设计档切换点上线后，用实测下限核算的总误差。

    早切换 T > L：白丢细节，误差 T - L；
    晚切换 T < L：尺寸已低于真实下限、图标糊掉，按 PENALTY 倍计罚。
    """
    total = 0.0
    for t, lm in zip(threshold_of_skill, lower_meas):
        gap = t - lm
        total += gap if gap >= 0 else -gap * PENALTY
    return total


def main() -> None:
    # 固定断言：段代价与 DP 最优性的非随机校验
    assert abs(segment_cost([0.25, 0.375, 0.5]) - 0.375) < 1e-12
    assert abs(segment_cost([0.25, 0.25, 0.375]) - 0.25) < 1e-12
    demo = sorted(design_lower(d) for d in [1, 2, 3])
    assert abs(dp_partition(demo, 2)[0] - 0.125) < 1e-12
    assert abs(dp_partition(demo, 2)[0] - brute_partition(demo, 2)) < 1e-12

    rng = random.Random(SEED)
    report: dict = {"params": {"S0": S0, "cap": KAP, "noise": NOISE,
                               "late_penalty": PENALTY, "seed": SEED},
                    "groups": {}}
    print("=" * 72)
    print("技能简版素材分档：下限反解 → 聚类定档 → 实测核对")
    print(f"基准栅格 S0={S0:g}px  份数上限={KAP}  实测抖动=±{NOISE:.0%}  种子={SEED}")
    print("=" * 72)

    flagged: list[str] = []
    agg_pred = agg_meas = agg_copies = 0.0

    for gid, details in GROUPS.items():
        skills = [f"{gid}-S{i+1}" for i in range(len(details))]
        l_design = [design_lower(d) for d in details]
        order = sorted(range(len(l_design)), key=l_design.__getitem__)
        vals = [l_design[i] for i in order]
        l_meas = [measure_lower(rng, l) for l in l_design]

        # E(K)、N(K) 函数，K=1..min(上限, 技能数)
        kmax = min(KAP, len(vals))
        e_func: dict[int, float] = {}
        schemes: dict[int, tuple[list[list[float]], list[float]]] = {}
        dp_ok = True
        for k in range(1, kmax + 1):
            err, segs, thr = dp_partition(vals, k)
            e_func[k] = round(err, 6)
            schemes[k] = (segs, thr)
            if abs(err - brute_partition(vals, k)) > 1e-12:
                dp_ok = False

        # 上限内取误差最小，并列取档数少者（省一份素材）
        k_star = min(range(1, kmax + 1), key=lambda k: (e_func[k], k))
        _, thresholds = schemes[k_star]

        # 每个技能所属档的切换点（按设计分段映射回原技能顺序）
        thr_of_skill = [0.0] * len(vals)
        cursor = 0
        for seg, thr in zip(*schemes[k_star]):
            for _ in seg:
                thr_of_skill[order[cursor]] = thr
                cursor += 1

        e_meas = deployed_error(thr_of_skill, l_meas)
        # 单档基线：全组共用最严设计下限
        t_one = max(l_design)
        e1_meas = deployed_error([t_one] * len(vals), l_meas)
        ratio = e_meas / e1_meas if e1_meas > 1e-15 else 0.0
        # 设计预测 vs 实测的直接核对：E_pred(K*)=0 时相对偏差不可定义，
        # 改用单档设计误差 E(1) 作分母（仍为零则只记绝对偏差）。
        e_pred_star = e_func[k_star]
        if e_pred_star > 1e-15:
            cross_check = abs(e_meas - e_pred_star) / e_pred_star
            check_basis = "E_pred(K*)"
        elif e_func[1] > 1e-15:
            cross_check = e_meas / e_func[1]
            check_basis = "E(1)（设计零误差，改以单档基线为分母）"
        else:
            cross_check = e_meas
            check_basis = "绝对偏差（单档设计误差亦为 0，相对偏差不可定义）"
        is_flag = ratio > FLAG_RATIO
        if is_flag:
            flagged.append(gid)

        agg_pred += e_func[k_star]
        agg_meas += e_meas
        agg_copies += k_star

        report["groups"][gid] = {
            "skills": [
                {"id": skills[i], "detail": details[i],
                 "lower_design": round(l_design[i], 6),
                 "lower_meas": round(l_meas[i], 6),
                 "switch_point": round(thr_of_skill[i], 6)}
                for i in range(len(skills))
            ],
            "E(K)": e_func, "N(K)": {k: k for k in e_func},
            "K_star": k_star,
            "switch_points_scale": [round(t, 6) for t in thresholds],
            "switch_points_px": [round(t * S0, 3) for t in thresholds],
            "dp_equals_bruteforce": dp_ok,
            "E_meas_star": round(e_meas, 6),
            "E1_meas_baseline": round(e1_meas, 6),
            "residual_ratio": round(ratio, 6),
            "pred_vs_meas_check": round(cross_check, 6),
            "check_basis": check_basis,
            "flag_over_10pct": is_flag,
        }

        print(f"\n【{gid}】技能细节数 {details}")
        print(f"  设计下限 L     : {[round(x, 4) for x in l_design]} "
              f"(= 栅格 {[round(x*S0,2) for x in l_design]} px)")
        print(f"  实测下限       : {[round(x, 4) for x in l_meas]}")
        print(f"  E(K) 总误差函数: {e_func}")
        print(f"  N(K) 份数函数  : {{1: 1, 2: 2, 3: 3}}（每档打包一份素材）")
        print(f"  DP 与暴力枚举核对: {'一致' if dp_ok else '不一致！'}")
        print(f"  上限 {KAP} 内最优档数 K* = {k_star}（下限簇数="
              f"{len(set(vals))}），切换点 {[round(t,4) for t in thresholds]} "
              f"= {[round(t*S0,2) for t in thresholds]} px")
        print(f"  实测总误差 E_meas(K*)={e_meas:.4f}，单档基线 E1_meas={e1_meas:.4f}，"
              f"残差占比={ratio:.1%} {'★超一成' if is_flag else '≤一成'}")
        print(f"  设计↔实测核对: {check_basis} 下偏差 {cross_check:.4f}；"
              f"份数核对 设计 {k_star} / 实测 {k_star}（切换点不变，份数相同）")

    report["flagged"] = flagged
    report["aggregate"] = {"pred_error_sum": round(agg_pred, 6),
                           "meas_error_sum": round(agg_meas, 6),
                           "copies_sum": agg_copies}
    out = Path(__file__).with_name("result.json")
    out.write_text(json.dumps(report, ensure_ascii=False, indent=2), encoding="utf-8")

    print("\n" + "=" * 72)
    print(f"四组合计：设计总误差 {agg_pred:.4f}，实测总误差 {agg_meas:.4f}，"
          f"总份数 {int(agg_copies)}（上限 {KAP * len(GROUPS)}）")
    if flagged:
        print(f"残差超一成的组: {', '.join(flagged)}，其档数与切换点已在上方标出（★）")
    else:
        print("所有组实测残差占比均不超过一成，无需额外出档数/切换点说明。")
    print(f"结构化结果已写入 {out}")


if __name__ == "__main__":
    main()
