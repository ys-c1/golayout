# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/vfx/` 暴击特效遮挡伤害数字的可见性模型：`V = ρ·(1−a)`、
  透出区下限、以及随特效时长收窄的“层级 × 透出区”可行集合
- `cmd/golayout/` 命令行，`solve` 子命令

暴击特效遮挡的根因分析与四组录像核对见
[`docs/crit-vfx-visibility.md`](docs/crit-vfx-visibility.md)；复算脚本在
`analysis/`，输出在 `artifacts/crit_vfx/`。

```
make test
go run ./cmd/golayout solve

python3 -I analysis/crit_vfx_visibility.py   # 解析模型
python3 -I analysis/crit_vfx_render.py       # 四组逐帧录像 PNG
python3 -I analysis/crit_vfx_measure.py      # 只读像素的独立核对
python3 -I analysis/crit_vfx_figures.py      # 三张图
```
