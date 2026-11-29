import math
T=33.0
b=[12.0,9.0,7.0,5.0]
x=[v/T for v in b]
assert abs(sum(x)-1)<1e-12

def analyze(rho,f):
    s=1-rho
    R=rho/(1+rho)
    k_star=math.ceil(math.log(1/(1+rho))/math.log(s)-1e-12)
    l=[v/T for v in f]; L=sum(l); D=1-L
    # 纯比例(无下限)轨迹 s^k x：每家破下限首轮
    ki=[]
    for i in range(4):
        kr=math.log(l[i]/x[i])/math.log(s)
        ki.append(math.floor(kr+1e-12)+1)
    K_safe=min(ki)-1
    # 第 k* 轮纯比例后的破下限缺口
    pure=[(s**k_star)*x[i] for i in range(4)]
    gaps=[max(l[i]-pure[i],0) for i in range(4)]
    # 带下限保护：触底封顶，缺口二次摊给其余活跃家；最多 n 轮(硬上界)
    z=list(x); pinned=set(); waves=[]
    # 目标：把四家总占比压到 1-R
    target=1-R
    for w in range(1,5):
        active=[i for i in range(4) if i not in pinned]
        need=target-sum(z[i] for i in pinned)
        base=sum(z[i] for i in active)
        lam=need/base
        newpinned=[]
        for i in active:
            y=lam*z[i]
            if y<l[i]-1e-12:
                newpinned.append(i)
        if not newpinned:
            for i in active: z[i]=lam*z[i]
            waves.append((w,lam,[]))
            break
        for i in newpinned:
            z[i]=l[i]; pinned.add(i)
        waves.append((w,lam,newpinned))
        if len(pinned)==4: break
    sum_check=sum(z)+(1-sum(z))  # 四家+储备
    return dict(rho=rho,s=s,R=R,Rms=R*T,k_star=k_star,L=L,D=D,ki=ki,K_safe=K_safe,
                pure=pure,gaps=gaps,l=l,feasible=R<=D+1e-12,z=z,pinned=pinned,
                waves=waves,sum_check=sum(z),agg_gap=max(L-target,0))

groups=[("组1 超支10%·松下限",.10,[8,6,5,3]),
        ("组2 超支10%·紧下限",.10,[10,8,6,5]),
        ("组3 超支30%·松下限",.30,[8,6,5,3]),
        ("组4 超支30%·紧下限",.30,[10,8,6,5])]
print(f"帧预算 T={T:g}ms  四家预算={b} 初始占比和={sum(x):.4f}")
for name,rho,f in groups:
    r=analyze(rho,f)
    print("="*86)
    print(f"{name}  下限(ms)={f}")
    print(f"每轮剩余系数 s=1-ρ={r['s']:.2f}(每轮缩减ρ={rho:.0%}); 需回收 R=ρ/(1+ρ)={r['R']:.6f}={r['Rms']:.4f}ms")
    print(f"无下限所需轮 k*={r['k_star']} | 各家破下限首轮 ki={r['ki']} | 不破下限轮数上界 K_safe={r['K_safe']} | 硬上界=n=4")
    print(f"总量可行 R<=D? {r['R']:.6f}<={r['D']:.6f}={r['feasible']}; 回退后四家占比和={r['sum_check']:.6f}, 储备={1-r['sum_check']:.6f}, 合计={r['sum_check']+(1-r['sum_check']):.6f}(应=1)")
    exceed=r['k_star']>r['K_safe']
    print(f"轮数是否超出上界 k*>{r['K_safe']}: {exceed}")
    if exceed:
        print(f"  >> 超支幅度 ρ={rho:.0%}。纯比例缩放到第{r['k_star']}轮被击穿的下限：")
        any_g=False
        for i in range(4):
            if r['gaps'][i]>1e-12:
                any_g=True
                print(f"     家{i+1}: 纯比例值={r['pure'][i]:.5f}({r['pure'][i]*T:.4f}ms) < 下限={r['l'][i]:.5f}({f[i]}ms)  缺口={r['gaps'][i]:.6f}={r['gaps'][i]*T:.4f}ms")
        if not any_g: print("     (各缺口在二次回退/封顶下被吸收，纯几何首次击穿见 ki)")
        if not r['feasible']:
            print(f"     总量已不可行：即使全部压到下限 L={r['L']:.4f} 仍高于目标 1-R={1-r['R']:.4f}，聚合下限缺口={r['agg_gap']:.6f}={r['agg_gap']*T:.4f}ms")
    print("  二次回退波浪(轮, 分摊系数λ, 本轮触底家):", [(w,round(lam,4),[i+1 for i in p]) for w,lam,p in r['waves']])
