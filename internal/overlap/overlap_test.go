package overlap

import (
	"math"
	"path/filepath"
	"testing"

	"golayout/api"
)

func opt() api.Options { return api.DefaultOptions() }

// TestCounterexampleInvariants 反例：宽度和超过容器时，宽度子系统必无解，
// 且理论最小重叠量恰为名义宽度和减容器宽。
func TestCounterexampleInvariants(t *testing.T) {
	c := &Case{
		ID: "CE", ContainerW: 375,
		Boxes:      []Box{{X: 0, W: 200}, {X: 175, W: 200}},
		RightBound: true,
	}
	cs := BuildConstraints(c)
	res, _ := WidthOnlySolve(cs, 2, c.ContainerW, opt())
	if res <= opt().Epsilon {
		t.Fatalf("宽度子系统应无解，残差=%v", res)
	}
	nominal := NominalWidthSum(c)
	if math.Abs(nominal-c.ContainerW-25) > 1e-6 {
		t.Fatalf("理论最小重叠应为 25px，得 %v", nominal-c.ContainerW)
	}
	// 全约束里位置约束自洽，但几何上仍实测到重叠。
	l := api.NewLayout(2)
	_, _ = api.Solve(cs, l, opt())
	pairs, px := MeasureOverlap(l)
	if len(pairs) == 0 || px <= 0 {
		t.Fatal("无约束冲突的配表也必须实测到重叠")
	}
}

// TestClassifyFourCases 四套配表的两类判定与实测相扣。
func TestClassifyFourCases(t *testing.T) {
	want := map[string]Class{
		"T1": NoOverlap,
		"T2": Conflict,
		"T3": Overwidth,
		"T4": Conflict,
	}
	for _, f := range []string{
		"T1_fit_clean.json",
		"T2_conflict.json",
		"T3_overwidth.json",
		"T4_conflict_gap.json",
	} {
		c, err := LoadCase(filepath.Join("..", "..", "testdata", "cases", f))
		if err != nil {
			t.Fatal(err)
		}
		r := Classify(c, opt())
		if r.Class != want[c.ID] {
			t.Fatalf("%s 期望 %s，实得 %s（宽度残差=%v 全残差=%v）",
				c.ID, want[c.ID], r.Class, r.WidthResid, r.FullResid)
		}
		// 实测必须和分类一致：A/B 类都得真的有重叠，无重叠类不得有重叠。
		if r.Class == NoOverlap && r.OverlapPairs != 0 {
			t.Fatalf("%s 判定无重叠却实测到 %d 对", c.ID, r.OverlapPairs)
		}
		if r.Class != NoOverlap && r.OverlapPairs == 0 {
			t.Fatalf("%s 判定 %s 却没实测到重叠", c.ID, r.Class)
		}
		// B 类：名义宽度左贴边排布的重叠量必须等于理论最小重叠量（超宽量）。
		// 全约束求解后的实测几何受投影缩水影响，只要求确实存在重叠。
		if r.Class == Overwidth && math.Abs(r.PackedPx-r.Excess) > 1e-6 {
			t.Fatalf("%s 贴边排布重叠 %.3fpx 应等于理论下限 %.3fpx", c.ID, r.PackedPx, r.Excess)
		}
		// A 类：宽度必须放得下，即宽度子系统可解。
		if r.Class == Conflict && r.WidthResid > opt().Epsilon {
			t.Fatalf("%s 冲突类的宽度子系统不该无解", c.ID)
		}
		t.Logf("%s: %s 名义宽度和=%.0f/%.0f 超宽=%.1f 宽度残差=%.2e 全残差=%.2e 求解器重叠=%d对/%.2fpx 贴边重叠=%.2fpx",
			c.ID, r.Class, r.NominalWidth, r.ContainerW, r.Excess,
			r.WidthResid, r.FullResid, r.OverlapPairs, r.OverlapPx, r.PackedPx)
	}
}

// TestWidthSubsystemSeparation 改位置约束消不掉 B 类：宽度子系统只含 5 条
// 固定宽度约束，删任何位置约束都动不到它们，超宽时必然无解。
func TestWidthSubsystemSeparation(t *testing.T) {
	c, err := LoadCase(filepath.Join("..", "..", "testdata", "cases", "T3_overwidth.json"))
	if err != nil {
		t.Fatal(err)
	}
	cs := BuildConstraints(c)
	sub := WidthSubsystem(cs, 5)
	if len(sub) != 5 {
		t.Fatalf("应抽出 5 条宽度约束，得 %d", len(sub))
	}
	res, _ := WidthOnlySolve(cs, 5, c.ContainerW, opt())
	if res <= opt().Epsilon {
		t.Fatal("超宽表的宽度子系统必须无解")
	}
	if math.Abs(NominalWidthSum(c)-400) > 1e-6 {
		t.Fatalf("名义宽度和应为 400px，得 %v", NominalWidthSum(c))
	}
}
