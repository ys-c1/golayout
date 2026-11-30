#!/usr/bin/env python3
"""读取 cmd/drift 输出的精确 JSON，为四组 (缩放比, 元素数) 渲染对照截图。

每张图三行量化轨迹（理想位置 / floor 向下截断 / round 四舍五入），
逐元素标出 {0,1} 偏差与累积漂移 D_k，漂移元素红色高亮。
脚本只读取通过命令行参数传入的 JSON，不 import 工作目录下的任何模块。
"""
import json
import sys

from PIL import Image, ImageDraw, ImageFont

FONT_CANDIDATES = [
    "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf",
    "/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
]

# 配色（中性色板）
INK = (33, 37, 41)
SUB = (108, 117, 125)
GRID = (222, 226, 230)
IDEAL = (73, 108, 165)      # 蓝：理想位置
FLOOR_C = (90, 138, 102)    # 绿：floor 轨迹
ROUND_C = (181, 96, 68)     # 砖红：round 轨迹
HIGHLIGHT = (252, 238, 233) # 漂移元素底色
HIGHLIGHT_INK = (176, 52, 26)
WHITE = (255, 255, 255)


def load_font(size):
    for path in FONT_CANDIDATES:
        try:
            return ImageFont.truetype(path, size)
        except OSError:
            continue
    return ImageFont.load_default()


def text_w(draw, s, font):
    return draw.textbbox((0, 0), s, font=font)[2]


def render(case, out_path):
    rows = case["rows"]
    n = case["n"]
    scale = case["scale_float"]
    f_title, f_head, f_cell, f_small = (
        load_font(22), load_font(15), load_font(14), load_font(12))

    # 布局参数
    label_w, cell_w, row_h = 150, 58, 34
    table_w = label_w + cell_w * n
    margin, head_h, title_h, foot_h = 20, 30, 64, 58
    h = title_h + head_h + row_h * 3 + foot_h + margin * 2
    w = table_w + margin * 2
    img = Image.new("RGB", (w, h), WHITE)
    d = ImageDraw.Draw(img)

    # 标题与摘要
    over = case["end_drift"] > 2
    title = f"缩放比 {scale}（{case['scale']}） × 元素数 {n}：末端累积漂移 D_{n} = {case['end_drift']} px"
    d.text((margin, margin), title, font=f_title, fill=INK)
    verdict = (f"偏差 > 2px：是（{case['end_drift']}px），逐元素偏差为 1 的元素共 {case['end_drift']} 个；"
               f"末元素单点偏差 = {rows[-1]['per_element']} px")
    if not over:
        verdict = f"偏差未超 2px；末端漂移 {case['end_drift']} px"
    d.text((margin, margin + 32), verdict, font=f_small, fill=HIGHLIGHT_INK if over else SUB)

    top = margin + title_h
    cols = ["元素 k", "理想位置 sk"] + [str(r["k"]) for r in rows]
    x0s = [margin + label_w + cell_w * i for i in range(n)]

    def cell_center(i):
        return x0s[i] + cell_w // 2

    def draw_grid_line(y):
        d.line([(margin, y), (margin + table_w, y)], fill=GRID)

    # 表头
    d.rectangle([margin, top, margin + table_w, top + head_h], fill=(245, 247, 249))
    d.text((margin + 8, top + 7), cols[0], font=f_head, fill=INK)
    for i, r in enumerate(rows):
        s = str(r["k"])
        d.text((cell_center(i) - text_w(d, s, f_head) // 2, top + 7), s, font=f_head, fill=SUB)
    draw_grid_line(top + head_h)

    def draw_track(label, key, color, y):
        d.text((margin + 8, y + 8), label, font=f_cell, fill=color)
        for i, r in enumerate(rows):
            x = cell_center(i)
            if key == "ideal":
                d.line([(x, y + 6), (x, y + row_h - 6)], fill=color, width=2)
                s = r["ideal_float"].rstrip("0").rstrip(".")
            else:
                s = str(r[key])
            if key != "ideal":
                d.text((x - text_w(d, s, f_cell) // 2, y + 8), s, font=f_cell, fill=INK)
        draw_grid_line(y + row_h)

    # 三行轨迹
    y1 = top + head_h
    draw_track("理想位置（未取整）", "ideal", IDEAL, y1)
    draw_track("floor 向下截断", "floor_pos", FLOOR_C, y1 + row_h)
    draw_track("round 四舍五入", "round_pos", ROUND_C, y1 + 2 * row_h)

    # 漂移元素整列高亮（覆盖在三条轨迹上的浅色底）
    for i, r in enumerate(rows):
        if r["per_element"] == 1:
            x = x0s[i]
            d.rectangle([x, y1, x + cell_w, y1 + 3 * row_h], fill=HIGHLIGHT)
            d.rectangle([x, y1, x + cell_w, y1 + 3 * row_h], outline=HIGHLIGHT_INK, width=1)
    # 高亮后重画文字，保证在底色之上
    for i, r in enumerate(rows):
        x = cell_center(i)
        if r["per_element"] == 1:
            for off, key in ((row_h, "floor_pos"), (2 * row_h, "round_pos")):
                s = str(r[key])
                d.text((x - text_w(d, s, f_cell) // 2, y1 + off + 8),
                       s, font=f_cell, fill=HIGHLIGHT_INK)

    # 底部两行：逐元素偏差与累积漂移
    yb = y1 + 3 * row_h + 6
    d.text((margin + 8, yb), "逐元素偏差 d_k ∈{0,1}", font=f_small, fill=SUB)
    d.text((margin + 8, yb + 20), "累积漂移 D_k=Σd_j", font=f_small, fill=SUB)
    for i, r in enumerate(rows):
        x = cell_center(i)
        dv = str(r["per_element"])
        d.text((x - text_w(d, dv, f_small) // 2, yb),
               dv, font=f_small, fill=HIGHLIGHT_INK if r["per_element"] else SUB)
        cv = str(r["cumulative"])
        d.text((x - text_w(d, cv, f_small) // 2, yb + 20),
               cv, font=f_small, fill=INK if r["cumulative"] else SUB)

    # 竖网格线
    for i in range(n + 1):
        x = margin + label_w + cell_w * i
        d.line([(x, top), (x, y1 + 3 * row_h)], fill=GRID)

    img.save(out_path)
    print(f"wrote {out_path} ({w}x{h})")


def main():
    if len(sys.argv) != 3:
        sys.exit("usage: render.py drift_report.json out_dir")
    report = json.load(open(sys.argv[1], encoding="utf-8"))
    for case in report["cases"]:
        name = f"case_s{case['scale_float']}_n{case['n']}.png"
        render(case, f"{sys.argv[2]}/{name}")


if __name__ == "__main__":
    main()
