# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/anchorcov/` 锚点覆盖判据：逐元素分 C/S，算占比 ρ 与可用区间
- `cmd/golayout/` 命令行，`solve` 子命令
- `cmd/anchorcov/` 读四套 HUD 配表，生成 `artifacts/anchor_coverage/` 产物
- `testdata/anchor/` 四套配表（9/13 元素 × 稀疏/标定）

```
make test
go run ./cmd/golayout solve
make anchorcov   # 等价 go run ./cmd/anchorcov
```

教材见 `artifacts/anchor_coverage/REPORT.md`。
