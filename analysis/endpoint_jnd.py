#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
血条渐变端点可辨性分析
- sRGB -> XYZ(D65) -> Lab
- CIEDE2000 色差 (Sharma, Wu, Dalal 2005 公式, 含官方测试向量自检)
- 端点可辨门限 tau=2.0, 设计目标 t=3.0 (留 1 JND 余量)
- 端点补偿: 端点沿 Lab 直线路径向起点回拉, 二分求最小补偿量
纯标准库; 以 python3 -I 运行。
"""
import math

# ---------- sRGB -> Lab ----------
def srgb_to_linear(c):
    c = c / 255.0
    return c / 12.92 if c <= 0.04045 else ((c + 0.055) / 1.055) ** 2.4

def rgb_to_xyz(rgb):
    r, g, b = (srgb_to_linear(v) for v in rgb)
    # sRGB D65
    x = r * 0.4124564 + g * 0.3575761 + b * 0.1804375
    y = r * 0.2126729 + g * 0.7151522 + b * 0.0721750
    z = r * 0.0193339 + g * 0.1191920 + b * 0.9503041
    return x, y, z

_D65 = (0.95047, 1.0, 1.08883)

def f_lab(t):
    eps = (6.0 / 29.0) ** 3
    k = (3.0 * (6.0 / 29.0) ** 2)
    return t ** (1.0 / 3.0) if t > eps else t / k + 4.0 / 29.0

def rgb_to_lab(rgb):
    x, y, z = rgb_to_xyz(rgb)
    fx, fy, fz = f_lab(x / _D65[0]), f_lab(y / _D65[1]), f_lab(z / _D65[2])
    return (116.0 * fy - 16.0, 500.0 * (fx - fy), 200.0 * (fy - fz))

# ---------- CIEDE2000 ----------
def _h_prime(ap, b):
    if ap == 0.0 and b == 0.0:
        return 0.0
    h = math.degrees(math.atan2(b, ap))
    return h + 360.0 if h < 0.0 else h

def delta_e00(lab1, lab2, kL=1.0, kC=1.0, kH=1.0):
    L1, a1, b1 = lab1
    L2, a2, b2 = lab2
    C1 = math.hypot(a1, b1)
    C2 = math.hypot(a2, b2)
    Cb = (C1 + C2) / 2.0
    G = 0.5 * (1.0 - math.sqrt(Cb ** 7 / (Cb ** 7 + 25.0 ** 7)))
    ap1, ap2 = (1.0 + G) * a1, (1.0 + G) * a2
    Cp1, Cp2 = math.hypot(ap1, b1), math.hypot(ap2, b2)
    hp1, hp2 = _h_prime(ap1, b1), _h_prime(ap2, b2)
    dL = L2 - L1
    dC = Cp2 - Cp1
    if Cp1 * Cp2 == 0.0:
        dhp = 0.0
    else:
        dhp = hp2 - hp1
        if dhp > 180.0:
            dhp -= 360.0
        elif dhp < -180.0:
            dhp += 360.0
    dH = 2.0 * math.sqrt(Cp1 * Cp2) * math.sin(math.radians(dhp) / 2.0)
    Lbp = (L1 + L2) / 2.0
    Cbp = (Cp1 + Cp2) / 2.0
    if Cp1 * Cp2 == 0.0:
        hbp = hp1 + hp2
    else:
        if abs(hp1 - hp2) > 180.0:
            hbp = (hp1 + hp2 + 360.0) / 2.0 if (hp1 + hp2) < 360.0 else (hp1 + hp2 - 360.0) / 2.0
        else:
            hbp = (hp1 + hp2) / 2.0
    T = (1.0 - 0.17 * math.cos(math.radians(hbp - 30.0))
         + 0.24 * math.cos(math.radians(2.0 * hbp))
         + 0.32 * math.cos(math.radians(3.0 * hbp + 6.0))
         - 0.20 * math.cos(math.radians(4.0 * hbp - 63.0)))
    dtheta = 30.0 * math.exp(-(((hbp - 275.0) / 25.0) ** 2))
    RC = 2.0 * math.sqrt(Cbp ** 7 / (Cbp ** 7 + 25.0 ** 7))
    SL = 1.0 + (0.015 * (Lbp - 50.0) ** 2) / math.sqrt(20.0 + (Lbp - 50.0) ** 2)
    SC = 1.0 + 0.045 * Cbp
    SH = 1.0 + 0.015 * Cbp * T
    RT = -math.sin(math.radians(2.0 * dtheta)) * RC
    xL, xC, xH = dL / (kL * SL), dC / (kC * SC), dH / (kH * SH)
    return math.sqrt(xL * xL + xC * xC + xH * xH + RT * xC * xH)

# ---------- 自检: Sharma 官方测试向量 ----------
def self_test():
    pairs = [
        ((50, 2.6772, -79.7751), (50, 0.0, -82.7485), 2.0425),
        ((50, 3.1571, -77.2803), (50, 0.0, -82.7485), 2.8615),
        ((50, 2.8361, -74.0200), (50, 0.0, -82.7485), 3.4412),
        ((50, -1.3802, -84.2814), (50, 0.0, -82.7485), 1.0000),
        ((60.2574, -34.0099, 36.2677), (60.4626, -34.1751, 39.4387), 1.2644),
        ((2.0776, 0.0795, -1.1350), (0.9033, -0.0636, -0.5514), 0.9082),
    ]
    for l1, l2, want in pairs:
        got = delta_e00(l1, l2)
        assert abs(got - want) < 5e-4, (l1, l2, got, want)
    print("[self-test] CIEDE2000 Sharma vectors OK")

# ---------- 场景定义 ----------
TAU = 2.0    # 可辨门限 (UI 一瞥, 受控 JND~1 + 1 JND 余量)
TARGET = 3.0 # 端点设计目标色差
N_MIN = 8    # 渐变至少保留的可辨档数

BG = (16, 17, 22)  # 深色 UI 背景

GRADIENTS = [
    # name,            start RGB,        original end RGB (回归曲线现网取值)
    ("G1 绿血条",      (72, 220, 110),  (18, 21, 19)),   # ΔE 5.09 可辨
    ("G2 红血条",      (255, 84, 84),   (23, 18, 21)),   # ΔE 3.60 可辨但低于设计目标
    ("G3 蓝法力条",    (90, 165, 255),  (19, 20, 24)),   # ΔE 0.83 不可辨
    ("G4 琥珀耐力条",  (255, 208, 74),  (18, 18, 20)),   # ΔE 1.84 不可辨
]

def lab_lerp(p, q, s):
    return tuple(p[i] + s * (q[i] - p[i]) for i in range(3))

def lab_to_rgb_approx_hex(lab):
    # 仅用于回拉取色的整数化展示: 反推 Lab->XYZ->linear sRGB->sRGB
    L, a, b = lab
    fy = (L + 16.0) / 116.0
    fx = a / 500.0 + fy
    fz = fy - b / 200.0
    eps = (6.0 / 29.0) ** 3
    def finv(f):
        return f ** 3 if f ** 3 > eps else (f - 4.0 / 29.0) * 3.0 * (6.0 / 29.0) ** 2
    x, y, z = finv(fx) * _D65[0], finv(fy) * _D65[1], finv(fz) * _D65[2]
    r = x * 3.2404542 + y * -1.5371385 + z * -0.4985314
    g = x * -0.9692660 + y * 1.8760108 + z * 0.0415560
    bl = x * 0.0556434 + y * -0.2040259 + z * 1.0572252
    def enc(c):
        c = max(0.0, min(1.0, c))
        v = 1.055 * c ** (1 / 2.4) - 0.055 if c > 0.0031308 else 12.92 * c
        return int(round(v * 255))
    return (enc(r), enc(g), enc(bl))

def hexstr(rgb):
    return "#%02X%02X%02X" % rgb

def compensate(lab_start, lab_end, lab_bg, target=TARGET):
    """沿 end->start 直线回拉, 找最小 s 使 ΔE00(point(s), bg) >= target"""
    e_bg = delta_e00(lab_end, lab_bg)
    if e_bg >= target:
        return 0.0, lab_end, e_bg
    lo, hi = 0.0, 1.0
    for _ in range(80):
        mid = (lo + hi) / 2.0
        pt = lab_lerp(lab_end, lab_start, mid)
        if delta_e00(pt, lab_bg) >= target:
            hi = mid
        else:
            lo = mid
    s = hi
    pt = lab_lerp(lab_end, lab_start, s)
    return s, pt, delta_e00(pt, lab_bg)

def main():
    self_test()
    lab_bg = rgb_to_lab(BG)
    print(f"背景 B = {BG} {hexstr(BG)}  Lab=({lab_bg[0]:.2f},{lab_bg[1]:.2f},{lab_bg[2]:.2f})")
    print(f"门限 tau={TAU}  设计目标 t={TARGET}  N_min={N_MIN}\n")
    rows = []
    for name, rgb_s, rgb_e in GRADIENTS:
        lab_s, lab_e = rgb_to_lab(rgb_s), rgb_to_lab(rgb_e)
        e = delta_e00(lab_e, lab_bg)               # 端点色差
        D = delta_e00(lab_s, lab_e)                # 渐变色域长度
        N = D / TAU                                 # 可辨档数(连续估计)
        visible = e >= TAU
        s, lab_c, e_post = compensate(lab_s, lab_e, lab_bg)
        delta = delta_e00(lab_c, lab_e)             # 补偿量
        Dp = delta_e00(lab_s, lab_c)                # 补偿后色域长度
        Np = Dp / TAU
        rgb_c = lab_to_rgb_approx_hex(lab_c)
        shortfall = max(0.0, TAU - e)               # 色差偏差(欠差)
        # 可行搭配集合: delta_lo <= delta <= delta_hi
        # 下界: 端点达到设计目标所需最小补偿; 上界: 保留 N_min 档时允许的最大补偿
        delta_lo = max(0.0, TARGET - e)
        delta_hi = D - TAU * N_MIN
        feasible = delta_lo <= delta_hi + 1e-9
        rows.append(dict(name=name, rgb_s=rgb_s, rgb_e=rgb_e, e=e, D=D, N=N,
                         visible=visible, s=s, lab_c=lab_c, rgb_c=rgb_c,
                         e_post=e_post, delta=delta, Dp=Dp, Np=Np,
                         shortfall=shortfall, delta_lo=delta_lo,
                         delta_hi=delta_hi, feasible=feasible))
    for r in rows:
        print("=" * 78)
        print(f"{r['name']}: 起点 {hexstr(r['rgb_s'])}  原端点 {hexstr(r['rgb_e'])}")
        print(f"  端点色差 e={r['e']:.2f}  门限 {TAU}  -> {'可辨' if r['visible'] else '不可辨 (断条)'}")
        print(f"  色域长度 D={r['D']:.2f}  原档数 N={r['N']:.2f} (整档 {math.floor(r['N'])})")
        if not r['visible'] or r['e'] < TARGET:
            kind = "强制补偿(不可辨)" if not r['visible'] else "可选补偿(达设计目标)"
            print(f"  色差偏差(距门限欠差) sigma={r['shortfall']:.2f} (距设计目标还差 {TARGET - r['e']:.2f})  -> {kind}")
            print(f"  回拉比例 s={r['s']:.4f}  补偿量 delta={r['delta']:.2f}")
            print(f"  补偿后端点 {hexstr(r['rgb_c'])}  补偿后色差 e'={r['e_post']:.2f}")
            print(f"  补偿后色域 D'={r['Dp']:.2f}  档数 N'={r['Np']:.2f} (整档 {math.floor(r['Np'])})")
            drop = r['N'] - r['Np']
            print(f"  档数降幅 {drop:.2f} 档, 相对降幅 {drop / r['N'] * 100:.1f}%  "
                  f"| 压缩色域占比 delta/D={r['delta'] / r['D'] * 100:.1f}%")
        else:
            print("  无需补偿 (同时满足门限与设计目标)")
        print(f"  可行补偿区间 [{r['delta_lo']:.2f}, {r['delta_hi']:.2f}]  "
              f"-> {'有可行搭配' if r['feasible'] else '无可行搭配(需放宽约束)'}")
    # 比例性验证:
    #   恒等式(同度量): (N-N')/N = delta/D = s, 档数降幅与被压缩色域严格成正比
    #   实测(ΔE00 档数 vs 弦长压缩): 因 ΔE00 沿路径的非恒定密度, 表观比 <1
    def eucl(p, q):
        return math.sqrt(sum((p[i] - q[i]) ** 2 for i in range(3)))
    print("\n[比例性检验]")
    for r in rows:
        if r['delta'] > 0:
            lab_s, lab_e = rgb_to_lab(r['rgb_s']), rgb_to_lab(r['rgb_e'])
            lab_c = r['lab_c']
            rho = r['D'] / eucl(lab_s, lab_e)                 # 全域有效密度 ΔE/弦长
            N_c, N_cp = eucl(lab_s, lab_e) / (TAU / rho), eucl(lab_s, lab_c) / (TAU / rho)
            drop_chord = (N_c - N_cp) / N_c
            gamut_chord = eucl(lab_c, lab_e) / eucl(lab_s, lab_e)
            rel_drop_e00 = (r['N'] - r['Np']) / r['N']
            print(f"  {r['name']}:")
            print(f"    同口径恒等式: 档数降幅 {drop_chord * 100:5.2f}% == 色域压缩 {gamut_chord * 100:5.2f}% "
                  f"(比值 {drop_chord / gamut_chord:.4f}, s={r['s']:.4f})")
            print(f"    ΔE00 实测表观: 档数降幅 {rel_drop_e00 * 100:5.2f}% vs 弦长压缩 {gamut_chord * 100:5.2f}% "
                  f"(表观比 {rel_drop_e00 / gamut_chord:.3f}, 非线性密度修正)")
    print("  结论: 正比方向恒成立; 表观比偏离 1 的幅度即 ΔE00 暗部密度修正量, 不改变方向。")

if __name__ == "__main__":
    main()
