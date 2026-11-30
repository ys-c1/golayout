# analysis/reading_order

屏幕阅读器朗读顺序的实测与论证。

- `REPORT.md` — 完整报告：遍历序定义、两序独立性证明、需声明元素集合、四组实测、边界判据复核。
- `report.txt` — `go run ./cmd/a11yreport` 的文本输出（四组表格 + 排列核对 + 判据探针）。
- `results.json` — 同上的机器可读版，含每对错读元素的朗读/视觉名次与偏差。

复现：

```
go test ./a11yorder/ -v
go run ./cmd/a11yreport
go run ./cmd/a11yreport json
```

实现：`a11yorder/`（测量脚手架）、`cmd/a11yreport/`（报告生成）。
