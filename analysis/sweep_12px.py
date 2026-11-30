# -*- coding: utf-8 -*-
"""12px 最紧内白字（β=1/8, γ=2, c=3px）下扫描 (r, s)，核对闭合边界 2r+s = c。"""
import json
import math
import os

import numpy as np
from scipy import ndimage as ndi

SS = 8
OUT = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "artifacts")


def ring(F, r, s, beta=1 / 8, gamma=2.0, angle_deg=90.0):
    t, c = beta * F, gamma * beta * F
    Ro, Ri = t + c / 2, c / 2
    pad = int((F + 6) * SS)
    side = 2 * (int(Ro * SS) + 2 * SS + pad)
    yy, xx = np.mgrid[0:side, 0:side]
    base = (np.hypot(yy - side // 2, xx - side // 2) <= Ro * SS) & \
           (np.hypot(yy - side // 2, xx - side // 2) >= Ri * SS)
    it = int(round(r * SS))
    stroked = ndi.binary_dilation(base, iterations=it) if it > 0 else base
    vx = s * SS * math.cos(math.radians(angle_deg))
    vy = s * SS * math.sin(math.radians(angle_deg))
    shadow = ndi.shift(stroked.astype(np.uint8), (vy, vx), order=0).astype(bool)
    m = stroked | shadow
    h, w = m.shape
    return m.reshape(h // SS, SS, w // SS, SS).mean(axis=(1, 3)) > 0.5


def sealed(mask):
    lab, n = ndi.label(~mask)
    border = set(np.r_[lab[0], lab[-1], lab[:, 0], lab[:, -1]].tolist())
    return all(i in border for i in range(1, n + 1))


def main():
    combos = [(1.0, 2.0), (0.5, 2.0), (1.0, 1.0), (0.5, 1.5), (0.0, 0.0), (0.5, 1.0)]
    rows = []
    for r, s in combos:
        m = ring(12, r, s)
        rows.append({"r": r, "s": s, "2r+s": 2 * r + s, "c": 3.0,
                     "predicted_sealed": 2 * r + s >= 3.0,
                     "measured_sealed": bool(sealed(m))})
    out = {"font_size": 12, "counter_width_c": 3.0, "sweep": rows}
    with open(os.path.join(OUT, "parameter_sweep_12px.json"), "w", encoding="utf-8") as f:
        json.dump(out, f, ensure_ascii=False, indent=2)
    print(json.dumps(out, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
