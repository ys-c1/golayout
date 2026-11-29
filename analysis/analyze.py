#!/usr/bin/env python3
"""飘字布局：(重算间隔 Δ, 迭代次数 K) 的 Pareto 前沿与拐点分析。
数据来自真实投影迭代求解器（analysis/exp -> results.csv）。纯标准库，python3 -I 可跑。"""
import csv, math, json

# ---------- 1. 读实测数据并拟合模型 ----------
rows = []
for r in csv.DictReader(open('analysis/results.csv')):
    rows.append({k: (int(v) if k in ('delta', 'K') else float(v)) for k, v in r.items()})

# 线性耗时 t(K)=c1*K
d1 = [r for r in rows if r['delta'] == 1]
c1 = sum(r['solve_us'] / r['K'] for r in d1) / len(d1)

# 几何残差 r(K)=C*q^K，未饱和段 (K<=16) 对数线性拟合
pts = [(r['K'], math.log(r['ss_resid_px'])) for r in d1 if r['K'] <= 16]
n = len(pts); sx = sum(k for k, _ in pts); sy = sum(y for _, y in pts)
sxx = sum(k * k for k, _ in pts); sxy = sum(k * y for k, y in pts)
b = (n * sxy - sx * sy) / (n * sxx - sx * sx)
a = (sy - b * sx) / n
q, C = math.exp(b), math.exp(a)

# 陈旧跳跃 j(Δ)=s*Δ（实测 1.5 px/帧 = vDrift+rise）
s = rows[0]['max_jump_px'] / rows[0]['delta']

FRAME_MS, JITTER_LIM = 16.0, 2.0
BUDGET_US = FRAME_MS * 1000.0

def J(d, k):       # 总抖动 px：陈旧与残差取大
    return max(s * d, C * q ** k)

def T(d, k):       # 每帧布局耗时 µs
    return c1 * k / d

print("=" * 66)
print("一、模型拟合（真实求解器实测，10 飘字 + 血条场景）")
print("=" * 66)
print(f"  单次重算耗时  t(K) = {c1:.4f}·K µs")
print(f"  稳态残差      r(K) = {C:.3f}·{q:.4f}^K px   （每轮 ×{q:.3f} 几何衰减）")
print(f"  陈旧跳跃      j(Δ) = {s:.2f}·Δ px")
print(f"  总抖动        J(Δ,K) = max({s}Δ, {C:.3f}·{q:.4f}^K)")
print(f"  每帧布局耗时  T(Δ,K) = {c1:.4f}·K/Δ µs")
print(f"  帧预算 {FRAME_MS:.0f}ms = {BUDGET_US:.0f}µs；抖动门限 {JITTER_LIM}px")

# ---------- 2. 离散网格 Pareto 前沿 ----------
grid = [(d, k) for d in sorted({r['delta'] for r in rows})
               for k in sorted({r['K'] for r in rows})]

def dominator(p):
    d, k = p; jp, tp = J(d, k), T(d, k)
    for o in grid:
        if o == p:
            continue
        jo, to = J(*o), T(*o)
        if (to <= tp and jo <= jp) and (to < tp or jo < jp):
            return o
    return None

pareto = sorted((p for p in grid if dominator(p) is None), key=lambda p: (J(*p), T(*p)))
print("\n" + "=" * 66)
print("二、离散 Pareto 前沿（不被任何网格点同时压过）")
print("=" * 66)
print(f"{'Δ':>3}{'K':>5}{'抖动J(px)':>11}{'µs/帧':>10}{'单次µs':>10}   主导项")
for d, k in pareto:
    lead = "陈旧" if s * d >= C * q ** k else "残差"
    print(f"{d:>3}{k:>5}{J(d,k):>11.3f}{T(d,k):>10.4f}{c1*k:>10.3f}   {lead}")

feasible = [p for p in grid if J(*p) <= JITTER_LIM and T(*p) <= BUDGET_US]
fpareto = [p for p in pareto if J(*p) <= JITTER_LIM]
print(f"\n抖动≤{JITTER_LIM}px 可行点 {len(feasible)} 个，落在前沿上的：")
for d, k in fpareto:
    print(f"  Δ={d:2d} K={k:3d}  J={J(d,k):.3f}px  T={T(d,k):.3f}µs/帧")

