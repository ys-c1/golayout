#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""切分辨率时提示动画「卡在半途」：进度跳变的可复算模型与核对数据。

播放器模型（与评审口径一致）：
    动画进度  p(t) = 已播时长 e(t) / 总时长 D
    e 是真实墙钟上已经播过的时长，D 是当前分辨率下该动画的总时长。
    分辨率切换的瞬间，实现把 D 从 D_old 重设为 D_new，但 e 保持不变
    （即「重置时长而不重置进度」）。

推导（详见 REPORT.md §2）：
    p0 = e / D_old = u                 （u 为切换时的已播比例）
    p1 = e / D_new = u · D_old / D_new
    Δp = p1 − p0 = u · (D_old − D_new) / D_new       <- 进度比例跳变
    Δτ = Δp · D_new = u · (D_old − D_new)            <- 秒跳变量（= 已播比例 × 时长差）
    ΔN = Δτ · fps  = u · (N_old − N_new)             <- 帧跳变量

总时长为何随分辨率变：以「恒定像素速度走完一段像素位移」定义的动画，
D = 位移 / 速度。分辨率提高使位移按比例放大，D 也随之放大；以时间
定义的动画（淡出、数值滚动）D 与分辨率无关。这一区分决定了必须重放的
动画集合（§3）。

输出目录 results/：
    expected_60fps.csv      四组、每次切换事件的逐帧期望值（录屏核对用）
    four_groups.csv         四组汇总：跳变次数、最大时长差、最大进度偏差
    four_groups_trials.json 每次事件明细
    jump_curve.csv          解析曲线（各 D_old/D_new 组合）
    clamp_boundary.csv      进度 >1 被夹取到 1 的边界事件
    replay_alignment.csv    三种重放策略的输入投递结果
    summary.json            关键数字汇总（含公式数值校验误差）

