#!/usr/bin/env python3
"""
3D isometric rendering of the feasible solid
    47 <= s * (L - 2p) <= 49,   L > 2p >= 0,  s > 0
as a translucent curved slab bounded by two hypersurfaces, plus 2D
sections in (s,L) at fixed p and (s,p) at fixed L. Pure Pillow/numpy.
Outputs:
  fig_feasible_region_3d.png
  fig_sections.png
  feasible_region.json
"""
import json
import os

import numpy as np
from PIL import Image, ImageDraw, ImageFont

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT = os.path.join(ROOT, "artifacts", "atlas_analysis")
FONT = ImageFont.load_default()
INK = (32, 36, 44, 255)
BG = (250, 250, 252, 255)
V0, TOL = 48, 1
DOM = {"s": (0.55, 1.25), "L": (36, 80), "p": (0, 12)}


# ---------------------------------------------------------- projection
# isometric basis vectors in screen px (x right, y down)
EX = np.array([150.0, 34.0])      # per unit s
EY = np.array([-9.5, 5.5])        # per px of L
EZ = np.array([0.0, -26.0])       # per px of p
ORIGIN = np.array([520.0, 430.0])


def project(s, L, p):
    s0, L0, p0 = DOM["s"][0], DOM["L"][0], DOM["p"][0]
    q = ORIGIN + (s - s0) * EX + (L - L0) * EY + (p - p0) * EZ
    return tuple(q)


def feasible(s, L, p):
    e = L - 2 * p
    return e > 0 and (V0 - TOL) <= s * e <= (V0 + TOL)


