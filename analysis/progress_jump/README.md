# 切分辨率时提示动画「卡在半途」分析

回访记录问题的完整分析：进度定义、跳变公式与证明、必须重放的动画集合、
四组数值核对、重放与输入状态对齐。

| 文件 | 内容 |
|---|---|
| `REPORT.md` | 主文档：公式推导（§2）、集合定理（§3）、四组核对（§4）、重放对齐（§5） |
| `sim_progress_jump.py` | 解析模型与全部数值表，`python3 -I sim_progress_jump.py` 复算（仅标准库） |
| `make_charts.py` | 重绘两张图（matplotlib；CJK 字体取自 `~/.local/share/fonts`） |
| `results/expected_60fps.csv` | 32 次切换事件的逐帧期望值，录屏核对待填表 |
| `results/four_groups.csv` | 四组汇总：跳变次数、时长差、最大进度偏差 |
| `results/four_groups_trials.json` | 事件明细（含夹取、可见判据） |
| `results/jump_curve.csv` | 各 `(D_old, D_new)` 组合的解析跳变量曲线 |
| `results/clamp_boundary.csv` | `u > D_new/D_old` 时进度夹到 1 的边界 |
| `results/replay_alignment.csv` | 三种重放策略的吞/重/投递帧数 |
| `results/summary.json` | 关键数字与公式校验误差 |
| `results/fig1_jump_theory.png` | 跳变量随已播比例的线性关系与四组测点 |
| `results/fig2_four_groups.png` | 四组跳变次数与重放输入投递 |

核心公式：`Δp = u·(D_old − D_new)/D_new`；必须重放集合
`S = {a : D_a(低分辨率) ≠ D_a(高分辨率)}`。

**取证说明**：本工作区没有 `reczz28fwqIFoFKL` 的录屏文件，已核对
`.feedback-data/recordings/index.json`（900 条）、`recordings/` 目录、
`auto-record.json` 与 job 记录。因此 §4.4 给出的是逐帧核对协议与期望值，
不是已完成的录屏比对；时长参数为工程假设，需真机标定后替换。

快速复算：

```bash
cd analysis/progress_jump
python3 -I sim_progress_jump.py
python3 make_charts.py  # 需 matplotlib，不用 -I
```
