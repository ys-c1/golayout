# -*- coding: utf-8 -*-
"""HUD 嵌套字号缩放：全部数值的精确核算。仅依赖标准库，用 python3 -I 运行。"""
import math


def line(*parts):
    print(" ".join(str(p) for p in parts) if parts else "")


# ---------- 1. 四组层数 x 系数的字号偏差 ----------
line("== 1. 四组层数×系数：实际字号比 m = c^n，偏差百分点 = (m-1)*100 ==")
line(f"{'层数n':>4} {'系数c':>6} {'c^n':>10} {'字号占比%':>10} {'偏差(pp)':>10} {'超10%?':>7}")
for n in (2, 3):
    for c in (0.90, 0.95):
        m = c ** n
        dev = (m - 1.0) * 100.0
        line(f"{n:>4} {c:>6.2f} {m:>10.6f} {m*100:>10.4f} {dev:>10.4f} {'是' if abs(dev) > 10 else '否':>7}")

line()
line("三级各乘 0.9 的核对：0.9^3 =", 0.9**3, " 偏差 =", (0.9**3 - 1) * 100, "pp")

# ---------- 2. 乘性传递与顺序无关 ----------
line()
line("== 2. 顺序无关：不同排列的乘积 ==")
import itertools
coefs = (0.90, 0.95, 0.90)
prods = {round(math.prod(p), 12) for p in itertools.permutations(coefs)}
line("系数", coefs, " 所有排列乘积集合:", prods, "（单值 => 与顺序无关）")

# ---------- 3. 可行域切片 I_n = [p_min^(1/n), p_max^(1/n)] ----------
line()
line("== 3. 可行系数区间 I_n 随层数收缩（p_min=0.90，两种 p_max）==")
for p_max in (1.00, 0.98):
    p_min = 0.90
    line(f"-- p_min={p_min}, p_max={p_max}, 对数宽度常数 L=ln(p_max/p_min)="
         f"{math.log(p_max/p_min):.6f}")
    line(f"{'n':>2} {'下界c_low':>10} {'上界c_high':>10} {'宽度w(n)':>10} {'对数宽L/n':>10}")
    for n in range(1, 7):
        lo = p_min ** (1.0 / n)
        hi = p_max ** (1.0 / n)
        line(f"{n:>2} {lo:>10.6f} {hi:>10.6f} {hi-lo:>10.6f} "
             f"{math.log(p_max/p_min)/n:>10.6f}")
    line()

# ---------- 4. 固定系数时的可行层数窗口 ----------
line("== 4. 固定 c 时可行整数层数 n_lo=ceil(ln p_max/ln c) .. n_hi=floor(ln p_min/ln c) ==")
p_min, p_max = 0.90, 1.00
for c in (0.90, 0.95):
    n_lo = math.ceil(math.log(p_max) / math.log(c))   # ln(1)=0
    n_hi = math.floor(math.log(p_min) / math.log(c) + 1e-12)
    line(f"c={c}: n_hi=floor({math.log(p_min)/math.log(c):.4f})={n_hi}")
line()

# ---------- 5. 补偿上限与临界层数 ----------
line("== 5. 字号补偿：q_min=p_min/c^n（字号达标），q_max=p_max/c^n（不撑破面板） ==")
p_min, p_max = 0.90, 1.00
line(f"{'n':>2} {'c':>5} {'完全抵消q=c^-n':>14} {'q_min':>10} {'q_max':>10}")
for n in (2, 3):
    for c in (0.90, 0.95):
        q_full = c ** (-n)
        line(f"{n:>2} {c:>5.2f} {q_full:>14.6f} {p_min*q_full:>10.6f} "
             f"{p_max*q_full:>10.6f}")
line()
line("基准字号放大上限 Q 下的临界层数 n* = floor(ln(p_min/Q)/ln c)，n>n* 补偿失效：")
line(f"{'Q':>5} {'c':>5} {'n*':>4}")
for Q in (1.00, 1.10, 1.25):
    for c in (0.90, 0.95):
        nstar = math.floor(math.log(p_min / Q) / math.log(c) + 1e-12)
        line(f"{Q:>5.2f} {c:>5.2f} {nstar:>4}")
line()
line("补偿后拥挤度核对：完全抵消(q=c^-n)时 κ_n = κ0 * q * c^n = κ0（红利全部吐回）")
line("p_max=1（设计稿顶满面板）时 q_max = c^-n，恰为完全抵消所需补偿，无任何余量")

# ---------- 6. 宽度单调性条件 t* >= 1 的数值检验 ----------
line()
line("== 6. 系数空间宽度 w(n) 单调递减条件 t*=ln(a/b)/(a-b)>=1, a=-ln p_min, b=-ln p_max ==")
for p_min, p_max in ((0.9, 1.0), (0.9, 0.98), (0.5, 0.9), (0.3, 0.9), (0.1, 0.9)):
    a, b = -math.log(p_min), -math.log(p_max)
    if b == 0:
        line(f"p_min={p_min}, p_max={p_max}: b=0，g(t)=1-e^-at 恒增 => w(n) 对所有 n 严格递减")
        continue
    t_star = math.log(a / b) / (a - b)
    line(f"p_min={p_min}, p_max={p_max}: t*={t_star:.3f} {'>=1，整数层上 w(n) 递减' if t_star >= 1 else '<1'}")
