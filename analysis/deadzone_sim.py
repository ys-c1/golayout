"""
Skill-bar insertion-line dead-zone model and jitter simulation.

Model
-----
Cell width        w  = 48 px.  Insertion rule: pick the nearest cell boundary
to the sampled cursor x; ties break at the midpoint m = boundary + w/2.
Sampling is discrete at rate f (default 60 Hz -> dt = 1/f).

Part 1  directional asymmetry + dead-zone width (monotonic ramps)
Part 2  jitter counts for 4 drag speeds (tremor dwell + hysteresis)
Part 3  hysteresis-width sweep -> minimum width that holds jitter <= 3

Run with:  python3 -I analysis/deadzone_sim.py
Pure standard library; numbers also written to artifacts/figures/results.txt.
"""
from __future__ import annotations

import json
import math
import os
import random

# ----------------------------- parameters -----------------------------------
W = 48.0                 # cell width, px
F = 60.0                 # pointer sampling rate, Hz
DT = 1.0 / F
SPEEDS = [50.0, 100.0, 200.0, 600.0]          # px/s (200 and 600 required)
D_EYE = 2.0              # practical JND of indicator motion (px), conservative
D_EYE_STRICT = 1.0       # high-contrast vernier threshold on a sharp display (px)
A_TREM = 0.75            # half peak-to-peak hand tremor amplitude (px)
TREM_F = 10.0            # tremor dominant frequency (Hz)
SIGMA = 0.25             # Gaussian residual noise s.d. (px)
DWELL_T = 2.5            # dwell time per trial (s)
N_TRIALS = 200
MID = W / 2.0            # switching midpoint between slot 0 and slot 1
RNG_SEED = 20261201

OUT_DIR = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                       os.pardir, "artifacts", "figures")
os.makedirs(OUT_DIR, exist_ok=True)


# ----------------------------- rule primitives ------------------------------
def nearest_slot(x: float) -> int:
    """Nearest-boundary insertion index in a w-wide cell (0 = left, 1 = right)."""
    return int(round(x / W))


def hysteresis_slot(prev: int, x: float, h: float) -> int:
    """Schmitt-trigger version: switch only h px beyond the midpoint."""
    if prev <= 0:
        return 1 if x >= MID + h else 0
    return 0 if x <= MID - h else 1


# ----------------------------- Part 1: dead zone ----------------------------
def part1_ramp(v: float) -> dict:
    """Sweep one cell right then left on the sampling grid; record where the
    displayed insertion line actually switches relative to the true midpoint."""
    # random sampling phase averaged over one full dt of phase offsets
    lags_right, lags_left = [], []
    n_phase = 200
    for k in range(n_phase):
        phase = k / n_phase * DT
        # rightward: samples at phase + n*dt, start well left of midpoint
        t = phase
        x = 0.0
        while x < W:
            if nearest_slot(x) == 1:
                lags_right.append(x - MID)   # >0: switch happens right of midpoint
                break
            t += DT
            x = v * t
        # leftward: start well right of midpoint
        t = phase
        x = W
        while x > 0.0:
            if nearest_slot(x) == 0:
                lags_left.append(MID - x)    # >0: switch happens left of midpoint
                break
            t += DT
            x = W - v * t
    d = v * DT
    return {
        "v": v,
        "d": d,
        "ratio_of_cell": d / W,
        "right_switch_min": min(lags_right),
        "right_switch_max": max(lags_right),
        "right_switch_mean": sum(lags_right) / len(lags_right),
        "left_switch_min": min(lags_left),
        "left_switch_max": max(lags_left),
        "left_switch_mean": sum(lags_left) / len(lags_left),
        # worst-case band spanning both directions: [MID-d, MID+d]
        "worst_case_band": 2 * d,
        "worst_case_ratio": 2 * d / W,
    }


# ----------------------------- Part 2: jitter -------------------------------
def tremor_series(rng: random.Random, dwell_t: float) -> list[float]:
    """Cursor held at the midpoint: mean drift ~0 plus 10 Hz tremor + noise."""
    n = int(dwell_t / DT)
    phase = rng.uniform(0.0, 2.0 * math.pi)
    xs = []
    for k in range(n):
        t = k * DT
        trem = A_TREM * math.sin(2 * math.pi * TREM_F * t + phase)
        xs.append(MID + trem + rng.gauss(0.0, SIGMA))
    return xs


def count_extra_flips(xs: list[float], h: float) -> int:
    """First slot change is the legitimate entry; every later change is jitter."""
    prev = nearest_slot(xs[0])
    flips = 0
    entered = False
    for x in xs[1:]:
        cur = hysteresis_slot(prev, x, h) if h > 0.0 else nearest_slot(x)
        if cur != prev:
            if entered:
                flips += 1
            entered = True
            prev = cur
    return flips


