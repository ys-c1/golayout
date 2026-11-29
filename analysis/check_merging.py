# 独立核对：飘字合并窗口 / 四组成功率与误并 / 可用区间 / 字号档（运行: python3 -I check_merging.py）
# 合并谓词：同一目标、相邻两条数字，出生时刻之差 d < W 即并（严格小于，d==W 不并）。
# 两类间隔：
#   实例内碎片间隔 d_in（一次伤害跳出多条碎片数字，应并）：50ms、100ms
#   相邻两次伤害间隔 d_out（不可并）：D = 200ms 或 500ms

def stream(D):
    """5 个伤害实例，每实例 3 条碎片；实例内间隔 50,100；末碎片到下一实例首碎片间隔 D。"""
    times, t = [], 0
    for _ in range(5):
        times += [t, t + 50, t + 150]
        t += 150 + D
    return times

def evaluate(times, W, D):
    should = should_hit = mustnot = false = 0
    false_diffs, rows = [], []
    for i in range(len(times) - 1):
        d = times[i + 1] - times[i]
        intra = d in (50, 100)          # 实例内碎片 => 应并；否则为伤害间隔 D => 不可并
        merged = d < W
        rows.append((d, "应并" if intra else "不可并", "并" if merged else "不并"))
        if intra:
            should += 1
            should_hit += merged
        else:
            mustnot += 1
            if merged:
                false += 1
                false_diffs.append(W - d)   # 误并时 窗口-间隔 的毫秒差
    rate = should_hit / should if should else 0.0
    print(f"  相邻间隔序列={[r[0] for r in rows]}")
    print(f"  应并碎片对={should} 实并={should_hit} 成功率={should_hit}/{should}={rate:.0%} | "
          f"不可并伤害对={mustnot} 误并={false}" + (f" 各对(W-间隔)ms={false_diffs}" if false else ""))
    return rate, false, false_diffs

print("== 四组核对：伤害间隔 D∈{200,500}ms × 窗口 W∈{80,150}ms ==")
for D in (200, 500):
    for W in (80, 150):
        print(f"[组 D={D}ms W={W}ms] 出生时刻={stream(D)}")
        evaluate(stream(D), W, D)
    print()

print("== 安全余量（伤害间隔 - 窗口），>0 表示该窗口绝不会误并该间隔 ==")
for D in (200, 500):
    for W in (80, 150):
        print(f"  D={D}ms W={W}ms -> D-W={D-W}ms (>0 安全；为 0 是严格<下的边界)")

print("\n== 反例：窗口越过最短伤害间隔（取 W=250ms > 200ms）==")
for D in (200, 500):
    print(f"[W=250ms 作用于 D={D}ms 流]")
    _, false, diffs = evaluate(stream(D), 250, D)
    if false > 1:
        print(f"  >> 误并 {false} 次(>1)，每次 间隔-窗口差值 W-D = 250-{D} = {diffs[0]}ms，共 {false} 次")

print("\n== 可用窗口区间（含帧抖动 j）==")
d_in_max, d_out_min, j = 100, 200, 8
lo, hi = d_in_max + j, d_out_min - j
print(f"  应并最大碎片间隔 d_in_max={d_in_max}ms；最短伤害间隔 d_out_min={d_out_min}ms；抖动 j={j}ms")
print(f"  下界 d_in_max+j={lo}ms  上界 d_out_min-j={hi}ms  可行区间 ({lo},{hi}) ms")
print(f"  候选 W=150 在区间内? {lo < 150 < hi} ; W=80 在区间内? {lo < 80 < hi}（80<下界 => 过小，漏并100ms碎片）")
print(f"  非空条件 d_out_min-d_in_max > 2j : {d_out_min-d_in_max} > {2*j} ? {d_out_min-d_in_max > 2*j}")

print("\n== 字号档与框容量（对接 golayout 框 x,y,w,h；宽度 px，等宽数字字身=F，内边距 p）==")
F0, F1, p, D0, Dm, w0, w1 = 14, 16, 5, 2, 4, 38, 88
cap0, cap1 = (w0 - 2*p)/F0, (w1 - 2*p)/F1
print(f"  原档 F0={F0} 框宽w0={w0}: 容量cap0=({w0}-{2*p})/{F0}={cap0:.2f} 字位，原数字D0={D0} 恰好放下(残差0)")
need_old, need_new = Dm*F0 + 2*p, Dm*F1 + 2*p
print(f"  合并后 Dm={Dm} 位: 留原档需宽={need_old} vs 框{w0} -> 残差 {need_old-w0} (>0 冲突, 挤出框外)")
print(f"             换上档 F1={F1} 需宽={need_new} vs 框{w1} -> 余量 {w1-need_new} (残差0 满足)，容量cap1={cap1:.2f}>={Dm}")
print(f"  反证 只加字号不换框: 需宽={need_new} vs 框{w0} -> 残差 {need_new-w0} (比原残差{need_old-w0}更大，证明字号档必须连带换同档框)")