仅依赖标准库；`python3 -I sim_progress_jump.py` 可复算。
"""

import json
import math
import os

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "results")

FPS = 60.0

# 分辨率两档与缩放比（1280x720 -> 1920x1080）。
SCALE = 1.5

# 四个动画。distance 型：D = 位移(px) / 速度(px/s)，位移随分辨率缩放；
# time 型：D 直接以秒给出，与分辨率无关。
ANIMS = [
    {"name": "提示_进入", "kind": "distance", "speed": 800.0,
     "len_lo": 240.0, "len_hi": 360.0},
    {"name": "提示_退出", "kind": "time", "d_lo": 0.30, "d_hi": 0.30},
    # 高光_呼吸跟着特效层缩放（s=1.25，与 UI 的 1.5 不同），
    # 因此它的两条跳变直线斜率与提示_进入不同。
    {"name": "高光_呼吸", "kind": "distance", "speed": 100.0,
     "len_lo": 80.0, "len_hi": 100.0},
    {"name": "数值_刷新", "kind": "time", "d_lo": 0.25, "d_hi": 0.25},
]


def durations(a):
    if a["kind"] == "distance":
        return a["len_lo"] / a["speed"], a["len_hi"] / a["speed"]
    return a["d_lo"], a["d_hi"]


DUR = [durations(a) for a in ANIMS]

# 四组 = 四个动画。每组 8 次分辨率切换事件，方向交替：
# 偶数次 lo->hi（低分辨率切到高分辨率），奇数次 hi->lo。
# u 取切换瞬间的已播比例；hi->lo 方向的 u 全部取在夹取边界以下，
# 夹取边界本身另见 clamp_boundary.csv。
U_VALUES = [
    ("lo->hi", 0.05), ("hi->lo", 0.03),
    ("lo->hi", 0.25), ("hi->lo", 0.20),
    ("lo->hi", 0.50), ("hi->lo", 0.45),
    ("lo->hi", 0.80), ("hi->lo", 0.60),
]

# 录屏按 60fps 逐帧读数：进度分辨率是 1/N_new（N_new = D_new*fps）。
# 1 帧的差在 60fps 录屏上本就处于帧量化噪声内（读数 ±1 帧），
# 2 帧（33ms）以上的进度阶跃在匀速位移动画上是一次可感知的顿挫，
# 因此「可见跳变」判据取 2 帧。玩家口述的「卡住」对应的是该判据以上的事件。
# 注意：判据只影响「跳变次数」这一列；Δp 公式与集合命题与判据无关。
VISIBLE_FRAMES = 2.0


def progress_after(u, d_old, d_new):
    """切换后的进度（未夹取）。"""
    return u * d_old / d_new


def jump_seconds(u, d_old, d_new):
    """秒跳变量 Δτ = u·(D_old − D_new)。"""
    return u * (d_old - d_new)


def jump_frames(u, d_old, d_new):
    """帧跳变量 ΔN = u·(N_old − N_new)。"""
    return u * FPS * (d_old - d_new)


def jump_progress(u, d_old, d_new):
    """进度比例跳变（未夹取）Δp = u·(D_old − D_new)/D_new。"""
    return jump_seconds(u, d_old, d_new) / d_new


def eval_event(u, d_old, d_new):
    """一次切换事件的完整计算，含进度夹取与录屏量化。"""
    n_old = d_old * FPS
    n_new = d_new * FPS
    p_formula = progress_after(u, d_old, d_new)
    # 进度只能落在 [0,1]；p_formula < 0 不可能（u,D>0）。p_formula > 1
    # 表示动画在切换瞬间直接走完，实际停在 1。
    p_actual = min(p_formula, 1.0)
    dlt_formula = jump_progress(u, d_old, d_new)
    dlt_actual = p_actual - u
    # 录屏逐帧读数把时间量化到 1/fps，进度分辨率是 1/N_new；
    # 连续值先按该分辨率取整，模拟录屏能读到的最近帧。
    dlt_measured = round(dlt_actual * n_new) / n_new
    dn_measured = round(dlt_actual * n_new)
    visible = abs(dlt_measured) * n_new >= VISIBLE_FRAMES - 1e-9
    return {
        "u": u,
        "d_old": d_old,
        "d_new": d_new,
        "d_diff": d_old - d_new,
        "n_old": n_old,
        "n_new": n_new,
        "n_before": u * n_old,
        "p_formula": p_formula,
        "p_actual": p_actual,
        "n_after": p_actual * n_new,
        "dtau": jump_seconds(u, d_old, d_new),
        "dn_formula": jump_frames(u, d_old, d_new),
        "dn_actual": dlt_actual * n_new,
        "dlt_formula": dlt_formula,
        "dlt_actual": dlt_actual,
        "dlt_measured": dlt_measured,
        "dn_measured": dn_measured,
        "deviation": dlt_measured - dlt_actual,
        "clamped": p_formula > 1.0,
        "visible": visible,
    }


def run_groups():
    rows, events = [], []
    for gid, (anim, (d_lo, d_hi)) in zip("ABCD", zip(ANIMS, DUR)):
        name = anim["name"]
        evs = []
        for direction, u in U_VALUES:
            d_old, d_new = (d_lo, d_hi) if direction == "lo->hi" else (d_hi, d_lo)
            e = eval_event(u, d_old, d_new)
            e.update({"group": gid, "anim": name, "direction": direction})
            evs.append(e)
        n_jump = sum(1 for e in evs if e["visible"])
        n_clamped = sum(1 for e in evs if e["clamped"])
        rows.append({
            "group": gid,
            "anim": name,
            "kind": anim["kind"],
            "d_lo": d_lo,
            "d_hi": d_hi,
            "d_diff": abs(d_lo - d_hi),
            "n_events": len(evs),
            "n_jump": n_jump,
            "n_clamped": n_clamped,
            "max_abs_dlt": max((abs(e["dlt_actual"]) for e in evs), default=0.0),
            "max_abs_dn": max((abs(e["dn_actual"]) for e in evs), default=0.0),
            "max_measure_dev": max((abs(e["deviation"]) for e in evs), default=0.0),
            "duration_changes": d_lo != d_hi,
        })
        events.extend(evs)
    return rows, events


def verify_formula():
    """在密集网格上把解析式与「先算 e 再除新时长」的定义式对比。

    同时校验集合命题：0<u<1 时 Δp ≠ 0 当且仅当 D_old ≠ D_new。
    """
    max_err = 0.0
    set_ok = True
    pairs = set()
    for lo, hi in DUR:
        pairs.add((lo, hi))
        pairs.add((hi, lo))
    for d_old, d_new in pairs:
        for k in range(1, 1000):
            u = k / 1000.0
            # 定义式：e = u*D_old；p0 = e/D_old；p1 = e/D_new
            e = u * d_old
            p0 = e / d_old
            p1 = e / d_new
            max_err = max(max_err, abs((p1 - p0) - jump_progress(u, d_old, d_new)))
            # 夹取前的集合命题
            nonzero = abs(p1 - p0) > 1e-12
            expect = d_old != d_new
            if nonzero != expect:
                set_ok = False
    return max_err, set_ok


def run_replay():
    """重放窗口内的输入投递。

    只对「必须重放」（时长随分辨率变化）的动画统计。重放窗口取该动画
    两档时长中较长者的一整轮：W = ceil(max(D_lo,D_hi)*fps)。
    输入事件取一次 8 帧（约 133ms）的按键，以及一个持续按住的键。

    三种策略：
      gated   重放期间输入管线被暂停，事件不采样也不缓存 -> 吞输入
      pass    输入照常采样并直接进实时逻辑，重放层再消费一次 -> 重复输入
      aligned 切换时把输入状态与事件日志复制给重放层，实时层保留原流：
              两边各消费一次，重放结束用实时流校正状态
    """
    tap_frames = 8
    rows = []
    for gid, (anim, (d_lo, d_hi)) in zip("ABCD", zip(ANIMS, DUR)):
        name = anim["name"]
        w = int(math.ceil(max(d_lo, d_hi) * FPS))
        if d_lo == d_hi:
            rows.append({
                "group": gid, "anim": name, "d_lo": d_lo, "d_hi": d_hi,
                "window_frames": 0, "tap_frames": tap_frames,
                "policy": "none", "swallowed_tap": 0, "swallowed_held": 0,
                "duplicated_tap": 0, "duplicated_held": 0,
                "delivered_tap": 0, "needs_replay": False,
            })
            continue
        tap_inside = tap_frames <= w
        for policy in ("gated", "pass", "aligned"):
            if policy == "gated":
                sw_tap = tap_frames if tap_inside else 0
                sw_held = w
                dup_tap = dup_held = 0
                delivered = 0 if tap_inside else 1
            elif policy == "pass":
                sw_tap = sw_held = 0
                dup_tap = tap_frames if tap_inside else 0
                dup_held = w
                delivered = 2
            else:
                sw_tap = sw_held = 0
                dup_tap = dup_held = 0
                delivered = 1
            rows.append({
                "group": gid, "anim": name, "d_lo": d_lo, "d_hi": d_hi,
                "window_frames": w, "tap_frames": tap_frames,
                "policy": policy, "swallowed_tap": sw_tap,
                "swallowed_held": sw_held, "duplicated_tap": dup_tap,
                "duplicated_held": dup_held, "delivered_tap": delivered,
                "needs_replay": True,
            })
    return rows


def main():
    os.makedirs(OUT, exist_ok=True)
    rows, events = run_groups()
    max_err, set_ok = verify_formula()

    # ---- 逐事件期望值（录屏核对表） ----
    with open(os.path.join(OUT, "expected_60fps.csv"), "w", encoding="utf-8") as f:
        f.write("group,anim,direction,u,d_old,d_new,n_old,n_new,n_before,n_after,"
                "delta_n_formula,delta_n_actual,delta_p_formula,delta_p_actual,"
                "delta_p_measured,measure_dev,clamped,visible_jump,"
                "frame_before,frame_after\n")
        for e in events:
            f.write(
                "{group},{anim},{direction},{u:.2f},{d_old:.2f},{d_new:.2f},"
                "{n_old:.0f},{n_new:.0f},{n_before:.3f},{n_after:.3f},"
                "{dn_formula:.3f},{dn_actual:.3f},{dlt_formula:.6f},{dlt_actual:.6f},"
                "{dlt_measured:.6f},{deviation:+.6f},{clamped},{visible},"
                "{fb},{fa}\n".format(
                    fb=int(math.floor(e["n_before"] + 1e-9)),
                    fa=int(math.floor(e["n_after"] + 1e-9)),
                    **e))

    with open(os.path.join(OUT, "four_groups_trials.json"), "w", encoding="utf-8") as f:
        json.dump(events, f, ensure_ascii=False, indent=2)

    with open(os.path.join(OUT, "four_groups.csv"), "w", encoding="utf-8") as f:
        f.write("group,anim,kind,d_lo,d_hi,d_diff,n_events,n_jump,n_clamped,"
                "max_abs_delta_p,max_abs_delta_n,max_measure_dev,duration_changes\n")
        for r in rows:
            f.write("{group},{anim},{kind},{d_lo:.2f},{d_hi:.2f},{d_diff:.2f},"
                    "{n_events},{n_jump},{n_clamped},{max_abs_dlt:.6f},"
                    "{max_abs_dn:.3f},{max_measure_dev:.6f},{duration_changes}\n".format(**r))

    # ---- 解析曲线 ----
    pairs = set()
    for lo, hi in DUR:
        pairs.add((lo, hi))
        pairs.add((hi, lo))
    with open(os.path.join(OUT, "jump_curve.csv"), "w", encoding="utf-8") as f:
        f.write("d_old,d_new,u,delta_tau_s,delta_n_frames,delta_p\n")
        for d_old, d_new in sorted(pairs):
            for k in range(0, 41):
                u = k / 40.0
                f.write("{:.2f},{:.2f},{:.4f},{:.6f},{:.4f},{:.6f}\n".format(
                    d_old, d_new, u, jump_seconds(u, d_old, d_new),
                    jump_frames(u, d_old, d_new), jump_progress(u, d_old, d_new)))

    # ---- 夹取边界 ----
    d_old, d_new = DUR[0][1], DUR[0][0]  # 提示_进入 hi->lo：0.45 -> 0.30
    boundary = []
    for u in (0.60, 0.65, 2.0 / 3.0, 0.70, 0.80, 0.90):
        e = eval_event(u, d_old, d_new)
        boundary.append(e)
    with open(os.path.join(OUT, "clamp_boundary.csv"), "w", encoding="utf-8") as f:
        f.write("u,d_old,d_new,p_formula,p_actual,delta_p_formula,delta_p_actual,clamped\n")
        for e in boundary:
            f.write("{u:.4f},{d_old:.2f},{d_new:.2f},{p_formula:.4f},{p_actual:.4f},"
                    "{dlt_formula:.6f},{dlt_actual:.6f},{clamped}\n".format(**e))

    # ---- 重放 ----
    replay = run_replay()
    with open(os.path.join(OUT, "replay_alignment.csv"), "w", encoding="utf-8") as f:
        f.write("group,anim,d_lo,d_hi,window_frames,tap_frames,policy,"
                "swallowed_tap,swallowed_held,duplicated_tap,duplicated_held,"
                "delivered_tap,needs_replay\n")
        for r in replay:
            f.write("{group},{anim},{d_lo:.2f},{d_hi:.2f},{window_frames},"
                    "{tap_frames},{policy},{swallowed_tap},{swallowed_held},"
                    "{duplicated_tap},{duplicated_held},{delivered_tap},"
                    "{needs_replay}\n".format(**r))

    summary = {
        "fps": FPS,
        "resolution_scale": SCALE,
        "visible_threshold_frames": VISIBLE_FRAMES,
        "anims": [
            {"name": a["name"], "kind": a["kind"], "d_lo": lo, "d_hi": hi,
             "duration_changes": lo != hi}
            for a, (lo, hi) in zip(ANIMS, DUR)
        ],
        "four_groups": rows,
        "events": events,
        "clamp_boundary": boundary,
        "replay": replay,
        "formula_max_error": max_err,
        "set_equivalence_holds": set_ok,
        "must_replay": [r["anim"] for r in rows if r["duration_changes"]],
        "no_replay": [r["anim"] for r in rows if not r["duration_changes"]],
    }
    with open(os.path.join(OUT, "summary.json"), "w", encoding="utf-8") as f:
        json.dump(summary, f, ensure_ascii=False, indent=2)

    # ---- 控制台摘要 ----
    print("组  动画        类型      D_lo/D_hi    ΔD    跳变次数  最大进度偏差  最大帧跳变  读数偏差")
    for r in rows:
        print("{group}   {anim:<10} {kind:<8} {d_lo:.2f}/{d_hi:.2f}  {d_diff:.2f}   "
              "{n_jump}/{n_events}      {max_abs_dlt:.4f}       {max_abs_dn:.2f}f      "
              "{max_measure_dev:.4f}".format(**r))
    print("\n必须重放:", "、".join(summary["must_replay"]) or "（无）")
    print("无需重放:", "、".join(summary["no_replay"]) or "（无）")
    print("公式数值校验最大误差: {:.3e}；集合等价性: {}".format(max_err, set_ok))
    print("\n重放窗口与输入投递（点按 8 帧 / 按住整段）：")
    for r in replay:
        if not r["needs_replay"]:
            print("  {group} {anim:<10} 无需重放".format(**r))
            continue
        print("  {group} {anim:<10} W={window_frames:>3}f {policy:<8} "
              "吞(点按/按住)={swallowed_tap:>2}/{swallowed_held:>2}f "
              "重={duplicated_tap:>2}/{duplicated_held:>2}f".format(**r))


if __name__ == "__main__":
    main()
