# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `cmd/golayout/` 命令行，`solve` 子命令
- `cmd/exp/` 形态变化重排实验：断点判定、冷暖启动轮数、帧耗与重叠实证，结果落 `artifacts/`

```
make test
go run ./cmd/golayout solve
go run ./cmd/exp
```