def main():
    # ---------------- numeric extents of the solid -------------------
    gs = np.linspace(*DOM["s"], 141)
    gL = np.linspace(*DOM["L"], 177)
    gp = np.linspace(*DOM["p"], 49)
    pts = np.array([(s, L, p) for s in gs for L in gL for p in gp
                    if feasible(s, L, p)])
    extents = {"n_grid_points_feasible": int(len(pts)),
               "s_range": [float(pts[:, 0].min()), float(pts[:, 0].max())],
               "L_range": [float(pts[:, 1].min()), float(pts[:, 1].max())],
               "p_range": [float(pts[:, 2].min()), float(pts[:, 2].max())]}
    examples = [{"L": L, "p": p, "e": L - 2 * p,
                 "s_star": round(V0 / (L - 2 * p), 4),
                 "s_band": [round((V0 - TOL) / (L - 2 * p), 4),
                            round((V0 + TOL) / (L - 2 * p), 4)]}
                for L in (48, 64) for p in (0, 2)]
    with open(os.path.join(OUT, "feasible_region.json"), "w") as f:
        json.dump({"target_V": V0, "tolerance": TOL,
                   "constraints": ["47 <= s*(L-2p) <= 49", "L > 2p >= 0", "s > 0"],
                   "grid_extents": extents, "example_combos": examples},
                  f, indent=2, ensure_ascii=False)

    # ======================= 3D slab ==================================
    W, H = 1000, 640
    img = Image.new("RGBA", (W, H), BG)
    d = ImageDraw.Draw(img)

    # domain wireframe
    smin, smax = DOM["s"]
    Lmin, Lmax = DOM["L"]
    pmin, pmax = DOM["p"]
    box = [(smin, Lmin, pmin), (smax, Lmin, pmin), (smax, Lmax, pmin),
           (smin, Lmax, pmin), (smin, Lmin, pmax), (smax, Lmin, pmax),
           (smax, Lmax, pmax), (smin, Lmax, pmax)]
    for a, b in [(0, 1), (1, 2), (2, 3), (3, 0), (4, 5), (5, 6),
                 (6, 7), (7, 4), (0, 4), (1, 5), (2, 6), (3, 7)]:
        d.line([project(*box[a]), project(*box[b])],
               fill=(205, 210, 220, 255), width=1)

    # Build the slab as a stack of (L,p) cells; each cell is a quad on
    # the lower surface (V=47) and one on the upper (V=49), joined at the
    # edges. Painter sort by screen depth (L small + p large = far).
    Ls = np.arange(Lmin, Lmax + 1, 2.0)
    ps = np.arange(pmin, pmax + 0.1, 1.0)
    cells = []
    for L in Ls:
        for p in ps:
            e = L - 2 * p
            if e <= 0:
                continue
            slo = max(smin, (V0 - TOL) / e)
            shi = min(smax, (V0 + TOL) / e)
            if shi <= slo:
                continue
            # 8 corners of the little s-interval box at this (L,p)
            c = [project(slo, L, p), project(shi, L, p),
                 project(slo, L + 2, p), project(shi, L + 2, p),
                 project(slo, L, p + 1), project(shi, L, p + 1),
                 project(slo, L + 2, p + 1), project(shi, L + 2, p + 1)]
            depth = L - 2.2 * p       # larger = nearer
            cells.append((depth, c, p))
    cells.sort(key=lambda t: t[0])

    overlay = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    od = ImageDraw.Draw(overlay)
    for depth, c, p in cells:
        t = (p - pmin) / (pmax - pmin)
        face = (int(70 + 130 * t), int(130 - 55 * t), int(215 - 110 * t), 38)
        edge = (int(70 + 130 * t), int(130 - 55 * t), int(215 - 110 * t), 95)
        # lower (p,p+1) and upper s faces as quads; draw all faces, the
        # painter order keeps nearer ones on top.
        od.polygon([c[0], c[2], c[6], c[4]], fill=face, outline=edge)   # s=lo side
        od.polygon([c[1], c[5], c[7], c[3]], fill=face, outline=edge)   # s=hi side
        od.polygon([c[4], c[6], c[7], c[5]], fill=face, outline=edge)   # p+1 top
        od.polygon([c[0], c[1], c[3], c[2]], fill=face, outline=edge)   # p bottom
    img.alpha_composite(overlay)

    # exact V=48 mid-surface curve family: one line per p across L
    d2 = ImageDraw.Draw(img)
    for p in range(0, 13, 2):
        prev = None
        for L in range(int(Lmin), int(Lmax) + 1, 2):
            e = L - 2 * p
            if e <= 0:
                prev = None
                continue
            s = V0 / e
            if not (smin <= s <= smax):
                prev = None
                continue
            q = project(s, L, p)
            if prev:
                d2.line([prev, q], fill=(25, 70, 150, 220), width=2)
            prev = q

    # example combos
    for ex in examples:
        q = project(ex["s_star"], ex["L"], ex["p"])
        r = 6
        d2.ellipse([q[0] - r, q[1] - r, q[0] + r, q[1] + r],
                   outline=(200, 60, 40, 255), width=2)
        d2.text((q[0] + 9, q[1] - 6),
                f"(s={ex['s_star']}, L={ex['L']}, p={ex['p']})",
                font=FONT, fill=(170, 40, 30, 255))

    # axis labels + legend
    d2.text((24, 18), "Feasible solid 47 <= s(L-2p) <= 49: a curved 3D slab "
                      "(one equation + band => volume, not curve)",
            font=FONT, fill=INK)
    d2.text(project(smax, Lmin, pmin) + np.array([12, 0]), "s", font=FONT, fill=INK)
    d2.text(project(smin, Lmax, pmin) + np.array([-6, -14]), "L", font=FONT, fill=INK)
    d2.text(project(smin, Lmin, pmax) + np.array([-10, -18]), "p", font=FONT, fill=INK)
    for i, p in enumerate(range(0, 13, 3)):
        t = (p - pmin) / (pmax - pmin)
        col = (int(70 + 130 * t), int(130 - 55 * t), int(215 - 110 * t), 255)
        y = 96 + i * 20
        d2.rectangle([24, y, 40, y + 12], fill=col)
        d2.text((46, y), f"p = {p} px", font=FONT, fill=INK)
    d2.text((24, 200), "dark blue lines: exact V=48 mid-surface",
            font=FONT, fill=(25, 70, 150, 255))
    d2.text((24, 218), "red circles: four requested example triples",
            font=FONT, fill=(170, 40, 30, 255))
    img.convert("RGB").save(os.path.join(OUT, "fig_feasible_region_3d.png"))

    # ======================= 2D sections ==============================
    W2, H2 = 1000, 440
    sec = Image.new("RGBA", (W2, H2), BG)
    sd = ImageDraw.Draw(sec)

    def axes(ox, title, xlabel, xrng, yrng):
        x0, y0, w, h = ox + 56, 64, 380, 300
        sd.rectangle([x0, y0, x0 + w, y0 + h], outline=(160, 165, 175, 255))
        sd.text((x0, 26), title, font=FONT, fill=INK)
        sd.text((x0 + w - 60, y0 + h + 26), xlabel, font=FONT, fill=INK)
        sd.text((x0 - 46, y0 - 16), "s", font=FONT, fill=INK)
        return x0, y0, w, h, xrng, yrng

    def band_curve(sd, x0, y0, w, h, xrng, yrng, xs, s_lo_fn, s_hi_fn, s_star_fn, ticks):
        def px(x):
            return x0 + (x - xrng[0]) / (xrng[1] - xrng[0]) * w
        def py(y):
            return y0 + h - (y - yrng[0]) / (yrng[1] - yrng[0]) * h
        poly_lo, poly_hi, star = [], [], []
        for x in xs:
            poly_lo.append((px(x), py(s_lo_fn(x))))
            poly_hi.append((px(x), py(s_hi_fn(x))))
            star.append((px(x), py(s_star_fn(x))))
        sd.polygon(poly_lo + poly_hi[::-1], fill=(90, 150, 220, 70))
        sd.line(star, fill=(30, 90, 170, 255), width=2)
        for tv, label in ticks:
            xx = px(tv)
            sd.line([xx, y0 + h, xx, y0 + h + 4], fill=INK)
            sd.text((xx - 8, y0 + h + 8), label, font=FONT, fill=INK)
        for sv in (0.6, 0.8, 1.0, 1.2):
            yy = py(sv)
            sd.line([x0 - 4, yy, x0, yy], fill=INK)
            sd.text((x0 - 34, yy - 5), f"{sv:.1f}", font=FONT, fill=INK)

    # (s, L) at p = 0 and p = 2
    for ox, pfx in ((0, 0), (500, 2)):
        x0, y0, w, h, xrng, yrng = axes(
            ox, f"(s, L) section, fixed p = {pfx}", "L (px)", (36, 80), (0.55, 1.25))
        Lxs = np.linspace(36, 80, 200)
        band_curve(sd, x0, y0, w, h, xrng, yrng, Lxs,
                   lambda L, p=pfx: (V0 - TOL) / (L - 2 * p),
                   lambda L, p=pfx: (V0 + TOL) / (L - 2 * p),
                   lambda L, p=pfx: V0 / (L - 2 * p),
                   [(40, "40"), (48, "48"), (56, "56"), (64, "64"), (72, "72"), (80, "80")])
        sd.text((x0, 46), "line s(L-2p)=48; shaded band 47..49",
                font=FONT, fill=(80, 110, 160, 255))
    sec.convert("RGB").save(os.path.join(OUT, "fig_sections.png"))
    print(json.dumps({"extents": extents, "examples": examples}, indent=2,
                     ensure_ascii=False))


if __name__ == "__main__":
    main()
