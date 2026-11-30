# -*- coding: utf-8 -*-
"""
灰度准入：多语言技能图标一致性核对（灰箱模型 + 可复算审计）

模型约定（与实机观测对齐的灰箱假设）：
1. 每个技能 s 有全语言不变的标准图标号 icon(s)，此处取 1..20。
2. 每个语言 L 有一张本地化名称表，按“本地化名称”排序后供按名称取图标：
   行 = (local_name(s, L), icon(s))。
3. 三个界面（技能栏 bar / 快捷轮盘 wheel / 结算页 settle）各自在自己的
   名称表副本上做二分查找，重复名称（同义条目）占据相邻行：
     bar、settle 取命中段的首行（bisect_left）；
     wheel        取命中段的末行（bisect_right - 1）。
4. 文字标签直接取自技能自身记录，不经过名称表查找；图标才走名称表。
脚本只依赖标准库；用 `python3 -I icon_audit.py` 运行。
"""
from __future__ import annotations

import bisect
import csv
import os
from dataclasses import dataclass

# ---------------------------------------------------------------- 基础数据
# 20 个技能：标准图标号 = 技能编号 1..20；基准语言为简体中文，名称全互异
SKILLS = [
    (1, "奥术斩击"), (2, "魔力斩击"), (3, "冰霜新星"), (4, "冰封爆发"),
    (5, "雷霆一击"), (6, "雷光斩"), (7, "疾风突袭"), (8, "风暴突刺"),
    (9, "治愈光环"), (10, "回春光雾"), (11, "剧毒迷雾"), (12, "腐蚀毒雾"),
    (13, "龙啸斩"), (14, "龙吟铁壁"), (15, "暗影步伐"), (16, "影袭步"),
    (17, "强袭"), (18, "天罚"), (19, "坚壁"), (20, "铁卫"),
]
ICON = {sid: sid for sid, _ in SKILLS}
ZH_NAME = dict(SKILLS)

# 各切换语言中的“同义条目”：两个技能在该语言下被本地化到同一名称。
# 数据事实：每对技能的标准图标号均相邻（j = i + 1），且同一语言内对子互不重叠。
LANGS = {
    "en": {
        "label": "English",
        "pairs": [
            ((1, 2), "Arcane Slash"),
            ((3, 4), "Frost Nova"),
            ((9, 10), "Healing Aura"),
            ((15, 16), "Shadow Step"),
        ],
    },
    "ja": {
        "label": "日本語",
        "pairs": [
            ((5, 6), "雷光斬"),
            ((7, 8), "疾風突き"),
            ((11, 12), "ポイズンミスト"),
        ],
    },
    "ko": {
        "label": "한국어",
        "pairs": [
            ((2, 3), "화염 폭발"),
            ((5, 6), "뇌전 베기"),
            ((8, 9), "치유의 안개"),
            ((11, 12), "독 안개"),
            ((13, 14), "용의 포효"),
            ((15, 16), "그림자 걸음"),
        ],
    },
    "fr": {
        "label": "français",
        "pairs": [
            ((1, 2), "Lame arcanique"),
            ((3, 4), "Nova de givre"),
            ((5, 6), "Frappe foudroyante"),
            ((7, 8), "Assaut du vent"),
            ((9, 10), "Aura de soin"),
            ((11, 12), "Brume toxique"),
            ((13, 14), "Mugissement du dragon"),
            ((15, 16), "Pas de l'ombre"),
        ],
    },
}
SURFACES = ["bar", "wheel", "settle"]
SURFACE_CN = {"bar": "技能栏", "wheel": "快捷轮盘", "settle": "结算页"}

# 示例配置：语言数取 3 与 5，技能固定 20 个
CONFIGS = {
    "三语言配置": ["zh", "en", "ja"],
    "五语言配置": ["zh", "en", "ja", "ko", "fr"],
}


# ---------------------------------------------------------------- 名称表与查找
@dataclass(frozen=True)
class Row:
    name: str
    icon: int


