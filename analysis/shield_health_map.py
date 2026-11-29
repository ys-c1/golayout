# -*- coding: utf-8 -*-
"""护盾条/血条二元耦合修正：收敛性与稳定轮数实验。

两套二元映射：
  (A) 朴素 Gauss-Seidel 修正（业务直接改宽度）
      约束 C1 护盾跟随: s = psi(x)；C2 叠放让位: x + s = 1（归一化，像素域 H+S=W=120）
      s_{n+1}=psi(x_n), x_{n+1}=1-s_{n+1}
      复合映射 g(x)=1-psi(x)，|g'(x)|=alpha(x)=-psi'(x)，回路增益 L=alpha（beta=1）
  (B) 仓库 Kaczmarz 归一化投影（internal/solve.Step 的实际行为）
      线性化 C1: alpha*H+S=c1，C2: H+S=W，复合投影谱半径
      rho(alpha)=(1+alpha)^2/(2(1+alpha^2))，rho<1 <=> alpha<1
"""
import math

W = 120.0                      # 轨道/护盾最大宽，像素
A, B = 0.30, 0.80              # 护盾响应过渡带（归一化血量）
SMAX, SMIN = 0.55, 0.25        # 护盾归一化宽上下界（66px ~ 30px）
DELTA = SMAX - SMIN
TAU_VIS_PX = 0.5               # 视觉稳定：单轮变化 < 0.5px
TAU_NUM_PX = 120.0 * 1e-6      # 数值稳定：归一化 1e-6（对齐仓库 Epsilon）= 1.2e-4 px
GROUPS = [1.00, 0.75, 0.50, 0.30]
MAXN = 4096


def q(t):
    return t * t * (3.0 - 2.0 * t)


def psi(h):
    """护盾归一化宽关于归一化血量的响应：平滑拐点的单调下降曲线（两端平台）。"""
    if h <= A:
        return SMAX
    if h >= B:
        return SMIN
    t = (h - A) / (B - A)
    return SMAX - DELTA * q(t)


def dpsi(h):
    if h <= A or h >= B:
        return 0.0
    t = (h - A) / (B - A)
    return -DELTA / (B - A) * 6.0 * t * (1.0 - t)


def alpha(h):
    """耦合系数 alpha = -d(护盾宽)/d(血量)；归一化与 px/px 同值。"""
    return -dpsi(h)


def rho_kaczmarz(a):
    """仓库式归一化两步投影的回路增益。"""
    return (1 + a) ** 2 / (2 * (1 + a * a))


def iterate(h0, rounded=False, clamp=False):
    """映射 (A) 的逐轮轨迹，返回 (x, s, 本轮最大像素变化)；第 0 轮为初值。"""
    x, s = h0, psi(h0)
    rows = [(x, s, 0.0)]
    for _ in range(MAXN):
        s_new = psi(x)
        x_new = 1.0 - s_new
        if clamp:  # Le 让位：血条只收缩
            x_new = min(x, x_new)
        if rounded:
            x_new = max(0, min(W, round(W * x_new))) / W
            s_new = max(0, min(W, round(W * s_new))) / W
        delta = W * max(abs(x_new - x), abs(s_new - s))
        x, s = x_new, s_new
        rows.append((x, s, delta))
        if (rounded and delta == 0.0) or (not rounded and delta < TAU_NUM_PX):
            break
    return rows


def freeze_round(rows, tau_px):
    """第一个 n，使 n 轮之后每轮变化都 < tau_px。"""
    for n in range(1, len(rows)):
        if all(r[2] < tau_px for r in rows[n:]):
            return n
    return None


def rounds_interval(e0_px, L):
    """定常增益反解：e0*L^n < tau => n > ln(tau/e0)/ln(L)，返回 (视觉轮, 数值轮)。"""
    if e0_px <= TAU_VIS_PX:
        return 0, 0
    if L <= 0.0:
        return 1, 1
    nv = math.ceil(math.log(TAU_VIS_PX / e0_px) / math.log(L))
    nn = math.ceil(math.log(TAU_NUM_PX / e0_px) / math.log(L))
    return nv, nn


def fixed_point():
    lo, hi = 0.0, 1.0
    for _ in range(200):
        mid = (lo + hi) / 2
        if mid + psi(mid) < 1.0:
            lo = mid
        else:
            hi = mid
    x = (lo + hi) / 2
    return x, psi(x), alpha(x)


