#!/usr/bin/env python3
"""从录像 PNG 独立反推特效不透明度与可见性，与解析模型逐帧核对。

使用 numpy + Pillow：`python3 -I analysis/crit_vfx_measure.py`。

只读 `artifacts/crit_vfx/recordings/` 与解析模型输出 `model.json`。测量侧不导入
渲染脚本，也不读取生成时使用的时长/层级参数；唯一取自录像清单 `manifest.json`
的场景量是特效色（相当于录像的色彩标定），与透明度、时长无关：

  1. 前置预卷帧里特效尚未开始，取其环带中位色为底色 base；
  2. 复合关系在线性光下是 L_obs = (1-a)·L_base + a·L_eff，故
        a_hat = <L_obs - base, L_eff - base> / |L_eff - base|²
     在环带上逐帧反演平均不透明度；
  3. 可见性 V_hat = rho·(1 - a_hat)，与模型 V = rho(1-a) 逐帧比较；
  4. 另有“对比度保留率”= 字形与环带亮度差 / 预卷帧基准。线性光下它恒等于
     1 - a，是与不透明度反演完全独立的第二判据。

输出 artifacts/crit_vfx/measurements.json。
"""
import json
import os

import numpy as np
from PIL import Image

FPS = 60.0
THETA = 0.5
HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.normpath(os.path.join(HERE, "..", "artifacts", "crit_vfx"))
REC = os.path.join(OUT, "recordings")


def s2l(c):
    c = np.asarray(c, float) / 255.0
    return np.where(c <= 0.04045, c / 12.92, ((c + 0.055) / 1.055) ** 2.4)


def luma(rgb):
    lin = s2l(rgb)
    return 0.2126 * lin[..., 0] + 0.7152 * lin[..., 1] + 0.0722 * lin[..., 2]


def load(path):
    return np.array(Image.open(path).convert("RGB"), float)


def glyph_and_ring(sample):
    """字形取高饱和金色像素；环带取字形连通区之外、中心附近的背景像素。"""
    g = (sample[..., 0] > 170) & (sample[..., 1] > 130) & (sample[..., 2] < 150)
    ys, xs = np.where(g)
    h, w = g.shape
    yy, xx = np.mgrid[0:h, 0:w]
    rad = np.hypot(xx - w / 2, yy - h / 2)
    # 环带半径必须完全落在字形包围盒之外，才能在纯背景上反演不透明度
    r_lo = max(np.hypot(xs - w / 2, ys - h / 2)) + 6
    r_hi = min(w / 2, h / 2) - 4
    if r_hi <= r_lo:
        r_lo, r_hi = 100, 160
    return g, (~g) & (rad < r_hi) & (rad > r_lo)


def main():
    with open(os.path.join(OUT, "model.json"), encoding="utf-8") as f:
        model = json.load(f)
    with open(os.path.join(REC, "manifest.json"), encoding="utf-8") as f:
        manifest = json.load(f)
    model_rows = {(round(r["duration"], 3), r["layer"]): r for r in model["rows"]}
    RHO = {layer: model["layers"][layer]["rho"] for layer in model["layers"]}
    a_peak = model["constants"]["aPeak"]
    pre = manifest.get("preRoll", 1)
    eff = np.array(manifest["effectColor"], float)

    sample = load(os.path.join(REC, manifest["groups"]["A"]["files"][0]))
    glyph, ring = glyph_and_ring(sample)

    out = {"groups": {},
           "method": "linear-light ring inversion of alpha; glyph contrast retention as second judge"}
    abs_err = []
    for key, meta in manifest["groups"].items():
        T, layer = meta["duration"], meta["layer"]
        imgs = [load(os.path.join(REC, name)) for name in meta["files"]]
        base = np.median(s2l(imgs[0])[ring], axis=0)   # 预卷帧环带中位色 = 无特效底色
        m = s2l(eff) - base                            # 特效色 - 底色（线性光通道向量）
        denom = float(np.dot(m, m))

        rows = []
        for idx, img in enumerate(imgs):
            k = idx - pre
            d = np.median(s2l(img)[ring] - base, axis=0)
            a_hat = float(np.clip(np.dot(d, m) / denom, 0.0, 1.0))
            v_hat = RHO[layer] * (1.0 - a_hat)
            y = luma(img)
            retain = (y[glyph].mean() - y[ring].mean()) / \
                     (luma(imgs[0])[glyph].mean() - luma(imgs[0])[ring].mean())
            rows.append({
                "frame": k, "t": round((k + 0.5) / FPS, 4),
                "alphaMeasured": round(a_hat, 5),
                "visibilityMeasured": round(v_hat, 5),
                "contrastRetention": round(float(retain), 5),
                "visible": v_hat >= THETA,
            })

        mr = model_rows[(round(T, 3), layer)]
        model_seq = [int(c) for c in mr["sequence"]]
        effect = rows[pre:pre + mr["frames"]]
        mism = [r["frame"] for i, r in enumerate(effect)
                if r["visible"] != bool(model_seq[i])]
        cmism = [r["frame"] for i, r in enumerate(effect)
                 if (RHO[layer] * r["contrastRetention"] >= THETA) != bool(model_seq[i])]
        # 反演精度：与模型逐帧不透明度对比
        for i, r in enumerate(effect):
            abs_err.append(abs(r["alphaMeasured"] - model_alpha(mr, i, a_peak)))
        out["groups"][key] = {
            "duration": T, "layer": layer, "frames": mr["frames"],
            "visibleModel": mr["visible"],
            "visibleMeasured": sum(1 for r in effect if r["visible"]),
            "frameMismatches": mism,
            "contrastMismatches": cmism,
            "rows": rows,
        }
        print(f"{key}: T={T}s {layer}  模型 {mr['visible']}/{mr['frames']}  "
              f"像素实测 {out['groups'][key]['visibleMeasured']}/{mr['frames']}  "
              f"逐帧不一致 {len(mism)} {mism}  "
              f"对比度判据不一致 {len(cmism)} {cmism}")

    out["alphaInversionMaxAbsError"] = round(max(abs_err), 6)
    out["alphaInversionMeanAbsError"] = round(sum(abs_err) / len(abs_err), 6)
    print(f"不透明度反演：平均绝对误差 {out['alphaInversionMeanAbsError']:.5f}，"
          f"最大 {out['alphaInversionMaxAbsError']:.5f}")
    path = os.path.join(OUT, "measurements.json")
    with open(path, "w", encoding="utf-8") as f:
        json.dump(out, f, ensure_ascii=False, indent=2)
    print("写出", path)


def model_alpha(mr, k, a_peak):
    """模型逐帧不透明度（由 model.json 的帧数与峰值 A 反算，仅用于精度对照）。"""
    import math
    return a_peak * math.sin(math.pi * (k + 0.5) / mr["frames"])


if __name__ == "__main__":
    main()
