# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/textwidth/` 昵称像素测宽与截断
- `cmd/golayout/` 命令行，`solve` 与 `hud` 子命令

```
make test
go run ./cmd/golayout solve
go run ./cmd/golayout hud
```

HUD 昵称截断的隐私影响评估分析见 `docs/hud-nickname-truncation.md`。
