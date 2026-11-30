"""面板展开投影错开：错峰进度建模与逐帧核验。

模型（题目给定）：
  单元素投影错开量 e(p) = D * p * (1 - p), p in [0,1] 为展开进度
  （速度比例滞后模型：缓动动画速度 ∝ p(1-p)，投影以固定时延渲染）
错峰：元素 i 的进度 p_i(t) = clamp((t - i*tau)/T, 0, 1), i = 0..N-1
"""
import math

D = 120.0          # 示例展开位移 px
T = 0.3            # 动画时长 s
N = 4              # 元素个数
FPS = 60.0
FRAME = 1.0 / FPS  # 16.67ms


def f(p):
    """单元素错开量，进度越界视为 0。"""
    if p <= 0.0 or p >= 1.0:
        return 0.0
    return D * p * (1.0 - p)


def progress(t, tau, i):
    p = (t - i * tau) / T
    return min(1.0, max(0.0, p))


def scheme_peaks(tau, dt=0.0001, k=1.0):
    """返回 (全组 spread 峰值, 相邻元素峰值, 峰值时刻, 60fps 采样 spread 峰值)。"""
    t_end = T + (N - 1) * tau + dt
    n = int(t_end / dt) + 1
    spread_peak = adj_peak = 0.0
    t_spread = t_adj = 0.0
    for j in range(n):
        t = j * dt
        es = [k * f(progress(t, tau, i)) for i in range(N)]
        sp = max(es) - min(es)
        ad = max(abs(es[i + 1] - es[i]) for i in range(N - 1))
        if sp > spread_peak:
            spread_peak, t_spread = sp, t
        if ad > adj_peak:
            adj_peak, t_adj = ad, t
    # 60fps 帧采样（真实渲染只能看到帧上的值）
    nf = int(t_end * FPS) + 2
    sampled = 0.0
    for j in range(nf):
        t = j / FPS
        es = [k * f(progress(t, tau, i)) for i in range(N)]
        sampled = max(sampled, max(es) - min(es))
    return spread_peak, adj_peak, t_spread, t_adj, sampled


print("== 1. 单元素 e(p)=D*p*(1-p) ==")
for p in (0.0, 0.25, 0.5, 0.75, 1.0):
    print(f"  p={p:4.2f}  e={f(p):6.2f}px")
p_star = 0.5
print(f"  解析最大值 D/4 = {D / 4:.2f}px @ p={p_star}, t={p_star * T:.3f}s")

print("\n== 2. 同进度（不错峰）峰值帧 ==")
sp, adj, ts, ta, samp = scheme_peaks(0.0)
print(f"  全组相对 spread 峰值={sp:.3f}px（理想同 D 时锁定，差在绝对滞后）")
print(f"  单元素绝对滞后峰值={f(0.5):.2f}px，全部落在 t={T / 2:.3f}s（第 9 帧边界）")

print("\n== 3. 错峰方案连续理论值 / 60fps 采样值 ==")
schemes = [
    ("S1 基线不错峰", 0.0),
    ("S2 每元素延迟1帧", FRAME),
    ("S3 每元素延迟半帧", FRAME / 2),
    ("S4 满足<=2px设计", 0.0016954),
]
for name, tau in schemes:
    s = tau / T
    W = (N - 1) * s
    formula_spread = D * W * (1 - W) if W > 0 else 0.0
    formula_adj = D * s * (1 - s) if s > 0 else 0.0
    sp, adj, ts, ta, samp = scheme_peaks(tau)
    print(f"  {name}: tau={tau * 1000:6.2f}ms s={s:.5f} W={W:.5f}")
    print(f"    解析 spread={formula_spread:6.2f}px 相邻={formula_adj:6.2f}px | "
          f"仿真 spread={sp:6.2f}px@{ts:.4f}s 相邻={adj:6.2f}px | 60fps采样={samp:6.2f}px")

print("\n== 4. 求解 spread<=2px 的错峰进度 ==")
b = 2.0
W_star = (1 - math.sqrt(1 - 4 * b / D)) / 2
s_star = W_star / (N - 1)
tau_star = s_star * T
print(f"  W*={W_star:.6f} s*={s_star:.6f} tau*={tau_star * 1000:.3f}ms "
          f"总错峰窗={W_star * T * 1000:.3f}ms")
print(f"  进度偏移 phi_i = {[round(i * s_star, 6) for i in range(N)]}")
print(f"  延迟 t_i      = {[round(i * tau_star * 1000, 3) for i in range(N)]} ms")
sp, adj, *_ = scheme_peaks(tau_star)
print(f"  仿真核验 spread 峰值={sp:.3f}px 相邻峰值={adj:.3f}px")

print("\n== 5. 截图 10px 锚点校准：k = 10/(D/4) ==")
k = 10.0 / (D / 4.0)
print(f"  k={k:.4f}（实际投影滞后系数为名义模型的 1/3，等效 D_eff={k * D:.1f}px）")
for name, tau in schemes:
    sp, adj, *_ , samp = scheme_peaks(tau, k=k)
    print(f"  {name}: 校准后 spread={sp:6.2f}px 60fps采样={samp:6.2f}px")

print("\n== 6. 不齐度边界：v=D/T ==",)
v = D / T
print(f"  v={v:.1f}px/s = {v / 1000:.3f}px/ms；近似 b≈v*W_t，精确 b=D*W*(1-W)")
for Wt_ms in (5.086, 16.667, 33.333):
    Wt = Wt_ms / 1000
    W = Wt / T
    print(f"  总错峰窗 {Wt_ms:6.2f}ms -> spread 峰值 {D * W * (1 - W):6.2f}px")
