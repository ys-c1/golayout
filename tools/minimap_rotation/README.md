# 小地图旋转：文字朝向与半像素模糊分析脚本

全部脚本以隔离模式运行（不加载用户 site-packages，仅依赖系统 dist-packages 的
numpy / Pillow），输出目录由命令行参数指定：

```bash
# 数值实验：残差扫描、勾股角枚举、对齐角计数反比、四组角度分级
python3 -I analysis.py ../../artifacts/minimap_rotation

# 成像验证：PIL 光栅化截图、lapVar / 灰阶占比度量、局部放大
python3 -I render.py ../../artifacts/minimap_rotation
```

模块说明：

| 文件 | 职责 |
|---|---|
| `common.py` | 旋转几何、残差 δ 与模糊分级 L0–L3、N=160 的 13 个固定标记、四组角度 |
| `analysis.py` | NumPy 向量化全网格扫描（0.1° 曲线 / 0.01° 计数）、勾股角连续枚举、数据图 |
| `render.py` | 1× 浮点仿射光栅化（亚像素管线）与 NEAREST 整数量化对照、模糊度量 |
| `pilplot.py` | 基于 Pillow 的极简绘图（matplotlib 在 `python -I` 下不可用） |

结论与图表解读见 `artifacts/minimap_rotation/REPORT.md`。
