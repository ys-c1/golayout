#!/usr/bin/env python3
"""冷却环（cooldown ring）多语言行为建模与录像校验。

三元组 T = (d, s, g)：
  d 方向：+1 顺时针 CW / -1 逆时针 CCW（相对观众屏幕）
  s 起点角：弧度，屏幕角约定 0=3 点方向，顺时针为正；12 点 = -pi/2
  g 进度增长：+1 已用弧随 p 增长（elapsed-fill），-1 剩余弧随 p 收缩（remaining-veil）

渲染弧 A_T(p)：从 s 沿 d 扫过长度 2*pi*f_g(p)，f_g(p)=p (g=+1) 或 1-p (g=−1)。
固定边（尾）= s，移动边（头）e1(p) = s + d*2*pi*f_g(p)，头速度符号 = d*g。

水平镜像（LTR->RTL）变换 M：(d, s, g) -> (-d, pi - s, g)（角度模 2*pi）。

子命令：
  record  按"构建产物"参数生成各路语言的录像 JSON（含两处故意植入的本地化缺陷）
  verify  从录像反观测 (d,s,g)，与镜像定理给出的期望值逐项比对
"""

from __future__ import annotations

import argparse
import json
import math
from pathlib import Path

TWO_PI = 2.0 * math.pi
FRAMES = [0.0, 0.25, 0.5, 0.75, 1.0]


def norm_angle(a: float) -> float:
    """归一化到 [-pi, pi)。"""
    return (a + math.pi) % TWO_PI - math.pi


def wrap_deg(a: float) -> float:
    return math.degrees(norm_angle(math.radians(a)))


def edges(d: int, s: float, g: int, p: float) -> tuple[float, float]:
    """返回 (尾角, 头角)，弧度。"""
    f = p if g == 1 else 1.0 - p
    return s, s + d * TWO_PI * f


def mirror(d: int, s: float, g: int) -> tuple[int, float, int]:
    return -d, norm_angle(math.pi - s), g


# ---- 基准规格（LTR）-----------------------------------------------------
# 角度用度存储，仅在计算时转弧度
ITEMS = {
    "R12": {"label": "12点起点环", "s_deg": -90.0},
    "R3": {"label": "3点起点环", "s_deg": 0.0},
}

# 语言 -> 布局方向；期望方向：LTR 顺时针，RTL 逆时针
LOCALES = {
    "en": {"dir": "ltr", "name": "英语"},
    "de": {"dir": "ltr", "name": "德语"},
    "ar": {"dir": "rtl", "name": "阿拉伯语"},
    "he": {"dir": "rtl", "name": "希伯来语"},
}


def expected_triple(locale: str, item: str) -> tuple[int, float, int]:
    """镜像定理给出的期望三元组（g 全局固定 +1）。"""
    base_s = math.radians(ITEMS[item]["s_deg"])
    if LOCALES[locale]["dir"] == "ltr":
        return +1, norm_angle(base_s), +1
    return mirror(+1, base_s, +1)


# ---- 录像生成 -----------------------------------------------------------
def build_triple(locale: str, item: str) -> tuple[int, float, int]:
    """构建产物实际使用的三元组。

    植入两处本地化缺陷：
      ar/R3：方向标志正确翻转，但起点未做镜像（3 点未搬到 9 点）
      he/R12：起点正确（12 点在镜像轴上），但方向标志漏翻
    """
    d, s, g = expected_triple(locale, item)
    if locale == "ar" and item == "R3":
        s = math.radians(0.0)  # 缺陷 1：起点角偏差 pi
    if locale == "he" and item == "R12":
        d = +1                 # 缺陷 2：方向漏翻
    return d, s, g


def record(out_dir: Path) -> None:
    out_dir.mkdir(parents=True, exist_ok=True)
    for locale in LOCALES:
        for item in ITEMS:
            d, s, g = build_triple(locale, item)
            frames = []
            for p in FRAMES:
                tail, head = edges(d, s, g, p)
                frames.append(
                    {
                        "p": p,
                        "tail_deg": round(math.degrees(tail), 4),
                        "head_deg": round(math.degrees(head), 4),
                    }
                )
            payload = {
                "locale": locale,
                "item": item,
                "convention": {"d": d, "s_deg": math.degrees(s), "g": g},
                "frames": frames,
            }
            (out_dir / f"{locale}_{item}.json").write_text(
                json.dumps(payload, ensure_ascii=False, indent=2), encoding="utf-8"
            )
    print(f"recorded {len(LOCALES) * len(ITEMS)} clips -> {out_dir}")


