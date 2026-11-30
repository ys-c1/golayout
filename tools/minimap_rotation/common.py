"""小地图旋转 —— 标记文字朝向与亚像素模糊分析的公共几何模块。

坐标约定
--------
N 为偶数，R = N/2。地图为 [-R, R) × [-R, R) 的 N×N 像素格，
标记位于像素中心，地图坐标 (u, v) 为整数，u, v ∈ {-R, …, R-1}，
地图中心取原点。屏幕坐标（相对中心）：

    x = u·cosθ − v·sinθ
    y = u·sinθ + v·cosθ

θ 为地图逆时针旋转角（弧度）。文字在地图坐标系中的自身朝向记为 α，
其屏幕朝向 φ = θ + α。要求文字水平即 φ = 0，故 α = −θ。
"""

from __future__ import annotations

import math
from dataclasses import dataclass

# dataviz 参考调色板（已通过 validate_palette 校验，light 模式）
BLUE = "#2a78d6"
ORANGE = "#eb6834"
AQUA = "#1baf7a"
YELLOW = "#eda100"
INK = "#0b0b0b"
INK2 = "#52514e"
MUTED = "#898781"
GRID = "#e1e0d9"
SURFACE = "#fcfcfb"
STATUS = {"good": "#0ca30c", "warn": "#fab219", "serious": "#ec835a", "critical": "#d03b3b"}

# 模糊分级（按标记锚点到最近整数像素格点的欧氏距离 δ，单位 px）
LEVELS = [
    ("L0", 0.25, "对齐，无可见模糊"),
    ("L1", 0.45, "轻度模糊"),
    ("L2", 0.60, "中度模糊（半像素级，笔画发虚）"),
    ("L3", math.sqrt(2.0) / 2.0 + 1e-12, "重度模糊，接近理论最坏值 √2/2 px"),
]
# 理论上任意点到最近整数格点的距离上限
MAX_RESIDUAL = math.sqrt(2.0) / 2.0


def blur_level(delta: float) -> str:
    for name, bound, _ in LEVELS:
        if delta <= bound + 1e-12:
            return name
    return "L3"


def frac_dist(t: float) -> float:
    """实数 t 到最近整数的距离，取值 [0, 0.5]。"""
    return abs(t - round(t))


def rotate_point(u: int, v: int, theta: float) -> tuple[float, float]:
    c, s = math.cos(theta), math.sin(theta)
    return u * c - v * s, u * s + v * c


def residual(u: int, v: int, theta: float) -> float:
    """标记锚点旋转后到最近整数像素位置的欧氏距离（px）。"""
    x, y = rotate_point(u, v, theta)
    return math.hypot(frac_dist(x), frac_dist(y))


def grid_points(n: int) -> list[tuple[int, int]]:
    r = n // 2
    return [(u, v) for u in range(-r, r) for v in range(-r, r)]


# N=160 示例地图上的 13 个固定标记：4 角点 + 4 边中点 + 5 内部点
MARKERS_160: list[tuple[str, int, int]] = [
    ("A", 79, 79),    # 右上 角点
    ("B", -79, 79),   # 左上 角点
    ("C", -79, -79),  # 左下 角点
    ("D", 79, -79),   # 右下 角点
    ("E", 79, 0),     # 右边缘中点
    ("F", -79, 0),    # 左边缘中点
    ("G", 0, 79),     # 上边缘中点
    ("H", 0, -79),    # 下边缘中点
    ("I", 40, 20),
    ("J", -30, 40),
    ("K", 0, 0),      # 地图中心
    ("L", 20, -50),
    ("M", -50, -20),
]

# 四组展示用旋转角（度）。G4 取 13 个固定标记在全周期扫描中的最坏角（9.1°）；
# 全网格最坏角 66.4°（δmax=0.7053）在报告中另行注明
GROUP_ANGLES_DEG = [0.0, 36.86989764584402, 15.0, 9.1]
GROUP_NAMES = ["G1", "G2", "G3", "G4"]


@dataclass
class MarkerStat:
    label: str
    u: int
    v: int
    x: float
    y: float
    delta: float
    level: str


def marker_stats(n: int, theta_deg: float,
                 markers: list[tuple[str, int, int]] | None = None) -> list[MarkerStat]:
    theta = math.radians(theta_deg)
    if markers is None:
        markers = [(f"p{i}", u, v) for i, (u, v) in enumerate(grid_points(n))]
    out: list[MarkerStat] = []
    for label, u, v in markers:
        x, y = rotate_point(u, v, theta)
        d = math.hypot(frac_dist(x), frac_dist(y))
        out.append(MarkerStat(label, u, v, x, y, d, blur_level(d)))
    return out
