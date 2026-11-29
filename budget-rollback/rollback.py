import math

T = 33.0                       # 帧预算 33ms
b = [12.0, 9.0, 7.0, 5.0]      # 四家预算 ms, 和=33
f = [8.0, 6.0, 5.0, 3.0]       # 各家下限 ms, 和=22
assert abs(sum(b)-T) < 1e-12
n = len(b)

x = [bi/T for bi in b]         # 占比
l = [fi/T for fi in f]         # 归一化下限
L = sum(l); D = 1.0-L          # 下限总和、可缩减总余量
print("占比 x =", [round(v,6) for v in x], " sum=", round(sum(x),6))
print("下限 l =", [round(v,6) for v in l], " L=", round(L,6), " 可缩减 D=1-L=", round(D,6))
print("下限(ms) =", f, " 可缩减总量(ms) =", round(T*D,4))
print("="*78)

for rho in (0.10, 0.30):
    s = 1.0-rho                                   # 每轮剩余系数(每轮缩减比例 rho)
    R = rho/(1.0+rho)                             # 让 (1+rho)*新预算<=T 所需累计回收占比
    k_star = math.ceil(math.log(1.0/(1.0+rho))/math.log(s) - 1e-12)  # 所需轮数
    # 各家“被压到下限”的首轮 k_i 与 不破坏任何下限的安全轮数上界
    breach = []
    for i in range(n):
        ratio = l[i]/x[i]
        kreal = math.log(ratio)/math.log(s)       # 实数临界点
        k_i = math.floor(kreal+1e-12)+1           # 首个严格低于下限的整数轮
        breach.append((kreal, k_i))
    K_safe = min(k_i for (_,k_i) in breach)-1     # 全部下限都还完好的最大轮数
    print(f"超支幅度 rho={rho:.0%}  每轮剩余系数 s=1-rho={s:.4f} (每轮缩减 {rho:.0%})")
    print(f"  需累计回收 R=rho/(1+rho)={R:.6f} ({R*100:.3f}% of {T:g}ms = {R*T:.4f}ms)")
    print(f"  所需轮数 k*=ceil(ln(1/(1+rho))/ln s) = {k_star}   不破坏下限的轮数上界 K_safe={K_safe}")
    print(f"  可行性: R<=D ? {R:.6f}<={D:.6f} = {R<=D}   k*<=K_safe ? {k_star<=K_safe}")
    # 逐家（四组）核对
    print("  家  b(ms) f(ms)  l/x      临界轮(实)  破下限首轮k_i  第k*轮后占比  下限缺口(占比) 缺口(ms)")
    for i in range(n):
        kreal,k_i = breach[i]
        xk = (s**k_star)*x[i]
        gap = l[i]-xk
        flag = "破坏" if k_i<=k_star else "ok"
        print(f"   {i+1}  {b[i]:4.0f}  {f[i]:4.0f}  {l[i]/x[i]:.4f}  {kreal:9.4f}  {k_i:8d}    {xk:.6f}   {max(gap,0):.6f}   {max(gap,0)*T:7.4f}  {flag}")
    # 若按模型一直缩到 k* 轮，累计回收与是否仍超支
    reclaimed = 1-s**k_star
    print(f"  经 {k_star} 轮累计回收={reclaimed:.6f} (需 {R:.6f})  仍超支? {reclaimed<R}")
    print("="*78)