# ---- 录像校验 -----------------------------------------------------------
def observe(clip: dict) -> tuple[int, float, int]:
    """从帧序列反观测 (d, s, g)。"""
    frames = clip["frames"]
    s_obs = math.radians(frames[0]["tail_deg"])  # p=0 时弧收缩在尾上
    # g：p=0 弧长接近 0 => 增长型 +1，否则收缩型 -1
    span0 = abs(frames[0]["head_deg"] - frames[0]["tail_deg"])
    g_obs = +1 if span0 < 1e-9 else -1
    # d：头角随 p 的运动方向（取最短角差符号）
    delta = wrap_deg(frames[1]["head_deg"] - frames[0]["head_deg"])
    d_obs = +1 if delta > 0 else -1
    return d_obs, norm_angle(s_obs), g_obs


def verify(in_dir: Path) -> int:
    rows = []
    failures = []
    for path in sorted(in_dir.glob("*.json")):
        clip = json.loads(path.read_text(encoding="utf-8"))
        locale, item = clip["locale"], clip["item"]
        d_exp, s_exp, g_exp = expected_triple(locale, item)
        d_obs, s_obs, g_obs = observe(clip)
        dev_deg = wrap_deg(math.degrees(s_obs) - math.degrees(s_exp))
        ok = (d_obs == d_exp and g_obs == g_exp and abs(dev_deg) < 1e-6)
        rows.append(
            {
                "locale": locale,
                "item": item,
                "d_exp": d_exp,
                "d_obs": d_obs,
                "s_exp_deg": round(math.degrees(s_exp), 2),
                "s_obs_deg": round(math.degrees(s_obs), 2),
                "dev_deg": round(dev_deg, 2),
                "g": g_obs,
                "ok": ok,
            }
        )
        if not ok:
            failures.append((locale, item, d_exp, d_obs, round(dev_deg, 2)))

    header = (
        "| 语言 | 环项 | 期望方向 | 观测方向 | 期望起点 | 观测起点 | "
        "起点角偏差 | 增长 | 结论 |\n"
        "|---|---|---|---|---|---|---|---|---|"
    )
    print(header)
    for r in rows:
        de = "CW" if r["d_exp"] == 1 else "CCW"
        do = "CW" if r["d_obs"] == 1 else "CCW"
        print(
            f"| {r['locale']} | {r['item']} | {de} | {do} | "
            f"{r['s_exp_deg']}° | {r['s_obs_deg']}° | {r['dev_deg']}° | "
            f"g={r['g']} | {'PASS' if r['ok'] else 'FAIL'} |"
        )

    if failures:
        print("\n反向/失配项报告：")
        for locale, item, d_exp, d_obs, dev in failures:
            if d_obs != d_exp:
                fork = f"全局方向标志 d[{locale}]（统一标志，不按环项倍增）"
            else:
                fork = f"起点表条目 S[{locale}][{item}]（L×K 分叉项之一）"
            print(
                f"- {LOCALES[locale]['name']}({locale}) / {ITEMS[item]['label']}："
                f"分叉项={fork}，期望方向={'CW' if d_exp==1 else 'CCW'} "
                f"观测={'CW' if d_obs==1 else 'CCW'}，起点角偏差={dev}°"
            )
        return 1
    print("\n全部录像与镜像定理一致。")
    return 0


def mirror_arc_point(a: float) -> float:
    """屏幕水平镜像作用在单个角度上：a -> pi - a（模 2*pi）。"""
    return norm_angle(math.pi - a)


