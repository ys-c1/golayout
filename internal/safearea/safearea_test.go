package safearea

import (
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"golayout/internal/model"
)

type element struct {
	ID string  `json:"id"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	W  float64 `json:"w"`
	H  float64 `json:"h"`
}

type fixture struct {
	Name            string             `json:"name"`
	ScreenW         float64            `json:"screenW"`
	ScreenH         float64            `json:"screenH"`
	Elements        []element          `json:"elements"`
	MeasuredClipped []string           `json:"measuredClipped"`
	MeasuredRatio   map[string]float64 `json:"measuredRatio"`
}

func (f *fixture) layout() *model.Layout {
	l := model.NewLayout(len(f.Elements))
	for i, e := range f.Elements {
		l.Set(i, e.X, e.Y, e.W, e.H)
	}
	return l
}

func ids(f *fixture, idx []int) []string {
	out := make([]string, len(idx))
	for k, i := range idx {
		out[k] = f.Elements[i].ID
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	as, bs := append([]string{}, a...), append([]string{}, b...)
	sort.Strings(as)
	sort.Strings(bs)
	for i := range as {
		if as[i] != bs[i] {
			return false
		}
	}
	return true
}

// TestTables 四套配表：被裁集合与实测核对，面积占比误差每表一个数。
func TestTables(t *testing.T) {
	files, err := filepath.Glob("testdata/table*.json")
	if err != nil || len(files) != 4 {
		t.Fatalf("应有四套配表: files=%v err=%v", files, err)
	}
	sort.Strings(files)
	a := Example()
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var f fixture
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatal(err)
		}
		lay := f.layout()

		byDef := Clipped(lay, f.ScreenW, f.ScreenH, a)
		bySolve := Violations(lay, f.ScreenW, f.ScreenH, a, 64)

		// 被裁集合 == 安全区约束单独求解的违规集
		if !equalStrings(ids(&f, byDef), ids(&f, bySolve)) {
			t.Errorf("%s: 定义集 %v != 求解违规集 %v", f.Name, ids(&f, byDef), ids(&f, bySolve))
		}
		// 与实测被裁集合核对
		if !equalStrings(ids(&f, byDef), f.MeasuredClipped) {
			t.Errorf("%s: 被裁集 %v != 实测 %v", f.Name, ids(&f, byDef), f.MeasuredClipped)
		}

		l, tt, r, b := a.Rect(f.ScreenW, f.ScreenH)
		maxErr := 0.0
		for _, i := range byDef {
			e := f.Elements[i]
			got := Ratio(e.X, e.Y, e.W, e.H, l, tt, r, b)
			if d := math.Abs(got - f.MeasuredRatio[e.ID]); d > maxErr {
				maxErr = d
			}
		}
		t.Logf("%s 被裁=%v 面积占比最大误差=%.6f", f.Name, ids(&f, byDef), maxErr)
	}
}

// TestSetEquality 随机布局上验证：被裁集合 == 安全区约束单独求解的违规集。
// 元素都生成在屏内（必与安全区相交，因为安全区上下通栏、两侧仅留 4%/6%）。
func TestSetEquality(t *testing.T) {
	a := Example()
	rng := rand.New(rand.NewSource(1))
	for trial := 0; trial < 200; trial++ {
		w := 300 + rng.Float64()*200
		h := 500 + rng.Float64()*400
		n := 1 + rng.Intn(10)
		lay := model.NewLayout(n)
		for i := 0; i < n; i++ {
			bw := 10 + rng.Float64()*w
			bh := 10 + rng.Float64()*100
			bx := rng.Float64() * (w - math.Min(bw, w))
			by := rng.Float64() * (h - bh)
			lay.Set(i, bx, by, bw, bh)
		}
		if !equalInts(Clipped(lay, w, h, a), Violations(lay, w, h, a, 64)) {
			t.Fatalf("trial=%d 两集合不一致", trial)
		}
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
