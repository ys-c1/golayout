# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/fold/` 面板折叠的裁剪矩形、露出量与像素测量
- `analysis/foldcheck/` 折叠录屏核对，输出 `artifacts/fold/`
- `cmd/golayout/` 命令行，`solve` 子命令

```
make test
go run ./cmd/golayout solve
go run ./analysis/foldcheck
```
