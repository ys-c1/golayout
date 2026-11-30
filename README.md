# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/damage/` 连续暴击数字合并：数值求和、标记并集、宽度模型与角标降级，含录像核对器
- `cmd/golayout/` 命令行，`solve` 与 `verify`（录像标记缺失核对）子命令

分析与四组录像核对结论见 [`docs/crit-merge-report.md`](docs/crit-merge-report.md)。

```
make test
go run ./cmd/golayout solve
go run ./cmd/golayout verify internal/damage/testdata/replay_level1.json \
  internal/damage/testdata/replay_level2.json \
  internal/damage/testdata/replay_level3.json \
  internal/damage/testdata/replay_level4.json
```
