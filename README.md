# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `cmd/golayout/` 命令行，`solve` 子命令
- `cmd/healthbar/` 血条案例：位数增长把"保条宽 vs 保图标位置"推成冲突，含换行/缩写退路与测试
- `tools/healthbar_render.py` 血条几何对照渲染，产物在 `artifacts/`
- `artifacts/healthbar-analysis.md` 完整推导（线性缩短、可行域、阈值 n*、缩写代价）

```
make test
go run ./cmd/golayout solve
go run ./cmd/healthbar
python3 tools/healthbar_render.py
```
