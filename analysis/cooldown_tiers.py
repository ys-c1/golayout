#!/usr/bin/env python3
"""冷却刷新定档：60fps 逐帧仿真（理论值核对用）。

模型：冷却总长 T 秒，指示条轨道像素长 L，指示器匀速 L/T px/s。
每 k 帧刷新一次，渲染端对指示器位置做最近像素取整。
"""
import math

FPS = 60
L_PX = 60.0          # 轨道像素长（示例取值，结论随 L 线性缩放）
R_BUDGET = 10.0      # 刷新频率预算 Hz（每帧刷=60Hz 太费，压到 10Hz 以内）
J_BUDGET = 2.0       # 单次视觉跳变预算 px
COOLDOWNS = [3, 6, 9, 12]


def refresh_frames_locked(M, k):
    """二次修正后的固定档：n=floor(M/k) 个等间隔 k，残差吸收进最后一档。"""
    n = M // k
    frames = [k * j for j in range(1, n + 1)]
    if frames and frames[-1] != M:
        frames[-1] = M          # 末档吸收残差，冷却结束必须落在 M
    return frames


def refresh_frames_naive(M, n):
    """朴素分档：每帧重算 round(j*M/n)，帧格上四舍五入。"""
    seen = []
    for j in range(1, n + 1):
        f = math.floor(j * M / n + 0.5)
        if not seen or f != seen[-1]:
            seen.append(f)
    return seen


def simulate(M, frames):
    """返回每次刷新的（帧号, 真实像素, 取整像素, 相对上档跳变px）。"""
    rows = []
    prev = 0.0
    for f in frames:
        real = L_PX * f / M
        snapped = round(real)          # 渲染端像素取整
        rows.append((f, real, snapped, snapped - prev))
        prev = snapped
    return rows


def main():
    print("不变量 r*J = L/T = 60/T px/s（反向关系，逐组代入 T）\n")

    # ---- 固定档候选集合：窗口 [k_min, k_max(T)] 内的整数帧档 ----
    k_min = math.ceil(FPS / R_BUDGET)
    print(f"下界 k_min = ceil(f/r0) = {k_min} 帧; "
          f"上界 k_max(T) = floor(f*T*j0/L) = floor(2T)\n")

    for T in COOLDOWNS:
        M = FPS * T
        kmax = int(math.floor(FPS * T * J_BUDGET / L_PX))
        tiers = list(range(k_min, kmax + 1))
        exact = [k for k in tiers if M % k == 0]   # 整除档：无尾档残差
        print(f"==== T={T}s  总格 M={M}帧 ====")
        print(f"连续 r 窗口: [{FPS/kmax:6.2f}, {FPS/k_min:5.2f}] Hz, "
              f"可用固定档 k∈[{{{k_min}..{kmax}}}] 共 {len(tiers)} 档")
        print(f"其中整除 M 的零尾档: {exact}  共 {len(exact)} 档")

        # 推荐档：窗口内最大 k（最省），即 k=2T
        k_rec = 2 * T
        fr = refresh_frames_locked(M, k_rec)
        sim = simulate(M, fr)
        jumps = [r[3] for r in sim]
        n_ref = len(fr)
        print(f"[推荐锁定档 k={k_rec}帧] 刷新 {n_ref} 次, "
              f"实测频率 {FPS/k_rec:.2f}Hz, 尾档={fr[-2]}->{fr[-1]} "
              f"({fr[-1]-fr[-2]}帧)")
        print(f"  理论跳变 J=k/T={k_rec/T:.4f}px; "
              f"实测跳变 min/max = {min(jumps):.1f}/{max(jumps):.1f}px, "
              f"最大取整误差 {max(abs(r[1]-r[2]) for r in sim):.3f}px")

        # 超 2px 的档：窗口外第一档 k=2T+1（证明 2px 边界是硬约束）
        k_over = 2 * T + 1
        fr2 = refresh_frames_locked(M, k_over)
        sim2 = simulate(M, fr2)
        j2 = [r[3] for r in sim2]
        print(f"[超预算档 k={k_over}帧] 间隔帧数 {k_over} "
              f"(理论 J={k_over/T:.4f}px > 2px), 实测跳变 "
              f"min/max = {min(j2[:-1]):.1f}/{max(j2[:-1]):.1f}px, "
              f"最大取整误差 {max(abs(r[1]-r[2]) for r in sim2):.3f}px, "
              f"尾跳 {j2[-1]:.1f}px")
        print()

    # ---- 档位抖动演示：朴素重算 round 与二次修正对比 ----
    print("==== 档位抖动演示（T=3s, 想分 n=40 次刷新, 连续间隔 4.5 帧）====")
    M = 180
    naive = refresh_frames_naive(M, 40)
    gaps_naive = [b - a for a, b in zip([0] + naive[:-1], naive)]
    alt = sum(1 for g in gaps_naive if g != gaps_naive[0])
    print(f"朴素逐次 round: 档位序列 {sorted(set(gaps_naive))} 两档抖动, "
          f"{alt}/{len(gaps_naive)} 次跳档")
    locked = refresh_frames_locked(M, 6)   # 修正：锁到固定档 k=6
    gaps_lock = [b - a for a, b in zip([0] + locked[:-1], locked)]
    print(f"二次修正锁定 k=6: 档位集合 {sorted(set(gaps_lock))}, "
          f"内部全部等间隔; 实测跳变 "
          f"{set(r[3] for r in simulate(M, locked))}")

    print("\n==== 抖动演示（T=6s, n=51, 连续间隔 ≈7.06 帧）====")
    M = 360
    naive = refresh_frames_naive(M, 51)
    gaps = [b - a for a, b in zip([0] + naive[:-1], naive)]
    print(f"朴素逐次 round: 档位 {sorted(set(gaps))}, "
          f"7帧档 {gaps.count(7)} 次, 8帧档 {gaps.count(8)} 次（交替出现）")
    locked = refresh_frames_locked(M, 7)
    sim = simulate(M, locked)
    print(f"二次修正锁定 k=7: 刷新 {len(locked)} 次, 尾档 "
          f"{locked[-1]-locked[-2]}帧吸收残差; 内部实测跳变 "
          f"{sorted(set(r[3] for r in sim[:-1]))}px, "
          f"尾跳 {sim[-1][3]}px")


if __name__ == "__main__":
    main()
