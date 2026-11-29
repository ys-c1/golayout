"""像素级实测：渲染 图标+角标，逐像素统计真实侵占面积。

输出：
1. 每个场景的 PNG（图标灰底 + 红色角标，重叠区可视觉核对）；
2. 像素统计的侵占面积/侵占比，与解析公式值对照。
几何与 model.py 完全一致：角标骑图标右上角，右缘、顶缘对齐。
"""
import json
import os

from PIL import Image, ImageDraw, ImageFont

FONT_PATH = "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"
W_DIGIT = {10: 6.953, 14: 9.734}
S = 32
SCALE = 8  # 超采样，渲染后缩回得到亚像素精度
OUT_DIR = os.path.join(os.path.dirname(__file__), "render")


def render_case(s, n, W=S, slot_anchor=False):
    """返回 (解析值dict, 像素实测dict, 图像)。slot_anchor=True 时角标锚定 32 槽位。"""
    w = W_DIGIT[s]
    p = 0.4 * s
    B = n * w + p
    H = s + p
    font = ImageFont.truetype(FONT_PATH, s * SCALE)

    Wp, Bp, Hp = int(round(W * SCALE)), B * SCALE, H * SCALE
    Sp = S * SCALE
    pad = Sp // 4
    canvas_w = max(Sp, int(Bp)) + pad * 2
    canvas_h = Sp + pad * 2
    img = Image.new("RGBA", (canvas_w, canvas_h), (255, 255, 255, 255))
    d = ImageDraw.Draw(img)
    # 独立遮罩：角标几何覆盖。两张——胶囊（实际）与矩形（解析公式口径）
    badge_mask = Image.new("L", (canvas_w, canvas_h), 0)
    rect_mask = Image.new("L", (canvas_w, canvas_h), 0)
    md = ImageDraw.Draw(badge_mask)
    rd = ImageDraw.Draw(rect_mask)

    # 图标盒（槽位锚定时图标宽 W，左对齐于槽位）
    icon = (pad, pad, pad + Wp, pad + Wp)
    d.rectangle(icon, fill=(180, 190, 205, 255), outline=(90, 100, 115, 255))

    # 角标盒：右缘对齐槽位右上角（槽位宽 S）
    if slot_anchor:
        bx1 = pad + Sp
    else:
        bx1 = pad + Wp
    bx0 = bx1 - Bp
    by0, by1 = pad, pad + Hp
    badge = (bx0, by0, bx1, by1)
    radius = Hp / 2
    d.rounded_rectangle(badge, radius=radius, fill=(220, 60, 50, 255))
    md.rounded_rectangle(badge, radius=radius, fill=255)
    rd.rectangle(badge, fill=255)

    # 数字居中
    text = "8" * n
    tb = d.textbbox((0, 0), text, font=font)
    tw, th = tb[2] - tb[0], tb[3] - tb[1]
    d.text((bx0 + (Bp - tw) / 2 - tb[0], by0 + (Hp - th) / 2 - tb[1]),
           text, font=font, fill=(255, 255, 255, 255))

    # 逐像素统计：图标盒 ∩ 遮罩（超采样分辨率），胶囊与矩形各测一次
    mp, rp = badge_mask.load(), rect_mask.load()
    capsule_samples = rect_samples = 0
    icon_samples = Wp * Wp
    for x in range(pad, pad + Wp):
        for y in range(pad, pad + Wp):
            if mp[x, y] > 0:
                capsule_samples += 1
            if rp[x, y] > 0:
                rect_samples += 1
    capsule_area = capsule_samples / (SCALE * SCALE)
    rect_area = rect_samples / (SCALE * SCALE)
    icon_area = icon_samples / (SCALE * SCALE)

    # 解析值
    a = max(0.0, W + B - S) if slot_anchor else min(B, W)
    h = min(H, W)
    ana_area = a * h
    ana = {"B": round(B, 2), "H": round(H, 2), "a": round(a, 2), "h": round(h, 2),
           "rw": round(a / W, 4), "ra": round(ana_area / (W * W), 4),
           "overlap_px": round(ana_area, 2)}
    measured = {"rect_overlap_px": round(rect_area, 2),
                "rect_ra": round(rect_area / icon_area, 4),
                "capsule_overlap_px": round(capsule_area, 2),
                "capsule_ra": round(capsule_area / icon_area, 4)}

    small = img.resize((canvas_w // SCALE, canvas_h // SCALE), Image.LANCZOS)
    tag = "slot" if slot_anchor else "ride"
    fname = f"s{s}_n{n}_{tag}_W{int(round(W))}.png"
    small.save(os.path.join(OUT_DIR, fname))
    return ana, measured, fname


def main():
    summary = []
    for s in (10, 14):
        for n in range(1, 4):
            ana, meas, fname = render_case(s, n)
            summary.append({"scene": fname, "analytic": ana, "measured": meas})
            print(f"{fname:28s} 解析 ra={ana['ra']:.3f} 重叠={ana['overlap_px']:7.2f}px² | "
                  f"矩形实测 ra={meas['rect_ra']:.3f} 重叠={meas['rect_overlap_px']:7.2f}px² | "
                  f"胶囊实测 ra={meas['capsule_ra']:.3f}")
    # 路径一收缩后的场景（槽位锚定 W=26.31 / W=24）
    for W in (26.31, 24.0):
        ana, meas, fname = render_case(10, 1, W=W, slot_anchor=True)
        summary.append({"scene": fname, "analytic": ana, "measured": meas})
        print(f"{fname:28s} 解析 ra={ana['ra']:.3f} 重叠={ana['overlap_px']:7.2f}px² | "
              f"矩形实测 ra={meas['rect_ra']:.3f} 重叠={meas['rect_overlap_px']:7.2f}px² | "
              f"胶囊实测 ra={meas['capsule_ra']:.3f}")
    with open(os.path.join(os.path.dirname(__file__), "render_check.json"), "w",
              encoding="utf-8") as fp:
        json.dump(summary, fp, ensure_ascii=False, indent=2)


if __name__ == "__main__":
    main()
