// 血条跟随横向漂移的端到端矩阵仿真。
//
// 三维锚点到屏幕像素的完整齐次链路（两条链路各自独立实现）：
//
//	p_clip = M·V·P_w   （投影矩阵 M 含平移列 t_x，外参 V 两条链路同源）
//	p_ndc  = p_clip / p_clip.w
//	x_s    = o + S·(ndc_x + 1)，S=W/2，o 为视口原点（像素）
//
// 相机空间锚点 p_c=(x_c, y_c, -d)，令 tanθ = x_c/d。展开含平移分量的
// 矩阵后：
//
//	ndc_x = f_n·tanθ - t_x
//	x_ren = (o_ren + S_ren) - S_ren·t_x + S_ren·f_n·tanθ
//	      = c + f_ren·tanθ        （同源校准：主点 c = o_ren+S_ren-S_ren·t_x）
//
// 渲染路径与 HUD 路径共用同一个 M（f_n、t_x 相同），但 HUD 画布的视口
// 缩放 S_hud 来自另一套坐标系（世界空间画布按锚点深度 d 标定），
// 与矩阵平移分量不同源：S_hud(d) = S_ren·(1-κd)。只要主点校准仍成立
// （θ=0 两链路重合），加性常量全部对消，漂移只剩焦距项：
//
//	D(d,θ) = x_hud - x_ren = (S_hud-S_ren)·f_n·tanθ
//	       = Δ(d)·tanθ，Δ(d) = -κ·d·f_ren（像素）
//
// 矩阵运算用 float32（与着色器/客户端布局一致），解析公式用 float64，
// 二者之差即与真机实测同口径的“像素偏差（残差）”。
package main

import (
	"fmt"
	"math"
	"os"
)

const (
	deg2rad = math.Pi / 180.0

	vfovDeg = 60.0  // 垂直视场角
	hPix    = 1920  // 渲染目标宽（像素）
	vPix    = 1080  // 渲染目标高（像素）
	kappa   = 1.0 / 600.0 // 每米深度的视口缩放失配：6 m 处 1%，12 m 处 2%
	headH   = 1.8   // 头顶锚点高度（米）

	driftLimitPx = 2.0
)

// Mat4 是列主序 4×4 矩阵（m[col][row]），与 GPU 常量布局一致，float32。
type Mat4 [4][4]float32

func (m Mat4) mul(v [4]float32) [4]float32 {
	var out [4]float32
	for r := 0; r < 4; r++ {
		var s float32
		for c := 0; c < 4; c++ {
			s += m[c][r] * v[c]
		}
		out[r] = s
	}
	return out
}

// perspectiveOffaxis 构造含平移分量的透视投影矩阵（OpenGL 风格）。
// m[2][0]=(r+l)/(r-l)=t_x 即矩阵的平移分量；t_x=0 退化为对称视锥。
func perspectiveOffaxis(l, r, b, t, near, far float32) Mat4 {
	return Mat4{
		{2 * near / (r - l), 0, 0, 0},
		{0, 2 * near / (t - b), 0, 0},
		{(r + l) / (r - l), (t + b) / (t - b), -(far + near) / (far - near), -1},
		{0, 0, -2 * far * near / (far - near), 0},
	}
}

func f32(x float64) float32 { return float32(x) }

// headPoint 构造深度 d、水平偏角 yawDeg 处的头顶锚点（相机空间，齐次）。
func headPoint(d, yawDeg float64) [4]float32 {
	th := yawDeg * deg2rad
	return [4]float32{f32(d * math.Sin(th)), f32(headH), f32(-d * math.Cos(th)), 1}
}

// ndcX 跑完整齐次变换并做透视除法，返回 NDC x。
func ndcX(m Mat4, p [4]float32) float32 {
	clip := m.mul(p)
	return clip[0] / clip[3]
}

// screenX 视口映射：x = o + S·(ndc+1)，S=W/2。
func screenX(ndc float32, originXPx, halfWidthPx float32) float32 {
	return originXPx + halfWidthPx*(ndc+1)
}

// focalPx 像素焦距（方形像素，水平/垂直相等）。
func focalPx() float64 { return float64(vPix) * 0.5 / math.Tan(vfovDeg*0.5*deg2rad) }

// analyticDrift 解析公式 D(d,θ)=Δ(d)·tanθ，Δ(d)=-κ·d·f。
func analyticDrift(d, yawDeg float64) float64 {
	return -kappa * d * focalPx() * math.Tan(yawDeg*deg2rad)
}

type row struct {
	d, yaw            float64
	ren, hud          float32
	simDrift, analytic float64
	residual           float64
	overLimit          bool
}

