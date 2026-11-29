# -*- coding: utf-8 -*-
"""
静态几何校验：解析生成 HTML 中的 SVG，用 PIL 字体度量估算 text 包围盒，
检查文本之间、文本与实测点之间的重叠（无浏览器环境下的布局兜底）。
运行：python3 -I analysis/check_layout.py
"""
import os
import re
import sys
import site

sys.path.append(site.getusersitepackages())  # PIL 在系统目录，matplotlib 不需要
from html.parser import HTMLParser

from PIL import ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
HTML = os.path.normpath(os.path.join(HERE, os.pardir, "artifacts", "spacing_band.html"))
FONT = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"

with open(HTML, encoding="utf-8") as f:
    doc = f.read()

svg = re.search(r"<svg.*?</svg>", doc, re.S).group(0)
font12 = ImageFont.truetype(FONT, 12)
font13 = ImageFont.truetype(FONT, 13)
font14 = ImageFont.truetype(FONT, 14)


def bbox_text(x, y, text, size, anchor_start=True):
    font = {12: font12, 13: font13, 14: font14}[size]
    l, t, r, b = font.getbbox(text)
    w, h = r - l, b - t
    return (x - (0 if anchor_start else w / 2), y - h, x + w, y + 4)


def overlap(a, b, pad=2):
    return not (a[2] + pad < b[0] or b[2] + pad < a[0] or
                a[3] + pad < b[1] or b[3] + pad < a[1])


class SVGParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.texts = []
        self.shapes = []

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag == "text":
            self._text_attrs = a
        elif tag in ("circle", "rect") and "hit" not in a.get("class", ""):
            cls = a.get("class", "")
            if cls in ("pt-in", "pt-oob", "break-pt"):
                cx = float(a.get("cx", 0))
                cy = float(a.get("cy", 0))
                rad = 9 if cls != "break-pt" else 8
                self.shapes.append((cls, (cx - rad, cy - rad, cx + rad, cy + rad)))

    def handle_data(self, data):
        if getattr(self, "_text_attrs", None) is not None and data.strip():
            a = self._text_attrs
            if "x" not in a or "y" not in a:  # 旋转轴标题走 transform，跳过包围盒检查
                self._text_attrs = None
                return
            size = 14 if "axis-title" in a.get("class", "") else (
                13 if "line-label" in a.get("class", "") or "dev-label" in a.get("class", "") else 12)
            x, y = float(a["x"]), float(a["y"])
            anchor_mid = a.get("text-anchor") == "middle"
            self.texts.append((data.strip()[:24],
                               bbox_text(x, y, data.strip(), size, not anchor_mid)))
            self._text_attrs = None


p = SVGParser()
p.feed(svg)

problems = []
for i, (n1, b1) in enumerate(p.texts):
    for n2, b2 in p.texts[i + 1:]:
        if overlap(b1, b2):
            problems.append(f"文本重叠: 「{n1}」 × 「{n2}」")
    for cls, sb in p.shapes:
        if overlap(b1, sb, pad=1):
            problems.append(f"文本压点: 「{n1}」 × {cls}")

print(f"文本 {len(p.texts)} 个，标记点 {len(p.shapes)} 个")
if problems:
    print("发现问题：")
    for q in problems:
        print(" -", q)
    sys.exit(1)
print("几何校验通过：无文本/标记重叠")
