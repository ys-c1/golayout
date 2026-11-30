#!/usr/bin/env python3
"""
Generate synthetic sprite atlases and rendered screenshots for the icon
visual-size analysis. All assets are deterministic (fixed seed) so the
report can be reproduced bit-for-bit.

Atlas conventions
-----------------
- A cell is an L x L square in atlas pixels.
- Padding p is uniform blank margin on every side of the cell; the glyph
  is rasterized inside the remaining (L - 2p) x (L - 2p) effective area.
- The atlas is rendered at scale s (linear), so the visual (on-screen)
  edge length is  V = s * (L - 2p).

Two atlas kinds are produced, sharing every (L, p) combination:
  K = keyboard glyph (rounded square with key cap)
  G = gamepad glyph (circle face button)
"""
import json
import math
import os
import random

from PIL import Image, ImageDraw, ImageFont
import numpy as np

SEED = 20261201
random.seed(SEED)

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT = os.path.join(ROOT, "artifacts", "atlas_analysis")
ATLAS_DIR = os.path.join(OUT, "atlases")
SHOT_DIR = os.path.join(OUT, "screenshots")
for d in (ATLAS_DIR, SHOT_DIR):
    os.makedirs(d, exist_ok=True)

TARGET_V = 48          # spec target visual edge, px
TOL = 1                # +/-1 px acceptance band
KIND_COLORS = {"K": (52, 101, 164, 255), "G": (176, 62, 62, 255)}
BG = (238, 240, 244, 255)
INK = (32, 36, 44, 255)
FONT = ImageFont.load_default()


