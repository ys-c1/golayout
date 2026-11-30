#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
图集白块问题：按名字哈希查页的模型、白块条件、打包约束唯一性、四组仿真。

记号
----
S            : N 个图标的名字集合；规范顺序 L* = 字典序
C            : 每页容量（题目取 32）
P = ceil(N/C): 页数
h(name)      : 名字哈希 = name 在 L* 中的序号 rank(name)
               —— 最小完美哈希，只依赖名字，与遍历顺序无关
运行时定位    : 线性槽位 h(name)；页码 E(name) = floor(h(name)/C)，槽号 h(name) mod C
打包          : 按某全局顺序 L 顺序填充，每 C 个一页；
               物理槽位 pos_L(name)，物理页 G_L(name) = floor(pos_L(name)/C)
白块（页级）  : E(name) != G_L(name)
白块（槽级）  : pos_L(name) != h(name)

用法: python3 -I atlas_whiteblock.py
"""
from __future__ import annotations
import itertools

C = 32
GROUPS = [32, 40, 64, 80]          # 四组图标数；页数依次为 1, 2, 2, 3
MASK32 = 0xFFFFFFFF
FNV_OFFSET = 0x811C9DC5
FNV_PRIME = 0x01000193


def fnv1a32(s: str) -> int:
    """FNV-1a 32 位，仅用于模拟“非名字顺序”的打包遍历序。"""
    h = FNV_OFFSET
    for b in s.encode("utf-8"):
        h ^= b
        h = (h * FNV_PRIME) & MASK32
    return h


def icon_names(n: int) -> list[str]:
    """规范图标名：icon_000000 …，等宽零填充，字典序 == 数值序。"""
    return [f"icon_{i:06d}" for i in range(n)]


def page_count(n: int, c: int = C) -> int:
    return (n + c - 1) // c


def name_hash(names_sorted: list[str], name: str) -> int:
    """名字哈希 = 字典序序号（最小完美哈希，只依赖名字）。"""
    return names_sorted.index(name)


def expected_page(names_sorted: list[str], name: str, c: int = C) -> int:
    """运行时页码：哈希槽位按容量 C 分块。"""
    return name_hash(names_sorted, name) // c


def mod_p_page(names_sorted: list[str], name: str, p: int) -> int:
    """对照：朴素取模查找 h mod P —— 用于展示页数变化的危害。"""
    return name_hash(names_sorted, name) % p


def pack(order: list[str], c: int = C) -> dict[str, int]:
    """按给定顺序顺序填充切页，返回 名字 -> 物理页码。"""
    return {name: i // c for i, name in enumerate(order)}


def white_blocks(names_sorted: list[str], order: list[str], c: int = C):
    """页级白块：返回 (白块数, 明细)。明细: (名字, 查找页, 物理页, 页差)。"""
    packed = pack(order, c)
    details = []
    for name in names_sorted:
        want = expected_page(names_sorted, name, c)
        got = packed[name]
        if want != got:
            details.append((name, want, got, got - want))
    return len(details), details


def slot_mismatches(names_sorted: list[str], order: list[str]) -> int:
    """槽级错位数：物理槽位 != 哈希槽位 的名字数。"""
    pos = {name: i for i, name in enumerate(order)}
    return sum(1 for name in names_sorted
               if pos[name] != name_hash(names_sorted, name))


def per_page_missing(names_sorted: list[str], order: list[str], c: int = C):
    """逐页缺失名差：期望在该页、实际不在的名字。"""
    p = page_count(len(names_sorted), c)
    packed = pack(order, c)
    rows = []
    for pg in range(p):
        expect = {n for n in names_sorted
                  if expected_page(names_sorted, n, c) == pg}
        actual = {n for n, q in packed.items() if q == pg}
        missing = sorted(expect - actual)
        stray = sorted(actual - expect)
        rows.append((pg, len(expect), len(actual), missing, stray))
    return rows


def main() -> None:
    print("=" * 78)
    print("一、图集查找：按名字哈希到页码；页数变化会改变取模结果")
    print("=" * 78)
    demo = icon_names(40)
    name = demo[35]  # icon_000035, h = 35
    print(f"  名字哈希 h({name}) = 35（与遍历顺序无关，只依赖名字）")
    for p in (1, 2, 3, 4):
        print(f"    朴素取模 h mod P: P={p} -> 页 {mod_p_page(demo, name, p)}"
            f"   ← 页数一变，同一名字查到不同页")
    print("  槽位分块 floor(h/C): C=32 -> 恒为页 1（旧图标不随页数增长而挪页）")
    print("  反证取模方案不可行：N=64,C=32,P=2 时即便严格按名字序打包，")
    names64 = icon_names(64)
    w, _ = white_blocks(names64, sorted(names64))
    # 用取模期望重算一次名字序打包的白块
    packed = pack(sorted(names64))
    mod_whites = sum(1 for n in names64
                     if mod_p_page(names64, n, 2) != packed[n])
    print(f"    h mod P 查找仍产生 {mod_whites} 个白块 → 运行时查找必须与")
    print(f"    排序分块对齐，即页码 = floor(h/C)、槽号 = h mod C。")

    print()
    print("=" * 78)
    print("二、四组图标数仿真（容量 C = 32）")
    print("-" * 78)
    print(f"{'图标数N':>6} {'页数P':>5} {'名字序打包':>12} {'FNV遍历序打包':>14}")
    all_results = []
    for n in GROUPS:
        names = icon_names(n)
        p = page_count(n)
        sorted_order = sorted(names)
        fnv_order = sorted(names, key=lambda s: (fnv1a32(s), s))
        w_sorted, _ = white_blocks(names, sorted_order)
        w_fnv, d_fnv = white_blocks(names, fnv_order)
        slot_fnv = slot_mismatches(names, fnv_order)
        all_results.append((n, p, w_sorted, w_fnv, slot_fnv, d_fnv))
        print(f"{n:>6} {p:>5} {w_sorted:>10} 个 {w_fnv:>11} 个"
              f"（另槽级错位 {slot_fnv}）")

    print()
    print("=" * 78)
    print("三、出现白块的组：图标数 / 页数 / 缺失名差（全量名单）")
    print("=" * 78)
    for n, p, w_sorted, w_fnv, slot_fnv, details in all_results:
        names = icon_names(n)
        fnv_order = sorted(names, key=lambda s: (fnv1a32(s), s))
        print(f"\n● N = {n}, P = {p}, 页级白块 = {w_fnv}, 槽级错位 = {slot_fnv}")
        if w_fnv == 0:
            print("  无白块：P=1 时所有图标物理上同在唯一一页，任何遍历序都不跨页。")
            continue
        rows = per_page_missing(names, fnv_order)
        for pg, nexp, nact, missing, stray in rows:
            print(f"  页{pg}: 期望{nexp}个 / 实装{nact}个, "
                  f"缺失{len(missing)}个, 串入{len(stray)}个")
            for m in missing:
                got = pack(fnv_order)[m]
                print(f"      缺失 {m}: 查找页={pg}, 物理页={got}, "
                      f"页差={got - pg:+d}")

    print()
    print("=" * 78)
    print("四、约束唯一性核验（穷举 N=4, C=2 的全部 24 种打包顺序）")
    print("=" * 78)
    small = icon_names(4)
    page_ok, slot_ok = [], []
    for perm in itertools.permutations(small):
        order = list(perm)
        if white_blocks(small, order, c=2)[0] == 0:
            page_ok.append(order)
        if slot_mismatches(small, order) == 0:
            slot_ok.append(order)
    print(f"  满足页级约束(K1~K3)的顺序有 {len(page_ok)} 种（页内可置换）:")
    for o in page_ok:
        print(f"      {o}")
    print(f"  再叠加槽位约束(K4)后只剩 {len(slot_ok)} 种: {slot_ok[0]}")
    print("  即：页级约束唯一确定“按名字分块”，槽级约束把顺序唯一钉死为字典序。")


    print()
    print("=" * 78)
    print("五、蒙特卡洛：1000 次随机打包遍历（对应 map 遍历序随机 -> 偶发白块）")
    print("=" * 78)
    import random
    rng = random.Random(20261201)
    TRIALS = 1000
    print(f"{'图标数N':>6} {'页数P':>5} {'最小':>5} {'中位':>5} {'最大':>5} "
          f"{'有白块构建占比':>14}   名字序打包")
    for n in GROUPS:
        names = icon_names(n)
        p = page_count(n)
        counts = []
        for _ in range(TRIALS):
            order = names[:]
            rng.shuffle(order)
            counts.append(white_blocks(names, order)[0])
        counts.sort()
        nonzero = sum(1 for x in counts if x > 0)
        med = counts[TRIALS // 2]
        print(f"{n:>6} {p:>5} {counts[0]:>5} {med:>5} {counts[-1]:>5} "
              f"{nonzero / TRIALS:>13.1%}   恒为 0")


if __name__ == "__main__":
    main()
