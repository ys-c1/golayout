# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/overlap/` 重叠两类判定：宽度子系统单独解，区分 A-冲突类 / B-超宽类
- `cmd/golayout/` 命令行，`solve` 子命令
- `cmd/overlapcheck/` 反例与四套配表的两类判定，写 `artifacts/report.json`
- `testdata/cases/` 四套配表（每套 5 元素，像素宽度，容器 375px）

```
make test
go run ./cmd/golayout solve
go run ./cmd/overlapcheck testdata/cases
```

验收论证（重叠 ≠ 约束冲突、两类判定条件与占比）见 `artifacts/验收结论.md`。
