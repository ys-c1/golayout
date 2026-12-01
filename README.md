# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/latency/` HUD 与投屏画面的同步偏差、补偿窗口与刷新率稳定性
- `cmd/golayout/` 命令行，`solve` 子命令
- `cmd/syncsim/` 投屏延迟的同步偏差与录屏统计模拟

```
make test
go run ./cmd/golayout solve
go run ./cmd/syncsim
```

## HUD 投屏延迟

彩排中 HUD 比投屏画面快半拍。推导见 `docs/hud-projection-latency.md`：

- 同步偏差 `D = Lp + Lr`（投屏延迟 + 渲染延迟差）；
- 给 HUD 加 `C = D` 可对齐，但操作反馈同时迟滞 `C`；
- 可用补偿区间 `[max(0,D-Tol), min(D+Tol,Feel)]`，偏差超过两帧后上界由 50 ms 手感预算决定；
- 四组投屏延迟的偏差、补偿与录屏统计，以及刷新率降低时偏差均值、方差与超标率的变化。

原始输出：`artifacts/syncsim-output.txt`。
