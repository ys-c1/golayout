# 小地图边缘箭头偏差分析配图
# 模型: 箭头方位 alpha = 目标方位角 phi - 地图旋转角 theta + 补偿 c(theta)
# 补偿表: 旋转角 [0,90] 度分 N 档, 档内取中点补偿
import math
import matplotlib

matplotlib.use("Agg")
from matplotlib import font_manager, pyplot as plt
import numpy as np

font_manager.fontManager.addfont("/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf")
plt.rcParams["font.family"] = "Noto Sans CJK SC"
plt.rcParams["axes.unicode_minus"] = False

# 调色板(dataviz 参考调色板, 已通过 validate_palette.js 校验)
SURFACE = "#fcfcfb"
INK = "#0b0b0b"
INK2 = "#52514e"
MUTED = "#898781"
GRID = "#e1e0d9"
BLUE = "#2a78d6"    # series-1: 正确/误差曲线
RED = "#d03b3b"     # status-critical: 超限

# ---- 参数 ----
N = 4                    # 档数
W = 90.0 / N             # 档宽 = 22.5°
THETAS = [0, 15, 45, 60]  # 四组示例旋转角
TARGETS = [30, 120, 210, 300]  # 四个目标方位角
TOL = 10.0               # 偏角容限


def bin_mid(theta):
    k = min(int(theta // W), N - 1)
    return (k + 0.5) * W


def err(theta):
    return bin_mid(theta) - theta


print("旋转角θ   所在档              补偿中点   偏角e      |e|>10°")
for t in THETAS:
    k = min(int(t // W), N - 1)
    e = err(t)
    print(f"{t:>5}°   [{k*W:>4.1f}°,{(k+1)*W:>4.1f}°)   {bin_mid(t):>6.2f}°   {e:+.2f}°   {'超限' if abs(e) > TOL else '合格'}")

# ---- 图: 左=偏角锯齿曲线, 右=四目标箭头对比 ----
fig = plt.figure(figsize=(13.5, 6.2), facecolor=SURFACE)

# ===== Panel A: 偏角 e(θ) 锯齿 =====
ax = fig.add_subplot(1, 2, 1)
ax.set_facecolor(SURFACE)
ax.axhspan(-TOL, TOL, color="#f0efec", zorder=0)
ax.axhline(0, color="#c3c2b7", lw=1, zorder=1)
for b in (TOL, -TOL):
    ax.axhline(b, color=MUTED, lw=0.8, ls=":", zorder=1)
ax.text(89, TOL + 0.7, "+10° 容限", ha="right", fontsize=9, color=INK2)
ax.text(89, -TOL - 2.2, "−10° 容限", ha="right", fontsize=9, color=INK2)

for k in range(N):
    x0, x1 = k * W, (k + 1) * W
    ax.plot([x0, x1], [W / 2, -W / 2], color=BLUE, lw=2, solid_capstyle="round", zorder=3)
    if k > 0:  # 跨档跳变
        ax.plot([x0, x0], [-W / 2, W / 2], color=BLUE, lw=1.2, ls=(0, (3, 2)), zorder=2)

# 标注跳变量
ax.annotate("", xy=(22.5, W / 2), xytext=(22.5, -W / 2),
            arrowprops=dict(arrowstyle="<->", color=INK2, lw=1.2))
ax.text(24.2, 0, f"跨档跳变 = 档宽 {W:.1f}°\n(与目标方位无关)", fontsize=9.5, color=INK2, va="center")

# 四组旋转角采样点
label_off = {0: (1.5, 1.2), 15: (1.5, -3.4), 45: (1.5, 1.2), 60: (1.5, -3.4)}
for t in THETAS:
    e = err(t)
    over = abs(e) > TOL
    c = RED if over else BLUE
    ax.scatter([t], [e], s=64, color=c, zorder=5,
               marker="^" if over else "o", edgecolor="white", linewidth=1.2)
    dx, dy = label_off[t]
    ax.text(t + dx, e + dy, f"θ={t}°\n偏角 {e:+.2f}°" + ("  超限!" if over else ""),
            fontsize=9.5, color=INK, va="center")

ax.set_xlim(-2, 92)
ax.set_ylim(-16, 16)
ax.set_xticks(range(0, 91, 15))
ax.set_xlabel("地图旋转角 θ（°）", fontsize=11, color=INK2)
ax.set_ylabel("箭头偏角 e = 补偿中点 − θ（°）", fontsize=11, color=INK2)
ax.set_title("A. 分档中点补偿的偏角锯齿（N=4 档，档宽 22.5°）", fontsize=12, color=INK, pad=10)
ax.grid(color=GRID, lw=0.7)
ax.set_axisbelow(True)
for s in ("top", "right"):
    ax.spines[s].set_visible(False)
for s in ("left", "bottom"):
    ax.spines[s].set_color("#c3c2b7")
ax.tick_params(colors=MUTED)

from matplotlib.lines import Line2D
legend_a = [
    Line2D([0], [0], color=BLUE, lw=2, label="偏角曲线 e(θ)"),
    Line2D([0], [0], marker="^", color="none", markerfacecolor=RED, markeredgecolor="white",
           markersize=9, label="偏角超限（|e|>10°）"),
    Line2D([0], [0], marker="o", color="none", markerfacecolor=BLUE, markeredgecolor="white",
           markersize=9, label="偏角合格"),
]
ax.legend(handles=legend_a, loc="lower left", fontsize=9, frameon=False)

# ===== Panel B: θ=45° 时四个目标的箭头对比(极坐标) =====
axp = fig.add_subplot(1, 2, 2, projection="polar")
axp.set_facecolor(SURFACE)
axp.set_theta_zero_location("N")
axp.set_theta_direction(-1)
ROT = 45.0
E = err(ROT)  # +11.25°
for phi in TARGETS:
    a_ok = math.radians((phi - ROT) % 360)
    a_bad = math.radians((phi - ROT + E) % 360)
    axp.annotate("", xy=(a_ok, 1.0), xytext=(0, 0),
                 arrowprops=dict(arrowstyle="-|>", color=BLUE, lw=2, mutation_scale=16))
    axp.annotate("", xy=(a_bad, 1.0), xytext=(0, 0),
                 arrowprops=dict(arrowstyle="-|>", color=RED, lw=1.6, ls="--", mutation_scale=13))
    axp.text(a_ok, 1.17, f"φ={phi}°", ha="center", va="center", fontsize=9.5, color=INK2)
axp.set_rticks([])
axp.set_rlim(0, 1.32)
axp.grid(color=GRID, lw=0.7)
axp.tick_params(colors=MUTED)
axp.set_title(f"B. θ=45° 时四个目标的屏幕箭头\n所有目标同偏 {E:+.2f}°（偏角与目标无关）",
              fontsize=12, color=INK, pad=18)
legend_b = [
    Line2D([0], [0], color=BLUE, lw=2, label="正确方位 α=φ−θ"),
    Line2D([0], [0], color=RED, lw=1.6, ls="--", label=f"补偿后方位 α=φ−θ{E:+.2f}°"),
]
axp.legend(handles=legend_b, loc="lower center", bbox_to_anchor=(0.5, -0.28),
           fontsize=9, frameon=False, ncol=1)

fig.suptitle("小地图边缘箭头指向错误（二级）——分档补偿偏差分析截图",
             fontsize=13.5, color=INK, y=0.985)
fig.tight_layout(rect=(0, 0.02, 1, 0.95))
out = "/home/ys/feedback/uidreczz28fwqIFq1N4/analysis/minimap_arrow.png"
fig.savefig(out, dpi=150, facecolor=SURFACE)
print("saved:", out)
