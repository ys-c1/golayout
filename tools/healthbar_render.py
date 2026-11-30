#!/usr/bin/env python3
# 血条几何对照渲染：所有尺寸按分析文档的像素模型绘制（K=24, w0=8）。
# 运行：python3 -I tools/healthbar_render.py
# 产物：artifacts/healthbar_bars.png, artifacts/healthbar_mockup.png
import os

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib import font_manager, patches

FONT_PATH = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"
font_manager.fontManager.addfont(FONT_PATH)
CJK = font_manager.FontProperties(fname=FONT_PATH)
plt.rcParams["font.family"] = CJK.get_name()
plt.rcParams["axes.unicode_minus"] = False

# —— 与文档、Go 演示一致的参数 ——
K = 24          # 固定占位（图标+间距）
W0 = 8          # 单个数字宽
WS = [160, 180, 240, 300]
NS = list(range(4, 10))
ICON = 20       # 图标块宽，含在 K 内
S = 1.0         # 图 1 布局像素 -> 绘图单位
ROW_H = 150.0
PITCH_X = 345.0

# dataviz 参考调色板（dark surface #1a1a19）
BG = "#1a1a19"
PLANE = "#0d0d0d"
TRACK = "#2c2c2a"
RING = (1, 1, 1, 0.10)
INK = "#f0efec"
MUTED = "#898781"
FILL = "#0ca30c"     # status good
WARN = "#fab219"     # warning

SAMPLE = {4: "9876", 5: "98765", 6: "987654", 7: "1234567",
          8: "12345678", 9: "123456789"}


def T(n):
    return W0 * n


def B(W, n):
    return W - K - T(n)


def draw_component(ax, ox, oy, W, n, scale=S, fill_ratio=1.0,
                   text_override=None, wrapped=False, warn4=False, warn6=False):
    """在 (ox,oy) 处按真实像素比例画一个血条组件，返回条右缘 x。"""
    w = W * scale
    h = 28 * scale
    # 容器外框
    ax.add_patch(patches.Rectangle((ox, oy), w, h, fill=False,
                                   edgecolor=RING, linewidth=1.2, zorder=2))
    # 图标块（ICON 宽，垂直居中，剩 4px 间隙并入 K）
    ix = ox + 2
    ax.add_patch(patches.FancyBboxPatch(
        (ix, oy + 6 * scale), ICON * scale, h - 12 * scale,
        boxstyle="round,pad=0,rounding_size=3", facecolor=MUTED,
        edgecolor="none", zorder=3))
    ax.text(ix + ICON * scale / 2, oy + h / 2, "HP", color=BG,
            ha="center", va="center", fontsize=8, zorder=4)
    # 条轨道起点：ox + K
    tx = ox + K * scale
    bar_w = B(W, n) * scale if not wrapped else (W - K) * scale
    ax.add_patch(patches.Rectangle(
        (tx, oy + 8 * scale), bar_w, h - 16 * scale,
        facecolor=TRACK, edgecolor="none", zorder=3))
    ax.add_patch(patches.Rectangle(
        (tx, oy + 8 * scale), bar_w * fill_ratio, h - 16 * scale,
        facecolor=FILL, edgecolor="none", zorder=4))
    # 数值文本（宽度模型：数字/字母 8px，小数点 4px）
    label = text_override if text_override is not None else SAMPLE[n]
    t_w = sum(4 if c == "." else W0 for c in label)
    if wrapped:
        ax.text(ox + w - 2, oy - 6, label, color=INK, ha="right",
                va="top", fontsize=10, zorder=4)
    else:
        ax.text(ox + w - 3, oy + h / 2, label, color=INK, ha="right",
                va="center", fontsize=10, zorder=5)
    # 警示描边
    if warn4 or warn6:
        ax.add_patch(patches.Rectangle((ox - 2, oy - 2), w + 4, h + 4,
                                       fill=False, edgecolor=WARN,
                                       linewidth=1.6, zorder=6))
    return tx, bar_w, t_w