def localized_names(lang: str) -> dict[int, str]:
    """返回 skill_id -> 本地化名称；未参与同义的技能给唯一占位名。"""
    if lang == "zh":
        return dict(SKILLS)
    spec = LANGS[lang]
    used: set[int] = set()
    names: dict[int, str] = {}
    for (a, b), shared in spec["pairs"]:
        names[a] = names[b] = shared
        used.update((a, b))
    n = 0
    for sid, _ in SKILLS:
        if sid not in used:
            n += 1
            names[sid] = f"{lang}-unique-{n:02d}"
    return names


def build_table(lang: str) -> list[Row]:
    names = localized_names(lang)
    return sorted((Row(names[s], ICON[s]) for s in names), key=lambda r: (r.name, r.icon))


def resolve(table: list[Row], surface: str, name: str) -> int:
    keys = [r.name for r in table]
    left = bisect.bisect_left(keys, name)
    if surface == "wheel":  # 命中段末行
        idx = bisect.bisect_right(keys, name) - 1
    else:                    # bar / settle：命中段首行
        idx = left
    return table[idx].icon


def synonym_clusters(table: list[Row]) -> list[list[Row]]:
    clusters: list[list[Row]] = []
    i = 0
    while i < len(table):
        j = i + 1
        while j < len(table) and table[j].name == table[i].name:
            j += 1
        if j - i >= 2:
            clusters.append(table[i:j])
        i = j
    return clusters


def is_adjacent(cluster: list[Row]) -> bool:
    icons = sorted(r.icon for r in cluster)
    return icons == list(range(icons[0], icons[0] + len(icons)))


# ---------------------------------------------------------------- 审计
def audit() -> tuple[list[dict], list[list[str]], list, list[int], list[int], int]:
    ledger: list[dict] = []
    checks: list[list[str]] = []

    # 不变量 0：基准语言无重复名称
    zh_tbl = build_table("zh")
    assert len({r.name for r in zh_tbl}) == len(zh_tbl), "基准语言存在同名条目"
    checks.append(["基准语言 zh 无同义条目", "PASS", "20 个名称全互异，不可能错图"])

    all_affected: set[int] = set()
    per_lang_summary = []

    for lang, spec in LANGS.items():
        table = build_table(lang)
        names = localized_names(lang)
        clusters = synonym_clusters(table)

        # 不变量 1：同义簇数量 = 声明对子数，簇大小均为 2
        assert len(clusters) == len(spec["pairs"])
        assert all(len(c) == 2 for c in clusters)
        # 不变量 2：名称表中同义条目确实相邻，且图标号连续（相邻图标号条件）
        assert all(is_adjacent(c) for c in clusters)

        p = len(clusters)
        affected = sorted(sid for c in clusters for sid in
                          (next(s for s in names if names[s] == c[0].name and ICON[s] == c[0].icon),
                           next(s for s in names if names[s] == c[0].name and ICON[s] == c[1].icon)))
        all_affected.update(affected)

        wrong_cells = 0
        per_surface_wrong = {sf: 0 for sf in SURFACES}
        for sid, _ in SKILLS:
            std = ICON[sid]
            for sf in SURFACES:
                shown = resolve(table, sf, names[sid])
                # 文字标签恒为技能自身记录中的名称，不经过名称表
                label_ok = names[sid] == localized_names(lang)[sid]
                assert label_ok
                if shown != std:
                    wrong_cells += 1
                    per_surface_wrong[sf] += 1
                    ledger.append({
                        "lang": lang, "surface": sf, "skill": sid,
                        "zh": ZH_NAME[sid], "local_name": names[sid],
                        "std_icon": std, "shown_icon": shown,
                        "delta": shown - std,
                    })
        # 结构恒等式：每对同义词产生恰好 3 个错图单元格
        assert wrong_cells == 3 * p
        # 偏差只可能是 ±1
        assert all(abs(row["delta"]) == 1 for row in ledger if row["lang"] == lang)
        per_lang_summary.append((lang, spec["label"], p, len(affected),
                                 per_surface_wrong, wrong_cells))
        checks.append([
            f"{lang} 邻接条件校验", "PASS",
            f"{p} 个同义簇全部图标号相邻；错图 {wrong_cells} 格，偏差均为 ±1",
        ])

    # 控制实验：构造一个图标号不相邻的同义对 (2,9)，证明它不产生“邻接错图”
    ctrl = [Row("ctrl-synonym", 2), Row("ctrl-synonym", 9),
            *[Row(f"ctrl-u{k:02d}", k) for k in (1, 3, 4, 5, 6, 7, 8, 10)]]
    ctrl.sort(key=lambda r: (r.name, r.icon))
    ccluster = synonym_clusters(ctrl)[0]
    delta_first = resolve(ctrl, "bar", "ctrl-synonym") - 9      # 技能 9 被解析到首行
    delta_last = resolve(ctrl, "wheel", "ctrl-synonym") - 2     # 技能 2 被解析到末行
    assert not is_adjacent(ccluster)
    assert (delta_first, delta_last) == (-7, +7)
    checks.append([
        "非相邻同义对控制实验", "PASS",
        "图标号 2/9 的同义对偏差为 -7/+7，被邻接判定排除；邻接是 ±1 错图的必要条件",
    ])

    # 全局汇总
    total_pairs = sum(len(s["pairs"]) for s in LANGS.values())
    assert len(ledger) == 3 * total_pairs
    never = [s for s, _ in SKILLS if s not in all_affected]
    return ledger, checks, per_lang_summary, sorted(all_affected), never, total_pairs  # type: ignore[return-value]


