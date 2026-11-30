// Command foldcheck 复算面板折叠的裁剪不匹配，并用无损录屏逐帧核对。
//
// 流程：按模型渲染每一帧 → 无损编码 → 用 ffmpeg 解码 → 只凭像素量出
// 面板内容顶边 → 与模型露出量逐帧比对，超出 1 像素的帧标出。
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"golayout/internal/fold"
)

const (
	duration = 0.25 // 折叠时长，秒
	fps      = 60   // 录屏帧率
	tolPx    = 1.0  // 容差，像素
)

var heights = []float64{120, 180, 240, 360}

type heightSummary struct {
	PanelH       float64 `json:"panel_h"`
	PeakProgress float64 `json:"peak_progress"`
	PeakModelPx  int     `json:"peak_model_px"`
	PeakActualPx int     `json:"peak_actual_px"`
	Plo          float64 `json:"p_lo"`
	Phi          float64 `json:"p_hi"`
	StartMS      float64 `json:"clean_window_start_ms"`
	EndMS        float64 `json:"clean_window_end_ms"`
	CleanTotalMS float64 `json:"clean_total_ms"`
	OverFrames   int     `json:"frames_with_reveal_over_1px"`
	MaxAbsDiff   int     `json:"max_measured_vs_model_diff_px"`
	Video        string  `json:"video"`
	PeakFramePNG string  `json:"peak_frame_png"`
}

type summary struct {
	DurationS float64         `json:"duration_s"`
	FPS       int             `json:"fps"`
	Tolerance float64         `json:"tolerance_px"`
	FrameRows int             `json:"frame_rows"`
	Mismatch  string          `json:"video_vs_model_mismatch"`
	Heights   []heightSummary `json:"heights"`
}

func main() {
	outDir := flag.String("out", "artifacts/fold", "输出目录")
	ffmpeg := flag.String("ffmpeg", "ffmpeg", "ffmpeg 可执行文件")
	flag.Parse()
	if err := run(*outDir, *ffmpeg); err != nil {
		fmt.Fprintln(os.Stderr, "foldcheck:", err)
		os.Exit(1)
	}
}

