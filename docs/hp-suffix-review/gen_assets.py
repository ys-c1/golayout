#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""血条数值后缀评审：生成四组数值区间截图、宽度步进图、期望宽度曲线、档数收益图。

模型约定（与 README.md 一致）：
- 每字符（数字、小数点、点、万）宽 9px
- 点档: v < 1e4      -> "{v}点"
- 万档: v >= 1e4     -> "{v/1e4:.p{f}f}万点"，基准方案 p=2
"""
import os
import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt
import numpy as np
from matplotlib import font_manager
from PIL import Image, ImageDraw, ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
IMG = os.path.join(HERE, "img")
os.makedirs(IMG, exist_ok=True)

FONT_PATH = os.path.expanduser("~/.local/share/fonts/NotoSansCJKsc-Regular.ttf")
font_manager.fontManager.addfont(FONT_PATH)
plt.rcParams["font.sans-serif"] = ["Noto Sans CJK SC"]
plt.rcParams["axes.unicode_minus"] = False

CW = 9          # 字宽 px
SCALE = 4       # 截图放大倍数
CELL = CW * SCALE
W_MAX = 63      # 布局最大宽 px


def fmt(v, p=2):
    if v < 10_000:
        return f"{v}点"
    return f"{v / 10_000:.{p}f}万点"


def width_of(s):
    return CW * len(s)


# ---------------------------------------------------------------- 截图绘制
F_CHAR = ImageFont.truetype(FONT_PATH, 30)
F_LAB = ImageFont.truetype(FONT_PATH, 22)
F_SMALL = ImageFont.truetype(FONT_PATH, 18)
F_TITLE = ImageFont.truetype(FONT_PATH, 26)

C_GRID = (180, 180, 180)
C_TXT = (30, 30, 30)
C_BAR_BG = (60, 46, 46)
C_BAR_FG = (76, 175, 80)
C_DIM = (90, 90, 90)
C_UP = (210, 60, 50)
C_OK = (40, 130, 60)


def draw_row(dr, y, v, p, bar_x, bar_w, row_h):
    """画一行：数值标签 + 血条 + 9px 字格文本 + 宽度标注。返回文本总宽(px, 逻辑值)。"""
    s = fmt(v, p)
    w = width_of(s)
    mid = y + row_h // 2
    dr.text((20, mid), f"v={v}", font=F_LAB, fill=C_TXT, anchor="lm")
    # 血条（宽 = W_MAX 逻辑像素）
    bar_h = 44
    dr.rounded_rectangle([bar_x, mid - bar_h // 2, bar_x + bar_w, mid + bar_h // 2],
                         radius=8, fill=C_BAR_BG, outline=(120, 120, 120), width=2)
    frac = min(v / 120_000, 1.0)
    if frac > 0:
        dr.rounded_rectangle([bar_x + 3, mid - bar_h // 2 + 3,
                              bar_x + 3 + (bar_w - 6) * frac, mid + bar_h // 2 - 3],
                             radius=6, fill=C_BAR_FG)
    # 文本字格，从血条左缘内缩 8px 开始
    tx = bar_x + 8
    for i, ch in enumerate(s):
        x0 = tx + i * CELL
        dr.rectangle([x0, mid - CELL // 2, x0 + CELL, mid + CELL // 2],
                     outline=C_GRID, width=1)
        dr.text((x0 + CELL / 2, mid), ch, font=F_CHAR, fill=(255, 255, 255), anchor="mm")
    # 宽度尺寸线
    dy = mid + CELL // 2 + 14
    x_end = tx + len(s) * CELL
    dr.line([tx, dy, x_end, dy], fill=C_DIM, width=2)
    dr.line([tx, dy - 5, tx, dy + 5], fill=C_DIM, width=2)
    dr.line([x_end, dy - 5, x_end, dy + 5], fill=C_DIM, width=2)
    over = w > W_MAX
    dr.text(((tx + x_end) / 2, dy + 16), f"{w}px" + ("  超宽!" if over else ""),
            font=F_SMALL, fill=C_UP if over else C_DIM, anchor="mm")
    return w


def range_image(fname, title, rows, note):
    """rows: [(v, p), ...]，相邻行之间画 Δ 标注。"""
    row_h = 130
    W = 1180
    H = 90 + row_h * len(rows) + 70
    img = Image.new("RGB", (W, H), (245, 245, 245))
    dr = ImageDraw.Draw(img)
    dr.text((20, 18), title, font=F_TITLE, fill=C_TXT)
    bar_x = 260
    bar_w = W_MAX * SCALE
    # W_MAX 参考线
    dr.line([bar_x + bar_w, 70, bar_x + bar_w, H - 60], fill=(200, 120, 120), width=2)
    dr.text((bar_x + bar_w + 8, 78), f"最大宽 {W_MAX}px", font=F_SMALL, fill=(200, 120, 120))
    widths = []
    for i, (v, p) in enumerate(rows):
        y = 70 + i * row_h
        widths.append(draw_row(dr, y, v, p, bar_x, bar_w, row_h))
        if i > 0:
            d = widths[i] - widths[i - 1]
            tier = abs(d) // CW
            mark = "（超一档!）" if tier > 1 else ""
            color = C_UP if d > 0 else (200, 130, 0)
            dr.text((W - 470, y + 8), f"Δ = {d:+d}px = {tier}档{mark}",
                    font=F_LAB, fill=color)
    dr.text((20, H - 44), note, font=F_SMALL, fill=(80, 80, 80))
    img.save(os.path.join(IMG, fname))
    print("saved", fname)


# 区间① 点档内 digit 边界
range_image(
    "range1.png",
    "区间① 点档 [1, 9999]：999 → 1000，进入 4 位数字",
    [(999, 2), (1000, 2)],
    "后缀「点」恒在，突增来自数字位数 +1：36px → 45px，+9px = 一档。10、100 处同理。",
)
# 区间② 点→万 跨界
range_image(
    "range2.png",
    "区间② 跨界 [9999, 10000]：后缀「万」首次出现",
    [(9999, 2), (10000, 2)],
    "「万点」2 字符后缀出现、数字 4 位塌缩为「1.00」：45px → 54px，+9px = 一档。",
)
# 区间③ 万档内
range_image(
    "range3.png",
    "区间③ 万档 [1万, 100万)：9.99万 → 10.00万",
    [(99900, 2), (100000, 2)],
    "万档内整数位 +1：54px → 63px，+9px = 一档。99.99万→100.00万（63→72px）同理，且 72px 超最大宽。",
)
# 区间④ 单次战斗事件跨两个阈值（超一档）
range_image(
    "range4.png",
    "区间④ 跨档事件：9999 → 100000（一次大额回血跨两个阈值）",
    [(9999, 2), (100000, 2)],
    "一次数值变化跨过 10^4 与 10^5 两个阈值：45px → 63px，+18px = 两档，突增超一档。",
)

# ---------------------------------------------------------------- 数据表（供 README 引用）
print("\n== 单边界跳变表（p=2） ==")
# 万档内边界取舍入翻转点之下的代表值（99999/1e4=9.9999 会舍入成 10.00，
# 可见跳变实际发生在 v=99950，见 README §6）
bounds = [(9, 10), (99, 100), (999, 1000), (9999, 10000),
          (99900, 100000), (999900, 1000000), (9999900, 10000000)]
for a, b in bounds:
    sa, sb = fmt(a), fmt(b)
    wa, wb = width_of(sa), width_of(sb)
    print(f"| {a}→{b} | {sa}({wa}px) | {sb}({wb}px) | {wb-wa:+d}px |")

print("\n== 超一档事件 ==")
events = [(9999, 10000, 0), (9999, 100000, 2), (999, 10000, 2), (9, 10000, 2)]
for a, b, p in events:
    sa, sb = fmt(a, p), fmt(b, p)
    wa, wb = width_of(sa), width_of(sb)
    print(f"| {a}→{b} (p={p}) | {sa} {wa}px | {sb} {wb}px | {wb-wa:+d}px = {abs(wb-wa)//CW}档 |")

# ---------------------------------------------------------------- 期望宽度
def make_mixture(thick):
    """返回采样函数。薄尾：60% 贴 8000-9999；厚尾：15% 在 1e5 以上。"""
    if thick:
        segs = [(0.20, 500, 8000), (0.55, 8000, 9999), (0.10, 1e4, 1e5),
                (0.08, 1e5, 1e6), (0.05, 1e6, 1e7), (0.02, 1e7, 1e8)]
    else:
        segs = [(0.25, 500, 8000), (0.60, 8000, 9999), (0.12, 1e4, 1e5),
                (0.03, 1e5, 1e6)]
    probs = np.array([s[0] for s in segs])
    probs /= probs.sum()
    rng = np.random.default_rng(42)
    n = 2_000_000
    idx = rng.choice(len(segs), size=n, p=probs)
    out = np.empty(n)
    for i, (_, lo, hi) in enumerate(segs):
        m = idx == i
        out[m] = rng.uniform(lo, hi, m.sum())
    return np.floor(out).astype(np.int64), segs


def w_chars(v, tiers):
    """tiers: [(T, p), ...] 按阈值升序；v<T0 为点档。返回字符数。"""
    v = np.asarray(v, dtype=np.float64)
    d = np.floor(np.log10(np.maximum(v, 1))).astype(np.int64) + 1
    w = d + 1  # 点档
    for T, p in tiers:
        m = v >= T
        dm = np.floor(np.log10(np.maximum(v[m] / 1e4, 1))).astype(np.int64) + 1
        ww = w.copy()
        ww[m] = dm + 1 + p + 2  # 整数位 + 小数点 + p 位小数 + 万点
        w = ww
    return w


def ewidth(v, tiers):
    return CW * w_chars(v, tiers).mean()


v_thin, segs_thin = make_mixture(False)
v_thick, segs_thick = make_mixture(True)

print("\n== 期望宽度（薄尾分布） ==")
for name, tiers in [("单阈值 T=1e4, p=2", [(1e4, 2)]),
                    ("单阈值 T=1e4, p=1", [(1e4, 1)]),
                    ("单阈值 T=1e4, p=0", [(1e4, 0)]),
                    ("两阈值 {(1e4,p2),(1e6,p1)}", [(1e4, 2), (1e6, 1)]),
                    ("三阈值 {(1e4,p2),(1e6,p1),(1e7,p0)}", [(1e4, 2), (1e6, 1), (1e7, 0)])]:
    w = CW * w_chars(v_thin, tiers)
    print(f"{name}: E[W]={w.mean():.2f}px  max={w.max()}px  P(W=45)={np.mean(w==45):.3f}")

print("\n== 边际收益 g_K = E*_K - E*_{K+1}（9px/字符） ==")
for label, v in [("薄尾", v_thin), ("厚尾", v_thick)]:
    base = ewidth(v, [(1e4, 2)])
    g2 = base - ewidth(v, [(1e4, 2), (1e6, 1)])
    g3 = ewidth(v, [(1e4, 2), (1e6, 1)]) - ewidth(v, [(1e4, 2), (1e6, 1), (1e7, 0)])
    tail6 = np.mean(v >= 1e6)
    tail7 = np.mean(v >= 1e7)
    print(f"{label}: E(1档)={base:.2f}  g2={g2:.3f}px (P≥1e6={tail6:.4f})  "
          f"g3={g3:.3f}px (P≥1e7={tail7:.4f})")

print("\n== E[W] 随阈值 T 变化（薄尾，p=1） ==")
for T in [1e4, 3e4, 1e5, 3e5, 1e6]:
    print(f"T={T:g}: E[W]={ewidth(v_thin, [(T, 1)]):.2f}px")

# ---------------------------------------------------------------- 图1：宽度步进
vs = np.unique(np.concatenate([
    np.arange(1, 10000, 1),
    np.logspace(4, 7, 4000).astype(np.int64),
]))
w2 = CW * w_chars(vs, [(1e4, 2)])
w1 = CW * w_chars(vs, [(1e4, 1)])
fig, ax = plt.subplots(figsize=(9, 4.6))
ax.step(vs, w2, where="post", color="#c23c32", lw=1.8, label="p=2（原方案）")
ax.step(vs, w1, where="post", color="#2a7abf", lw=1.4, ls="--", label="p=1")
ax.set_xscale("log")
ax.axhline(W_MAX, color="#999", ls=":", lw=1.2)
ax.text(1.2, W_MAX + 0.8, f"最大宽 {W_MAX}px", fontsize=9, color="#777")
for T in [10, 100, 1000, 1e4, 1e5, 1e6, 1e7]:
    ax.axvline(T, color="#ddd", lw=0.8, zorder=0)
ax.annotate("+9px 突增", xy=(1e4, 54), xytext=(30, 60),
            arrowprops=dict(arrowstyle="->", color="#c23c32"), color="#c23c32", fontsize=10)
ax.set_xlabel("血量 v（对数轴）")
ax.set_ylabel("文本宽 W (px)")
ax.set_title("宽度步进：每个 10^k 边界 +9px（p=2 时万档不省宽度，p=1 每处省 9px）")
ax.legend()
fig.tight_layout()
fig.savefig(os.path.join(IMG, "width_step.png"), dpi=140)
plt.close(fig)
print("saved width_step.png")

# ---------------------------------------------------------------- 图2：偏斜分布与贴边
fig, axes = plt.subplots(1, 2, figsize=(10, 4.2))
ax = axes[0]
ax.hist(v_thin, bins=np.logspace(2.5, 6.2, 60), color="#2a7abf", alpha=0.8)
ax.set_xscale("log")
ax.axvline(1e4, color="#c23c32", ls="--", lw=1.4)
ax.text(1.06e4, ax.get_ylim()[1] * 0.9, "阈值 T=10⁴", color="#c23c32", fontsize=10)
ax.set_title("数值分布（偏斜：60% 堆在 8000–9999）")
ax.set_xlabel("血量 v（对数轴）")
ax.set_ylabel("频次")
ax = axes[1]
w = CW * w_chars(v_thin, [(1e4, 2)])
vals, cnt = np.unique(w, return_counts=True)
ax.bar([str(x) for x in vals], cnt / cnt.sum(), color="#2a7abf")
for i, c in enumerate(cnt / cnt.sum()):
    ax.text(i, c + 0.01, f"{c:.1%}", ha="center", fontsize=10)
ax.set_title("单阈值 p=2 下的宽度分布：83% 贴 45px 档边")
ax.set_xlabel("文本宽 (px)")
ax.set_ylabel("占比")
fig.tight_layout()
fig.savefig(os.path.join(IMG, "skew_edge.png"), dpi=140)
plt.close(fig)
print("saved skew_edge.png")

# ---------------------------------------------------------------- 图3：E[W] 随阈值与精度
Ts = np.logspace(4, 6.5, 60)
fig, ax = plt.subplots(figsize=(8.6, 4.4))
for p, c in [(0, "#2a9d8f"), (1, "#2a7abf"), (2, "#c23c32")]:
    E = [ewidth(v_thin, [(T, p)]) for T in Ts]
    ax.plot(Ts, E, color=c, lw=1.8, label=f"p={p}")
ax.set_xscale("log")
ax.axvline(1e4, color="#999", ls=":", lw=1)
ax.text(1.04e4, ax.get_ylim()[0] + 0.2, "语义锚点 10⁴", fontsize=9, color="#777")
ax.set_xlabel("阈值 T（对数轴）")
ax.set_ylabel("期望文本宽 E[W] (px)")
ax.set_title("期望宽度对阈值单调：精度 p 才是杠杆，p=2 全程不省宽度")
ax.legend()
fig.tight_layout()
fig.savefig(os.path.join(IMG, "expected_width.png"), dpi=140)
plt.close(fig)
print("saved expected_width.png")

# ---------------------------------------------------------------- 图4：档数边际收益
fig, ax = plt.subplots(figsize=(8.2, 4.2))
labels = ["g2\n加(10^6, p1)档", "g3\n加(10^7, p0)档"]
thin_g, thick_g = [], []
for v, acc in [(v_thin, thin_g), (v_thick, thick_g)]:
    e1 = ewidth(v, [(1e4, 2)])
    e2 = ewidth(v, [(1e4, 2), (1e6, 1)])
    e3 = ewidth(v, [(1e4, 2), (1e6, 1), (1e7, 0)])
    acc.extend([e1 - e2, e2 - e3])
x = np.arange(2)
ax.bar(x - 0.18, thin_g, width=0.36, color="#2a7abf", label="薄尾（P≥10^6≈0）")
ax.bar(x + 0.18, thick_g, width=0.36, color="#c23c32", label="厚尾（P≥10^6=7%）")
ax.axhline(0.5, color="#555", ls="--", lw=1.2)
ax.text(1.32, 0.53, "突增成本预算 κ=0.5px", fontsize=9, color="#555")
for i, (a, b) in enumerate(zip(thin_g, thick_g)):
    ax.text(i - 0.18, a + 0.01, f"{a:.2f}", ha="center", fontsize=10)
    ax.text(i + 0.18, b + 0.01, f"{b:.2f}", ha="center", fontsize=10)
ax.set_xticks(x)
ax.set_xticklabels(labels)
ax.set_ylabel("边际期望宽度收益 (px)")
ax.set_title("收益递减与取舍边界：边际收益 > κ 才值得加一档")
ax.legend()
fig.tight_layout()
fig.savefig(os.path.join(IMG, "tiers.png"), dpi=140)
plt.close(fig)
print("saved tiers.png")