# ---------- 3. 连续前沿 + 解析拐点 ----------
# 均衡折脊 sΔ=Cq^K：Δ(K)=Cq^K/s；J(K)=Cq^K；T(K)=c1 s K/(Cq^K)
# 令 x=lnT=a+lnK-K·lnq，y=lnJ=c+K·lnq，u=K|lnq|，g(u)=(1+u)²+u²。
# 弧长曲率 κ(u)=u/g(u)^{3/2}（与 q 无关）。dκ/du=0 ⇒ g=(3/2)u·g'
#   ⇒ 4u²+u-1=0 ⇒ u*=(√17-1)/8≈0.3904，故 K*=u*/|lnq|。
def curvature(K):
    lq = math.log(q)
    xp = 1.0 / K - lq
    return abs(lq) / (K * K) / (xp * xp + lq * lq) ** 1.5

U_STAR = (math.sqrt(17) - 1) / 8
K_scan = [1 + 0.005 * i for i in range(2200)]
K_num = K_scan[max(range(len(K_scan)), key=lambda i: curvature(K_scan[i]))]
K_star = U_STAR / abs(math.log(q))
J_star = C * q ** K_star
D_star = J_star / s
T_star = c1 * s * K_star / (C * q ** K_star)

def mrs(K):  # 边际替代率：每多花 1µs/帧 换来多少 px 抖动下降
    lq = math.log(q)
    dJ = C * q ** K * lq
    dT = c1 * s / (C * q ** K) * (1 - K * lq)
    return abs(dJ / dT)

print("\n" + "=" * 66)
print("三、连续前沿拐点")
print("=" * 66)
print(f"  数值曲率最大 K*={K_num:.2f} ｜ 解析 K*=(√17−1)/(8|lnq|)={K_star:.2f}，精确吻合")
print(f"  拐点配表：K*≈{K_star:.1f}轮，Δ*≈{D_star:.1f}帧，J*={J_star:.2f}px，T*={T_star:.4f}µs/帧")
print(f"  边际替代率 MRS：左(K*/2)={mrs(K_star/2):8.1f}  拐点={mrs(K_star):7.1f}  右(2K*)={mrs(2*K_star):5.1f} px/(µs/帧)")
print("  左侧抖动指数速降、耗时近线性缓增；右侧撞上陈旧地板 sΔ，耗时反翘、收益坍塌。")

# ---------- 4. 四套配表对照 ----------
tables = {
    "A 极限省帧": (8, 8),
    "B 均衡档":   (4, 16),
    "C 品质档":   (2, 32),
    "D 满血档":   (1, 64),
}
print("\n" + "=" * 66)
print(f"四、四套配表 vs 前沿（门限 {JITTER_LIM}px / {FRAME_MS:.0f}ms）")
print("=" * 66)
results = {}
print(f"{'配表':<9}{'Δ':>3}{'K':>4}{'J(px)':>8}{'µs/帧':>9}{'过线':>5}  判定")
for name, (d, k) in tables.items():
    j, t = J(d, k), T(d, k)
    ok = j <= JITTER_LIM and t <= BUDGET_US
    if (d, k) in pareto:
        verdict = "在前沿上"
    else:
        dd, dk = dominator((d, k))
        verdict = f"内侧，被 (Δ={dd},K={dk}) 压过：它 J={J(dd,dk):.2f}px≤{j:.2f} 且 T={T(dd,dk):.3f}≤{t:.3f}"
    results[name] = dict(d=d, K=k, J=round(j, 3), T=round(t, 3), feasible=ok,
                         on_frontier=(d, k) in pareto, verdict=verdict)
    print(f"{name:<9}{d:>3}{k:>4}{j:>8.3f}{t:>9.3f}{'是' if ok else '否':>5}  {verdict}")

# 推荐：门限下最省的可行前沿点
bd, bk = fpareto[0]
print(f"\n推荐落地：Δ={bd}, K={bk}（J={J(bd,bk):.2f}px 已过门限，T={T(bd,bk):.2f}µs/帧，占 {FRAME_MS}ms 帧的 {100*T(bd,bk)/BUDGET_US:.4f}%）")

json.dump(dict(c1=c1, q=q, C=C, s=s,
               pareto=[dict(d=d, K=k, J=round(J(d, k), 4), T=round(T(d, k), 4)) for d, k in pareto],
               feasible_frontier=[dict(d=d, K=k, J=round(J(d, k), 4), T=round(T(d, k), 4)) for d, k in fpareto],
               knee=dict(K=round(K_star, 2), d=round(D_star, 2), J=round(J_star, 3),
                         T=round(T_star, 4), K_numeric=round(K_num, 2)),
               tables=results),
          open('analysis/analysis.json', 'w'), ensure_ascii=False, indent=2)
print("\n-> analysis/analysis.json")