def part2_jitter() -> dict:
    rng = random.Random(RNG_SEED)
    report = {}
    for v in SPEEDS:
        natural_h = v * DT          # dead zone that temporal sampling creates
        bare, natural, h_practical, h_strict = [], [], [], []
        for _ in range(N_TRIALS):
            xs = tremor_series(rng, DWELL_T)
            bare.append(count_extra_flips(xs, 0.0))
            natural.append(count_extra_flips(xs, natural_h))
            # explicit hysteresis at the visual-limit upper bounds
            h_practical.append(count_extra_flips(xs, D_EYE))
            h_strict.append(count_extra_flips(xs, D_EYE_STRICT))
        report[v] = {
            "natural_deadzone_px": natural_h,
            "natural_deadzone_ratio": natural_h / W,
            "bare_mean": sum(bare) / N_TRIALS,
            "bare_p95": sorted(bare)[int(0.95 * N_TRIALS)],
            "natural_mean": sum(natural) / N_TRIALS,
            "natural_p95": sorted(natural)[int(0.95 * N_TRIALS)],
            "natural_trials_over3": sum(1 for j in natural if j > 3),
            "h2px_mean": sum(h_practical) / N_TRIALS,
            "h2px_p95": sorted(h_practical)[int(0.95 * N_TRIALS)],
            "h1px_mean": sum(h_strict) / N_TRIALS,
            "h1px_p95": sorted(h_strict)[int(0.95 * N_TRIALS)],
        }
    return report


# ----------------------------- Part 3: H sweep ------------------------------
def part3_sweep() -> dict:
    """Scan one-sided hysteresis h; find smallest h holding 95th-pct jitter <=3."""
    rng = random.Random(RNG_SEED + 1)
    trails = [tremor_series(rng, DWELL_T) for _ in range(N_TRIALS)]
    grid = [0.0, 0.25, 0.5, 0.75, 1.0, 1.25, 1.5, 2.0]
    rows = []
    h_min = None
    for h in grid:
        flips = [count_extra_flips(xs, h) for xs in trails]
        p95 = sorted(flips)[int(0.95 * N_TRIALS)]
        mean = sum(flips) / N_TRIALS
        rows.append({"h": h, "mean_flips": mean, "p95_flips": p95})
        if h_min is None and p95 <= 3:
            h_min = h
    return {
        "rows": rows,
        "h_min_observed": h_min,
        "h_min_theory": A_TREM + 2 * SIGMA,      # cover ~95% tremor excursion
        "visual_upper_bound": D_EYE,
        "visual_upper_bound_strict": D_EYE_STRICT,
        "no_jitter_interval_theory": [A_TREM + 2 * SIGMA, D_EYE],
        "strict_interval_feasible": A_TREM + 2 * SIGMA <= D_EYE_STRICT,
    }


def main() -> None:
    p1 = [part1_ramp(v) for v in SPEEDS]
    p2 = part2_jitter()
    p3 = part3_sweep()
    result = {"params": {"w": W, "f": F, "dt": DT, "speeds": SPEEDS,
                         "d_eye": D_EYE, "tremor_half_amp": A_TREM,
                         "sigma": SIGMA, "trials": N_TRIALS},
              "part1": p1, "part2": p2, "part3": p3}
    out = os.path.join(OUT_DIR, "sim_results.json")
    with open(out, "w", encoding="utf-8") as fh:
        json.dump(result, fh, indent=2, ensure_ascii=False)

    lines = []
    lines.append("Part 1: switching offset vs true midpoint (px)")
    for r in p1:
        lines.append(
            f"  v={r['v']:6.1f}  d=v/f={r['d']:5.2f}px ({r['ratio_of_cell']*100:5.2f}% of cell)  "
            f"right switch +[{r['right_switch_min']:.2f},{r['right_switch_max']:.2f}] "
            f"mean {r['right_switch_mean']:.2f} | "
            f"left switch -[{r['left_switch_min']:.2f},{r['left_switch_max']:.2f}] "
            f"mean {r['left_switch_mean']:.2f} | "
            f"two-sided band {r['worst_case_band']:.2f}px"
        )
    lines.append("")
    lines.append("Part 2: jitter flips during 2.5s midpoint dwell (200 trials)")
    for v in SPEEDS:
        r = p2[v]
        lines.append(
            f"  v={v:6.1f}  natural D={r['natural_deadzone_px']:5.2f}px "
            f"({r['natural_deadzone_ratio']*100:5.2f}% cell) | "
            f"bare mean {r['bare_mean']:5.2f} p95 {r['bare_p95']} | "
            f"natural-D mean {r['natural_mean']:5.2f} p95 {r['natural_p95']} "
            f"trials>3: {r['natural_trials_over3']} | "
            f"h=2px mean {r['h2px_mean']:4.2f} p95 {r['h2px_p95']} | "
            f"h=1px mean {r['h1px_mean']:4.2f} p95 {r['h1px_p95']}"
        )
    lines.append("")
    lines.append("Part 3: hysteresis width sweep (one-sided h, px)")
    for row in p3["rows"]:
        lines.append(f"  h={row['h']:4.2f}  mean flips={row['mean_flips']:5.2f}  "
                     f"p95={row['p95_flips']}")
    lines.append(f"  h_min observed={p3['h_min_observed']}  "
                 f"theory={p3['h_min_theory']:.2f}  practical upper bound={D_EYE}px  "
                 f"strict upper bound={D_EYE_STRICT}px  "
                 f"strict feasible={p3['strict_interval_feasible']}")
    text = "\n".join(lines)
    print(text)
    with open(os.path.join(OUT_DIR, "results.txt"), "w", encoding="utf-8") as fh:
        fh.write(text + "\n")


if __name__ == "__main__":
    main()
