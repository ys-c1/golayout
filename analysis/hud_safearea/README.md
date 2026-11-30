# HUD 安全区缓动分析

上线检查表"切分辨率时 HUD 位置要有缓动"的完整分析、证明与数值核对。

| 文件 | 内容 |
|---|---|
| `hud_easing_analysis.md` | 主文档：直线缓动中点越界、交集拐点引理、拐点数下界定理（g_min−1）、顺畅度取舍、四组核对与录屏协议 |
| `hud_easing_sim.py` | 60FPS 逐帧数值核对（仅依赖 numpy；绘图用 matplotlib），`python3 -I hud_easing_sim.py` 运行 |
| `measured_60fps.csv` | 四组（Δ∈{12,36} × 直线/折线）13 帧期望数值，供实测录屏逐帧比对 |
| `fig_violation_and_path.png` | A：逐帧越界曲线；B：2D 路径几何与交集拐点 |

核心数值：直线缓动中点峰值 Δ/2（12px→6px，36px→18px）；单拐点折线（Q∈S₀∩S₁）全程 0px，越界差 6px / 18px。
