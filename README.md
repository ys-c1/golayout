# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/reusepool/` 元素复用池：可见/隐藏集合的不交并、回收错乱与残留、可用区间
- `cmd/golayout/` 命令行，`solve` 子命令
- `cmd/reusepool/` 逐组核对峰值与池大小，生成 `artifacts/reuse_pool/` 产物

```
make test
go run ./cmd/golayout solve
make reusepool   # 等价 go run ./cmd/reusepool
```

教材见 `docs/reuse-pool.md`。
