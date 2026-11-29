package main

import (
	"math"
	"testing"
)

const tol = 1e-9

// 拐点误差的两种表达式恒等: e0=x0(k1-s)=(M-x0)(s-k2)
func TestErrorIdentity(t *testing.T) {
	g := group{"t", 200, 1000}
	s := g.W / g.M
	k1, x0 := 1.0, 5.0
	y0 := k1 * x0
	k2 := (g.W - y0) / (g.M - x0)
	lhs := x0 * (k1 - s)
	rhs := (g.M - x0) * (s - k2)
	if math.Abs(lhs-rhs) > tol {
		t.Fatalf("e0 identity broken: %v != %v", lhs, rhs)
	}
	if math.Abs(lhs-4.0) > tol {
		t.Fatalf("G1 e0 want 4 got %v", lhs)
	}
}

// 锥的四个顶点(G1, eps=10)全部落在可行域内, 域内任取一点三条边界均满足
func TestConeVerticesG1(t *testing.T) {
	g := group{"t", 200, 1000}
	s := g.W / g.M
	verts := []struct{ x, e float64 }{
		{0, 0},          // V0 退化点(线性映射)
		{0, 10},         // V1 截点(B2 面与 x0=0)
		{50, 10},        // V2 B1 与 B2 交点: x0=eps/(1-s)
		{g.M, 0},        // V3 退化边终点
	}
	for _, p := range verts {
		if !(p.e >= -tol) ||
			!(p.e <= eps+tol) ||
			!(p.e <= s*(g.M-p.x)+tol) {
			t.Fatalf("vertex (%v,%v) outside cone", p.x, p.e)
		}
	}
	// 域内一点: x0=5, e0=4 => k1=s+e0/x0=1, k2=s-e0/(M-x0)
	x0, e0 := 5.0, 4.0
	k1 := s + e0/x0
	k2 := s - e0/(g.M-x0)
	if k1 < 1/delta || math.Abs(e0) > eps || k2 < 0 {
		t.Fatalf("interior point rejected: k1=%v k2=%v", k1, k2)
	}
}

// 下界 e*=D-1 四组核对
func TestLowerBound(t *testing.T) {
	cases := []struct {
		g       group
		wantE   float64
		feasible bool
	}{
		{group{"G1", 200, 1000}, 4.0, true},
		{group{"G2", 200, 10000}, 49.0, false},
		{group{"G3", 320, 10000}, 30.25, false},
		{group{"G4", 320, 1000}, 2.125, true},
	}
	for _, c := range cases {
		D := c.g.M / c.g.W
		eStar := D - 1
		if math.Abs(eStar-c.wantE) > tol {
			t.Fatalf("%s e* want %v got %v", c.g.name, c.wantE, eStar)
		}
		if (eStar <= eps) != c.feasible {
			t.Fatalf("%s feasibility mismatch", c.g.name)
		}
		// 最优点 k2 必须非负 => B3 不卡下界, 条件 D<=W
		k1s, x0s := 1.0, D
		y0 := k1s * x0s
		k2 := (c.g.W - y0) / (c.g.M - x0s)
		if k2 < -tol {
			t.Fatalf("%s B3 binds at optimum unexpectedly", c.g.name)
		}
	}
}

// 线性死区/顶格区实测值
func TestLinearZones(t *testing.T) {
	want := []struct {
		g                       group
		dead, pin, pinWidth     int
	}{
		{group{"G1", 200, 1000}, 2, 998, 3},
		{group{"G2", 200, 10000}, 24, 9975, 26},
		{group{"G3", 320, 10000}, 15, 9985, 16},
		{group{"G4", 320, 1000}, 1, 999, 2},
	}
	for _, c := range want {
		dead, pin := linearDead(c.g), linearPin(c.g)
		if dead != c.dead || pin != c.pin || int(c.g.M)-pin+1 != c.pinWidth {
			t.Fatalf("%s zones got dead=%d pin=%d width=%d", c.g.name, dead, pin, int(c.g.M)-pin+1)
		}
	}
}

// B3 专项: x0>W 且预算放宽到 W 时 k2 转负
func TestB3Cross(t *testing.T) {
	g := group{"t", 200, 1000}
	v := evaluateRelaxed(g, candidate{"d", 1, 210}, g.W)
	if v.b3 || v.k2 >= 0 {
		t.Fatalf("B3 should be crossed, k2=%v", v.k2)
	}
}
