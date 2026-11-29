"""实测角标数字字形宽度（PIL 真实渲染，像素级）。

只读取系统可信字体，不读取 artifacts 内的外部数据。
数字在常规 UI 字体中为等宽（tabular），脚本同时核验这一点。
"""
import json
import os

from PIL import Image, ImageDraw, ImageFont

FONTS = {
    "DejaVuSans-Bold": "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
    "FreeSansBold": "/usr/share/fonts/truetype/freefont/FreeSansBold.ttf",
}
SIZES = [10, 14]
OUT = os.path.join(os.path.dirname(__file__), "measure.json")


def pixel_measure(path, size):
    """返回每个数字的像素步进宽与墨迹宽。"""
    font = ImageFont.truetype(path, size)
    img = Image.new("L", (size * 8, size * 4), 0)
    d = ImageDraw.Draw(img)
    rows = {}
    for ch in "0123456789":
        bb = d.textbbox((0, 0), ch, font=font)
        rows[ch] = {
            "advance": round(d.textlength(ch, font=font), 3),
            "ink": bb[2] - bb[0],
        }
    return rows


def main():
    result = {}
    for name, path in FONTS.items():
        result[name] = {"pixel": {}}
        for s in SIZES:
            result[name]["pixel"][str(s)] = pixel_measure(path, s)
    with open(OUT, "w", encoding="utf-8") as fp:
        json.dump(result, fp, ensure_ascii=False, indent=2)

    for name, data in result.items():
        print(f"== {name} ==")
        for s in SIZES:
            pxs = [v["advance"] for v in data["pixel"][str(s)].values()]
            inks = [v["ink"] for v in data["pixel"][str(s)].values()]
            tabular = max(pxs) - min(pxs) < 0.01
            print(f"  字号 {s:2d}px: 步进宽={pxs[0]:.3f}px (等宽={tabular}) "
                  f"墨迹宽 {min(inks)}~{max(inks)}px")


if __name__ == "__main__":
    main()
