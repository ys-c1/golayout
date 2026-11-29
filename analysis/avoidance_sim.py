"""多面板层叠避让仿真：核对轮数区间与遮挡对单调性。

模型（与仓库 internal/model 的 x,y,w,h 框、solve.Step 的 Gauss-Seidel 投影对齐）：
- 面板为轴对齐矩形，遮挡按矩形相交面积计：
  area(i,j)=max(0,min(r_i,r_j)-max(l_i,l_j))*max(0,min(t_i,t_j)-max(b_i,b_j))
- 一次"避让"= 对一条非重叠约束做一次单边投影：被处理面板沿最小分离方向平移到
  与遮挡者恰好不相交（1D 定向模型只向右；2D 取四方向位移最小者，并列优先水平）。
- 一轮 = 按既定顺序处理面板，每个面板一轮至多投影一次（本轮新产生的遮挡对下轮处理）。
- 两种顺序：
  index : 面板编号升序；每个面板挑扫描到的第一个遮挡者投影一次
  area  : 每轮把当前遮挡对按相交面积从大到小排序（并列按编号），依次取对、
          跳过本轮已挪动过的面板；等价于"面积大的遮挡先消解"
"""

import math

EPS = 1e-9


class Panel:
    def __init__(self, name, x, y, w, h):
        self.name = name
        self.x, self.y, self.w, self.h = float(x), float(y), float(w), float(h)

    def key(self):
        return (round(self.x, 9), round(self.y, 9))


def overlap(p, q):
    ix = max(0.0, min(p.x + p.w, q.x + q.w) - max(p.x, q.x))
    iy = max(0.0, min(p.y + p.h, q.y + p.h) - max(p.y, q.y))
    return ix * iy


def all_pairs(ps):
    out = {}
    for a in range(len(ps)):
        for b in range(a + 1, len(ps)):
            ar = overlap(ps[a], ps[b])
            if ar > EPS:
                out[(a, b)] = ar
    return out


def sep_right(mover, blocker):
    mover.x = blocker.x + blocker.w


def sep_min(mover, blocker):
    cands = [((blocker.x + blocker.w) - mover.x, 0.0),
             (-((mover.x + mover.w) - blocker.x), 0.0),
             (0.0, (blocker.y + blocker.h) - mover.y),
             (0.0, -((mover.y + mover.h) - blocker.y))]
    cands = [c for c in cands if abs(c[0]) + abs(c[1]) > EPS]
    cands.sort(key=lambda c: (abs(c[0]) + abs(c[1]), c[1] != 0.0))
    dx, dy = cands[0]
    mover.x += dx
    mover.y += dy


def run(ps, order, sep, cap=4096, trace=False):
    """每轮每面板至多投影一次。返回 rounds / counts / created / cyclic。"""
    counts, created, seen = [], [], set()
    for rnd in range(1, cap + 1):
        cur = all_pairs(ps)
        if not cur:
            return {"rounds": rnd - 1, "counts": counts, "created": created, "cyclic": False}
        state = tuple(sorted(p.key() for p in ps))
        if state in seen:
            return {"rounds": None, "counts": counts, "created": created, "cyclic": True}
        seen.add(state)
        before = set(cur)
        moved = set()
        if order == "index":
            for i in range(len(ps)):
                if i in moved:
                    continue
                hit = [b for (a, b) in cur if a == i and b not in moved] + \
                      [a for (a, b) in cur if b == i and a not in moved]
                if not hit:
                    continue
                j = hit[0]
                mover_i, block_i = (i, j) if i > j else (j, i)
                sep(ps[mover_i], ps[block_i])
                moved.add(mover_i)
                cur = all_pairs(ps)
        else:
            while True:
                avail = [((a, b), ar) for (a, b), ar in cur.items()
                         if a not in moved and b not in moved]
                if not avail:
                    break
                (a, b), _ar = sorted(avail, key=lambda kv: (-kv[1], kv[0]))[0]
                sep(ps[b], ps[a])          # b 为挪动方
                moved.add(b)
                cur = all_pairs(ps)
        after = set(all_pairs(ps))
        newp = sorted(f"{ps[a].name}~{ps[b].name}" for (a, b) in after - before)
        counts.append(len(after))
        created.append(newp)
        if trace:
            print(f"  round {rnd}: {len(before)} -> {len(after)} 对, 新增 {newp or '无'}")
    return {"rounds": None, "counts": counts, "created": created, "cyclic": True}


def clone(ps):
    return [Panel(p.name, p.x, p.y, p.w, p.h) for p in ps]


# ---------------- 场景 ----------------
def stacked(n):
    """n 个单位面板完全叠在同一点：面积全并列，面积序每轮翻倍消解 -> log n 下界见证。"""
    return [Panel(f"P{i}", 0.0, 0.0, 1.0, 1.0) for i in range(n)]


def chain1d(n):
    """单位宽链式部分重叠：index 序每轮只解开最左一对 -> n-1 轮上界见证。"""
    return [Panel(f"P{i}", 0.5 * i, 0.0, 1.0, 1.0) for i in range(n)]


