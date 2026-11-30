# -*- coding: utf-8 -*-
"""冷却扇形遮罩的像素级"实测"模拟器。

模型（与分析文档一致）：
- 图标边长 S=40px，内切圆半径 r=20px，圆心为原点，y 轴向上。
- 遮罩是从正上方(12 点钟方向)起、顺时针扫过 θ 度的扇形；覆盖率 p=θ/360。
- 倒计时数字放在一个 h×w 的字形盒里，盒中心在圆心上方 d px（圆心距 d）。
- 可辨读解析判据：遮罩前沿（半径射线）尚未吞掉字形盒左下角，即整条基线
  还没被扫过。实测判据（像素真值）：高分辨率栅格化遮罩中盒左下角未被覆盖，
  可见像素占比作为连续量佐证。

运行：python3 -I cooldown_sim.py
"""
import math
import sys

import numpy as np
from PIL import Image, ImageDraw, ImageFont

S = 40                 # 图标边长 px
R = S / 2.0            # 内切圆半径
W = 8                  # 字形盒固定宽 px（h=10 与 h=14 两组共用）
FONT_PATH = "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"
ANGLES = [180, 210, 216, 225]   # 四组角度：50% / 58.3% / 60% / 62.5% 覆盖率
HEIGHTS = [10, 14]
GLYPH = "8"            # 笔画最多、对遮挡最敏感的数字


def sector_mask(theta_deg, n=400):
    """高分辨率栅格化扇形遮罩，返回 (n,n) 布尔数组，True=被遮罩。"""
    t = math.radians(theta_deg)
    xs = np.linspace(-R, R, n)
    ys = np.linspace(-R, R, n)
    X, Y = np.meshgrid(xs, ys)
    # 自正上方顺时针的极角：φ = 90° - atan2(y,x)，模 360°
    phi = np.mod(np.pi / 2 - np.arctan2(Y, X), 2 * np.pi)
    inside = X**2 + Y**2 <= R**2
    return inside & (phi <= t + 1e-12), inside, xs, ys


def mask_fraction(theta_deg):
    m, inside, _, _ = sector_mask(theta_deg, n=800)
    # 圆内被遮罩像素 / 圆内像素；连续模型下应等于 theta/360
    return m.sum() / inside.sum()


def render_glyph(h):
    """以目标字高 h 渲染数字，返回二值数组（1=字形像素）与字形盒几何。"""
    font = ImageFont.truetype(FONT_PATH, h + 4)          # 稍大再缩，保证 cap height≈h
    img = Image.new("L", (h * 3, h * 3), 0)
    d = ImageDraw.Draw(img)
    bbox = d.textbbox((0, 0), GLYPH, font=font)
    d.text((-bbox[0], -bbox[1]), GLYPH, font=font, fill=255)
    glyph = np.asarray(img)
    ys, xs = np.where(glyph > 0)
    cap = glyph[ys.min():ys.max() + 1, xs.min():xs.max() + 1] > 0
    ch, cw = cap.shape
    # 等比缩放进 h×W 盒（保持宽高比，优先满足字高 h）
    scale = min(h / ch, W / cw)
    th, tw = max(1, round(ch * scale)), max(1, round(cw * scale))
    pil = Image.fromarray((cap * 255).astype(np.uint8)).resize(
        (tw, th), Image.Resampling.LANCZOS)
    cap = np.asarray(pil) > 0
    box = np.zeros((h, W), dtype=bool)
    y0 = (h - th) // 2          # 垂直居中；宽度受限时字高略小于盒高
    x0 = (W - tw) // 2
    box[y0:y0 + th, x0:x0 + tw] = cap
    return box


