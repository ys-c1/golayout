# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `cmd/golayout/` 命令行，`solve` 子命令

小地图地形缓存（标记停住问题的诊断）：

- `internal/minimap/` 键控查询、字段集合与必要性测试
- `cmd/minimapbench/` 四组机型的标记偏移表，`-json` 供绘图
- `docs/minimap-terrain-cache.md` 分析与核对报告

```
make test
go run ./cmd/golayout solve
go run ./cmd/minimapbench
```
