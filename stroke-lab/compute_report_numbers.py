import json
E=json.load(open("areas_exact.json"))
def r(g,s): return E[g][int(round(s*100))]
def K(a,b): return (max(a,b)+.05)/(min(a,b)+.05)
def C(g,s,L): 
    x=r(g,s); return K(x[2]/x[4],L) if x[4]>0 else K(0,L)
def crossings(g,L,t=4.5):
    out=[]
    for i in range(400):
        a,b=i/100,(i+1)/100
        va,vb=C(g,a,L),C(g,b,L)
        if (va-t)*(vb-t)<=0 and va!=vb:
            out.append(round(a+(t-va)*(b-a)/(vb-va),2))
    return out
def cap(g,frac):
    for i in range(400):
        a,b=i/100,(i+1)/100
        wa,wb=r(g,a)[2]/r(g,a)[1], r(g,b)[2]/r(g,b)[1]
        if wa>=frac>wb: return round(a+(wa-frac)*(b-a)/(wa-wb),2)
    return None
print("A0 国 %.2f  口 %.2f  永 %.2f"%(r("国",0)[1],r("口",0)[1],r("永",0)[1]))
print("\nL   C0    Cinf  minC@s     crossings   white@each")
for L in (0.05,0.10,0.15,0.175,0.1833,0.20,0.25,0.30,0.40):
    cr=crossings("国",L)
    mn=min((C("国",i/100,L),i/100) for i in range(401))
    ws=[round(100*r("国",x)[2]/r("国",0)[1],1) for x in cr]
    print(f"{L:<6} {K(1,L):5.2f} {K(0,L):5.2f} {mn[0]:5.2f}@{mn[1]:4.2f}  {str(cr):<18} {ws}")
print("\ncaps:")
for g in ("国","口","永"):
    print(f"  {g}: "+"  ".join(f"{int(f*100)}%->{cap(g,f)}" for f in (0.5,0.25,0.10,0.05,0.01)))
print("\nmatrix:")
for L in (0.10,0.20,0.30,0.40):
    print(f" L={L}: "+"  ".join(f"{s}:{C('国',s,L):.2f}({100*r('国',s)[2]/r('国',0)[1]:.0f}%)" for s in (0,0.5,1.0,1.5,2.0,3.0)))
# export chart
out=[]
for i in range(0,301,2):
    s=i/100
    out.append([round(s,2)]+[round(C("国",s,L),3) for L in (0.10,0.20,0.30)]+[round(100*r("国",s)[2]/r("国",0)[1],1)])
json.dump(out,open("chart.json","w"))
# also save summary
json.dump(dict(crossings={str(L):crossings("国",L) for L in (0.10,0.20,0.30,0.40)},
               caps={g:[cap(g,f) for f in (0.5,0.25,0.10,0.05,0.01)] for g in ("国","口","永")},
               A0={g:r(g,0)[1] for g in ("国","口","永")}),
          open("exact_summary.json","w"),indent=1,ensure_ascii=False)
print("\nchart rows",len(out))
