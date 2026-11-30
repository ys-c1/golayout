"""基于 PIL 的极简绘图模块（matplotlib 替代），保证 python -I 下可运行。

提供折线图、散点标注、柱状图、图例与中文文本，坐标按给定绘图区映射。
"""

from __future__ import annotations

import math
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from PIL import Image, ImageDraw, ImageFont

from common import GRID, INK, INK2, MUTED, SURFACE

FONT_REG = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"


def font(size: int) -> ImageFont.FreeTypeFont:
    return ImageFont.truetype(FONT_REG, size)


class Canvas:
    def __init__(self, w: int, h: int, title: str = ""):
        self.img = Image.new("RGB", (w, h), SURFACE)
        self.d = ImageDraw.Draw(self.img)
        self.w, self.h = w, h
        self.f_title = font(20)
        self.f_axis = font(14)
        self.f_tick = font(12)
        self.f_small = font(11)
        if title:
            self.d.text((w // 2, 14), title, fill=INK, font=self.f_title, anchor="mt")

    def save(self, path: str) -> None:
        self.img.save(path)

    def text(self, xy: tuple[float, float], s: str, fill: str = INK,
             size: str = "axis", anchor: str = "la") -> None:
        f = {"title": self.f_title, "axis": self.f_axis,
             "tick": self.f_tick, "small": self.f_small}[size]
        self.d.text(xy, s, fill=fill, font=f, anchor=anchor)

    def line(self, p1, p2, fill: str, width: int = 1, dash: tuple[int, int] | None = None) -> None:
        if dash is None:
            self.d.line([p1, p2], fill=fill, width=width)
            return
        dx, dy = p2[0] - p1[0], p2[1] - p1[1]
        length = math.hypot(dx, dy)
        if length == 0:
            return
        ux, uy = dx / length, dy / length
        pos, on = 0.0, True
        while pos < length:
            seg = min(dash[0] if on else dash[1], length - pos)
            if on:
                a = (p1[0] + ux * pos, p1[1] + uy * pos)
                b = (p1[0] + ux * (pos + seg), p1[1] + uy * (pos + seg))
                self.d.line([a, b], fill=fill, width=width)
            pos += seg
            on = not on


class Plot:
    """带坐标轴映射的 2D 绘图区。"""

    def __init__(self, canvas: Canvas, box: tuple[int, int, int, int],
                 xlim: tuple[float, float], ylim: tuple[float, float]):
        self.c = canvas
        self.x0, self.y0, self.x1, self.y1 = box
        self.xmin, self.xmax = xlim
        self.ymin, self.ymax = ylim

    def px(self, x: float, y: float) -> tuple[float, float]:
        fx = (x - self.xmin) / (self.xmax - self.xmin)
        fy = 1 - (y - self.ymin) / (self.ymax - self.ymin)
        return (self.x0 + fx * (self.x1 - self.x0),
                self.y0 + fy * (self.y1 - self.y0))

    def frame(self, xticks: list[float], yticks: list[float],
              xlabel: str = "", ylabel: str = "", xfmt=None, yfmt=None) -> None:
        d = self.c.d
        for t in yticks:
            p = self.px(self.xmin, t)
            d.line([(self.x0, p[1]), (self.x1, p[1])], fill=GRID, width=1)
            d.text((self.x0 - 7, p[1]), (yfmt or (lambda v: f"{v:g}"))(t),
                   fill=INK2, font=self.c.f_tick, anchor="rm")
        for t in xticks:
            p = self.px(t, self.ymin)
            d.line([(p[0], self.y0), (p[0], self.y1)], fill=GRID, width=1)
            d.text((p[0], self.y1 + 6), (xfmt or (lambda v: f"{v:g}"))(t),
                   fill=INK2, font=self.c.f_tick, anchor="ma")
        d.rectangle([self.x0, self.y0, self.x1, self.y1], outline="#c3c2b7", width=1)
        if xlabel:
            d.text(((self.x0 + self.x1) // 2, self.y1 + 28), xlabel,
                   fill=INK, font=self.c.f_axis, anchor="ma")
        if ylabel:
            d.text((self.x0 - 46, (self.y0 + self.y1) // 2), ylabel,
                   fill=INK, font=self.c.f_axis, anchor="mm")

    def plot_line(self, xs, ys, color: str, width: int = 2) -> None:
        pts = [self.px(x, y) for x, y in zip(xs, ys)]
        self.c.d.line(pts, fill=color, width=width, joint="curve")

    def hline(self, y: float, color: str, width: int = 1,
              dash: tuple[int, int] | None = None) -> None:
        p1, p2 = self.px(self.xmin, y), self.px(self.xmax, y)
        self.c.line(p1, p2, color, width, dash)

    def vline(self, x: float, color: str, width: int = 1,
              dash: tuple[int, int] | None = None) -> None:
        p1, p2 = self.px(x, self.ymin), self.px(x, self.ymax)
        self.c.line(p1, p2, color, width, dash)

    def marker(self, x: float, y: float, color: str, r: int = 4) -> None:
        p = self.px(x, y)
        self.c.d.ellipse([p[0] - r, p[1] - r, p[0] + r, p[1] + r],
                         fill=color, outline=SURFACE, width=1)

    def annotate(self, x: float, y: float, text: str, dx: int = 8, dy: int = -6,
                 color: str = INK2, size: str = "small") -> None:
        p = self.px(x, y)
        self.c.text((p[0] + dx, p[1] + dy), text, fill=color, size=size)

    def arrow(self, x1, y1, x2, y2, color: str, width: int = 1) -> None:
        p1, p2 = self.px(x1, y1), self.px(x2, y2)
        self.c.d.line([p1, p2], fill=color, width=width)
        ang = math.atan2(p2[1] - p1[1], p2[0] - p1[0])
        for a in (ang + 2.6, ang - 2.6):
            self.c.d.line([p2, (p2[0] + 8 * math.cos(a), p2[1] + 8 * math.sin(a))],
                          fill=color, width=width)


def legend(draw: ImageDraw.ImageDraw, origin: tuple[int, int], items: list[tuple[str, str]],
           f: ImageFont.FreeTypeFont, row_h: int = 20, swatch: int = 14) -> None:
    x, y = origin
    for color, label in items:
        draw.rectangle([x, y, x + swatch, y + swatch], fill=color, outline=SURFACE)
        draw.text((x + swatch + 6, y + swatch // 2), label, fill=INK, font=f, anchor="lm")
        y += row_h
