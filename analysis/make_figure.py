#!/usr/bin/env python3
"""生成楔形可行域示意图 (analysis/wedge.svg)。
预算演示取值 s0=1px, w0=8px, H=16px；θ 取 25°–75° 以便看到带宽约束的竖直截线。"""
import math

# 画布与绘图区
W, Hc = 860, 560
L, R, T, B = 88, 30, 40, 78          # 左/右/上/下边距
PW, PH = W - L - R, Hc - T - B

TH0, TH1 = 25.0, 75.0                # x: 角度
P0, P1 = 0.0, 2.0                    # y: 像素宽 px
S0, W0, HB = 1.0, 8.0, 16.0          # 台阶预算、带宽预算、示例血条高度


def X(th):
    return L + (th - TH0) / (TH1 - TH0) * PW


def Y(p):
    return T + (P1 - p) / (P1 - P0) * PH


def p_step(th):                       # 台阶约束上界 p = s0/tanθ
    return S0 / math.tan(math.radians(th))


th_c = math.degrees(math.acos(W0 / HB))   # 带宽约束临界角 = 60°

# 曲线上的点
ths = [TH0 + i * 0.5 for i in range(int((TH1 - TH0) / 0.5) + 1)]
curve = "M " + " L ".join(f"{X(t):.1f} {Y(p_step(t)):.1f}" for t in ths)

# 楔形填充：从 (30°,0) 沿 x 轴到 θc，再沿台阶曲线回到 (30°, 曲线值)
ths_w = [30 + i * 0.5 for i in range(int((th_c - 30) / 0.5) + 1)]
wedge = (f"M {X(30):.1f} {Y(0):.1f} L "
         + " L ".join(f"{X(t):.1f} {Y(p_step(t)):.1f}" for t in ths_w)
         + f" L {X(th_c):.1f} {Y(0):.1f} Z")

# 轴刻度
xticks = [30, 40, 50, 60, 70]
yticks = [0, 0.5, 1.0, 1.5, 2.0]

grid = []
for t in xticks:
    grid.append(f'<line x1="{X(t):.1f}" y1="{T}" x2="{X(t):.1f}" y2="{T+PH}" class="grid"/>')
for p in yticks:
    grid.append(f'<line x1="{L}" y1="{Y(p):.1f}" x2="{L+PW}" y2="{Y(p):.1f}" class="grid"/>')

xt = "".join(
    f'<text x="{X(t):.1f}" y="{T+PH+22}" class="tick" text-anchor="middle">{t}°</text>'
    for t in xticks)
yt = "".join(
    f'<text x="{L-10}" y="{Y(p)+4:.1f}" class="tick" text-anchor="end">{p:g}</text>'
    for p in yticks)

# 四个 p=1 实测点
points = [
    (30, 1.0, "H16·30° / H24·30°", True, -150, -12),
    (60, 1.0, "H16·60°", False, -12, -10),
    (60, 1.0, "H24·60°", False, 10, 18),
]
pts = []
for t, p, name, ok, dx, dy in points:
    fill = "var(--good)" if ok else "var(--bad)"
    pts.append(
        f'<circle cx="{X(t):.1f}" cy="{Y(p):.1f}" r="6.5" fill="{fill}" '
        f'stroke="var(--surface)" stroke-width="2"/>')
    pts.append(
        f'<text x="{X(t)+dx:.1f}" y="{Y(p)+dy:.1f}" class="ptlabel">{name}</text>')

# p=2 空心点（同角度）
hollow = [(30, 2.0), (60, 2.0)]
for t, p in hollow:
    pts.append(f'<circle cx="{X(t):.1f}" cy="{Y(p):.1f}" r="6" fill="none" '
               f'stroke="var(--bad)" stroke-width="2"/>')