def measure(theta_deg, h, d, n=1200):
    """在给定角度、字高、圆心距下做一次像素实测。"""
    m, inside, xs, ys = sector_mask(theta_deg, n=n)
    box = render_glyph(h)
    # 字形盒在连续坐标中的范围（盒中心 y=d，盒底 y=d-h/2）
    x_lo, x_hi = -W / 2.0, W / 2.0
    y_lo, y_hi = d - h / 2.0, d + h / 2.0
    ix = np.where((xs >= x_lo) & (xs <= x_hi))[0]
    iy = np.where((ys >= y_lo) & (ys <= y_hi))[0]
    # 把 h×W 字形盒最近邻映射到高分辨率遮罩网格
    sub = m[iy[0]:iy[-1] + 1, ix[0]:ix[-1] + 1]
    bh, bw = box.shape
    gi = np.linspace(0, sub.shape[0] - 1, bh).round().astype(int)
    gj = np.linspace(0, sub.shape[1] - 1, bw).round().astype(int)
    sub_ds = sub[np.ix_(gi, gj)]
    glyph_px = box
    visible = glyph_px & ~sub_ds
    total = int(glyph_px.sum())
    vis = int(visible.sum())
    # 按字形实际占据的行统计（缩窄后字形未必占满盒底行）
    occupied = np.where(glyph_px.any(axis=1))[0]
    b_row = occupied[0]                       # 字形最低笔画行 = 基线行
    base_g = glyph_px[b_row, :]
    base_v = visible[b_row, :]
    g_mid = occupied[len(occupied) // 2]      # 字形垂直中点
    low_rows = occupied[occupied <= g_mid]    # 下半截笔画行
    low_g = glyph_px[low_rows, :]
    low_v = visible[low_rows, :]
    return {
        "visible_frac": vis / total,
        "baseline_visible": (base_v.sum() / max(base_g.sum(), 1)),
        "lower_visible": (low_v.sum() / max(low_g.sum(), 1)),
        "corner_covered": bool(sub_ds[0, 0]),          # 盒左下角是否被吞
    }


def analytic_theta_max(h, d):
    """解析上界：盒左下角极角。d<h/2 跨轴区间；d>=h/2 整盒在轴上区间。"""
    a = W / 2.0
    if d < h / 2:
        return 180.0 + math.degrees(math.atan2(a, h / 2.0 - d))
    return 360.0 - math.degrees(math.atan2(a, d - h / 2.0))


def main():
    print("== 1. 覆盖率实测 vs 扇形理论 p=θ/360 ==")
    print(f"{'θ':>5} {'p理论':>8} {'p实测':>8}")
    for th in ANGLES:
        print(f"{th:>5} {th/360:>8.4f} {mask_fraction(th):>8.4f}")

    print("\n== 2. 解析上界 θmax（圆心距 d 的函数）==")
    for h in HEIGHTS:
        row = [f"h={h:>2}:"]
        for d in (0, 2, 4, h / 2 - 0.01, h / 2 + 0.01, 10, 13):
            row.append(f"d={d:>5}: {analytic_theta_max(h, d):.2f}°")
        print("  " + "  ".join(row))

    print("\n== 2b. 栅格二分实测临界角 vs 解析 θmax（d=0）==")
    for h in HEIGHTS:
        lo, hi = 180.0, 260.0
        for _ in range(40):
            mid = (lo + hi) / 2
            if measure(mid, h, 0.0, n=800)["corner_covered"]:
                hi = mid
            else:
                lo = mid
        print(f"  h={h:>2}: 解析={analytic_theta_max(h,0):7.3f}°  "
              f"栅格实测={(lo+hi)/2:7.3f}°  偏差={abs((lo+hi)/2-analytic_theta_max(h,0)):.3f}°")

    print("\n== 3. 四组角度 × 两种字高（d=0 居中）的判定核对 ==")
    header = (f"{'θ':>4} {'p':>5} {'h':>3} | {'可见像素':>8} {'基线可见':>8} "
              f"{'下半截可见':>10} {'角被吞':>6} | {'朴素60%':>7} {'解析判据':>8} {'像素实测':>8} | 核对")
    print(header)
    mismatches = []
    for th in ANGLES:
        for h in HEIGHTS:
            r = measure(th, h, 0.0)
            naive = (th / 360) < 0.60
            analytic = th < analytic_theta_max(h, 0.0)
            # 像素实测判据：遮罩前沿尚未吞掉字形盒角点（可见像素率作连续佐证）
            raster = not r["corner_covered"]
            verdict = "一致" if (naive == analytic == raster) else "★判错"
            print(f"{th:>4} {th/360:>5.3f} {h:>3} | {r['visible_frac']:>8.3f} "
                  f"{r['baseline_visible']:>8.3f} {r['lower_visible']:>10.3f} "
                  f"{str(r['corner_covered']):>6} | {str(naive):>7} {str(analytic):>8} "
                  f"{str(raster):>8} | {verdict}")
            if verdict != "一致":
                mismatches.append((th, h, r))

    print("\n== 4. 判错角度明细（覆盖率 / 字高 / 实测可见率）==")
    if not mismatches:
        print("  无")
    for th, h, r in mismatches:
        print(f"  θ={th}° 覆盖率 p={th/360:.4f}（{th/360*100:.1f}%）字高 h={h}px："
              f"像素可见率={r['visible_frac']:.3f}，基线可见={r['baseline_visible']:.3f}，"
              f"下半截可见={r['lower_visible']:.3f}，左下角被吞={r['corner_covered']}")

    print("\n== 5. 上移放宽上界 vs 边框碰撞（要求 θ=216° 仍可辨读）==")
    target = 216.0
    for h in HEIGHTS:
        # 解析：θmax(d) >= 216  →  d >= h/2 - (W/2)/tan(36°)
        need = max(0.0, h / 2 - (W / 2) / math.tan(math.radians(36)))
        d_border = R - 2 - h / 2          # 盒顶与边框留 2px 余量
        # d* 处射线恰好压在角点上，栅格离散会判为覆盖，复核时加 0.05px 安全余量
        ok_need = not measure(target, h, need + 0.05)["corner_covered"]
        ok_border = not measure(target, h, d_border)["corner_covered"]
        print(f"  h={h:>2}: 需要 d>={need:5.2f}px；边框允许 d<={d_border:5.2f}px；"
              f"搭配区间 d∈[{need:.2f}, {d_border:.2f}]")
        print(f"        θmax 由 {analytic_theta_max(h,0):.2f}° 放宽到 "
              f"{analytic_theta_max(h,d_border):.2f}°；"
              f"216° 栅格复核 下端点={'可辨读' if ok_need else '被吞'} / "
              f"上端点={'可辨读' if ok_border else '被吞'}")


if __name__ == "__main__":
    sys.exit(main())
