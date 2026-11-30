# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/linebreak/` 整字断行：贪心 + 一遍自右向左回改，含回改分析（见其 `README.md`）
- `cmd/golayout/` 命令行，`solve` 子命令
- `cmd/lbcheck/` 断行回改分析：紧界构造与四组句长实测

```
make test
go run ./cmd/golayout solve
go run ./cmd/lbcheck
```
