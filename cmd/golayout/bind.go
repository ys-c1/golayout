package main

import (
	"fmt"
	"strings"

	"golayout/internal/bind"
)

// 四组改名实验的参数（与 internal/bind 测试一致）。
var renameGroups = []bind.Spec{
	{Renamed: "hp", OldName: "hp", NewName: "health", Frames: 12, RenameAt: 5, Seed: 1000},
	{Renamed: "hp_max", OldName: "hp_max", NewName: "max_health", Frames: 12, RenameAt: 5, Seed: 1000},
	{Renamed: "mp", OldName: "mp", NewName: "mana", Frames: 12, RenameAt: 5, Seed: 1000},
	{Renamed: "score", OldName: "score", NewName: "points", Frames: 12, RenameAt: 5, Seed: 1000},
}

// runBind 跑四组改名实验并打印逐条实测报告。
func runBind() {
	fmt.Println("数据绑定改名影响实测（共 12 帧，第 5 帧起改名生效）")
	fmt.Println(strings.Repeat("=", 72))
	for _, s := range renameGroups {
		els := bind.NewHUD()
		predicted := bind.Affected(els, s.OldName)
		results := bind.Run(els, s)
		expStalls := bind.ExpectedStalls(s)

		fmt.Printf("\n【组 %s 改名：%s -> %s】按名推算受影响 %d 个\n",
			s.Renamed, s.OldName, s.NewName, len(predicted))

		var direct, derived []string
		for _, e := range predicted {
			if e.Kind() == "直连" {
				direct = append(direct, e.ID())
			} else {
				derived = append(derived, e.ID())
			}
		}
		fmt.Printf("  直连受影响: %s\n", strings.Join(direct, "、"))
		fmt.Printf("  派生受影响(间接来源): %s\n", strings.Join(derived, "、"))

		stalled := 0
		for _, r := range results {
			if r.Stalls == 0 {
				continue
			}
			stalled++
			deviation := r.Stalls - expStalls
			fmt.Printf("  - 停更 | 元素=%-8s 类型=%s 字段=%-18s 首停帧=%d 停帧数=%d 偏差=%d 保持值逐帧相等=%t 最大真值偏差=%.1f\n",
				r.El.ID(), r.El.Kind(), strings.Join(r.El.Fields(), "+"),
				r.StallFrame, r.Stalls, deviation, r.HeldSame, r.MaxGap)
		}
		fmt.Printf("  实测停更元素数=%d，推算数=%d，集合大小相等=%t\n",
			stalled, len(predicted), stalled == len(predicted))
	}

	// 恢复演示：新名绑定的全新实例在新名世界里零停帧。
	fmt.Println("\n【恢复演示】按通知改绑到新名后")
	fresh := bind.NewDirect("血条(新绑定)", "health", "hp")
	clean := bind.Spec{Renamed: "hp", OldName: "hp", NewName: "health", Frames: 7, RenameAt: 0, Seed: 1000}
	cr := bind.Run([]bind.Element{fresh}, clean)
	fmt.Printf("  元素=%s 停帧数=%d 更新帧数=%d 末值=%.0f（元素未损坏，改绑即恢复）\n",
		cr[0].El.ID(), cr[0].Stalls, cr[0].Updates, cr[0].FinalValue)
}
