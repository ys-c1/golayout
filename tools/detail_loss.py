#!/usr/bin/env python3
"""
Detail-loss experiment under the real render pipeline.

Pipeline model (matches the shipped bug): the engine draws the L x L cell
at a FIXED screen footprint of 48 px, i.e. render scale s = 48 / L, and
does NOT compensate for padding. Padding p therefore shrinks the glyph's
effective source edge to e = L - 2p, and its on-screen edge becomes
V = s * e = 48 * (L - 2p) / L — exactly the shrink seen in the screenshots.

A detail level k is a feature stroke k atlas px wide. After rendering it
occupies k * s screen px. It is counted as surviving iff resampling leaves
at least one opaque (alpha >= 128) pixel in that stroke's band.

Sweeps:
  - L in {48, 64}, p in {0, 1, 2, 3, 4, 6, 8, 10, 12}
Output:
  artifacts/atlas_analysis/detail_loss.json
  artifacts/atlas_analysis/screenshots/shot_detail_loss.png
"""
import json
import os

import numpy as np
from PIL import Image, ImageDraw, ImageFont

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT = os.path.join(ROOT, "artifacts", "atlas_analysis")
SHOT = os.path.join(OUT, "screenshots")
V_TARGET = 48
FONT = ImageFont.load_default()
INK = (32, 36, 44, 255)
BG = (238, 240, 244, 255)
BLUE = (52, 101, 164, 255)


