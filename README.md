# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/rebuild/` HUD 重建耗时模型、分帧可行区域与尖峰
- `cmd/golayout/` 命令行，`solve` 子命令
- `cmd/rebuildsim/` 四组元素数重建尖峰扫描与分帧可行性报告

```
make test
go run ./cmd/golayout solve
go run ./cmd/rebuildsim artifacts/rebuild
```

HUD 分辨率切换重建尖峰的分析：`docs/rebuild-analysis.md`。
