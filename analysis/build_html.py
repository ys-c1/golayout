# -*- coding: utf-8 -*-
"""
生成独立可交互 HTML（内联 SVG + 原生 JS，零外部依赖）-> artifacts/spacing_band.html
含：十字线 tooltip（三条线全系列读数）、实测点 24px+ 命中区与焦点态、
    明暗双模式色板、表格视图。数据来自 spacing_data.json。
运行：python3 -I analysis/build_html.py
"""
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.join(HERE, os.pardir)
DATA = os.path.join(ROOT, "artifacts", "spacing_data.json")
OUT = os.path.join(ROOT, "artifacts", "spacing_band.html")

with open(DATA, encoding="utf-8") as f:
    d = json.load(f)

r = d["params"]["r_px"]
alpha = d["params"]["alpha"]
Wb = d["params"]["W_break"]
k = d["slope_interval"]["k_pick"]
rows = d["measured"]

# ---- SVG 几何（viewBox 坐标）----
ML, MR, MT, MB = 78, 30, 60, 56
W_PX, H_PX = 980, 560
PW, PH = W_PX - ML - MR, H_PX - MT - MB
X0, X1 = 200.0, 2700.0
Y0, Y1 = -8.0, 90.0


def X(w):
    return ML + (w - X0) / (X1 - X0) * PW


def Y(g):
    return MT + (Y1 - g) / (Y1 - Y0) * PH


def pts(fn, n=80, w0=X0, w1=X1):
    step = (w1 - w0) / (n - 1)
    return " ".join(f"{X(w0 + i * step):.1f},{Y(fn(w0 + i * step)):.1f}" for i in range(n))


line_lo = pts(lambda w: r)
line_hi = pts(lambda w: alpha * w)
line_curve = pts(lambda w: k * w)

# 带多边形（Wb 到 X1）
band = (
    f"M{X(Wb):.1f},{Y(r):.1f} "
    + " ".join(f"L{X(w):.1f},{Y(alpha * w):.1f}"
               for w in [X1 * i / 12 for i in range(1, 13)])
    + f" L{X(X1):.1f},{Y(r):.1f} Z"
)

# 网格 + 刻度
xticks = [500, 1000, 1500, 2000, 2500]
yticks = [0, 10, 20, 30, 40, 50, 60, 70, 80, 90]
grid_svg = []
for t in xticks:
    grid_svg.append(
        f'<line x1="{X(t):.1f}" y1="{MT}" x2="{X(t):.1f}" y2="{MT + PH}" class="grid"/>')
    grid_svg.append(
        f'<text x="{X(t):.1f}" y="{MT + PH + 20:.1f}" class="tick" text-anchor="middle">{t}</text>')
for t in yticks:
    grid_svg.append(
        f'<line x1="{ML}" y1="{Y(t):.1f}" x2="{ML + PW}" y2="{Y(t):.1f}" class="grid"/>')
    grid_svg.append(
        f'<text x="{ML - 10}" y="{Y(t) + 4:.1f}" class="tick" text-anchor="end">{t}</text>')
grid_svg = "\n".join(grid_svg)

# 实测点
point_svg = []
for i, row in enumerate(rows):
    cx, cy = X(row["W"]), Y(row["g_meas"])
    oob = row["deviation_px"] > 0
    cls = "pt-oob" if oob else "pt-in"
    shape = (
        f'<rect x="{cx - 7:.1f}" y="{cy - 7:.1f}" width="14" height="14" rx="2" '
        f'transform="rotate(45 {cx:.1f} {cy:.1f})" class="{cls}"/>'
        if oob else
        f'<circle cx="{cx:.1f}" cy="{cy:.1f}" r="7" class="{cls}"/>'
    )
    point_svg.append(f'''
    <g class="pt-group" tabindex="0" role="button" aria-label="实测点 W={row["W"]:g} g={row["g_meas"]:g}">
      <circle cx="{cx:.1f}" cy="{cy:.1f}" r="14" class="hit"/>
      {shape}
    </g>''')
point_svg = "\n".join(point_svg)

