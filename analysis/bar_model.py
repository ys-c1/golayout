#!/usr/bin/env python3 -I
"""分段血条：填充方向 D 与段序 P 的四组属性组合模型。

定义
----
逻辑段索引 i = 1..N：1 = 头部（最后被清空），N = 尾部（最先被清空）。
物理槽位 x = 1..N，按屏幕左 -> 右编号。
属性 1 填充方向 D：
  LTR 血量从左往右长，填充左起前 h 个槽位；
  RTL 血量从右往左长，填充右起前 h 个槽位。
属性 2 段序 P（槽位上的逻辑索引排列，左 -> 右）：
  正序 = [1, 2, ..., N]；逆序 = [N, ..., 2, 1]。
正确血条要求：任意血量 h 下，被填充的恰好是逻辑前缀 {1..h}。
"""

from dataclasses import dataclass


@dataclass(frozen=True)
class Combo:
    name: str
    lang: str          # 语言方向
    fill: str          # 填充方向 D
    order: str         # 段序 P
    rtl: bool          # D 是否 RTL
    reversed_layout: bool  # P 是否逆序


COMBOS = [
    Combo("A", "LTR 从左", "左->右", "正序 1..N", False, False),
    Combo("B", "RTL 从右", "右->左", "逆序 N..1", True, True),
    Combo("C", "RTL 从右", "右->左", "正序 1..N（只翻填充方向）", True, False),
    Combo("D", "LTR 从左", "左->右", "逆序 N..1（只翻段序）", False, True),
]


def layout(n: int, reversed_layout: bool) -> list[int]:
    """槽位 x=1..N（左->右）上的逻辑索引。"""
    seq = list(range(1, n + 1))
    return seq[::-1] if reversed_layout else seq


def filled_slots(n: int, h: int, rtl: bool) -> set[int]:
    """血量 h 时被填充的物理槽位编号（1 起）。"""
    if rtl:  # 右起前 h 个
        return set(range(n - h + 1, n + 1))
    return set(range(1, h + 1))  # 左起前 h 个


def render(n: int, h: int, rtl: bool, reversed_layout: bool) -> str:
    lay = layout(n, reversed_layout)
    slots = filled_slots(n, h, rtl)
    width = len(str(n))
    cells = [
        f"{lay[x - 1]:>{width}}" if x in slots else " " * width + "·"
        for x in range(1, n + 1)
    ]
    return "[" + " ".join(cells) + "]"


def analyze(n: int) -> None:
    print(f"==================== N = {n} 段 ====================")
    levels = sorted({n, n - 1, max(1, n // 2), 1, 0})

    for c in COMBOS:
        print(f"\n组合 {c.name} | 语言方向 {c.lang} | 填充方向 {c.fill} | 段序 {c.order}")
        lay = layout(n, c.reversed_layout)
        print("  槽位左->右逻辑索引:", lay)
        for h in levels:
            print(f"  h={h:>{len(str(n))}}: {render(n, h, c.rtl, c.reversed_layout)}")

        # 掉第一滴血（h: N -> N-1）时首个被清空的槽位与逻辑段
        before = filled_slots(n, n, c.rtl)
        after = filled_slots(n, n - 1, c.rtl)
        first_empty_slot = (before - after).pop()
        first_empty_idx = lay[first_empty_slot - 1]
        edge = "最右" if first_empty_slot == n else "最左" if first_empty_slot == 1 else f"槽位{first_empty_slot}"

        # 与该语言方向下正确血条的段序差值（逐槽位）
        correct_lay = layout(n, c.rtl)  # 正确组合：RTL 必须逆序、LTR 必须正序
        deltas = [lay[x] - correct_lay[x] for x in range(n)]
        nonzero = [(x + 1, d) for x, d in enumerate(deltas) if d != 0]

        legal = (c.rtl == c.reversed_layout)
        print(f"  -> 首空逻辑段 i={first_empty_idx}（物理位置：{edge}，槽位 {first_empty_slot}）")
        print(f"  -> 遍历序 == 逻辑序？ {'是' if legal else '否'}：{'合法组合' if legal else '排错组合（段序颠倒）'}")
        if nonzero:
            print(f"  -> 段序差值（实际索引-正确索引，按槽位）: 首槽 {deltas[0]:+d}，"
                  f"末槽 {deltas[-1]:+d}，最大绝对差值 {max(abs(d) for d in deltas)}（= N-1 = {n - 1}）")
        else:
            print("  -> 段序差值：0（与正确排列一致）")


if __name__ == "__main__":
    for n in (5, 10):
        analyze(n)
        print()
