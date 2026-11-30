#!/usr/bin/env python3
"""把四张 40px 渲染图拼成带标注的四联对照图。"""
import os

from PIL import Image, ImageDraw, ImageFont

HERE = os.path.dirname(__file__)
SHOTS = os.path.join(HERE, "..", "screenshots")
SCALE = 5
PAD = 18
LABEL_H = 46

LABELS = {
    1: "n=1  g=+3.97px  不重叠",
    2: "n=2  g=+2.30px  不重叠",
    3: "n=3  g=+0.17px  亚像素",
    4: "n=4  g=-2.12px  重叠59.5px",
}


def load_font(size: int):
    path = os.path.expanduser(
        "~/.local/share/fonts/NotoSansCJKsc-Regular.ttf")
    if os.path.exists(path):
        return ImageFont.truetype(path, size)
    return ImageFont.truetype(
        "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", size)


def main() -> None:
    font = load_font(17)
    tiles = []
    for n in (1, 2, 3, 4):
        tag = "overlap" if n == 4 else "clear"
        im = Image.open(os.path.join(SHOTS, f"n{n}_{tag}_40.png"))
        im = im.resize((40 * SCALE, 40 * SCALE), Image.NEAREST)
        label_w = ImageDraw.Draw(Image.new("RGB", (1, 1))).textbbox(
            (0, 0), LABELS[n], font=font)[2] + 12
        tile_w = max(im.width, label_w)
        tile = Image.new("RGB", (tile_w, im.height + LABEL_H), (255, 255, 255))
        d = ImageDraw.Draw(tile)
        d.text((6, 11), LABELS[n], fill=(20, 20, 20), font=font)
        tile.paste(im, ((tile_w - im.width) // 2, LABEL_H))
        tiles.append(tile)

    w = sum(t.width for t in tiles) + PAD * 5
    h = tiles[0].height + PAD * 2
    sheet = Image.new("RGB", (w, h), (230, 230, 230))
    x = PAD
    for t in tiles:
        sheet.paste(t, (x, PAD))
        x += t.width + PAD
    out = os.path.join(SHOTS, "contact_sheet.png")
    sheet.save(out)
    print("saved", out, sheet.size)


if __name__ == "__main__":
    main()