def fixed_design(L):
    """A fixed icon design for atlas size L: probe bars with FIXED atlas
    positions and stroke widths k = 1..k_max, laid across the full cell.
    Padding is then applied by blanking a p-wide frame around the cell,
    mimicking the atlas pipeline where padding eats into the artwork.
    Returns (levels, base image with bars at absolute positions)."""
    img = Image.new("RGBA", (L, L), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    k_max = L // 8
    y, levels = 2, []
    for k in range(1, k_max + 1):
        if y + k > L - 2:
            break
        d.rectangle([2, y, L - 3, y + k - 1], fill=BLUE)
        levels.append({"k": k, "y0": y, "y1": y + k - 1})
        y += k + 2
    return levels, img


def apply_padding(base: Image.Image, p: int):
    """Blank the p-wide outer frame (uniform padding on every side)."""
    if p <= 0:
        return base.copy()
    out = base.copy()
    d = ImageDraw.Draw(out)
    L = out.width
    blank = (0, 0, 0, 0)
    d.rectangle([0, 0, L - 1, p - 1], fill=blank)
    d.rectangle([0, L - p, L - 1, L - 1], fill=blank)
    d.rectangle([0, 0, p - 1, L - 1], fill=blank)
    d.rectangle([L - p, 0, L - 1, L - 1], fill=blank)
    return out


def surviving_levels(rendered: Image.Image):
    a = np.asarray(rendered.split()[-1])
    opaque_rows = np.where((a >= 128).any(axis=1))[0]
    if len(opaque_rows) == 0:
        return 0, []
    bands, start, prev = [], opaque_rows[0], opaque_rows[0]
    for r in opaque_rows[1:]:
        if r == prev + 1:
            prev = r
        else:
            bands.append((start, prev))
            start = prev = r
    bands.append((start, prev))
    return len(bands), [int(b[1] - b[0] + 1) for b in bands]


def run_sweep(L):
    s = V_TARGET / L                 # fixed pipeline scale, NOT padding-aware
    levels, base = fixed_design(L)
    designed = len(levels)
    rows, shots = [], []
    for p in (0, 1, 2, 3, 4, 6, 8, 10, 12):
        e = L - 2 * p
        if e < 8:
            continue
        cell = apply_padding(base, p)
        side = round(L * s)
        rendered = cell.resize((side, side), Image.LANCZOS)
        n_surv, widths = surviving_levels(rendered)
        # design-space model: a level k with span [y0,y1] is clipped by
        # padding iff y1 < p or y0 >= L-p; surviving bars additionally
        # need k*s >= 1 screen px (k >= ceil(L/48)).
        k_floor = int(np.ceil(L / V_TARGET))
        model_surv = sum(1 for lv in levels
                         if lv["y0"] >= p and lv["y1"] < L - p and lv["k"] >= k_floor)
        clipped = sum(1 for lv in levels
                      if lv["y1"] < p or lv["y0"] >= L - p)
        rows.append({
            "L": L, "padding_p": p, "effective_e": e,
            "pipeline_s": round(s, 4),
            "glyph_visual_edge_px": round(s * e),
            "designed_levels": designed,
            "levels_clipped_by_padding": clipped,
            "surviving_levels": n_surv,
            "lost_levels": designed - n_surv,
            "model_min_stroke_atlas_px": k_floor,
            "model_surviving_levels": model_surv,
            "surviving_band_screen_widths_px": widths})
        shots.append((p, e, rendered))
    # padding cap for retaining the 1-px-atlas detail:
    # need 1*s >= 1 screen px. With fixed s = 48/L this depends on L only;
    # the padding-controlled cap is instead on visual edge >= 1 px per
    # retained feature of width k: s*(L-2p) >= k  =>  p <= (L - k/s)/2.
    caps = {
        "scale_floor_for_1px_detail": f"s>=1 -> L<={V_TARGET} (L={L}: {'ok' if L <= V_TARGET else '1px detail already lost at p=0'})",
        "p_max_for_visual_edge_at_least_k": "p <= floor((L - k/s)/2), s=48/L",
        "p_max_visual_edge_ge_24px": int((L - 24 / s) // 2),
        "p_max_visual_edge_ge_32px": int((L - 32 / s) // 2),
        "p_max_visual_edge_ge_40px": int((L - 40 / s) // 2)}
    return rows, shots, caps


def main():
    all_rows, all_shots, caps = {}, [], {}
    for L in (48, 64):
        rows, shots, c = run_sweep(L)
        all_rows[str(L)] = rows
        all_shots.append((L, shots))
        caps[str(L)] = c

    with open(os.path.join(OUT, "detail_loss.json"), "w") as f:
        json.dump({"V_target": V_TARGET, "pipeline": "s=48/L fixed",
                   "sweeps": all_rows, "caps": caps}, f, indent=2,
                  ensure_ascii=False)

    # contact sheet: rows = L, columns = p
    pad, gap, colw, rowh, labelw = 14, 16, 96, 84, 60
    n_cols = max(len(sh) for _, sh in all_shots)
    width = labelw + n_cols * colw + pad
    height = pad + len(all_shots) * rowh + 24
    canvas = Image.new("RGBA", (width, height), BG)
    d = ImageDraw.Draw(canvas)
    y = pad
    for L, shots in all_shots:
        d.text((pad, y + rowh // 2), f"L={L}", font=FONT, fill=INK)
        x = labelw
        for p, e, im in shots:
            white = Image.new("RGBA", im.size, (255, 255, 255, 255))
            white.alpha_composite(im)
            canvas.alpha_composite(white, (x, y + 14))
            d.text((x, y), f"p={p} e={e}", font=FONT, fill=INK)
            x += colw
        y += rowh
    canvas.convert("RGB").save(os.path.join(SHOT, "shot_detail_loss.png"))

    for L, rows in ((48, all_rows["48"]), (64, all_rows["64"])):
        print(f"--- L={L} ---")
        print(f"{'p':>2} {'e':>3} {'V':>4} {'design':>6} {'clip':>4} {'surv':>4} {'lost':>4} {'model':>5}  widths")
        for r in rows:
            print(f"{r['padding_p']:>2} {r['effective_e']:>3} {r['glyph_visual_edge_px']:>4} "
                  f"{r['designed_levels']:>6} {r['levels_clipped_by_padding']:>4} {r['surviving_levels']:>4} "
                  f"{r['lost_levels']:>4} {r['model_surviving_levels']:>5}  {r['surviving_band_screen_widths_px']}")
        print("caps:", json.dumps(caps[str(L)], ensure_ascii=False))


if __name__ == "__main__":
    main()
