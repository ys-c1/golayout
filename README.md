# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `cmd/golayout/` 命令行，`solve` 子命令
- `api/hud_text.go` HUD 缩放动画的字宽阶梯模型与重排计数，`docs/hud-text-reflow.md` 是结论报告
- `cmd/hudscan/` 打印跳变比与四组缩放区间的解析/实测对照

```
make test
go run ./cmd/golayout solve
go run ./cmd/hudscan
```
