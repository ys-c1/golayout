import math
T=33.0
b=[12.0,9.0,7.0,5.0]; x=[v/T for v in b]
loose=[8,6,5,3]; tight=[10,8,6,5]

def kbreach(i,l,s):
    kr=math.log(l[i]/x[i])/math.log(s)
    return math.floor(kr+1e-12)+1

def block(title,rho,f,s):
    l=[v/T for v in f]; L=sum(l); D=1-L
    R=rho/(1+rho)
    kstar=math.ceil(math.log(1/(1+rho))/math.log(s)-1e-12)
    ki=[kbreach(i,l,s) for i in range(4)]
    Ksafe=min(ki)-1
    pure=[(s**kstar)*x[i] for i in range(4)]
    gaps=[max(l[i]-pure[i],0) for i in range(4)]
    print("="*90); print(title)
    print(f" ρ={rho:.0%} 每轮剩余s={s:.3f}(每轮缩减r={1-s:.0%}) 目标回收R=ρ/(1+ρ)={R:.5f}={R*T:.4f}ms 可缩减D=1-L={D:.4f}")
    print(f" 无下限所需轮 k*=ceil(ln(1/1+ρ)/ln s)={kstar}  各家破下限首轮ki={ki}  不破下限轮数上界K_safe={Ksafe}  硬上界n=4")
    print(f" k*≤K_safe? {kstar<=Ksafe}   总量可行R≤D? {R<=D+1e-12}")
    if kstar>Ksafe:
        for i in range(4):
            if gaps[i]>1e-12:
                print(f"   ✗ 家{i+1} 第{kstar}轮纯比例值={pure[i]:.5f}({pure[i]*T:.3f}ms)<下限{l[i]:.5f}({f[i]}ms) 缺口={gaps[i]:.5f}={gaps[i]*T:.3f}ms")
        # 仍未被纯比例击穿但几何上更早会破的家
        early=[(i+1,ki[i]) for i in range(4) if ki[i]<=kstar and gaps[i]<=1e-12]
        if early: print(f"   · 几何临界(继续按此比例会破)的家: {early}")
        if R>D+1e-12:
            ag=L-(1-R); print(f"   ✗ 总量不可行: 全压到下限L={L:.4f}仍高于目标1-R={1-R:.4f} 聚合缺口={ag:.5f}={ag*T:.3f}ms")

print(f"帧预算T={T:g}ms 四家预算b={b}(和{sum(b)}) 初始占比和={sum(x):.3f}")
print("\n#### 视角A：每轮缩减率=当轮超支比例 (s=1-ρ)，四组=两档超支×两档下限 ####")
for rho in (.10,.30):
    for tag,f in (("松下限",loose),("紧下限",tight)):
        block(f"[ρ={rho:.0%} · {tag}] 下限(ms)={f}",rho,f,1-rho)
print("\n#### 视角B：固定每轮缩减率 r=10% (s=0.9)，展示多轮与上界被超过 ####")
for rho in (.10,.30):
    for tag,f in (("松下限",loose),("紧下限",tight)):
        block(f"[固定r=10% · ρ={rho:.0%} · {tag}] 下限(ms)={f}",rho,f,0.9)
