import json
from fontTools.ttLib import TTFont
from fontTools.pens.recordingPen import RecordingPen
from shapely.geometry import Polygon
from shapely.ops import unary_union

FONT="/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"

def contours(ch, size):
    f=TTFont(FONT,fontNumber=0); gs=f.getGlyphSet()
    rp=RecordingPen(); gs[f.getBestCmap()[ord(ch)]].draw(rp)
    k=size/f['head'].unitsPerEm
    out=[]; cur=[]
    def P(p): return (p[0]*k, -p[1]*k)
    for op,args in rp.value:
        if op=="moveTo":
            if len(cur)>2: out.append(cur)
            cur=[P(args[0])]
        elif op in ("lineTo",):
            cur.append(P(args[0]))
        elif op=="qCurveTo":
            pts=[P(a) for a in args]
            # fontTools qCurveTo may end with None for closed contour; handle all implied points
            p0=cur[-1]; ctrl=pts[:-1]; end=pts[-1] if pts[-1] is not None else pts[0]
            seq=ctrl+[end]
            for i,c in enumerate(seq):
                t=(i+1)/len(seq)
                cur.append(((1-t)*(1-t)*p0[0]+2*(1-t)*t*c[0]+t*t*end[0],
                            (1-t)*(1-t)*p0[1]+2*(1-t)*t*c[1]+t*t*end[1]))
        elif op=="curveTo":
            pts=[P(a) for a in args]; p0=cur[-1]
            for i in range(1,25):
                t=i/24; u=1-t
                cur.append((u**3*p0[0]+3*u*u*t*pts[0][0]+3*u*t*t*pts[1][0]+t**3*pts[2][0],
                            u**3*p0[1]+3*u*u*t*pts[0][1]+3*u*t*t*pts[1][1]+t**3*pts[2][1]))
        elif op=="closePath":
            if len(cur)>2: out.append(cur)
            cur=[]
        elif op=="endPath":
            if len(cur)>2: out.append(cur)
            cur=[]
    if len(cur)>2: out.append(cur)
    return out

def signed(c):
    a=0
    for i in range(len(c)):
        x1,y1=c[i]; x2,y2=c[(i+1)%len(c)]; a+=x1*y2-x2*y1
    return a/2

def polys(ch,size):
    cs=contours(ch,size)
    pos=[Polygon(c).buffer(0) for c in cs if signed(c)>0]
    neg=[Polygon(c).buffer(0) for c in cs if signed(c)<0]
    p=unary_union(pos)
    if neg: p=p.difference(unary_union(neg))
    return p, cs

def measure(ch):
    P,cs=polys(ch,24)
    A0=P.area
    rows=[]
    for i in range(0,401):
        s=i/100; r=s/2
        if r>0:
            grown=P.buffer(r,join_style=1,cap_style=1)
            core=P.buffer(-r,join_style=1)
        else:
            grown=P; core=P
        rows.append([round(s,2),round(A0,3),round(core.area,3),round(grown.area-A0,3),round(grown.area,3)])
    return rows

out={}
for ch in ("国","口","永"):
    out[ch]=measure(ch)
    print(ch,"contours",len(contours(ch,24)),"A0",out[ch][0][1])
json.dump(out,open("areas_exact.json","w"))
for s in (0.25,0.5,1.0,1.5,1.75,2.0,2.5,3.0):
    r=out["国"][int(s*100)]
    print(f"  s={s}: Ac={r[2]:8.2f} Ao={r[3]:8.2f} w={100*r[2]/r[1]:5.1f}%")
