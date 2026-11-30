#!/usr/bin/env python3
"""
Independent measurement pass: open the rendered screenshots, locate every
icon from pixel content alone (no manifest values), measure its visual
edge length, and compare against the formula prediction V = s*(L-2p).

Output: artifacts/atlas_analysis/measurements.json
The script exits non-zero if any measured value deviates from prediction
by more than the acceptance band.
"""
import json
import os

import numpy as np
from PIL import Image

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT = os.path.join(ROOT, "artifacts", "atlas_analysis")
SHOT = os.path.join(OUT, "screenshots")
BG_RGB = np.array([238, 240, 244])     # screenshot backdrop
WHITE = np.array([255, 255, 255])
TOL = 1


def components(mask):
    """Connected components (4-neighbour) on a boolean mask via BFS."""
    h, w = mask.shape
    seen = np.zeros_like(mask, dtype=bool)
    out = []
    for sy in range(h):
        for sx in range(w):
            if mask[sy, sx] and not seen[sy, sx]:
                stack = [(sy, sx)]
                seen[sy, sx] = True
                ys, xs = [], []
                while stack:
                    y, x = stack.pop()
                    ys.append(y)
                    xs.append(x)
                    for dy, dx in ((1, 0), (-1, 0), (0, 1), (0, -1)):
                        ny, nx = y + dy, x + dx
                        if 0 <= ny < h and 0 <= nx < w and mask[ny, nx] and not seen[ny, nx]:
                            seen[ny, nx] = True
                            stack.append((ny, nx))
                out.append((min(xs), min(ys), max(xs) + 1, max(ys) + 1))
    return out


def measure_screenshot(path):
    """Locate glyphs from pixel content alone: any pixel that is neither the
    grey canvas backdrop nor white/near-white tile area, grouped into blobs
    and filtered by bounding-box size. Returns bbox and center per glyph."""
    im = np.array(Image.open(path).convert("RGB")).astype(int)
    mx, mn = im.max(axis=2), im.min(axis=2)
    # glyph pixels: saturated colors OR clearly darker than the backdrop;
    # this keeps resampled pastel edges and inner light details in one blob
    colored = ((mx - mn) > 25) | (mx < 180)
    blobs = [bb for bb in components(colored)
             if (bb[2] - bb[0]) >= 12 and (bb[3] - bb[1]) >= 12]
    blobs.sort(key=lambda bb: (bb[1], bb[0]))
    results = []
    for x0, y0, x1, y1 in blobs:
        gw, gh = x1 - x0, y1 - y0
        results.append({"glyph_bbox_px": [int(gw), int(gh)],
                        "center": [(x0 + x1) // 2, (y0 + y1) // 2],
                        "at_xy": [int(x0), int(y0)]})
    return results
    return results


def main():
    with open(os.path.join(OUT, "manifest.json")) as f:
        manifest = json.load(f)

    report = {"target_V": 48, "tolerance_px": TOL, "shots": []}
    ok = True

    # matrix screenshots: two rows x two kinds; order left->right K, G
    for entry in manifest["screenshots"]:
        L, p = entry["L"], entry["padding"]
        e = L - 2 * p
        measured = measure_screenshot(os.path.join(OUT, entry["file"]))
        # row A = common s=1 (first 2 tiles), row B = corrected (next 2)
        rows = [("common_s=1.0", 1.0, measured[0:2]),
                (f"corrected_s={entry['corrected_s']}", entry["corrected_s"], measured[2:4])]
        shot = {"file": entry["file"], "L": L, "padding": p, "effective_e": e, "rows": []}
        for row_name, s, cells in rows:
            for kind, m in zip(("K", "G"), cells):
                predicted_cell = round(L * s)
                predicted_glyph = round(e * s)
                glyph_w = m["glyph_bbox_px"][0]
                d_glyph = glyph_w - predicted_glyph
                within = abs(d_glyph) <= TOL
                ok &= within
                shot["rows"].append({
                    "row": row_name, "kind": kind, "s": s,
                    "formula_V_cell_px": predicted_cell,
                    "formula_glyph_px": predicted_glyph,
                    "measured_glyph_px": glyph_w,
                    "deviation_glyph_px": d_glyph,
                    "within_band": within})
        report["shots"].append(shot)

    # shipped close-up: K L48 p0 vs G L48 p2 at s=1
    cu = manifest["shipped_closeup"]
    measured = measure_screenshot(os.path.join(OUT, cu["file"]))
    pairs = []
    for kind, m, spec in zip(("K", "G"), measured, (cu["K"], cu["G"])):
        L, p = spec["L"], spec["padding"]
        predicted = round((L - 2 * p) * 1.0)
        glyph_w = m["glyph_bbox_px"][0]
        dev = glyph_w - predicted
        within = abs(dev) <= TOL
        ok &= within
        pairs.append({"kind": kind, "L": L, "padding": p,
                      "formula_glyph_px": predicted,
                      "measured_glyph_px": glyph_w,
                      "deviation_px": dev, "within_band": within})
    delta = pairs[0]["measured_glyph_px"] - pairs[1]["measured_glyph_px"]
    report["shipped_closeup"] = {"file": cu["file"], "pairs": pairs,
                                 "measured_K_minus_G_px": delta,
                                 "expected_delta_px": 4,
                                 "relative_shrink_pct": round(100 * delta / pairs[0]["measured_glyph_px"], 2)}
    report["all_within_band"] = ok

    with open(os.path.join(OUT, "measurements.json"), "w") as f:
        json.dump(report, f, indent=2, ensure_ascii=False)
    print(json.dumps(report, indent=2, ensure_ascii=False))
    if not ok:
        raise SystemExit("measurement mismatch outside acceptance band")


if __name__ == "__main__":
    main()
