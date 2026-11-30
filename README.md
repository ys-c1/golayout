# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/hit/` 可点击性的透明度函数与淡出误触模型，分析见 `docs/clickability-debt.md`
- `cmd/golayout/` 命令行，`solve` 子命令

```
make test
go run ./cmd/golayout solve
```