func run(outDir, ffmpeg string) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	sm := summary{DurationS: duration, FPS: fps, Tolerance: tolPx}

	fmt.Println("== 示例：H=240, p=0.5，裁剪矩形与内容矩形 ==")
	clip, err := fold.ClipRect(fold.PanelX, fold.CreaseY, fold.PanelW, 240, 0.5)
	if err != nil {
		return err
	}
	content, err := fold.ContentRect(fold.PanelX, fold.CreaseY, fold.PanelW, 240, 0.5)
	if err != nil {
		return err
	}
	cl, ch := fold.RowSpan(clip.Y, clip.H)
	dl, dh := fold.RowSpan(content.Y, content.H)
	fmt.Printf("裁剪矩形 x=%.0f y=%.0f w=%.0f h=%.0f，行 [%d,%d)\n", clip.X, clip.Y, clip.W, clip.H, cl, ch)
	fmt.Printf("内容矩形 x=%.0f y=%.0f w=%.0f h=%.0f，行 [%d,%d)\n", content.X, content.Y, content.W, content.H, dl, dh)
	fmt.Printf("露出高度 = 内容顶边 - 裁剪顶边 = %.0f - %.0f = %.0f px\n\n", content.Y, clip.Y, content.Y-clip.Y)

	fmt.Println("== 一像素容差的进度窗口（T=0.25s）==")
	fmt.Printf("%5s %13s %13s %12s %12s %12s\n", "H", "p_lo", "p_hi", "t_lo/ms", "t_hi/ms", "fps_needed")
	all := make([]fold.FrameRow, 0, 64)
	for i, h := range heights {
		w, err := fold.ForTolerance(h, tolPx)
		if err != nil {
			return err
		}
		sm.Heights = append(sm.Heights, heightSummary{
			PanelH: h, Plo: w.Lo, Phi: w.Hi,
			StartMS: w.Lo * duration * 1000, EndMS: w.Hi * duration * 1000,
			CleanTotalMS: 2 * w.Lo * duration * 1000,
			Video:        videoName(h), PeakFramePNG: peakPNGName(h),
		})
		fmt.Printf("%5.0f %13.9f %13.9f %12.6f %12.6f %12.3f\n", h, w.Lo, w.Hi,
			w.Lo*duration*1000, w.Hi*duration*1000, 1/(w.Lo*duration))
		_ = i
	}
	fmt.Println()

	for i, h := range heights {
		rows, err := measureHeight(outDir, ffmpeg, h)
		if err != nil {
			return err
		}
		all = append(all, rows...)
		hs := &sm.Heights[i]
		for _, r := range rows {
			if r.ActualPx >= hs.PeakActualPx {
				hs.PeakActualPx = r.ActualPx
				hs.PeakModelPx = r.ModelPx
				hs.PeakProgress = r.Progress
			}
			if r.Flag {
				hs.OverFrames++
			}
			if d := abs(r.Diff); d > hs.MaxAbsDiff {
				hs.MaxAbsDiff = d
			}
		}
		if err := writePeakPNG(outDir, h, hs.PeakProgress); err != nil {
			return err
		}
		if err := writeCorrectPNG(outDir, h, hs.PeakProgress); err != nil {
			return err
		}
	}

	sm.FrameRows = len(all)
	maxDiff := 0
	for _, r := range all {
		if d := abs(r.Diff); d > maxDiff {
			maxDiff = d
		}
	}
	if maxDiff > 1 {
		sm.Mismatch = "有帧的像素测量与模型相差超过 1 像素"
	} else {
		sm.Mismatch = "无：全部帧的像素测量与模型相差不超过 1 像素"
	}

	var csvBuf bytes.Buffer
	if err := fold.WriteFrameCSV(&csvBuf, all); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "measurements.csv"), csvBuf.Bytes(), 0o644); err != nil {
		return err
	}
	b, err := json.MarshalIndent(sm, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "summary.json"), append(b, '\n'), 0o644); err != nil {
		return err
	}
	return printReport(sm, all, outDir)
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func videoName(h float64) string   { return fmt.Sprintf("fold_H%03.0f.mkv", h) }
func peakPNGName(h float64) string { return fmt.Sprintf("peak_H%03.0f.png", h) }

func writePeakPNG(outDir string, h, p float64) error {
	return snapshot(outDir, peakPNGName(h), h, p, true)
}

func writeCorrectPNG(outDir string, h, p float64) error {
	return snapshot(outDir, strings.Replace(peakPNGName(h), "peak_", "correct_", 1), h, p, false)
}

