"""可用区 = 屏幕矩形 - 刘海矩形 - 四角圆角外区域 的几何分析与像素核对。

口径：
- 解析面积：连续几何闭式公式。
- 栅格面积：逐像素中心判定（与 internal/corner 的 PixelCount 同口径），
  像素中心在可用区内才计数；另给超采样(SS=4)的面积积分口径。
所有设备坐标取整数（风格指南：HUD 坐标一律取整）。
脚本只依赖标准库 + numpy + PIL，独立于仓库内任何代码运行：python3 -I。
"""
import json
import math
import os

import numpy as np
from PIL import Image, ImageDraw

OUT = os.path.dirname(os.path.abspath(__file__))
SHOTS = os.path.join(OUT, "shots")
NOTCH_H = 44          # 示例刘海高 px（题目给定）
RADII = (24, 32)      # 示例圆角半径 px（题目给定）
SS = 4                # 超采样倍数
K = 1.0 - math.pi / 4.0  # 单个角“方块减四分之一圆”的系数 ≈ 0.2146

# 主四机型：来自 internal/corner/dataset.go 的 SampleDevice（半径 24/32 正好对应）。
# W/H 为整数；notch_w 为假设的居中刘海宽（题目未给，取 160px，见报告敏感性分析）。
CORNER_DEVICES = [
    dict(name="M1 720x1280",  W=720,  H=1280, r=24, notch_w=160),
    dict(name="M2 1080x2400", W=1080, H=2400, r=32, notch_w=160),
    dict(name="M3 1440x3120", W=1440, H=3120, r=24, notch_w=160),
    dict(name="M4 2208x1840", W=2208, H=1840, r=32, notch_w=160),
]

# 交叉核对四机型：来自 internal/safearea/testdata/table{1..4}.json 的屏幕尺寸，
# 半径按机型序配 24/32/24/32（与 corner 集的两种半径一致）。
SAFE_DEVICES = [
    dict(name="T1 360x640",  W=360, H=640, r=24, notch_w=160),
    dict(name="T2 375x667",  W=375, H=667, r=32, notch_w=160),
    dict(name="T3 320x568",  W=320, H=568, r=24, notch_w=160),
    dict(name="T4 390x844",  W=390, H=844, r=32, notch_w=160),
]


def analytic(W, H, notch_w, notch_h, r):
    """返回各部分解析面积与占比。前提：刘海与四角不重叠（居中且足够宽）。"""
    screen = W * H
    notch = notch_w * notch_h
    corner = K * r * r          # 单个角
    gap = notch + 4.0 * corner  # 缺口总面积
    usable = screen - gap
    return dict(screen=screen, notch=notch, corner_one=corner,
                corner_all=4.0 * corner, gap=gap,
                usable=usable, ratio=usable / screen)


def _usable_mask(gg):
    """在超采样坐标网格上返回可用区布尔掩膜（True=可用）。"""
    W, H = gg["W"], gg["H"]
    r, nw, nh = gg["r"], gg["notch_w"], NOTCH_H
    x, y = gg["x"], gg["y"]
    in_screen = (x >= 0) & (x < W) & (y >= 0) & (y < H)
    # 刘海：顶部居中矩形
    nx0 = (W - nw) / 2.0
    in_notch = (x >= nx0) & (x < nx0 + nw) & (y >= 0) & (y < nh)
    # 圆角：四个角的 r x r 方块内，落在圆外的像素属于“圆角外”缺口
    in_corner_cut = np.zeros_like(in_screen)
    rc = r * r
    # 左上
    m = (x < r) & (y < r)
    in_corner_cut |= m & (((x - r) ** 2 + (y - r) ** 2) > rc)
    # 右上
    m = (x >= W - r) & (y < r)
    in_corner_cut |= m & (((x - (W - r)) ** 2 + (y - r) ** 2) > rc)
    # 左下
    m = (x < r) & (y >= H - r)
    in_corner_cut |= m & (((x - r) ** 2 + (y - (H - r)) ** 2) > rc)
    # 右下
    m = (x >= W - r) & (y >= H - r)
    in_corner_cut |= m & (((x - (W - r)) ** 2 + (y - (H - r)) ** 2) > rc)
    return in_screen & ~in_notch & ~in_corner_cut


