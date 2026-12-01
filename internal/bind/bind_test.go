package bind

import (
	"testing"
)

// 四组改名实验：字段、预期受影响元素数（直连+派生）、预期停帧数。
var groups = []Spec{
	{Renamed: "hp", OldName: "hp", NewName: "health", Frames: 12, RenameAt: 5, Seed: 1000},
	{Renamed: "hp_max", OldName: "hp_max", NewName: "max_health", Frames: 12, RenameAt: 5, Seed: 1000},
	{Renamed: "mp", OldName: "mp", NewName: "mana", Frames: 12, RenameAt: 5, Seed: 1000},
	{Renamed: "score", OldName: "score", NewName: "points", Frames: 12, RenameAt: 5, Seed: 1000},
}

func TestRenameGroups(t *testing.T) {
	for _, s := range groups {
		t.Run(s.Renamed, func(t *testing.T) {
			els := NewHUD()

			// —— 命题 3/4：受影响集合大小 == 按名读该字段的元素数 ——
			want := Affected(els, s.OldName)
			gotStalled := map[string]bool{}

			res := Run(els, s)
			expStalls := ExpectedStalls(s)
			for _, r := range res {
				// 未受影响元素：零停帧、每帧都更新。
				if r.Stalls != 0 {
					gotStalled[r.El.ID()] = true
				}
			}
			if len(gotStalled) != len(want) {
				t.Fatalf("[%s] 实测停更元素数=%d，按名推算=%d", s.Renamed, len(gotStalled), len(want))
			}
			for _, e := range want {
				if !gotStalled[e.ID()] {
					t.Fatalf("[%s] 元素 %s 应停更但实测正常", s.Renamed, e.ID())
				}
			}

			// —— 命题 2：停住的元素保持上一帧的值（逐帧相等），停帧数偏差为 0 ——
			for _, r := range res {
				if r.Stalls == 0 {
					if r.Updates != s.Frames {
						t.Fatalf("[%s] 元素 %s 未受影响却少更新: updates=%d", s.Renamed, r.El.ID(), r.Updates)
					}
					continue
				}
				if r.Stalls != expStalls {
					t.Fatalf("[%s] 元素 %s 停帧数偏差=%d（实测 %d，预期 %d）",
						s.Renamed, r.El.ID(), r.Stalls-expStalls, r.Stalls, expStalls)
				}
				if r.StallFrame != s.RenameAt {
					t.Fatalf("[%s] 元素 %s 首停帧=%d，应为改名帧 %d", s.Renamed, r.El.ID(), r.StallFrame, s.RenameAt)
				}
				if !r.HeldSame {
					t.Fatalf("[%s] 元素 %s 停住期间显示值发生变化，未保持上一帧: %v", s.Renamed, r.El.ID(), r.Held)
				}
			}
		})
	}
}

// TestDirectAndDerivedSplit 验证受影响集合可拆成直连与派生（间接来源）两组。
func TestDirectAndDerivedSplit(t *testing.T) {
	els := NewHUD()
	for _, s := range groups {
		aff := Affected(els, s.OldName)
		var direct, derived int
		for _, e := range aff {
			switch e.Kind() {
			case "直连":
				direct++
			case "派生":
				derived++
			}
		}
		if direct+derived != len(aff) {
			t.Fatalf("[%s] 直连+派生 != 总数", s.Renamed)
		}
	}
}

// TestRecovery 证明元素没坏：把绑定改成新名后立即恢复更新。
func TestRecovery(t *testing.T) {
	s := Spec{Renamed: "hp", OldName: "hp", NewName: "health", Frames: 12, RenameAt: 5, Seed: 1000}

	// 阶段一：旧绑定，第 5 帧起停更。
	els := NewHUD()
	res := Run(els, s)
	var bar *DirectElement
	var stalled Result
	for i, e := range els {
		if e.ID() == "血条" {
			bar = e.(*DirectElement)
			stalled = res[i]
		}
	}
	if stalled.Stalls != ExpectedStalls(s) || stalled.HeldSame == false {
		t.Fatalf("停更阶段不符合预期: stalls=%d heldSame=%v", stalled.Stalls, stalled.HeldSame)
	}
	frozen := bar.Current()

	// 阶段二：按接口通知把绑定字段改成新名，重跑同一时间线。
	// 统计在元素上累计，故用增量；改名帧之后数据源已按新名投递，改绑元素不应再停。
	bar.Field = "health"
	stallsBefore := bar.Stalls()
	updatesBefore := bar.Updates()
	res2 := Run([]Element{bar}, s)
	addedStalls := res2[0].Stalls - stallsBefore
	addedUpdates := res2[0].Updates - updatesBefore
	// 改名帧之前（0..RenameAt-1）数据源仍投旧名 hp，改绑成 health 的元素取不到，停 RenameAt 帧；
	// 改名帧之后（RenameAt..Frames-1）投新名 health，改绑元素全部命中，零新增停帧。
	if addedStalls != s.RenameAt {
		t.Fatalf("改绑后新增停帧=%d，应只在改名前窗口停 %d 帧", addedStalls, s.RenameAt)
	}
	if addedUpdates != s.Frames-s.RenameAt {
		t.Fatalf("改绑后改名窗口新增更新=%d，应为 %d", addedUpdates, s.Frames-s.RenameAt)
	}
	if bar.Current() == frozen {
		t.Fatal("改绑后显示值仍是冻结值，恢复失败")
	}

	// 干净核对：全新元素直接以新名绑定、全程投递新名，应零停帧且每帧更新。
	fresh := NewDirect("血条(新绑定)", "health", "hp")
	clean := Spec{Renamed: "hp", OldName: "hp", NewName: "health", Frames: 7, RenameAt: 0, Seed: 1000}
	cleanRes := Run([]Element{fresh}, clean)
	if cleanRes[0].Stalls != 0 || cleanRes[0].Updates != clean.Frames {
		t.Fatalf("新绑定实例应零停帧: stalls=%d updates=%d", cleanRes[0].Stalls, cleanRes[0].Updates)
	}
}

// TestUnrelatedElementUnaffected 不读改名字段的元素全程正常（对照组）。
func TestUnrelatedElementUnaffected(t *testing.T) {
	s := groups[0] // 改名 hp
	els := NewHUD()
	res := Run(els, s)
	for _, r := range res {
		if r.El.ID() == "护盾条" { // 只读 shield，与 hp 无关
			if r.Stalls != 0 || r.Updates != s.Frames {
				t.Fatalf("对照组元素被误伤: stalls=%d updates=%d", r.Stalls, r.Updates)
			}
		}
	}
}