// snapshot 存一帧静图：正确实现（content 与裁剪等高）用于对照。
func snapshot(outDir, name string, h, p float64, buggy bool) error {
	buf := fold.NewScene()
	if err := fold.DrawFrame(buf, h, p, buggy); err != nil {
		return err
	}
	img := image.NewRGBA(image.Rect(0, 0, fold.FrameW, fold.FrameH))
	for y := 0; y < fold.FrameH; y++ {
		for x := 0; x < fold.FrameW; x++ {
			c, _ := fold.PxAt(buf, x, y)
			img.Set(x, y, color.RGBA{R: c[0], G: c[1], B: c[2], A: 255})
		}
	}
	f, err := os.Create(filepath.Join(outDir, name))
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

// measureHeight 渲染并核对一个面板高度：先编码成无损录像，再解码逐帧量。
func measureHeight(outDir, ffmpeg string, h float64) ([]fold.FrameRow, error) {
	frames, err := fold.Frames(h, duration, fps)
	if err != nil {
		return nil, err
	}
	raw := make([][]byte, 0, len(frames))
	for _, f := range frames {
		buf := fold.NewScene()
		if err := fold.DrawFrame(buf, h, f.Progress, true); err != nil {
			return nil, err
		}
		raw = append(raw, buf)
	}
	video := filepath.Join(outDir, videoName(h))
	if err := encodeRaw(ffmpeg, video, raw); err != nil {
		return nil, err
	}
	decoded, err := decodeRaw(ffmpeg, video)
	if err != nil {
		return nil, err
	}
	if len(decoded) != len(raw) {
		return nil, fmt.Errorf("%s: 解码得到 %d 帧，应为 %d 帧", video, len(decoded), len(raw))
	}
	for i := range raw {
		if !bytes.Equal(decoded[i], raw[i]) {
			return nil, fmt.Errorf("%s: 第 %d 帧解码后与渲染不一致，录像不是无损的", video, i)
		}
	}
	rows := make([]fold.FrameRow, 0, len(frames))
	for i, f := range frames {
		m, err := fold.Measure(decoded[i], h, f.Progress)
		if err != nil {
			return nil, fmt.Errorf("%s 第 %d 帧: %w", video, i, err)
		}
		rows = append(rows, fold.CompareRow(h, f.Frame, f.Progress, f.Time, f.Reveal, m.Exposed))
	}
	return rows, nil
}

func encodeRaw(ffmpeg, path string, frames [][]byte) error {
	args := []string{
		"-y", "-loglevel", "error",
		"-f", "rawvideo", "-pix_fmt", "rgb24",
		"-s", fmt.Sprintf("%dx%d", fold.FrameW, fold.FrameH),
		"-r", strconv.Itoa(fps), "-i", "-",
		"-c:v", "ffv1", "-pix_fmt", "bgr0", path,
	}
	cmd := exec.Command(ffmpeg, args...)
	var in, stderr bytes.Buffer
	for _, f := range frames {
		in.Write(f)
	}
	cmd.Stdin = &in
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg 编码 %s: %v: %s", path, err, stderr.String())
	}
	return nil
}

func decodeRaw(ffmpeg, path string) ([][]byte, error) {
	cmd := exec.Command(ffmpeg, "-loglevel", "error", "-i", path, "-f", "rawvideo", "-pix_fmt", "rgb24", "-")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg 解码 %s: %v", path, err)
	}
	size := fold.FrameW * fold.FrameH * 3
	if len(out)%size != 0 {
		return nil, fmt.Errorf("%s: 解码输出 %d 字节不是整帧", path, len(out))
	}
	frames := make([][]byte, 0, len(out)/size)
	for off := 0; off < len(out); off += size {
		frames = append(frames, out[off:off+size])
	}
	return frames, nil
}

func printReport(s summary, rows []fold.FrameRow, outDir string) error {
	fmt.Println("== 逐帧录屏核对 ==")
	fmt.Printf("%5s %10s %10s %10s %10s %9s %8s\n", "H", "峰值进度", "帧峰值/px", "实测峰值", "模型峰值", "超1px帧", "测量差")
	for _, h := range s.Heights {
		fmt.Printf("%5.0f %10.6f %10.3f %10d %10d %9d %8d\n", h.PanelH, h.PeakProgress,
			h.PanelH*h.PeakProgress*(1-h.PeakProgress), h.PeakActualPx, h.PeakModelPx,
			h.OverFrames, h.MaxAbsDiff)
	}
	fmt.Println()

	fmt.Println("== 超一像素的帧：高度、进度、实测露出与超出量 ==")
	fmt.Printf("%5s %5s %10s %8s %8s %8s %8s\n", "H", "帧", "进度", "实测", "模型", "测量差", "超出")
	n := 0
	for _, r := range rows {
		if !r.Flag {
			continue
		}
		n++
		fmt.Printf("%5.0f %5d %10.6f %8d %8d %8d %8d\n", r.PanelH, r.Frame, r.Progress,
			r.ActualPx, r.ModelPx, r.Diff, r.Exceed)
	}
	if n == 0 {
		fmt.Println("（无）")
	}
	fmt.Printf("\n逐帧共 %d 行；像素测量与模型的最大差 %d 像素；%s\n", s.FrameRows, maxDiffAll(rows), s.Mismatch)
	fmt.Printf("输出目录：%s（measurements.csv、summary.json、fold_H*.mkv、peak_H*.png）\n", outDir)
	return nil
}

func maxDiffAll(rows []fold.FrameRow) int {
	m := 0
	for _, r := range rows {
		if d := abs(r.Diff); d > m {
			m = d
		}
	}
	return m
}