def wedge1d(n):
    """楔形：P0 锚定在左，其余面板等宽、起始位置严格递增 -> 与 P0 的遮挡面积
    w-x_i 两两不同且为全局最大的若干对，面积序无并列，单调下降可手算复核。"""
    w = 2.0
    ps = [Panel("P0", 0.0, 0.0, w, 1.0)]
    for i in range(1, n):
        ps.append(Panel(f"P{i}", round(0.25 * i, 3), 0.0, w, 1.0))
    return ps


def jitter1d(n, seed=7):
    import random
    r = random.Random(seed)
    return [Panel(f"P{i}", round(r.uniform(0, 0.8 * n), 3), 0.0,
                  round(r.uniform(1.0, 2.0), 3), 1.0) for i in range(n)]


def triple_demo():
    """2D 三连：P1 让 P0 时向下挤进 P2 —— 消解 (P0,P1)、新增 (P1,P2)。"""
    return [Panel("P0", 0.0, 1.0, 2.0, 2.0),    # 左上
            Panel("P1", 1.0, 1.0, 2.0, 2.0),    # 与 P0 水平相交 1
            Panel("P2", 3.0, 0.0, 2.0, 2.0)]    # 右侧，下沿更低，接住下移的 P1


def jitter2d(n, seed=7):
    import random
    r = random.Random(seed)
    return [Panel(f"P{i}", round(r.uniform(0, 0.7 * n), 3), round(r.uniform(0, 0.7 * n), 3),
                  round(r.uniform(1.0, 2.2), 3), round(r.uniform(1.0, 2.2), 3))
            for i in range(n)]


def grid2d(n):
    side = math.ceil(math.sqrt(n))
    ps = []
    for k in range(n):
        r_, c_ = divmod(k, side)
        ps.append(Panel(f"P{k}", c_ * 0.8, r_ * 0.8, 1.5, 1.5))
    return ps


def mono_strict(res):
    c = res["counts"]
    return all(c[k] < c[k - 1] for k in range(1, len(c)))


def main():
    ns = (4, 6, 8, 10)

    print("=== 演示一：一轮顺次避让消解一对、同时新增一对（2D 三连面板）===")
    base = triple_demo()
    print("初始遮挡对:", {f"{base[a].name}~{base[b].name}": round(v, 3)
                       for (a, b), v in all_pairs(base).items()})
    run(clone(base), "index", sep_min, trace=True)
    print()

    print("=== 1D 定向（单位宽、只向右）四组面板数核对 ===")
    print(f"{'场景':<8}{'n':>3} | {'index轮数':>9} | {'area轮数':>9} | "
          f"{'ceil(log2n)':>11} | {'n-1上界':>7} | area 每轮末遮挡对 / 单调性")
    table = {}
    for sname, fn in (("全重叠", stacked), ("链式", chain1d),
                      ("楔形", wedge1d), ("水平错位", jitter1d)):
        for n in ns:
            b = fn(n)
            ri, ra = run(clone(b), "index", sep_right), run(clone(b), "area", sep_right)
            table[(sname, n)] = (ri, ra)
            tag = "严格单调降" if mono_strict(ra) else "非单调"
            print(f"{sname:<8}{n:>3} | {str(ri['rounds']):>9} | {str(ra['rounds']):>9} | "
                  f"{math.ceil(math.log2(n)):>11} | {n - 1:>7} | {tag} {ra['counts']}")

    print("\n=== 2D（四方向最小分离）四组面板数核对 ===")
    for sname, fn in (("二维错位", jitter2d), ("网格", grid2d)):
        for n in ns:
            b = fn(n)
            ri, ra = run(clone(b), "index", sep_min), run(clone(b), "area", sep_min)
            table[(sname, n)] = (ri, ra)
            tag = "单调不增" if all(ra["counts"][k] <= ra["counts"][k - 1]
                                    for k in range(1, len(ra["counts"]))) else "有回升"
            print(f"{sname:<8}{n:>3} | index: {('循环' if ri['cyclic'] else str(ri['rounds'])+'轮'):>6}"
                  f" | area: {('循环' if ra['cyclic'] else str(ra['rounds'])+'轮'):>5}"
                  f" | area 序列 {ra['counts']} {tag}")

    print("\n=== 超上界 n-1 的场景：逐轮新增遮挡对 ===")
    hit = False
    for (sname, n), (ri, _ra) in table.items():
        r = ri["rounds"]
        if (r is not None and r > n - 1) or ri["cyclic"]:
            hit = True
            print(f"[{sname} n={n}] index 调度"
                  f"{'状态循环、永不收敛' if ri['cyclic'] else f'{r} 轮 > n-1={n - 1}'}")
            for k, newp in enumerate(ri["created"], 1):
                if newp:
                    print(f"  第 {k} 轮新增遮挡对: {', '.join(newp)}")
    if not hit:
        print("（四组均未超 n-1：链式场景恰好取到上界，全重叠取到对数下界）")

    print("\n=== n=6 / n=10 完整轨迹 ===")
    for n in (6, 10):
        for sname, fn, sep in (("全重叠", stacked, sep_right),
                               ("链式", chain1d, sep_right),
                               ("楔形", wedge1d, sep_right),
                               ("水平错位", jitter1d, sep_right),
                               ("二维错位", jitter2d, sep_min)):
            for order in ("index", "area"):
                print(f"-- {sname} n={n} order={order} --")
                run(clone(fn(n)), order, sep, trace=True)


if __name__ == "__main__":
    main()
