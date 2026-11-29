# -*- coding: utf-8 -*-
"""
血条—技能图标间距：可容许带 + 等视觉密度曲线 + 实测点偏差。

判据（g = 间距 px，W = 屏宽 px，r = 图标圆角半径 8 px，alpha = 3%）：
  粘连判据  g < r                 —— 间距小于圆角半径即粘连
  浪费判据  g > alpha * W         —— 间距超过屏宽 3% 即白占地方
可容许带：r <= g <= alpha * W，仅当 W >= r/alpha 时非空。

等视觉密度：g/W = k（间距占屏宽比例恒定，视觉密度处处相同），
带内要求 r <= k W <= alpha W，对一切 W in [W_lo, W_hi] 成立，
故斜率区间 r/W_lo <= k <= alpha。取区间中点作代表曲线。

运行：python3 -I analysis/spacing_band.py
输出：artifacts/spacing_data.json
"""
import json
import os

# ---- 设计参数 ----
R = 8.0            # 图标圆角半径 px（粘连阈值，下界）
ALPHA = 0.03       # 屏宽占比（浪费阈值，上界斜率）
W_LO = 1366.0      # 设计域最小屏宽（示例屏宽之一）
W_HI = 2560.0      # 设计域最大屏宽（示例屏宽之一）

# 断点：下界与上界相交处，带宽度为零（带宽最窄）
W_BREAK = R / ALPHA

# ---- 等视觉密度曲线 g = k W 的斜率区间（设计域内）----
K_LO = R / W_LO          # 在最窄屏处恰好不低于下界
K_HI = ALPHA             # 不超过上界
K_MID = (K_LO + K_HI) / 2.0
K_PICK = 0.018           # 工程取整，落在区间内，接近中点

# ---- 四组屏宽实测间距（px）----
# 两组带外（一粘连、一浪费），两组带内
MEASURED = [
    {"W": 1366.0, "g_meas": 6.0},    # 低于下界 -> 粘连
    {"W": 1600.0, "g_meas": 32.0},   # 带内
    {"W": 1920.0, "g_meas": 60.0},   # 高于上界 -> 浪费
    {"W": 2560.0, "g_meas": 47.0},   # 带内
]


def band_lower(W: float) -> float:
    return R


def band_upper(W: float) -> float:
    return ALPHA * W


def band_width(W: float) -> float:
    """带的垂直宽度（间距方向），W >= W_BREAK 时非负。"""
    return ALPHA * W - R


def deviation_out_of_band(W: float, g: float) -> float:
    """带外偏差像素：低于下界记下界差值，高于上界记上界差值，带内记 0。"""
    lo, hi = band_lower(W), band_upper(W)
    if g < lo:
        return round(lo - g, 2)
    if g > hi:
        return round(g - hi, 2)
    return 0.0


def main() -> None:
    print("== 判据 ==")
    print(f"粘连: g < {R:g} px | 浪费: g > {ALPHA:g} W")
    print(f"可容许带: {R:g} <= g <= {ALPHA:g} W")
    print()
    print("== 可容许带存在性 ==")
    print(f"断点 W* = r/alpha = {W_BREAK:.4f} px（约 {W_BREAK:.1f}）")
    print(f"带宽 b(W) = {ALPHA:g}W - {R:g}，db/dW = {ALPHA:g} > 0")
    print(f"b(W*) = {band_width(W_BREAK):.2f} px  <- 最窄（零）")
    print(f"b({W_LO:g}) = {band_width(W_LO):.2f} px | b({W_HI:g}) = {band_width(W_HI):.2f} px")
    print()
    print("== 等视觉密度曲线斜率区间（设计域 W in [%g, %g]）==" % (W_LO, W_HI))
    print(f"k in [r/W_lo, alpha] = [{K_LO:.6f}, {K_HI:.6f}]")
    print(f"即 [{K_LO*100:.4f}%, {K_HI*100:.2f}%] 屏宽，区间宽 {(K_HI-K_LO)*100:.4f} 个百分点")
    print(f"中点 k_mid = {K_MID:.6f}（{K_MID*100:.4f}%）；工程取 k = {K_PICK:g}（{K_PICK*100:.2f}%）")
    print(f"全可行域 [W*, inf) 上区间退化为单点 k = {ALPHA:g}")
    print()

    rows = []
    print("== 四组实测逐组比对（偏差像素各记一个数：带外距离，带内为 0）==")
    header = f"{'W':>6} {'g实测':>6} {'下界r':>6} {'上界0.03W':>9} {'g曲线':>7} {'带外偏差px':>10} {'结论'}"
    print(header)
    for m in MEASURED:
        W, gm = m["W"], m["g_meas"]
        lo, hi = band_lower(W), band_upper(W)
        gc = K_PICK * W
        dev = deviation_out_of_band(W, gm)
        if gm < lo:
            verdict = "粘连（带外·下）"
        elif gm > hi:
            verdict = "浪费（带外·上）"
        else:
            verdict = "带内"
        row = {
            "W": W,
            "g_meas": gm,
            "band_lo": round(lo, 2),
            "band_hi": round(hi, 2),
            "g_curve": round(gc, 2),
            "residual_vs_curve": round(gm - gc, 2),
            "deviation_px": dev,
            "verdict": verdict,
        }
        rows.append(row)
        print(f"{W:>6.0f} {gm:>6.1f} {lo:>6.1f} {hi:>9.2f} {gc:>7.2f} {dev:>10.2f}  {verdict}")

    # 示例屏宽上的带与曲线
    samples = {}
    for W in (W_LO, W_HI):
        samples[str(int(W))] = {
            "band_lo": round(band_lower(W), 2),
            "band_hi": round(band_upper(W), 2),
            "band_width": round(band_width(W), 2),
            "g_curve": round(K_PICK * W, 2),
        }
    print()
    print("== 示例屏宽 ==")
    for W, s in samples.items():
        print(f"W={W}: 带 [{s['band_lo']}, {s['band_hi']}] px，带宽 {s['band_width']} px，曲线 g={s['g_curve']} px")

    out = {
        "params": {"r_px": R, "alpha": ALPHA, "W_lo": W_LO, "W_hi": W_HI,
                   "W_break": round(W_BREAK, 4)},
        "slope_interval": {"k_lo": round(K_LO, 6), "k_hi": K_HI,
                           "k_mid": round(K_MID, 6), "k_pick": K_PICK},
        "band_width": {"at_break": round(band_width(W_BREAK), 4),
                       "at_W_lo": round(band_width(W_LO), 2),
                       "at_W_hi": round(band_width(W_HI), 2)},
        "samples": samples,
        "measured": rows,
    }
    here = os.path.dirname(os.path.abspath(__file__))
    dest = os.path.join(here, os.pardir, "artifacts", "spacing_data.json")
    with open(dest, "w", encoding="utf-8") as f:
        json.dump(out, f, ensure_ascii=False, indent=2)
    print(f"\n写出 {os.path.normpath(dest)}")


if __name__ == "__main__":
    main()
