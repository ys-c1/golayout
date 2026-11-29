# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `cmd/golayout/` 命令行，`solve` 子命令

```
make test
go run ./cmd/golayout solve
```

## 分段血条缝隙分析

`cmd/healthbar` 用本求解器把 n 个等宽段摆进总宽 W，栅格化后量取整缝隙，
验证“缝隙宽度只取两个相邻整数、宽窄差恒为 1 像素”，并枚举等宽可行段数。
推导、证明与四组参数（W∈{200,320}、n∈{5,10}）的实测核对见
[`docs/healthbar-gaps.md`](docs/healthbar-gaps.md)。

```
go run ./cmd/healthbar -W 200 -n 10 -s 18
go run ./cmd/healthbar -enumerate -W 200 -s 18 -n 2
```
