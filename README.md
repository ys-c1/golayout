# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计（含外部变量、活动集开关）
- `internal/conflict/` 逐条删约束定位冲突
- `internal/impact/` 安全区变化的受影响集合分析与增量阈值推导
- `cmd/golayout/` 命令行，`solve` 子命令
- `cmd/impact/` 命令行，`report`/`curve` 子命令

```
make test
go run ./cmd/golayout solve
go run ./cmd/impact report
```

分析文档见 `docs/impact-analysis.md`，曲线图见 `artifacts/impact_curve.png`。