def figure_bars(out):
    fig, axes = plt.subplots(4, 1, figsize=(20.6, 9.6), dpi=110)
    fig.patch.set_facecolor(PLANE)
    for r, W in enumerate(WS):
        ax = axes[r]
        ax.set_facecolor(BG)
        ax.set_xlim(0, PITCH_X * 6 + 20)
        ax.set_ylim(-48, ROW_H + 18)
        ax.set_xticks([]); ax.set_yticks([])
        for sp in ax.spines.values():
            sp.set_visible(False)
        b4, b6 = B(W, 4), B(W, 6)
        ax.text(6, ROW_H - 6, f"容器 W={W}px（K={K}，每多一位条宽 −8px）",
                color=INK, fontsize=12, ha="left", va="top")
        for c, n in enumerate(NS):
            ox = 20 + c * PITCH_X
            oy = 30.0
            d4 = (b4 - B(W, n)) / b4
            d6 = (b6 - B(W, n)) / b6
            tx, bar_w, _ = draw_component(
                ax, ox, oy, W, n, warn4=d4 > 0.20, warn6=d6 > 0.20)
            # 4 位 / 6 位基线长度刻度（细线，便于肉眼比缩短）
            ax.plot([tx, tx + b4], [oy - 12, oy - 12], color=MUTED,
                    linewidth=0.8, zorder=2)
            ax.plot([tx, tx + b6], [oy - 18, oy - 18], color="#6250d6",
                    linewidth=0.8, zorder=2)
            title = f"{n}位  T={T(n)}px"
            ax.text(ox, oy + 40, title, color=INK, fontsize=10,
                    ha="left", va="bottom")
            pct = B(W, n) / W
            ax.text(ox, oy - 24, f"B={B(W, n)}px  占比 {pct:.1%}",
                    color=INK, fontsize=9.5, ha="left", va="top")
            tags = []
            if d4 > 0.20:
                tags.append(f"⚠ 较4位↓{d4:.1%}")
            if d6 > 0.20:
                tags.append(f"⚠ 较6位↓{d6:.1%}")
            if tags:
                ax.text(ox, oy - 38, "  ".join(tags),
                        color=WARN, fontsize=9.5, ha="left", va="top")
        if r == 0:
            ax.plot([], [], color=MUTED, linewidth=0.8, label="4 位基线条长")
            ax.plot([], [], color="#6250d6", linewidth=0.8, label="6 位基线条长")
            ax.legend(loc="upper right", prop=CJK, facecolor=BG,
                      edgecolor="none", labelcolor=INK, fontsize=9)
    fig.suptitle("满条几何对照：容器宽固定时，数值位数增长对填充条宽的挤压（黄框=缩短超 20%）",
                 color=INK, fontsize=14, y=0.985)
    fig.tight_layout(rect=(0, 0, 1, 0.96))
    fig.savefig(out, facecolor=fig.get_facecolor(), bbox_inches="tight")
    plt.close(fig)


def figure_mockup(out):
    W = 180
    scale = 2.2
    fig, ax = plt.subplots(figsize=(12.4, 11.2), dpi=110)
    fig.patch.set_facecolor(PLANE)
    ax.set_facecolor(BG)
    ax.set_xlim(0, 1000)
    ax.set_ylim(0, 800)
    ax.set_xticks([]); ax.set_yticks([])
    for sp in ax.spines.values():
        sp.set_visible(False)
    ratio = 0.8
    rows = [
        dict(title="① 6 位单行（基线）  T=48px  B=108px，填充 80% → 视觉填充宽 86.4px",
             n=6, oy=640, wrapped=False, text=None, warn=False),
        dict(title="② 7 位单行（玩家反馈形态）  T=56px  B=100px，同比例填充视觉宽 80px，短了 6.4px",
             n=7, oy=470, wrapped=False, text=None, warn=True),
        dict(title="③ 退路 A 换行  条行 T=0  B=156px，文本下移一行（代价：垂直余量 ≥ 一行文本高）",
             n=7, oy=300, wrapped=True, text=None, warn=False),
        dict(title="④ 退路 B 缩写 1.23M  T=36px  B=120px（代价：精度损失与本地化可读性）",
             n=7, oy=120, wrapped=False, text="1.23M", warn=False),
    ]
    ox = 60.0
    for row in rows:
        ax.text(ox, row["oy"] + 78, row["title"], color=INK, fontsize=11.5,
                ha="left", va="bottom")
        if row["wrapped"]:
            draw_component(ax, ox, row["oy"], W, row["n"], scale=scale,
                           fill_ratio=ratio, wrapped=True)
        else:
            draw_component(ax, ox, row["oy"], W, row["n"], scale=scale,
                           fill_ratio=ratio, text_override=row["text"])
        # 基线（6 位）填充宽参考虚线，放在组件下方，与下一行标题保持行距
        base_visual = B(W, 6) * scale * ratio
        tx = ox + K * scale
        ref_y = row["oy"] - 24
        ax.plot([tx, tx + base_visual], [ref_y, ref_y],
                color=WARN if row["warn"] else MUTED,
                linewidth=1.0, linestyle="--", zorder=2)
        ax.text(tx + base_visual + 8, ref_y,
                "基线填充宽 86.4px" + (" ← 当前仅 80px" if row["warn"] else ""),
                color=WARN if row["warn"] else MUTED, fontsize=9, va="center")
    fig.suptitle("W=180 容器实机样式示意（同填充比例 80%，差异全部来自条宽 B 的几何缩短）",
                 color=INK, fontsize=14, y=0.975)
    fig.tight_layout(rect=(0, 0, 1, 0.96))
    fig.savefig(out, facecolor=fig.get_facecolor(), bbox_inches="tight")
    plt.close(fig)


def main():
    here = os.path.dirname(os.path.abspath(__file__))
    out_dir = os.path.join(os.path.dirname(here), "artifacts")
    os.makedirs(out_dir, exist_ok=True)
    p1 = os.path.join(out_dir, "healthbar_bars.png")
    p2 = os.path.join(out_dir, "healthbar_mockup.png")
    figure_bars(p1)
    figure_mockup(p2)
    # 数值自检，与文档表格对齐
    assert B(180, 7) == 100 and T(7) == 56
    assert (B(160, 6) - B(160, 9)) / B(160, 6) > 0.20   # 27.3%
    assert (B(160, 4) - B(160, 7)) / B(160, 4) > 0.20   # 23.1%
    assert (B(180, 4) - B(180, 7)) / B(180, 4) > 0.19   # 19.4%，贴近两成
    print("wrote", p1)
    print("wrote", p2)


if __name__ == "__main__":
    main()