def raster(W, H, r, nw, nh=NOTCH_H, ss=SS):
    """超采样栅格：返回 (缺口像素数折算面积, 可用面积, 占比)。"""
    xs = (np.arange(W * ss) + 0.5) / ss
    ys = (np.arange(H * ss) + 0.5) / ss
    x, y = np.meshgrid(xs, ys)
    gg = dict(W=W, H=H, r=r, notch_w=nw, x=x, y=y)
    usable = _usable_mask(gg)
    usable_area = usable.sum() / (ss * ss)
    screen = W * H
    return screen - usable_area, usable_area, usable_area / screen


def pixel_centers(W, H, r, nw, nh=NOTCH_H):
    """1px 整数网格，数像素中心落在可用区的个数（对应 corner.PixelCount 口径）。"""
    xs = np.arange(W) + 0.5
    ys = np.arange(H) + 0.5
    x, y = np.meshgrid(xs, ys)
    gg = dict(W=W, H=H, r=r, notch_w=nw, x=x, y=y)
    usable = _usable_mask(gg)
    return int(usable.sum())


def render_shot(dev, path, downscale=2):
    """合成一张“实拍”风格截图：屏幕黑底，缺口(刘海/圆角)高亮，可用区暗绿。"""
    W, H, r, nw = dev["W"], dev["H"], dev["r"], dev["notch_w"]
    scale = downscale
    w, h = W // scale, H // scale
    img = Image.new("RGB", (w, h), (18, 20, 24))            # 屏幕外/底
    d = ImageDraw.Draw(img)
    rs = r / scale
    # 圆角屏幕主体
    d.rounded_rectangle([0, 0, w - 1, h - 1], radius=rs, fill=(38, 46, 58))
    # 可用区（向内缩 r 的矩形轮廓示意，实际非矩形）用细网格点表达
    nx0 = (W - nw) / 2.0 / scale
    nws = nw / scale
    nhs = NOTCH_H / scale
    d.rectangle([nx0, 0, nx0 + nws - 1, nhs - 1], fill=(225, 84, 74))   # 刘海=红
    # 四角缺口用红色楔形强调
    for cx, cy in [(0, 0), (w, 0), (0, h), (w, h)]:
        d.ellipse([cx - rs, cy - rs, cx + rs, cy + rs], outline=(225, 84, 74), width=2)
    img.save(path)


def analyze(devices, label):
    rows = []
    for dev in devices:
        W, H, r, nw = dev["W"], dev["H"], dev["r"], dev["notch_w"]
        a = analytic(W, H, nw, NOTCH_H, r)
        gap_rast, usable_rast, ratio_rast = raster(W, H, r, nw)
        pc = pixel_centers(W, H, r, nw)
        # 反半径（同机型另一半径）用于“随半径变化”对照
        r_alt = 32 if r == 24 else 24
        a_alt = analytic(W, H, nw, NOTCH_H, r_alt)
        row = dict(dev=dev, analytic=a,
                   raster=dict(gap=gap_rast, usable=usable_rast, ratio=ratio_rast),
                   pixel_centers=pc,
                   ratio_delta_vs_alt=a_alt["ratio"] - a["ratio"],
                   r_alt=r_alt)
        rows.append(row)
        render_shot(dev, os.path.join(SHOTS, f"{label}_{dev['name'].split()[0]}.png"))
    return rows


