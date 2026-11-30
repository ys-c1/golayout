# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/hud/` 暂停冻结快照、时间量传递闭包标脏、重算顺序与外溢
- `cmd/golayout/` 命令行，`solve` 子命令
- `cmd/hudexp/` 暂停/恢复重算实验，输出 JSON 与 HTML 柱状图到 `artifacts/`

```
make test
go run ./cmd/golayout solve
go run ./cmd/hudexp -out artifacts
```

`hudexp` 对四组元素数（8/16/24/32，示例 16 元素、5 个时间量种子）各测一次
重算量与外溢量，解析预测与引擎实测逐项核对，并在 `artifacts/hud_report.html`
并排出柱状图；越界柱标注外溢元素名与偏差。
