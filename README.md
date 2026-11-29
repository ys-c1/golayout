# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `cmd/golayout/` 命令行，`solve` 子命令
- `cmd/boundcheck/` 轮数上界与判停的实测程序
- `docs/iteration-bound.md` 上界推导、四套配表对照与判停结论

```
make test
go run ./cmd/golayout solve
go run ./cmd/boundcheck
```

迭代上界取 `N = m·κλ·ln(D/ε)`（κλ 为同层正规阵最大/最小正特征值之比），
判停阈值默认 `2N`；超阈值仍不达容差返回 `ErrNoProgress`，不是「发散」。
投影迭代是非扩张的，本身不会数值发散。
