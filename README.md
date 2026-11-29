# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/check/` 检查器：违反对、残差、约束编号，按残差×优先级排序（证明与排序规则见 `docs/checker.md`）
- `cmd/golayout/` 命令行，`solve` 与 `check` 子命令

```
make test
go run ./cmd/golayout solve
go run ./cmd/golayout check
```
