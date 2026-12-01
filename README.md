# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/margin/` 屏宽留白分配：固定比例取余 / 屏高锚定自适应、密度区间
- `internal/render/` 分配结果渲染成 mock 截图并从像素反量密度偏差
- `cmd/golayout/` 命令行，`solve` 子命令
- `cmd/marginsim/` 四组宽高比留白模拟，出截图与实测报告

```
make test
go run ./cmd/golayout solve
go run ./cmd/marginsim artifacts/sim
```

带鱼屏（21:9、32:9）留白问题的调参日志与分析：

- `docs/tuning-log.md`：现象与复现数据
- `docs/margin-analysis.md`：取余分配公式、两条证明、密度区间随宽高比收窄、
  四组宽高比截图核对（21:9 偏差 30.47%、32:9 偏差 99.22% 超一成）
