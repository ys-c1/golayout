#!/usr/bin/env python3
"""从 results.csv 拟合模型并导出绘图数据 plot_data.json（纯标准库）。"""
import csv, json, math, sys

rows = []
for r in csv.DictReader(open('analysis/results.csv')):
    rows.append({k: (int(v) if k in ('delta', 'K') else float(v)) for k, v in r.items()})

d1 = [r for r in rows if r['delta'] == 1]
c1 = sum(r['solve_us'] / r['K'] for r in d1) / len(d1)
pts = [(r['K'], math.log(r['ss_resid_px'])) for r in d1 if r['K'] <= 16]
n = len(pts); sx = sum(k for k, _ in pts); sy = sum(y for _, y in pts)
sxx = sum(k * k for k, _ in pts); sxy = sum(k * y for k, y in pts)
b = (n * sxy - sx * sy) / (n * sxx - sx * sx)
a = (sy - b * sx) / n
q, C, s = math.exp(b), math.exp(a), 1.5

def J(d, k):
    return max(s * d, C * q ** k)

def T(d, k):
    return c1 * k / d

grid = [(r['delta'], r['K']) for r in rows]

def dominator(p):
    jp, tp = J(*p), T(*p)
    for o in grid:
        if o == p:
            continue
        if T(*o) <= tp and J(*o) <= jp and (T(*o) < tp or J(*o) < jp):
            return o
    return None

pareto = {p for p in grid if dominator(p) is None}

# 连续均衡前沿，截断在视箱下沿 J≈0.95
curve = []
K = 0.5
while K <= 40:
    Jv = C * q ** K
    if Jv < 0.95:
        break
    curve.append(dict(T=round(c1 * K / (Jv / s), 4), J=round(Jv, 4)))
    K *= 1.04

# 拐点：u*=(√17-1)/8
u = (math.sqrt(17) - 1) / 8
K_star = u / abs(math.log(q))
J_star = C * q ** K_star
knee = dict(T=round(c1 * K_star / (J_star / s), 4), J=round(J_star, 3))

out = dict(
    points=[dict(d=d, k=k, J=round(J(d, k), 3), T=round(T(d, k), 4), pareto=(d, k) in pareto)
            for d, k in grid],
    curve=curve, knee=knee,
    tables=[dict(name="A 极限省帧", d=8, k=8), dict(name="B 均衡档", d=4, k=16),
            dict(name="C 品质档", d=2, k=32), dict(name="D 满血档", d=1, k=64)],
    fit=dict(c1=round(c1, 4), q=round(q, 4), C=round(C, 3), s=s))
json.dump(out, open('analysis/plot_data.json', 'w'), ensure_ascii=False)

# 注入模板生成最终 HTML
tmpl = open('analysis/frontier.tmpl.html').read()
assert '{l=' not in tmpl, "模板存在非法对象字面量"
open('analysis/frontier.html', 'w').write(
    tmpl.replace('__PLOT_DATA__', json.dumps(out, ensure_ascii=False)))
print(f"export: c1={c1:.4f} q={q:.4f} C={C:.3f} knee={knee} -> plot_data.json / frontier.html", file=sys.stderr)