# ---------------------------------------------------------------- glyphs
def draw_keyboard_glyph(d: ImageDraw.ImageDraw, x: int, y: int, w: int):
    """Rounded key cap filling the effective box (bbox exactly w x w)."""
    # outer shape spans the whole effective box so the pixel bbox equals e
    d.rounded_rectangle([x, y, x + w - 1, y + w - 1],
                        radius=max(2, round(w * 0.18)),
                        fill=KIND_COLORS["K"], outline=(18, 38, 72, 255),
                        width=max(1, w // 32))
    # inner highlight, proportional to effective size (detail under scaling)
    inset = max(2, round(w * 0.14))
    d.rounded_rectangle([x + inset, y + inset,
                         x + w - 1 - inset, y + w // 2],
                        radius=max(1, round(w * 0.1)),
                        outline=(210, 224, 250, 255), width=1)
    # a fine detail line that disappears first under aggressive downscale
    lw = max(1, round(w * 0.03))
    d.line([(x + inset, y + w - inset), (x + w - 1 - inset, y + w - inset)],
           fill=(210, 224, 250, 255), width=lw)


def draw_gamepad_glyph(d: ImageDraw.ImageDraw, x: int, y: int, w: int):
    """Circular face button inscribed in the effective box (bbox w x w)."""
    d.ellipse([x, y, x + w - 1, y + w - 1],
              fill=KIND_COLORS["G"], outline=(92, 20, 20, 255),
              width=max(1, w // 32))
    # inner ring detail, proportional to effective size
    rp = round(w * 0.22)
    d.ellipse([x + rp, y + rp, x + w - 1 - rp, y + w - 1 - rp],
              outline=(248, 214, 214, 255), width=1)
    # tiny center dot: the first detail lost when effective size shrinks
    c = w // 2
    rdot = max(1, round(w * 0.05))
    d.ellipse([c - rdot, c - rdot, c + rdot, c + rdot],
              fill=(248, 214, 214, 255))


GLYPHS = {"K": draw_keyboard_glyph, "G": draw_gamepad_glyph}


# ---------------------------------------------------------------- atlases
def make_atlas(kind: str, L: int, p: int) -> Image.Image:
    img = Image.new("RGBA", (L, L), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    e = L - 2 * p
    GLYPHS[kind](d, p, p, e)
    return img


# ------------------------------------------------------------- rendering
def render_cell(atlas: Image.Image, s: float) -> Image.Image:
    side = max(1, round(atlas.width * s))
    return atlas.resize((side, side), Image.LANCZOS)


def alpha_bbox(img: Image.Image):
    """Opaque-pixel bounding box; returns (w, h, count)."""
    import numpy as np
    a = np.asarray(img.split()[-1])
    mask = a > 16
    if not mask.any():
        return 0, 0, 0
    ys, xs = np.where(mask)
    return int(xs.max() - xs.min() + 1), int(ys.max() - ys.min() + 1), int(mask.sum())


def labeled(draw, xy, text):
    draw.text(xy, text, font=FONT, fill=INK)


def build_screenshot(name, rows):
    """rows: list of (row_title, cells); cells: list of (title, image)."""
    pad, gap, row_h, title_w = 14, 26, 86, 190
    cell_w = 150
    n_cols = max(len(c) for _, c in rows)
    width = title_w + n_cols * cell_w + pad
    height = pad + len(rows) * row_h + 24
    canvas = Image.new("RGBA", (width, height), BG)
    d = ImageDraw.Draw(canvas)
    y = pad
    for row_title, cells in rows:
        labeled(d, (pad, y + row_h // 2 - 4), row_title)
        x = title_w
        for cell_title, im in cells:
            # checker backdrop so transparent padding is visible
            bg = Image.new("RGBA", im.size, (255, 255, 255, 255))
            bg.alpha_composite(im)
            canvas.alpha_composite(bg, (x + (cell_w - im.width) // 2, y + 18))
            labeled(d, (x, y + 2), cell_title)
            x += cell_w
        y += row_h
    d.text((pad, height - 18), name, font=FONT, fill=(110, 116, 128, 255))
    canvas.convert("RGB").save(os.path.join(SHOT_DIR, name))


def main():
    Ls, ps = (48, 64), (0, 2)
    kinds = ("K", "G")
    manifest = {"target_V": TARGET_V, "tolerance": TOL, "atlases": [],
                "screenshots": [], "formula": "V = s * (L - 2*p)"}

    # 1) atlases: 2 kinds x 2 L x 2 p = 8
    atlases = {}
    for kind in kinds:
        for L in Ls:
            for p in ps:
                img = make_atlas(kind, L, p)
                fname = f"atlas_{kind}_L{L}_p{p}.png"
                img.save(os.path.join(ATLAS_DIR, fname))
                e = L - 2 * p
                s_star = TARGET_V / e
                atlases[(kind, L, p)] = img
                manifest["atlases"].append({
                    "kind": "keyboard" if kind == "K" else "gamepad",
                    "file": f"atlases/{fname}", "L": L, "padding": p,
                    "effective_e": e, "s_star_for_48": round(s_star, 5)})

    # 2) four matrix screenshots, one per (L, p): two render rows each
    for L in Ls:
        for p in ps:
            tag = f"L{L}_p{p}"
            e = L - 2 * p
            # row A: bug pattern — both atlases forced to the same scale s=1
            common = 1.0
            cells_a, cells_b = [], []
            for kind in kinds:
                im = render_cell(atlases[(kind, L, p)], common)
                w, h, n = alpha_bbox(im)
                cells_a.append((f"{kind} s=1.00 -> {im.width}px cell", im))
                # row B: per-atlas corrected scale so effective edge -> 48
                s_star = TARGET_V / e
                im2 = render_cell(atlases[(kind, L, p)], s_star)
                cells_b.append((f"{kind} s={s_star:.4f} -> {im2.width}px cell", im2))
            name = f"shot_{tag}.png"
            build_screenshot(name, [
                (f"{tag} common scale s=1", cells_a),
                (f"{tag} corrected scale s*=48/({L}-2*{p})", cells_b)])
            manifest["screenshots"].append({"file": f"screenshots/{name}",
                                            "L": L, "padding": p, "common_s": common,
                                            "corrected_s": round(TARGET_V / e, 5)})

    # 3) shipped-bug close-up: both kinds at L=48, K padding 0 vs G padding 2, s=1
    k48 = atlases[("K", 48, 0)]
    g48 = atlases[("G", 48, 2)]
    rk, rg = render_cell(k48, 1.0), render_cell(g48, 1.0)
    wk, hk, _ = alpha_bbox(rk)
    wg, hg, _ = alpha_bbox(rg)
    build_screenshot("shot_shipped_closeup.png", [
        ("shipped atlases, s=1", [
            (f"K L48 p0 glyph bbox {wk}x{hk}", rk),
            (f"G L48 p2 glyph bbox {wg}x{hg}", rg)])])
    manifest["shipped_closeup"] = {
        "file": "screenshots/shot_shipped_closeup.png",
        "K": {"L": 48, "padding": 0, "measured_glyph_px": [wk, hk]},
        "G": {"L": 48, "padding": 2, "measured_glyph_px": [wg, hg]},
        "delta_px": wk - wg}

    with open(os.path.join(OUT, "manifest.json"), "w") as f:
        json.dump(manifest, f, indent=2, ensure_ascii=False)
    print(json.dumps(manifest, indent=2, ensure_ascii=False))


if __name__ == "__main__":
    main()
