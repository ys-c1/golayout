# golayout

布局约束求解：线性约束、优先级分层、投影迭代、冲突定位。

- `api/` 对外入口，`Options` 是参数声明处
- `internal/model/` 约束与布局定义
- `internal/solve/` 投影迭代与残差统计
- `internal/conflict/` 逐条删约束定位冲突
- `internal/motion/` HUD 元素可动区间：解析夹逼区间 + 像素级拖拽实测，含四套配表
- `cmd/golayout/` 命令行，`solve` 与 `motion` 子命令

```
make test
go run ./cmd/golayout solve
go run ./cmd/golayout motion   # 产出 artifacts/motion/intervals.{json,txt}
```

## 可动区间

`internal/motion` 把“元素还能挪多远”定义为：固定其余变量、仅沿一条轴移动时，
所有已满足约束仍然满足的位移集合。每条线性约束在该轴上切出一条半直线（不等式）
或一个点（等式），可行区间即这些切痕的交——下界取所有下界的最大值，上界取所有
上界的最小值，两端各自记录“最近的那条约束”的名字。

- 区间长度可为零（元素被钉死），此时方向数为 0；但方向数为 0 不必然意味着
  区间长度为零：半像素钉死轴解析宽度为 0.5px，整像素拖拽却两向都走不动。
- 加密套在稀疏套上只增约束，区间宽度单调收缩（测试 `TestIntervalsShrinkWithMoreConstraints`）。
- 解析宽度与 1px 步长实测宽度逐轴对照，误差只来自像素量化（<1px）；算宽了的行
  会点名实际夹住拖拽范围的约束。四套配表（5/8 元素 × 稀疏/加密）各记一个套级误差数。