// runCase 在给定平移分量 tX（NDC）下跑一组视角/距离，返回八行结果。
func runCase(tX float32) []row {
	near, far := f32(0.1), f32(500.0)
	top := near * f32(math.Tan(vfovDeg*0.5*deg2rad))
	right := top * f32(float64(hPix)/float64(vPix))

	// 由 t_x 反推非对称左右裁面：(r+l)/(r-l)=t_x。
	l := right * (tX - 1)
	r := right * (tX + 1)
	m := perspectiveOffaxis(l, r, -top, top, near, far)

	sRen := f32(hPix) * 0.5
	c := f32(hPix) * 0.5 // 共享主点：屏幕中心 960 px
	// 同源校准：光轴（ndc=-t_x）必须落在主点 c，据此反解视口原点 o。
	oRen := c - sRen*(1-tX)

	distances := []float64{6, 12}
	angles := []float64{0, 10, 20, 30}

	var rows []row
	for _, d := range distances {
		// HUD 视口缩放与矩阵平移分量不同源：按深度重标定。
		sHud := sRen * f32(1.0-kappa*d)
		oHud := c - sHud*(1-tX) // 主点校准保持成立 → θ=0 漂移必须为 0
		for _, yaw := range angles {
			p := headPoint(d, yaw)
			nx := ndcX(m, p)
			ren := screenX(nx, oRen, sRen)
			hud := screenX(nx, oHud, sHud)
			sim := float64(hud - ren)
			ana := analyticDrift(d, yaw)
			rows = append(rows, row{
				d: d, yaw: yaw, ren: ren, hud: hud,
				simDrift: sim, analytic: ana, residual: sim - ana,
				overLimit: math.Abs(sim) > driftLimitPx,
			})
		}
	}
	return rows
}

func printTable(title string, rows []row) {
	fmt.Println(title)
	fmt.Println("| 距离 d(m) | 视角 θ(°) | 渲染路径 x(px) | HUD 路径 x(px) | 仿真漂移(px) | 公式 Δ·tanθ(px) | 残差(px) | >2px |")
	fmt.Println("|---:|---:|---:|---:|---:|---:|---:|:---:|")
	for _, r := range rows {
		flag := ""
		if r.overLimit {
			flag = "⚠️ 超差"
		}
		fmt.Printf("| %.0f | %.0f | %.3f | %.3f | %+.4f | %+.4f | %+.5f | %s |\n",
			r.d, r.yaw, r.ren, r.hud, r.simDrift, r.analytic, r.residual, flag)
	}
	fmt.Println()
}

func main() {
	f := focalPx()
	fmt.Println("# 血条横向漂移：端到端矩阵仿真 vs 解析公式")
	fmt.Println()
	fmt.Printf("相机 vfov=%.0f°，目标 %dx%d，像素焦距 f=%.3f px，κ=%.6f /m，阈值 %.0f px\n\n",
		vfovDeg, hPix, vPix, f, kappa, driftLimitPx)

	// 情形一：对称视锥（t_x=0, o=0），隔离“视口缩放不同源”这一单一变量。
	rowsSym := runCase(0)
	printTable("## 情形一：对称视锥 t_x=0（基线）", rowsSym)

	// 情形二：非对称视锥 t_x=0.1，平移分量与视口原点同源校准。
	// 若漂移公式不变，即证明平移分量本身无辜，残差只来自缩放不同源。
	rowsOff := runCase(0.1)
	printTable("## 情形二：非对称视锥 t_x=0.1（平移分量与视口原点同源校准）", rowsOff)

	fmt.Println("## 漂移 ≤ 2 px 的视角区间：|θ| ≤ θ_max(d)=arctan(2/(κ·d·f))")
	for _, d := range []float64{3, 6, 9, 12, 15} {
		delta := kappa * d * f
		thetaMax := math.Atan(driftLimitPx/delta) / deg2rad
		fmt.Printf("- d=%2.0f m：|Δ(d)|=κ·d·f=%6.3f px，θ∈[-%.2f°, +%.2f°]\n",
			d, delta, thetaMax, thetaMax)
	}

	fmt.Println()
	fmt.Println("## 超差清单（|漂移|>2 px）：视角 / 距离 / 像素偏差")
	n := 0
	for _, r := range rowsSym {
		if r.overLimit {
			n++
			fmt.Printf("- d=%.0f m, θ=%.0f°：漂移 %+.3f px（公式 %+.3f px，残差 %+.5f px）\n",
				r.d, r.yaw, r.simDrift, r.analytic, r.residual)
		}
	}
	if n == 0 {
		fmt.Println("（无）")
	}

	csv, err := os.Create("drift_measurements.csv")
	if err != nil {
		panic(err)
	}
	defer csv.Close()
	fmt.Fprintln(csv, "case,distance_m,yaw_deg,render_x_px,hud_x_px,sim_drift_px,analytic_px,residual_px,over_2px")
	for _, r := range rowsSym {
		fmt.Fprintf(csv, "symmetric,%.0f,%.0f,%.4f,%.4f,%.4f,%.4f,%.6f,%v\n",
			r.d, r.yaw, r.ren, r.hud, r.simDrift, r.analytic, r.residual, r.overLimit)
	}
	for _, r := range rowsOff {
		fmt.Fprintf(csv, "offaxis_t0.1,%.0f,%.0f,%.4f,%.4f,%.4f,%.4f,%.6f,%v\n",
			r.d, r.yaw, r.ren, r.hud, r.simDrift, r.analytic, r.residual, r.overLimit)
	}
}