def selfcheck() -> int:
    """数值验证四条形式断言。"""
    tol = 1e-12
    s0 = math.radians(0.0)
    s12 = -math.pi / 2.0

    # 断言 1（等价引理）：s 相同且 d*g 相同 => 全 p 头角相同；改一个量必不相同
    for base_s in (s0, s12):
        ref = (+1, base_s, +1)
        same_sem = (-1, base_s, -1)          # 翻 d、g，保留 s 与 d*g
        flip_d = (-1, base_s, +1)            # 只翻 d
        flip_s = (+1, base_s + math.pi, +1)  # 只改 s
        # p=0、p=1 为满/空退化点；p=1/2 时头角恒在对径点 s+pi，
        # 也无法区分 d（方向退化帧）。在一般帧比较：
        for p in (0.13, 0.87):
            _, h_ref = edges(*ref, p)
            _, h_sem = edges(*same_sem, p)
            _, h_fd = edges(*flip_d, p)
            assert abs(norm_angle(h_sem - h_ref)) < tol
            assert abs(norm_angle(h_fd - h_ref)) > 0.1
        # 改 s 的偏差恒为 pi，任何非退化帧都可分辨（含 p=1/2）
        for p in (0.13, 0.5, 0.87):
            _, h_ref = edges(*ref, p)
            _, h_fs = edges(*flip_s, p)
            assert abs(abs(norm_angle(h_fs - h_ref)) - math.pi) < tol
    print("PASS 断言1 等价引理：s 与 d*g 决定弧；单改任一元头角跑到另一侧")

    # 断言 2（镜像恒等式）：M(T) 的头/尾角 == T 头/尾角的镜像，对两种 g 都成立
    for g in (+1, -1):
        T = (+1, s0, g)
        Tm = mirror(*T)
        for p in (0.0, 0.25, 0.5, 0.75, 1.0):
            t0, h0 = edges(*T, p)
            t1, h1 = edges(*Tm, p)
            assert abs(norm_angle(t1 - mirror_arc_point(t0))) < tol
            assert abs(norm_angle(h1 - mirror_arc_point(h0))) < tol
    print("PASS 断言2 镜像恒等式：M(d,s,g)=(-d, pi-s, g) 对所有 p、两种 g 成立")

    # 断言 3（不可行性）：固定 d=+1,g=+1 时不存在 s 能复现 R3 的 RTL 镜像
    # 等价条件要求 s 同时等于 0（保尾）与 pi（保头侧），而 0 != pi
    d0, s_ltr, g0 = +1, s0, +1
    d_m, s_m, g_m = mirror(d0, s_ltr, g0)
    need_head_sign = d_m * g_m      # RTL 头速度符号
    assert need_head_sign == -1
    # 固定 (+1, s, +1) 的头速度恒为 +1，与 -1 冲突，与 s 无关
    assert (+1) * (+1) != need_head_sign
    # R12 同试：s=-pi/2 镜像后仍是 -pi/2，但头速度符号同样冲突
    _, s12m, _ = mirror(d0, s12, g0)
    assert norm_angle(s12m - s12) < tol and (+1) * (+1) != d_m * g_m
    print("PASS 断言3 固定 d,g 无解：头速度符号被 d*g 钉死，起点 s 无法补救")

    # 断言 4（错误一侧）：g=+1 弧从尾增长；若误用 g=-1（其余不变），
    # 消耗发生在尾 s 一侧而非头一侧
    T = (+1, s0, +1)
    Twrong = (+1, s0, -1)
    p = 0.25
    _, head_correct = edges(*T, p)
    tail_wrong, head_wrong = edges(*Twrong, p)
    # 正确实现的移动边在 +90°；错误实现的移动边（1-p 弧的头）在 -90°，即尾侧
    assert abs(norm_angle(head_correct - math.pi / 2)) < tol
    assert abs(norm_angle(head_wrong - (-math.pi / 2))) < tol
    # 两移动边分居对径位置（归一化角差为 ±pi）
    assert abs(abs(norm_angle(head_wrong - head_correct)) - math.pi) < tol
    print("PASS 断言4 单翻 g 使进度从错误一侧（尾侧）消耗，移动边相差 pi")
    return 0


def expected_table() -> None:
    """打印两种/四种语言 × 两个起点的期望参数表。"""
    for n in (2, 4):
        locales = list(LOCALES)[:n]
        print(f"\n=== {n} 语言示例 ===")
        print("| 语言 | 布局 | 环项 | d | s（度） | 镜像后 s（度） | 起点偏差 |")
        print("|---|---|---|---|---|---|---|")
        for locale in locales:
            for item, spec in ITEMS.items():
                d, s, _ = expected_triple(locale, item)
                base = spec["s_deg"]
                dev = wrap_deg(math.degrees(s) - base)
                print(
                    f"| {locale} | {LOCALES[locale]['dir']} | {item} | "
                    f"{'CW' if d==1 else 'CCW'} | {base}° | "
                    f"{round(math.degrees(s),2)}° | {round(dev,2)}° |"
                )


def main() -> int:
    ap = argparse.ArgumentParser()
    sub = ap.add_subparsers(dest="cmd", required=True)
    r = sub.add_parser("record")
    r.add_argument("out_dir", type=Path)
    v = sub.add_parser("verify")
    v.add_argument("in_dir", type=Path)
    sub.add_parser("table")
    sub.add_parser("selfcheck")
    args = ap.parse_args()
    if args.cmd == "record":
        record(args.out_dir)
        return 0
    if args.cmd == "verify":
        return verify(args.in_dir)
    if args.cmd == "selfcheck":
        return selfcheck()
    expected_table()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
