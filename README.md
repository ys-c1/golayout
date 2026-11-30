# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/heading/` 旋转小地图朝向箭头：屏幕朝向、恒差与偏差周期
- `cmd/golayout/` 命令行，`solve` 子命令
- `cmd/headingcheck/` 打印旋转角 × 出屏目标的箭头偏差表

```
make test
go run ./cmd/golayout solve
go run ./cmd/headingcheck
```
