# 飘字布局：重算频率 × 迭代次数的抖动/耗时前沿

用仓库内真实投影迭代求解器（`internal/solve`）做的定量分析，回答美术的配置问题：
伤害飘字浮在血条上方时，「布局多久重算一次（Δ 帧）」与「每次重算迭代几轮（K）」怎么配不抖。

## 复现流水线

```
go run ./analysis/exp        # 真实求解器跑 9(Δ)×8(K)=72 个搭配，240 帧实测 -> results.csv
python3 -I analysis/analyze.py    # 拟合定律、Pareto 前沿、解析拐点、四配表对照 -> analysis.json
python3 -I analysis/export_plot.py # 从同一 CSV 导出绘图数据并注入模板 -> frontier.html
```

`python3 -I` 隔离模式运行；分析脚本仅用标准库。`make test` 不受影响（实验在独立 package main）。

## 场景

血条每帧垂直漂移 0.9px（镜头晃动），飘字每帧上浮 0.6px，10 个飘字以 P2 锚点约束挂在血条上、
P1 碰撞约束防重叠，P3 固定尺寸/血条位置。热启动（初始布局即在理想位），消除冷启动瞬态。

## 实测拟合出的定律

| 量 | 公式 | 实测参数 |
|---|---|---|
| 单次重算耗时 | `t(K)=c₁·K` | c₁≈0.237 µs/轮，严格线性 |
| 稳态求解残差 | `r(K)=C·q^K` | C≈13.37px，q≈0.7553，每轮几何收缩 |
| 陈旧跳跃 | `j(Δ)=s·Δ` | s=1.5 px/帧（=0.9+0.6） |
| 总抖动 | `J=max(sΔ, Cq^K)` | 两源独立，取大为地板 |
| 每帧摊销耗时 | `T=c₁K/Δ` | — |

## 文件

- `exp/main.go` 测量程序（真实求解器，高重复计时到 ns 级）
- `analyze.py` 拟合 + 离散 Pareto + 连续前沿解析拐点 + 四配表支配判定
- `export_plot.py` / `frontier.tmpl.html` / `frontier.html` 交互式前沿图（含悬停、深浅色、2px 门限线）
- `results.csv` / `analysis.json` / `plot_data.json` 原始与中间数据
