# 图标多倍率重采样实验

回答"能不能只出一套 4x 大图让引擎缩"的可复现实验。与 `artifacts/` 完全隔离，
不读取其中任何数据；仅依赖 Pillow + numpy。

## 运行

```bash
python3 -I resample_audit.py
```

（从仓库根目录运行：`python3 -I analysis/resample_audit.py`）

## 方法

1. 24 倍超采样画布上绘制连续参考图（24 可被 1/2/3/4 整除，整数桶的盒式降采样
   等价精确面积积分），作为各目标分辨率的理想栅格化真值。
2. 引擎结果 = 最近倍率桶位图经 LANCZOS（另含 BOX/BILINEAR/NEAREST 对照）重采样。
3. 指标：RMSE(0–255)、PSNR(dB)、拉普拉斯方差保留率（高频保留率，<1 糊、>1 振铃）、
   FFT 高频能量占比（细节密度）。

## 实验 → 输出

| 实验 | CSV | 图/帧 |
|---|---|---|
| 三方向缩放 + 滤镜对照 | `out/exp1_scenarios.csv`、`out/exp2_filters.csv` | `out/fig1_scenarios.png` |
| 细节密度扫描 | `out/exp3_density.csv` | `out/fig2_density.png` |
| 16 款设备截图审计（4x-only / 齐备两库） | `out/exp4_audit_*.csv`、`out/exp4_summary_*.csv` | `out/frames/*.png` |

脚本确定性：同版本依赖下重跑输出与现有产物逐字节一致。
结论与解读见 `docs/icon-scaling-note.md`。