def report(rows, label):
    print(f"\n================ {label} ================")
    print(f"常数 K=1-pi/4 = {K:.6f}（单角缺口 = K*r^2）；刘海高 h_n={NOTCH_H}")
    for row in rows:
        d = row["dev"]
        a = row["analytic"]
        rr = row["raster"]
        diff_ratio = (rr["ratio"] - a["ratio"]) * 100  # 百分点
        print(f"\n{d['name']}  W={d['W']} H={d['H']} r={d['r']} 刘海宽={d['notch_w']}")
        print(f"  屏幕面积        {a['screen']:>14.2f}")
        print(f"  刘海缺口        {a['notch']:>14.2f}  (= notch_w*h_n)")
        print(f"  单角缺口        {a['corner_one']:>14.4f}  (= K*r^2, r={d['r']})")
        print(f"  四角缺口        {a['corner_all']:>14.4f}")
        print(f"  缺口合计        {a['gap']:>14.2f}")
        print(f"  可用区(解析)    {a['usable']:>14.2f}  占比 {a['ratio']*100:.4f}%")
        print(f"  可用区(超采样)  {rr['usable']:>14.2f}  占比 {rr['ratio']*100:.4f}%  差 {diff_ratio:+.5f} 百分点")
        print(f"  像素中心计数    {row['pixel_centers']:>14d}  / {d['W']*d['H']}")
        print(f"  换 r={row['r_alt']} 占比 { (a['ratio']+row['ratio_delta_vs_alt'])*100:.4f}%  半径变化占比差 {row['ratio_delta_vs_alt']*100:+.5f} 百分点")
    # 跨机型：占比极差（最大-最小），判断是否超一成(10 个百分点)
    ratios = [r["analytic"]["ratio"] * 100 for r in rows]
    print(f"\n  组内占比: min={min(ratios):.4f}% max={max(ratios):.4f}% 极差={max(ratios)-min(ratios):.4f} 百分点 "
          f"-> {'超过一成' if max(ratios)-min(ratios) > 10 else '未超过一成(10pp)'}")
    return rows


if __name__ == "__main__":
    os.makedirs(SHOTS, exist_ok=True)
    c_rows = analyze(CORNER_DEVICES, "corner")
    s_rows = analyze(SAFE_DEVICES, "safe")
    report(c_rows, "主四机型 (corner.SampleDevice)")
    report(s_rows, "交叉四机型 (safearea 屏幕尺寸)")

    # 半径扫描：证明占比随 r 加速下降（二阶差为负）
    print("\n================ 半径扫描 (M1 720x1280, notch_w=160) ================")
    W, H, nw = 720, 1280, 160
    base = analytic(W, H, nw, NOTCH_H, 0)["ratio"]
    prev_d1 = None
    seq = []
    for r in range(0, 41, 4):
        a = analytic(W, H, nw, NOTCH_H, r)
        d1 = (a["ratio"] - base) if r == 0 else None
        seq.append((r, a["ratio"] * 100))
        print(f"  r={r:2d}  占比={a['ratio']*100:.5f}%  相对r=0损失={(base-a['ratio'])*100:.5f}pp  四角缺口/K = {4*r*r:.1f}")
    ratios_seq = [analytic(W, H, nw, NOTCH_H, r)["ratio"] for r in range(0, 41, 4)]
    d2 = np.diff(np.array(ratios_seq), n=2)
    print(f"  二阶差分(应全<0，表示加速下降): {np.round(d2*1e9, 4)}")

    # 敏感性：刘海宽取屏宽 45% 时的占比（M1）
    print("\n================ 刘海宽度敏感性 (M1) ================")
    for frac in (160 / 720, 0.45):
        nw2 = round(720 * frac)
        a24 = analytic(720, 1280, nw2, NOTCH_H, 24)
        a32 = analytic(720, 1280, nw2, NOTCH_H, 32)
        print(f"  notch_w={nw2} ({frac*100:.1f}% 屏宽): r24 占比 {a24['ratio']*100:.4f}% | r32 占比 {a32['ratio']*100:.4f}%")

    # 落盘汇总 JSON
    def dump(rows):
        out = []
        for row in rows:
            d = row["dev"]
            out.append(dict(name=d["name"], W=d["W"], H=d["H"], r=d["r"],
                            notch_w=d["notch_w"], notch_h=NOTCH_H,
                            analytic=row["analytic"], raster=row["raster"],
                            pixel_centers=row["pixel_centers"],
                            ratio_delta_vs_alt_pp=row["ratio_delta_vs_alt"] * 100))
        return out
    with open(os.path.join(OUT, "results.json"), "w") as f:
        json.dump(dict(K=K, notch_h=NOTCH_H, radii=list(RADII),
                       corner_devices=dump(c_rows), safe_devices=dump(s_rows)),
                  f, ensure_ascii=False, indent=2)
    print(f"\n结果已写入 {os.path.join(OUT, 'results.json')}，截图在 {SHOTS}/")
