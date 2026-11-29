# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/segment/` 断点增删的分段重构：相邻段可容许带相交才可合并，
  承重断点拒绝删除，段数下界为可容许带连通分支数
- `cmd/golayout/` 命令行，`solve` 子命令求解，`refactor` 子命令跑分段重构实验
- `docs/segment-refactor-proof.md` 合并局部性与段数下界的形式化证明

```
make test
go run ./cmd/golayout solve
go run ./cmd/golayout refactor
```