svg = f'''<svg viewBox="0 0 {W} {Hc}" role="img" aria-label="切角与像素宽平面上的楔形可行域">
  <defs>
    <marker id="arrow" markerWidth="9" markerHeight="9" refX="7" refY="4.5" orient="auto">
      <path d="M0,0 L9,4.5 L0,9 Z" fill="var(--axis)"/>
    </marker>
  </defs>
  <rect x="0" y="0" width="{W}" height="{Hc}" rx="10" fill="var(--surface)"/>
  {''.join(grid)}
  <!-- 楔形可行域 -->
  <path d="{wedge}" fill="var(--series1)" fill-opacity="0.16"
        stroke="var(--series1)" stroke-width="1.4"/>
  <!-- 台阶约束曲线 p = s0/tanθ -->
  <path d="{curve}" fill="none" stroke="var(--series1)" stroke-width="2.4"/>
  <!-- 带宽约束截线 θ = θc -->
  <line x1="{X(th_c):.1f}" y1="{T}" x2="{X(th_c):.1f}" y2="{T+PH}"
        stroke="var(--series2)" stroke-width="2" stroke-dasharray="7 5"/>
  <!-- 角度区间 30°–60° -->
  <line x1="{X(30):.1f}" y1="{T+PH}" x2="{X(60):.1f}" y2="{T+PH}"
        stroke="var(--axis)" stroke-width="2.4"/>
  <!-- 坐标轴 -->
  <line x1="{L}" y1="{T+PH}" x2="{L+PW+14}" y2="{T+PH}" stroke="var(--axis)"
        stroke-width="1.6" marker-end="url(#arrow)"/>
  <line x1="{L}" y1="{T+PH}" x2="{L}" y2="{T-12}" stroke="var(--axis)"
        stroke-width="1.6" marker-end="url(#arrow)"/>
  {xt}{yt}
  <text x="{L+PW/2}" y="{Hc-26}" class="axislabel" text-anchor="middle">切角 θ（切边与水平方向夹角）</text>
  <text x="26" y="{T+PH/2}" class="axislabel" text-anchor="middle"
        transform="rotate(-90 26 {T+PH/2})">像素宽 p (px)</text>
  <!-- 曲线标注 -->
  <text x="{X(37):.1f}" y="{Y(p_step(37))-10:.1f}" class="clabel" fill="var(--series1)">
    p = s₀/tanθ（台阶 s≤s₀）</text>
  <text x="{X(th_c)+8:.1f}" y="{T+18}" class="clabel" fill="var(--series2)">
    θ=θc=arccos(w₀/H)=60°（带宽 w≥w₀）</text>
  <text x="{X(45):.1f}" y="{Y(0.55):.1f}" class="clabel" fill="var(--series1)"
        text-anchor="middle">楔形可行域</text>
  {''.join(pts)}
  <!-- 图例 -->
  <g transform="translate({L+PW-232},{T+8})">
    <rect x="0" y="0" width="224" height="64" rx="8" fill="var(--surface)"
          stroke="var(--border)"/>
    <circle cx="16" cy="20" r="6" fill="var(--good)"/>
    <text x="30" y="24" class="legend">满足预算的实测点</text>
    <circle cx="16" cy="44" r="6" fill="var(--bad)"/>
    <text x="30" y="48" class="legend">越界实测点（实心 p=1，空心 p=2）</text>
  </g>
</svg>'''

html = f'''<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>楔形可行域示意图</title>
<style>
  .viz-root {{
    color-scheme: light;
    --surface: #fcfcfb; --text: #0b0b0b; --muted: #52514e;
    --axis: #52514e; --grid: #e1e0d9; --border: rgba(11,11,11,0.10);
    --series1: #2a78d6; --series2: #eb6834; --good: #1baf7a; --bad: #d03b3b;
  }}
  @media (prefers-color-scheme: dark) {{
    .viz-root {{
      color-scheme: dark;
      --surface: #1a1a19; --text: #f0efec; --muted: #c3c2b7;
      --axis: #c3c2b7; --grid: #2c2c2a; --border: rgba(255,255,255,0.10);
      --series1: #3987e5; --series2: #d95926; --good: #199e70; --bad: #e66767;
    }}
  }}
  body {{ margin:0; background: var(--surface); }}
  .viz-root {{ font: 13px system-ui, -apple-system, "Segoe UI", sans-serif;
               color: var(--text); max-width: 900px; margin: 0 auto; padding: 16px; }}
  svg {{ width: 100%; height: auto; }}
  .grid {{ stroke: var(--grid); stroke-width: 1; }}
  .tick {{ fill: var(--muted); font-variant-numeric: tabular-nums; }}
  .axislabel {{ fill: var(--text); font-weight: 600; }}
  .clabel {{ font-weight: 600; }}
  .ptlabel {{ fill: var(--text); font-weight: 600; }}
  .legend {{ fill: var(--muted); }}
</style>
</head>
<body class="viz-root">
{svg}
</body>
</html>'''

with open("/home/ys/feedback/uidreczz28fodQyWV8J/analysis/wedge.html", "w") as f:
    f.write(html)
with open("/home/ys/feedback/uidreczz28fodQyWV8J/analysis/wedge.svg", "w") as f:
    f.write(svg)
print("th_c =", th_c)
print("p(30)=", p_step(30), " p(60)=", p_step(60))
print("wrote analysis/wedge.html and analysis/wedge.svg")