# 表格行
trs = []
for row in rows:
    cls = ' class="row-oob"' if row["deviation_px"] > 0 else ""
    trs.append(
        f"<tr{cls}><td>{row['W']:g}</td><td>{row['g_meas']:g}</td>"
        f"<td>{row['band_lo']:g}</td><td>{row['band_hi']:.2f}</td>"
        f"<td>{row['g_curve']:.2f}</td><td>{row['residual_vs_curve']:+.2f}</td>"
        f"<td><strong>{row['deviation_px']:g}</strong></td><td>{row['verdict']}</td></tr>")
table_rows = "\n".join(trs)

html = f"""<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>血条—技能图标间距：可容许带与等视觉密度曲线</title>
<style>
  .viz-root {{
    color-scheme: light;
    --surface: #fcfcfb; --page: #f9f9f7;
    --ink: #0b0b0b; --ink-2: #52514e; --muted: #898781;
    --grid: #e1e0d9; --axis: #c3c2b7; --border: rgba(11,11,11,.10);
    --blue: #2a78d6; --orange: #eb6834; --aqua: #1baf7a; --red: #d03b3b;
    --band: #cde2fb;
  }}
  @media (prefers-color-scheme: dark) {{
    :root:not([data-theme="light"]) .viz-root {{
      color-scheme: dark;
      --surface: #1a1a19; --page: #0d0d0d;
      --ink: #f0efec; --ink-2: #c3c2b7; --muted: #898781;
      --grid: #2c2c2a; --axis: #383835; --border: rgba(255,255,255,.10);
      --blue: #3987e5; --orange: #d95926; --aqua: #199e70; --red: #e66767;
      --band: #184f95;
    }}
  }}
  :root[data-theme="dark"] .viz-root {{
    color-scheme: dark;
    --surface: #1a1a19; --page: #0d0d0d;
    --ink: #f0efec; --ink-2: #c3c2b7; --muted: #898781;
    --grid: #2c2c2a; --axis: #383835; --border: rgba(255,255,255,.10);
    --blue: #3987e5; --orange: #d95926; --aqua: #199e70; --red: #e66767;
    --band: #184f95;
  }}
  * {{ box-sizing: border-box; }}
  body.viz-root {{
    margin: 0; padding: 28px 20px 48px; background: var(--page);
    color: var(--ink);
    font-family: system-ui, -apple-system, "Segoe UI", "Noto Sans CJK SC", sans-serif;
  }}
  .wrap {{ max-width: 1040px; margin: 0 auto; }}
  h1 {{ font-size: 20px; font-weight: 650; margin: 0 0 4px; }}
  .sub {{ color: var(--ink-2); font-size: 13.5px; margin: 0 0 18px; }}
  .card {{
    background: var(--surface); border: 1px solid var(--border);
    border-radius: 12px; padding: 16px 16px 8px; position: relative;
  }}
  .theme-btn {{
    position: absolute; top: 14px; right: 16px; z-index: 5;
    background: transparent; color: var(--ink-2);
    border: 1px solid var(--border); border-radius: 8px;
    padding: 5px 12px; font-size: 12.5px; cursor: pointer;
  }}
  .theme-btn:hover {{ color: var(--ink); border-color: var(--axis); }}
  svg {{ width: 100%; height: auto; display: block; }}
  .grid {{ stroke: var(--grid); stroke-width: 1; }}
  .axis-line {{ stroke: var(--axis); stroke-width: 1.4; }}
  .tick {{ fill: var(--muted); font-size: 12.5px; }}
  .axis-title {{ fill: var(--ink); font-size: 14px; font-weight: 600; }}
  .b-lo {{ stroke: var(--blue); stroke-width: 2.2; fill: none; }}
  .b-hi {{ stroke: var(--orange); stroke-width: 2.2; fill: none; }}
  .b-curve {{ stroke: var(--aqua); stroke-width: 2.2; stroke-dasharray: 8 5; fill: none; }}
  .band-fill {{ fill: var(--band); opacity: .5; }}
  .line-label {{ font-size: 13px; font-weight: 600; }}
  .pt-in {{ fill: var(--ink); stroke: var(--surface); stroke-width: 1.5; }}
  .pt-oob {{ fill: var(--red); stroke: var(--surface); stroke-width: 1.5; }}
  .pt-group .hit {{ fill: transparent; cursor: pointer; outline: none; }}
  .pt-group:focus .hit, .pt-group:hover .hit {{ fill: var(--border); }}
  .pt-group:focus .pt-in, .pt-group:focus .pt-oob {{ stroke-width: 3; }}
  .break-pt {{ fill: var(--ink-2); }}
  .break-label {{ fill: var(--ink-2); font-size: 12.5px; }}
  .dev-label {{ fill: var(--red); font-size: 13px; font-weight: 700; }}
  .cross {{ stroke: var(--muted); stroke-width: 1; stroke-dasharray: 4 4; opacity: 0; }}
  .overlay {{ fill: transparent; cursor: crosshair; }}
  .tooltip {{
    position: absolute; pointer-events: none; opacity: 0; z-index: 10;
    background: var(--surface); border: 1px solid var(--border);
    border-radius: 10px; padding: 10px 12px; min-width: 190px;
    box-shadow: 0 6px 22px rgba(0,0,0,.16); font-size: 12.5px;
    transition: opacity .08s;
  }}
  .tooltip .tt-title {{ color: var(--ink); font-weight: 700; margin-bottom: 6px; }}
  .tooltip .tt-row {{ display: flex; align-items: center; gap: 8px; margin: 3px 0; color: var(--ink-2); }}
  .tooltip .tt-row strong {{ color: var(--ink); margin-left: auto; font-variant-numeric: tabular-nums; }}
  .tooltip .key {{ width: 16px; height: 0; border-top-width: 3px; border-top-style: solid; flex: none; }}
  .tooltip .key.dash {{ border-top-style: dashed; }}
  .legend {{ display: flex; flex-wrap: wrap; gap: 14px 22px; margin: 12px 4px 4px; font-size: 12.5px; color: var(--ink-2); }}
  .legend .li {{ display: flex; align-items: center; gap: 7px; }}
  .legend .sw {{ width: 20px; height: 0; border-top: 3px solid; flex: none; }}
  .legend .sw.dash {{ border-top-style: dashed; }}
  .legend .sw.rect {{ height: 12px; border: none; opacity: .55; border-radius: 2px; }}
  .legend .sw.diamond {{ width: 11px; height: 11px; border: none; border-radius: 2px; transform: rotate(45deg); }}
  .legend .sw.dot {{ height: 12px; width: 12px; border-radius: 50%; border: none; }}
  table {{ width: 100%; border-collapse: collapse; margin-top: 22px; font-size: 13px;
           background: var(--surface); border: 1px solid var(--border); border-radius: 12px; overflow: hidden; }}
  caption {{ text-align: left; font-weight: 650; padding: 12px 14px 6px; color: var(--ink); }}
  th, td {{ padding: 9px 12px; text-align: right; border-bottom: 1px solid var(--grid);
            font-variant-numeric: tabular-nums; }}
  th:first-child, td:first-child, th:last-child, td:last-child {{ text-align: left; }}
  thead th {{ color: var(--muted); font-weight: 600; font-size: 12px; }}
  tbody tr:last-child td {{ border-bottom: none; }}
  tr.row-oob td {{ color: var(--red); }}
  tr.row-oob td strong {{ font-weight: 750; }}
  .note {{ color: var(--muted); font-size: 12px; margin: 10px 4px 0; }}
</style>
</head>
<body class="viz-root">
<div class="wrap">
  <h1>血条与技能图标间距：可容许带与等视觉密度曲线</h1>
  <p class="sub">圆角半径 r = 8 px，浪费阈值 α = 3%。粘连判据 g &lt; r，浪费判据 g &gt; αW；两判据随屏宽反向变化，围出楔形可容许带。</p>
  <div class="card" id="card">
    <button class="theme-btn" id="themeBtn" type="button">切换深色</button>
    <svg id="chart" viewBox="0 0 {W_PX} {H_PX}" role="img"
         aria-label="间距 g 与屏宽 W 平面上的可容许带、等密度曲线与四个实测点">
      {grid_svg}
      <line x1="{ML}" y1="{MT + PH}" x2="{ML + PW}" y2="{MT + PH}" class="axis-line"/>
      <line x1="{ML}" y1="{MT}" x2="{ML}" y2="{MT + PH}" class="axis-line"/>
      <path d="{band}" class="band-fill"/>
      <polyline points="{line_lo}" class="b-lo"/>
      <polyline points="{line_hi}" class="b-hi"/>
      <polyline points="{line_curve}" class="b-curve"/>
      <circle cx="{X(Wb):.1f}" cy="{Y(r):.1f}" r="6" class="break-pt"/>
      <text x="{X(Wb) + 14:.1f}" y="{Y(r) + 34:.1f}" class="break-label">断点 W* ≈ {Wb:.1f} px，带宽 = 0（最窄）</text>
      <text x="{X(2680):.1f}" y="{Y(r) - 8:.1f}" class="line-label" fill="var(--blue)" text-anchor="end">g = r = 8（粘连下界）</text>
      <text x="{X(2680):.1f}" y="{Y(alpha * 2700) - 8:.1f}" class="line-label" fill="var(--orange)" text-anchor="end">g = 0.03W（浪费上界）</text>
      <text x="{X(2150):.1f}" y="{Y(k * 2150) + 18:.1f}" class="line-label" fill="var(--aqua)">g = 0.018W（等密度）</text>
      {point_svg}
      <line id="cross" class="cross" y1="{MT}" y2="{MT + PH}"/>
      <rect class="overlay" x="{ML}" y="{MT}" width="{PW}" height="{PH}" id="ov"/>
      <text x="{ML + PW / 2:.1f}" y="{H_PX - 12}" class="axis-title" text-anchor="middle">屏宽 W（px）</text>
      <text transform="translate(22,{MT + PH / 2:.1f}) rotate(-90)" class="axis-title" text-anchor="middle">间距 g（px）</text>
    </svg>
    <div class="tooltip" id="tt"></div>
    <div class="legend">
      <span class="li"><span class="sw rect" style="background:var(--band)"></span>可容许带 r ≤ g ≤ 0.03W</span>
      <span class="li"><span class="sw" style="border-color:var(--blue)"></span>粘连下界 g = 8</span>
      <span class="li"><span class="sw" style="border-color:var(--orange)"></span>浪费上界 g = 0.03W</span>
      <span class="li"><span class="sw dash" style="border-color:var(--aqua)"></span>等密度 g = 0.018W</span>
      <span class="li"><span class="sw diamond" style="background:var(--red)"></span>实测·带外</span>
      <span class="li"><span class="sw dot" style="background:var(--ink)"></span>实测·带内</span>
    </div>
  </div>

  <table>
    <caption>四组实测逐组比对（“偏差 px”为带外距离，带内记 0）</caption>
    <thead><tr>
      <th>屏宽 W</th><th>实测 g</th><th>下界 r</th><th>上界 0.03W</th>
      <th>曲线 g</th><th>对曲线残差</th><th>偏差 px</th><th>结论</th>
    </tr></thead>
    <tbody>
{table_rows}
    </tbody>
  </table>
  <p class="note">键盘：Tab 可聚焦每个实测点并显示读数；十字线在绘图区内随指针吸附，同时给出三条线在该屏宽下的间距值。</p>
</div>

<script>
(function () {{
  const R = {r}, ALPHA = {alpha}, K = {k}, WB = {Wb};
  const ML = {ML}, MT = {MT}, PW = {PW}, PH = {PH};
  const X0 = {X0}, X1 = {X1}, Y0 = {Y0}, Y1 = {Y1};
  const svg = document.getElementById('chart');
  const ov = document.getElementById('ov');
  const cross = document.getElementById('cross');
  const tt = document.getElementById('tt');
  const card = document.getElementById('card');
  const rows = {json.dumps(rows, ensure_ascii=False)};

  const sx = w => ML + (w - X0) / (X1 - X0) * PW;
  const sy = g => MT + (Y1 - g) / (Y1 - Y0) * PH;
  const invX = px => X0 + (px - ML) / PW * (X1 - X0);

  function cssVar(name) {{
    return getComputedStyle(document.body).getPropertyValue(name).trim();
  }}
  function row(key, color, dash, label, val) {{
    const div = document.createElement('div');
    div.className = 'tt-row';
    const sp = document.createElement('span');
    sp.className = dash ? 'key dash' : 'key';
    sp.style.borderColor = color;
    const nm = document.createElement('span');
    nm.textContent = label;
    const v = document.createElement('strong');
    v.textContent = val.toFixed(2) + ' px';
    div.append(sp, nm, v);
    return div;
  }}
  function showTip(clientX, clientY, node) {{
    tt.replaceChildren(node);
    tt.style.opacity = '1';
    const cr = card.getBoundingClientRect();
    let left = clientX - cr.left + 14;
    let top = clientY - cr.top + 14;
    if (left + tt.offsetWidth > cr.width - 8) left = clientX - cr.left - tt.offsetWidth - 14;
    if (top + tt.offsetHeight > cr.height - 8) top = clientY - cr.top - tt.offsetHeight - 14;
    tt.style.left = Math.max(6, left) + 'px';
    tt.style.top = Math.max(6, top) + 'px';
  }}
  function lineTip(w) {{
    const node = document.createElement('div');
    const t = document.createElement('div');
    t.className = 'tt-title';
    t.textContent = '屏宽 W = ' + Math.round(w) + ' px';
    node.appendChild(t);
    node.appendChild(row(cssVar('--blue'), false, '粘连下界 g=r', R));
    node.appendChild(row(cssVar('--orange'), false, '浪费上界 g=0.03W', ALPHA * w));
    node.appendChild(row(cssVar('--aqua'), true, '等密度 g=0.018W', K * w));
    return node;
  }}
  function pointTip(r0) {{
    const node = document.createElement('div');
    const t = document.createElement('div');
    t.className = 'tt-title';
    t.textContent = '实测 W=' + r0.W + ' g=' + r0.g_meas;
    node.appendChild(t);
    const mk = (label, val, strong) => {{
      const div = document.createElement('div');
      div.className = 'tt-row';
      const nm = document.createElement('span');
      nm.textContent = label;
      const v = document.createElement(strong ? 'strong' : 'span');
      v.textContent = val;
      div.append(nm, v);
      node.appendChild(div);
    }};
    mk('带范围', '[' + r0.band_lo + ', ' + r0.band_hi.toFixed(2) + '] px');
    mk('曲线值', r0.g_curve.toFixed(2) + ' px（残差 ' + r0.residual_vs_curve.toFixed(2) + '）');
    mk('带外偏差', r0.deviation_px + ' px', true);
    const vd = document.createElement('div');
    vd.className = 'tt-row';
    const vn = document.createElement('span');
    vn.textContent = '结论';
    const vv = document.createElement('strong');
    vv.textContent = r0.verdict;
    vv.style.color = r0.deviation_px > 0 ? cssVar('--red') : cssVar('--aqua');
    vd.append(vn, vv);
    node.appendChild(vd);
    return node;
  }}

  ov.addEventListener('pointermove', e => {{
    const rect = svg.getBoundingClientRect();
    const px = (e.clientX - rect.left) / rect.width * {W_PX};
    const w = Math.max(X0, Math.min(X1, invX(px)));
    cross.setAttribute('x1', sx(w));
    cross.setAttribute('x2', sx(w));
    cross.style.opacity = '1';
    showTip(e.clientX, e.clientY, lineTip(w));
  }});
  ov.addEventListener('pointerleave', () => {{
    cross.style.opacity = '0';
    tt.style.opacity = '0';
  }});

  document.querySelectorAll('.pt-group').forEach((g, i) => {{
    const r0 = rows[i];
    g.addEventListener('pointerenter', e => showTip(e.clientX, e.clientY, pointTip(r0)));
    g.addEventListener('focus', () => {{
      const cr = g.getBoundingClientRect();
      showTip(cr.x + cr.width / 2, cr.y + cr.height / 2, pointTip(r0));
    }});
    g.addEventListener('pointerleave', () => {{ tt.style.opacity = '0'; }});
    g.addEventListener('blur', () => {{ tt.style.opacity = '0'; }});
  }});

  const btn = document.getElementById('themeBtn');
  btn.addEventListener('click', () => {{
    const dark = document.documentElement.getAttribute('data-theme') === 'dark';
    document.documentElement.setAttribute('data-theme', dark ? 'light' : 'dark');
    btn.textContent = dark ? '切换深色' : '切换浅色';
  }});
}})();
</script>
</body>
</html>
"""

with open(OUT, "w", encoding="utf-8") as f:
    f.write(html)
print(f"写出 {os.path.normpath(OUT)}（{len(html)} 字节）")
