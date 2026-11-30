# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/hud/` HUD 元素按优先级顺次避让、轮数与估计，见 `docs/hud-avoidance.md`
- `cmd/golayout/` 命令行，`solve` 子命令
- `cmd/hudbench/` 四组元素的避让轮数与估计对照

```
make test
go run ./cmd/golayout solve
go run ./cmd/hudbench -ensemble 200
```