def main() -> None:
    out = os.path.join(os.path.dirname(os.path.abspath(__file__)), "out")
    os.makedirs(out, exist_ok=True)
    ledger, checks, per_lang, affected, never, total_pairs = audit()

    print("== 结构校验 ==")
    for name, ok, detail in checks:
        print(f"[{ok}] {name}: {detail}")

    print("\n== 各语言受影响集合与错图数（20 技能 × 3 界面 = 60 格/语言）==")
    print(f"{'语言':<4}{'同义词对p':>8}{'受影响技能|S|=2p':>16}"
          f"{'技能栏错':>10}{'轮盘错':>8}{'结算错':>8}{'错图合计':>10}")
    for lang, label, p, size, psf, total in per_lang:
        print(f"{lang:<4}{p:>8}{size:>16}{psf['bar']:>10}{psf['wheel']:>8}"
              f"{psf['settle']:>8}{total:>10}")
    print(f"合计  同义词对 {total_pairs}；受影响(语言,技能)条目 {2*total_pairs}；"
          f"错图单元格 {len(ledger)}；曾受影响技能 {len(affected)} 个 {affected}；"
          f"四语言均不受影响技能 {never}")

    print("\n== 示例配置 ==")
    for cfg, langs in CONFIGS.items():
        switchable = [l for l in langs if l != "zh"]
        groups = len(switchable)
        cells = groups * 3 * 20
        wrong = sum(total for lang, _, _, _, _, total in per_lang if lang in switchable)
        shots = groups * 3
        print(f"{cfg}: 语言 {langs}；截图组 {groups}（{switchable}），"
              f"截图 {shots} 张，核对单元格 {cells}，错图 {wrong} 格")

    csv_path = os.path.join(out, "wrong_icon_ledger.csv")
    with open(csv_path, "w", newline="", encoding="utf-8") as f:
        w = csv.DictWriter(f, fieldnames=["lang", "surface", "skill", "zh",
                                          "local_name", "std_icon", "shown_icon", "delta"])
        w.writeheader()
        w.writerows(ledger)
    print(f"\n逐格错图台账已写出: {csv_path}（{len(ledger)} 行）")

    # 名称全表（报告附录 A 的唯一生成源，避免手工填表与脚本不一致）
    all_names = {lang: localized_names(lang) for lang in ("en", "ja", "ko", "fr")}
    paired = {
        lang: {s for (a, b), _ in LANGS[lang]["pairs"] for s in (a, b)}
        for lang in all_names
    }
    md_path = os.path.join(out, "name_table.md")
    with open(md_path, "w", encoding="utf-8") as f:
        f.write("| 图标号 | 中文 | English | 日本語 | 한국어 | français |\n")
        f.write("|---|---|---|---|---|---|\n")
        for sid, zh in SKILLS:
            cells = []
            for lang in ("en", "ja", "ko", "fr"):
                v = all_names[lang][sid]
                cells.append(v + (" ★" if sid in paired[lang] else ""))
            f.write(f"| {sid} | {zh} | " + " | ".join(cells) + " |\n")
    print(f"名称全表已写出: {md_path}")


if __name__ == "__main__":
    main()
