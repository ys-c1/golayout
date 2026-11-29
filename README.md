# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/collapse/` 按框对最小间距（阈值 4px）判定崩解簇
- `cmd/golayout/` 命令行，`solve` 子命令
- `cmd/evidence/` 无解返回值、法向位移、四组约束集崩解核对的证据程序，分析见 `docs/collapse-analysis.md`

```
make test
go run ./cmd/golayout solve
go run ./cmd/evidence
```
