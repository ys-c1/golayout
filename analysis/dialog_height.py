#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
对话框跨语言高度分档模型。

模型链路:
  屏宽 Ws -> 框宽 W = 0.6*Ws
  字高 Hg -> 行距 L = 0.8*Hg
  语言 i: 平均字宽 w_i, 译文字数 c_i
  渲染墨宽 s_i = c_i * w_i
  行数 n_i = ceil(s_i / W)
  原始框高 h_i = n_i * L
  偶数取整 R(h) = 2*ceil(h/2)
分档: 按 h 排序后连续分段, 每档统一加高到档内最大高度;
  目标 J = 档内空白浪费 + 档数 * C 最小。
穷举 2^(n-1)=128 种分段, 与 O(n^2) 动态规划互相校验。
"""
import json
import math
import os

# ---------------------------------------------------------------- 参数
WS = 390.0            # 屏宽 px (典型手机)
W = 0.6 * WS          # 框宽 234
HG = 18.0             # 字高 px
L = 0.8 * HG          # 行距 14.4 px
C_TIER = 28.5         # 每档固定成本 (px 当量: 设计/适配/QA)
EPS = 1.0             # 逐项核对像素误差容差

# 8 种示例语言: (名称, 18px 字号下平均字宽 advance px)
LANGS = [
    ("JP", 18.0), ("KR", 17.5), ("ZH", 17.0), ("TH", 14.0),
    ("EL", 12.5), ("RU", 12.0), ("DE", 10.5), ("EN", 9.0),
]

# 四组分布: 同一台词在各语言下的译文字数 c_i (按 LANGS 顺序)
DISTS = {
    "D1_短句悬殊": [10, 12, 10, 16, 22, 24, 30, 53],
    "D2_长句两级": [22, 24, 22, 34, 42, 44, 52, 62],
    "D3_双峰聚类": [20, 22, 20, 70, 80, 82, 95, 110],
    "D4_均匀阶梯": [20, 24, 30, 40, 60, 62, 95, 110],
}

SWEEP_C = [0.0, 10.0, 20.0, 28.5, 40.0, 60.0]


def ceil_even(x):
    """向上取到最近的偶数像素。"""
    return 2 * math.ceil(x / 2.0)


def spearman_rho(xs, ys):
    """带打结的 Spearman 秩相关。"""
    def ranks(v):
        order = sorted(range(len(v)), key=lambda i: v[i])
        r = [0.0] * len(v)
        p = 0
        while p < len(v):
            q = p
            while q + 1 < len(v) and v[order[q + 1]] == v[order[p]]:
                q += 1
            avg = (p + q) / 2.0 + 1.0
            for t in range(p, q + 1):
                r[order[t]] = avg
            p = q + 1
        return r
    rx, ry = ranks(xs), ranks(ys)
    mx = sum(rx) / len(rx)
    my = sum(ry) / len(ry)
    num = sum((a - mx) * (b - my) for a, b in zip(rx, ry))
    denx = math.sqrt(sum((a - mx) ** 2 for a in rx))
    deny = math.sqrt(sum((b - my) ** 2 for b in ry))
    return num / (denx * deny)


def seg_cost(h, p, q, rounded):
    """排序后段 [p,q] 的浪费: 统一加高到档内最大高度。"""
    if rounded:
        top = ceil_even(h[q])
    else:
        top = h[q]
    return sum(top - h[i] for i in range(p, q + 1))


def dp_solve(h, C, rounded):
    """O(n^2) DP: f[j] 前 j 个语言的最小目标值, 返回 (最优值, 档数, 切点list)。"""
    n = len(h)
    f = [float("inf")] * (n + 1)
    parent = [None] * (n + 1)
    f[0] = 0.0
    for j in range(1, n + 1):
        for p in range(1, j + 1):
            val = f[p - 1] + seg_cost(h, p - 1, j - 1, rounded) + C
            if val < f[j] - 1e-12:
                f[j] = val
                parent[j] = p - 1
    cuts, j = [], n
    while parent[j] is not None and j > 0:
        p = parent[j]
        if p > 0:
            cuts.append(p)
        j = p
    cuts.sort()
    return f[n], len(cuts) + 1, cuts


def dp_curve(h, C, rounded):
    """每个档数 k=1..n 的最优目标值。"""
    n = len(h)
    dp = [[float("inf")] * (n + 1) for _ in range(n + 1)]
    dp[0][0] = 0.0
    for k in range(1, n + 1):
        for j in range(k, n + 1):
            for p in range(k - 1, j):
                cand = dp[k - 1][p] + seg_cost(h, p, j - 1, rounded) + C
                if cand < dp[k][j]:
                    dp[k][j] = cand
    return {k: round(dp[k][n], 6) for k in range(1, n + 1)}


def brute_force(h, C, rounded):
    """穷举 2^(n-1) 个连续分段, 返回 {档数: 最优目标}, 以及全局最优切点。"""
    n = len(h)
    best = {}
    best_cuts = None
    best_val = float("inf")
    for mask in range(1 << (n - 1)):
        cuts = [j + 1 for j in range(n - 1) if mask & (1 << j)]
        bounds = [0] + cuts + [n]
        waste = 0.0
        for a, b in zip(bounds[:-1], bounds[1:]):
            waste += seg_cost(h, a, b - 1, rounded)
        k = len(cuts) + 1
        val = waste + k * C
        if k not in best or val < best[k]:
            best[k] = val
        if val < best_val - 1e-12:
            best_val, best_cuts = val, cuts
    return {k: round(v, 6) for k, v in best.items()}, best_cuts, round(best_val, 6)


def analyze(name, counts):
    rows = []
    for (lang, w), c in zip(LANGS, counts):
        s = c * w
        n_lines = math.ceil(s / W)
        h = n_lines * L
        rows.append(dict(lang=lang, w=w, c=c, s=round(s, 2),
                         n=n_lines, h=round(h, 4), hr=ceil_even(h)))
    # 排序 (按原始框高, 同高保持语言顺序)
    order = sorted(range(len(rows)), key=lambda i: (rows[i]["h"], i))
    hs = [rows[i]["h"] for i in order]
    hrs = [rows[i]["hr"] for i in order]
    ordered = [rows[i]["lang"] for i in order]

    # 间隙表 (排序后)
    gaps = []
    for j in range(len(hs) - 1):
        gaps.append(dict(gap_index=j + 1, between=f"{ordered[j]}|{ordered[j+1]}",
                         g_cont=round(hs[j + 1] - hs[j], 4),
                         g_round=hrs[j + 1] - hrs[j]))

    res = dict(name=name, rows=rows, order=ordered, hs=hs, hrs=hrs, gaps=gaps,
               rho_n_vs_w=round(spearman_rho([r["w"] for r in rows],
                                             [r["n"] for r in rows]), 6))
    for rounded in (False, True):
        curve_dp = dp_curve(hs, C_TIER, rounded)
        curve_bf, cuts_bf, val_bf = brute_force(hs, C_TIER, rounded)
        val_dp, k_dp, cuts_dp = dp_solve(hs, C_TIER, rounded)
        assert curve_dp == curve_bf, (name, rounded, curve_dp, curve_bf)
        assert abs(val_dp - val_bf) < 1e-9 and cuts_dp == cuts_bf
        tag = "round" if rounded else "cont"
        bounds = [0] + cuts_dp + [len(hs)]
        tiers = []
        waste = 0.0
        delivered_total = 0.0
        defects = 0
        for a, b in zip(bounds[:-1], bounds[1:]):
            top_raw = hs[b - 1]
            top = ceil_even(top_raw) if rounded else top_raw
            members = ordered[a:b]
            tw = 0.0
            for i in range(a, b):
                slack = top - hs[i]
                tw += slack
                if rounded and slack > EPS + 1e-12:
                    defects += 1
            waste += tw
            delivered_total += top * (b - a)
            tiers.append(dict(members=members, top_raw=round(top_raw, 4),
                              top_even=top, waste=round(tw, 4)))
        res[tag] = dict(
            J=round(val_dp, 6), k=k_dp, cuts=cuts_dp,
            cut_gap_indices=cuts_dp,  # 切点 j 即排序后第 j 个间隙
            curve=curve_dp, tiers=tiers,
            waste=round(waste, 6),
            delivered_total=round(delivered_total, 6),
            waste_pct=round(100.0 * waste / delivered_total, 4),
            defects_over_1px=defects if rounded else None,
            J_k1=curve_dp[1], J_k8=curve_dp[8],
        )

    # 取整导致的浪费上升与档数变化
    res["rounding_uplift"] = round(res["round"]["waste"] - res["cont"]["waste"], 6)
    res["k_changed_by_rounding"] = res["round"]["k"] != res["cont"]["k"]

    # 一档 (不分档) 基准, 用于 15% 红线核对
    top1 = ceil_even(hs[-1])
    waste1 = sum(top1 - x for x in hs)
    delivered1 = top1 * len(hs)
    res["k1_baseline"] = dict(top_even=top1, waste=round(waste1, 4),
                              delivered=delivered1,
                              waste_pct=round(100.0 * waste1 / delivered1, 4),
                              defects=sum(1 for x in hs if top1 - x > EPS + 1e-12))
    return res


def fixed_n_demo(N=30):
    """固定字数 N: 行数 n = ceil(N*w/W), 演示与字宽的同向关系。"""
    out = []
    for lang, w in LANGS:
        s = N * w
        out.append(dict(lang=lang, w=w, s=round(s, 2), n=math.ceil(s / W),
                        capacity_per_line=math.floor(W / w)))
    return out


def main():
    results = dict(params=dict(Ws=WS, W=W, Hg=HG, line_leading=L,
                               tier_cost_C=C_TIER, px_tolerance=EPS,
                               even_rule="R(h)=2*ceil(h/2)"),
                   fixed_N_demo=fixed_n_demo(30),
                   distributions={},
                   sweep_C=SWEEP_C, sweep={})
    for name, counts in DISTS.items():
        results["distributions"][name] = analyze(name, counts)

    # C 扫描: 各分布在连续/取整下的最优档数
    for name, counts in DISTS.items():
        hs = results["distributions"][name]["hs"]
        results["sweep"][name] = [
            dict(C=c,
                 k_cont=dp_solve(hs, c, False)[1],
                 k_round=dp_solve(hs, c, True)[1])
            for c in SWEEP_C
        ]

    # 全局自检: 框高逐项恒等式 h = n*L, 取整为偶数且不低于原值
    for d in results["distributions"].values():
        for r in d["rows"]:
            assert abs(r["h"] - r["n"] * L) < 1e-12
            assert r["hr"] % 2 == 0 and r["hr"] >= r["h"]

    out_path = os.path.join(os.path.dirname(__file__), "..", "artifacts",
                            "dialog_height_results.json")
    with open(out_path, "w", encoding="utf-8") as f:
        json.dump(results, f, ensure_ascii=False, indent=2)
    print("wrote", os.path.abspath(out_path))

    # 控制台摘要
    for name, d in results["distributions"].items():
        print(f"\n== {name} ==  行数向量={[r['n'] for r in d['rows']]}  "
              f"rho(n,w)={d['rho_n_vs_w']}")
        print("  连续: k=%d 切点(间隙号)=%s 浪费=%.2f  J=%.2f" %
              (d["cont"]["k"], d["cont"]["cuts"], d["cont"]["waste"], d["cont"]["J"]))
        print("  取整: k=%d 切点(间隙号)=%s 浪费=%.2f (上升 %.2f) 浪费率=%.2f%%  "
              "超差项=%d  J=%.2f" %
              (d["round"]["k"], d["round"]["cuts"], d["round"]["waste"],
               d["rounding_uplift"], d["round"]["waste_pct"],
               d["round"]["defects_over_1px"], d["round"]["J"]))
        print("  一档基准浪费率=%.2f%%" % d["k1_baseline"]["waste_pct"])


if __name__ == "__main__":
    main()