def main():
    xs, ss, astar = fixed_point()
    amax = max(alpha(A + (B - A) * i / 1000) for i in range(1001))
    print("== 1. 模型与耦合系数（按护盾宽对血量的偏导）==")
    print(f"W={W:g}px，护盾带 h∈[{A},{B}]，护盾宽 {W*SMIN:g}~{W*SMAX:g}px；"
          f"alpha(h)=-psi'(h)，峰值 {amax:.4f}")
    print(f"不动点 H*={W*xs:.2f}px S*={W*ss:.2f}px，alpha(x*)={astar:.4f}")
    print("收敛判据：复合映射 g=1-psi 的 |g'|=alpha，全局 alpha<1 即压缩映射，"
          "唯一不动点指数收敛；alpha=1 临界失稳。")
    print()

    print("== 2. 接近 L=1 时反解轮数区间（满量程 e0=120px，定常增益）==")
    print(f"阈值：视觉 {TAU_VIS_PX}px / 数值 {TAU_NUM_PX:.4f}px；"
          "n∈[ceil(ln(τ视/e0)/lnL), ceil(ln(τ数/e0)/lnL)]")
    print(f"{'L(GS)':>7} {'n视':>6} {'n数':>7} | {'rho(Kac)':>9} {'n视':>7} {'n数':>8}")
    for a in (0.99, 0.95, 0.90, 0.80):
        v1, n1 = rounds_interval(W, a)
        r = rho_kaczmarz(a)
        v2, n2 = rounds_interval(W, r)
        print(f"{a:7.2f} {v1:6d} {n1:7d} | {r:9.5f} {v2:7d} {n2:8d}")
    print("（Kaczmarz 增益 rho 比 alpha 更快贴近 1：alpha=0.99 时数值轮约 68 万，"
          "默认 64 轮预算远不够——见 Go 测试 TestShieldHealthCoupling）")
    print()

    print("== 3. 四组血量：实际稳定轮数 vs 初值区间 vs 路径安全上界（映射A，连续值）==")
    print(f"{'h0':>5} {'alpha0':>7} {'路径Lmax':>8} {'e0/px':>7} | "
          f"{'实际n视':>6} {'实际n数':>6} | {'初值区间':>10} {'判定':>4} | "
          f"{'路径上界':>10} {'保证':>4}")
    under = []
    for h0 in GROUPS:
        rows = iterate(h0)
        nvis = freeze_round(rows, TAU_VIS_PX)
        nnum = freeze_round(rows, TAU_NUM_PX)
        a0 = alpha(h0)
        lpath = max(alpha(r[0]) for r in rows[:-1])
        e0 = W * abs(h0 - xs)
        iv0, in0 = rounds_interval(e0, a0)
        ivp, inp = rounds_interval(e0, lpath)
        f0 = "估少" if in0 < nnum else ("保守" if in0 > nnum else "命中")
        ok = "成立" if nnum <= inp and nvis <= ivp else "失效"
        if f0 == "估少":
            under.append(h0)
        print(f"{h0:5.2f} {a0:7.4f} {lpath:8.4f} {e0:7.2f} | "
              f"{nvis:6d} {nnum:6d} | [{iv0:4d},{in0:3d}] {f0:>4} | "
              f"[{ivp:4d},{inp:3d}] {ok:>4}")
    print("初值区间用 alpha(h0) 一点线性化；路径上界用轨迹上 Lmax，"
          "由中值定理 |e_n|<=e0*Lmax^n 严格保证。平台区 alpha0=0 使初值区间失效。")
    print()

    print("== 4. 像素取整版（UI 实渲染）：各组第几轮起宽度不再变化 ==")
    for h0 in GROUPS:
        rows = iterate(h0, rounded=True)
        nf = freeze_round(rows, 0.5)
        tag = " ← 初值区间估少组" if h0 in under else ""
        print(f"h0={h0:4.2f}: 第 {nf:2d} 轮起整数像素宽度冻结，"
              f"末态 H={W*rows[-1][0]:5.1f}px S={W*rows[-1][1]:5.1f}px{tag}")
    print()

    print("== 5. 估少组逐轮轨迹（连续值，视觉冻结轮标出）==")
    for h0 in under:
        rows = iterate(h0)
        nvis = freeze_round(rows, TAU_VIS_PX)
        print(f"-- h0={h0:.2f}：alpha0={alpha(h0):.3f}，初值区间预测 1 轮，"
              f"实际视觉冻结于第 {nvis} 轮、数值稳定于第 {freeze_round(rows, TAU_NUM_PX)} 轮")
        for n, (x, s, d) in enumerate(rows[:nvis + 2]):
            mark = "  ← 此后每轮变化<0.5px" if n == nvis else ""
            print(f"  n={n:2d}  H={W*x:8.3f}px  S={W*s:8.3f}px  Δ={d:9.5f}px{mark}")
        print()

    print("== 6. 附：Le 让位投影（血条只收缩不扩张）会在非不动点假稳定 ==")
    for h0 in GROUPS:
        rows = iterate(h0, rounded=True, clamp=True)
        nf = freeze_round(rows, 0.5)
        hx, hs2 = W * rows[-1][0], W * rows[-1][1]
        print(f"h0={h0:4.2f}: 第 {nf:2d} 轮冻结于 H={hx:5.1f}px S={hs2:5.1f}px，"
              f"距不动点 {math.hypot(hx-W*xs, hs2-W*ss):.2f}px（约束未满足但投影不再动作）")


if __name__ == "__main__":
    main()
