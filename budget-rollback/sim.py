import math
T=33.0
b=[12.0,9.0,7.0,5.0]                       # 四家预算 ms, 和=33
x=[v/T for v in b]                          # 初始占比, 和=1

def run(rho, f):
    s=1.0-rho                                # 每轮剩余系数；每轮按超支比例 rho 缩减
    R=rho/(1.0+rho)                          # 让 (1+rho)*新预算<=T 所需累计回收(占比)
    k_star=math.ceil(math.log(1/(1+rho))/math.log(s)-1e-12)  # 无下限约束时所需轮数(轮数下界)
    l=[v/T for v in f]; L=sum(l); D=1.0-L    # 下限、可缩减总余量
    # 解析：不破坏任何下限的安全轮数上界 K_safe
    k_i=[]
    for i in range(4):
        kr=math.log(l[i]/x[i])/math.log(s)  # 实数临界
        k_i.append(math.floor(kr+1e-12)+1)   # 首个严格破下限的整数轮
    K_safe=min(k_i)-1
    # 仿真：带下限封顶的逐轮比例回退（触底→二次回退，缺口改摊其余各家）
    z=list(x); done=0.0; log=[]; breached={}
    rnd=0
    while done < R-1e-12 and rnd<50:
        rnd+=1
        active=[i for i in range(4) if z[i]>l[i]+1e-12]
        if not active:
            break
        target=min(rho*(1-done), R-done)     # 本轮目标回收量(占比)
        # 先对所有活跃家按比例试缩
        trial={i:z[i]*s for i in active}
        capped={i:max(trial[i],l[i]) for i in active}
        got=sum(z[i]-capped[i] for i in active)
        # 触底家未承担够的量 = 二次回退，按占比再摊给仍有余量的家
        short=target-got
        while short>1e-12:
            room={i:capped[i]-l[i] for i in active if capped[i]>l[i]+1e-12}
            if not room: break
            base=sum(room.values())
            progressed=False
            for i in list(room):
                take=min(short*room[i]/base, room[i])
                capped[i]-=take; short-=take; progressed=True
            if not progressed: break
        for i in active:
            if capped[i]<=l[i]+1e-9:
                capped[i]=l[i]
                if i not in breached: breached[i]=rnd
            z[i]=capped[i]
        got=1-sum(z)
        done=got
        log.append((rnd,round(done,6),[round(v,5) for v in z]))
    feasible_aggr = R<=D+1e-12
    return dict(rho=rho,s=s,R=R,Rms=R*T,k_star=k_star,K_safe=K_safe,L=L,D=D,
                feasible_aggr=feasible_aggr,breached=breached,k_i=k_i,
                rounds=rnd,z=z,log=log,l=l)

groups=[
    ("组1 超支10% × 松下限", 0.10,[8,6,5,3]),
    ("组2 超支10% × 紧下限", 0.10,[10,8,6,5]),
    ("组3 超支30% × 松下限", 0.30,[8,6,5,3]),
    ("组4 超支30% × 紧下限", 0.30,[10,8,6,5]),
]
for name,rho,f in groups:
    r=run(rho,f)
    print("="*84)
    print(f"{name}   下限(ms)={f}  L={r['L']:.4f} 可缩减D=1-L={r['D']:.4f}({r['D']*T:.3f}ms)")
    print(f"每轮剩余 s=1-rho={r['s']:.2f}(每轮缩减{rho:.0%}); 需累计回收 R=rho/(1+rho)={r['R']:.6f}={r['Rms']:.4f}ms")
    print(f"无下限所需轮数(下界) k*={r['k_star']}   不破坏任何下限的轮数上界 K_safe={r['K_safe']}")
    print(f"总量可行(R<=D)? {r['feasible_aggr']}   各家破下限首轮 k_i={r['k_i']}")
    over = r['k_star']>r['K_safe']
    print(f"轮数超出上界? k*({r['k_star']}) > K_safe({r['K_safe']}) = {over}")
    if r['breached']:
        for i,rnd in sorted(r['breached'].items(),key=lambda kv:kv[1]):
            gap=r['l'][i]-r['z'][i]
            print(f"   家{i+1} 在第{rnd}轮触底/破下限: 终值占比={r['z'][i]:.5f} 下限={r['l'][i]:.5f} 缺口={max(gap,0):.6f}({max(gap,0)*T:.4f}ms)")
    else:
        print("   无家破下限")
    print(" 逐轮(累计回收, 各家占比):")
    for row in r['log']: print("  ",row)
