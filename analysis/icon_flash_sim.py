#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
图标选中态「灰度 -> 叠色」两步提交导致的闪白：
  1. 闪白路径集合枚举（有向 / 无向两种口径）
  2. 帧级渲染时间线 + 录屏采样时间线双侧计数
  3. 状态合并方案的状态数与单步切换成本对照

仅使用标准库，固定随机种子，结果可复现。
运行：python3 -I icon_flash_sim.py --outdir ../artifacts
"""
from __future__ import annotations

import argparse
import csv
import json
import math
import os
import random

# ---- 时间模型（毫秒）-------------------------------------------------------
RENDER_FRAME_MS = 1000.0 / 60.0   # 渲染侧 vsync：16.67ms
CAPTURE_FRAME_MS = 1000.0 / 30.0  # 录屏侧采样：33.33ms
CAPTURE_PHASE_MS = 8.333          # 录屏相对渲染的固定相位差
SWITCH_INTERVAL_MS = 100.0        # 联调脚本每次切换间隔
REQ_JITTER_MS = 5.0               # 切换请求到达抖动 ±5ms
CAP_JITTER_MS = 2.0               # 录屏采样抖动 ±2ms


def flash_paths(n: int, ready: set[int]) -> list[tuple[int, int]]:
    """全部闪白直切路径（有向）：起点、终点均为未就绪状态。"""
    return [
        (i, j)
        for i in range(n)
        for j in range(n)
        if i != j and i not in ready and j not in ready
    ]


def undirected_pairs(n: int, ready: set[int]) -> list[tuple[int, int]]:
    return [
        (i, j)
        for i in range(n)
        for j in range(i + 1, n)
        if i not in ready and j not in ready
    ]


def simulate(n: int, switches: int, ready: set[int], seed: int) -> dict:
    rng = random.Random(seed)
    state = 0
    transitions: list[dict] = []

    for k in range(switches):
        req_t = k * SWITCH_INTERVAL_MS + rng.uniform(-REQ_JITTER_MS, REQ_JITTER_MS)
        nxt = rng.choice([s for s in range(n) if s != state])
        is_flash = state not in ready and nxt not in ready

        gray_commit = math.ceil(req_t / RENDER_FRAME_MS) * RENDER_FRAME_MS
        if is_flash:
            # 两步提交：灰度先上屏，叠色在下一个 vsync 上屏 -> 中间一帧纯灰度
            color_commit = gray_commit + RENDER_FRAME_MS
            phase = "two-phase"
        else:
            # 已就绪：预合成缓存单帧直出，无中间态
            color_commit = gray_commit
            phase = "one-phase"

        transitions.append(
            dict(
                idx=k,
                src=state,
                dst=nxt,
                flash=is_flash,
                phase=phase,
                req_ms=round(req_t, 3),
                gray_commit_ms=round(gray_commit, 3),
                color_commit_ms=round(color_commit, 3),
            )
        )
        state = nxt

    # ---- 录屏侧：30Hz 采样点落入纯灰度区间才算“录到闪白帧” ----
    end_ms = transitions[-1]["color_commit_ms"] + RENDER_FRAME_MS
    p = 0
    for tr in transitions:
        tr["cap_hits"] = 0
    while True:
        cap_t = p * CAPTURE_FRAME_MS + CAPTURE_PHASE_MS + rng.uniform(
            -CAP_JITTER_MS, CAP_JITTER_MS
        )
        if cap_t > end_ms:
            break
        for tr in transitions:
            if tr["flash"] and tr["gray_commit_ms"] <= cap_t < tr["color_commit_ms"]:
                tr["cap_hits"] += 1
                break
        p += 1

    flash_transitions = [t for t in transitions if t["flash"]]
    renderer_flash_frames = len(flash_transitions)          # 每次闪白恰有 1 个纯灰度呈现帧
    capture_flash_frames = sum(t["cap_hits"] for t in transitions)
    hit_paths = sorted({(t["src"], t["dst"]) for t in flash_transitions})

    return dict(
        n=n,
        switches=switches,
        ready=sorted(ready),
        transitions=transitions,
        renderer_flash_frames=renderer_flash_frames,
        capture_flash_frames=capture_flash_frames,
        frame_deviation=capture_flash_frames - renderer_flash_frames,
        distinct_flash_paths_hit=hit_paths,
    )


def merge_cost_model(n: int, r: int) -> dict:
    """
    示意性成本模型（单位：相对绘制成本，假设显式列出）：
      缓存预算固定为 B 个位图槽；合并后每个位图像素载荷翻倍 -> 槽位减半
      未合并命中：直接 blit 预合成图            = 1.0
      未合并未命中：灰度 1 + 叠色 1（两步）      = 2.0，且带 1 帧闪白
      合并后命中：blit 1 + 合成/选择 0.5         = 1.5
      合并后未命中：重建合并位图 2 + 入缓存 0.5  = 2.5，无闪白
    """
    B = n / 2.0
    h_before = min(B / max(n - r, 1), 1.0)
    n2 = n / 2.0  # 合并后状态数
    h_after = min((B / 2.0) / n2, 1.0)
    before = h_before * 1.0 + (1 - h_before) * 2.0
    after = h_after * 1.5 + (1 - h_after) * 2.5
    return dict(
        states_before=n,
        states_after=n2,
        hit_rate_before=round(h_before, 3),
        hit_rate_after=round(h_after, 3),
        cost_before=round(before, 3),
        cost_after=round(after, 3),
        slowdown=round(after / before, 3),
    )


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--outdir", required=True)
    args = ap.parse_args()
    os.makedirs(args.outdir, exist_ok=True)

    groups = [(4, 20), (4, 50), (6, 20), (6, 50)]
    summary: dict = {"groups": [], "path_enumeration": {}, "merge_model": []}

    # ---- 路径枚举：r=0 主口径 + n=4,r=1 的“减去已就绪”示例 ----
    for n, _ in groups:
        rdy: set[int] = set()
        d = flash_paths(n, rdy)
        u = undirected_pairs(n, rdy)
        summary["path_enumeration"][f"n{n}_r0"] = dict(
            directed_paths=d,
            directed_size=len(d),
            undirected_pairs=u,
            undirected_size=len(u),
        )
    rdy1 = {3}
    d1 = flash_paths(4, rdy1)
    u1 = undirected_pairs(4, rdy1)
    summary["path_enumeration"]["n4_r1"] = dict(
        ready=sorted(rdy1),
        directed_paths=d1,
        directed_size=len(d1),
        undirected_pairs=u1,
        undirected_size=len(u1),
    )

    # ---- 四组切换模拟 ----
    for gid, (n, T) in enumerate(groups, start=1):
        res = simulate(n, T, set(), seed=1000 + gid)
        log_path = os.path.join(args.outdir, f"frame_log_n{n}_t{T}.csv")
        with open(log_path, "w", newline="", encoding="utf-8") as f:
            w = csv.DictWriter(
                f,
                fieldnames=[
                    "idx", "src", "dst", "flash", "phase",
                    "req_ms", "gray_commit_ms", "color_commit_ms", "cap_hits",
                ],
            )
            w.writeheader()
            w.writerows(res["transitions"])
        summary["groups"].append(
            dict(
                group=f"G{gid}",
                n=n,
                switches=T,
                possible_flash_paths=(n * (n - 1)),
                distinct_flash_paths_hit=len(res["distinct_flash_paths_hit"]),
                renderer_flash_frames=res["renderer_flash_frames"],
                capture_flash_frames=res["capture_flash_frames"],
                frame_deviation=res["frame_deviation"],
                frame_log=os.path.basename(log_path),
            )
        )

    # ---- 合并方案成本对照 ----
    for n in (4, 6):
        summary["merge_model"].append(merge_cost_model(n, r=0))

    out = os.path.join(args.outdir, "simulation_summary.json")
    with open(out, "w", encoding="utf-8") as f:
        json.dump(summary, f, ensure_ascii=False, indent=2)
    print(json.dumps(summary["groups"], ensure_ascii=False, indent=2))
    print("wrote", out)


if __name__ == "__main__":
    main()
