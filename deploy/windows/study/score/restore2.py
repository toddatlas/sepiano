import sys, warnings, collections, bisect, random, glob, os
import numpy as np
warnings.filterwarnings('ignore')
LIM=int(sys.argv[2]); sys.argv=[sys.argv[0], sys.argv[1], '0']
src=open(sys.argv[1]+'/restore.py').read().split("rng = random.Random(7)")[0]
exec(src)
exec(open(sys.argv[1]+'/dtwmap.py').read())

def restore2(score, trans, evidence=True, span=0.5, need=3, guard=0.25, tol=0.03, likely=None, ties=False, short=0.0):
    mapf = dtw_map(score, trans)
    pairs = []
    for W in (0.4, 0.2, 0.1):
        pairs = match(score, trans, mapf, W)
        mapf = time_map(score, trans, pairs)
    mi = {i: j for i, j in pairs}
    mj = {j for i, j in pairs}
    anchors = sorted((score[i][1], trans[j][1]) for i, j in pairs)
    ax = [a[0] for a in anchors]
    byp = collections.defaultdict(list)
    for j, n in enumerate(trans): byp[n[0]].append((n[1], j))
    for p in byp: byp[p].sort()
    tv = sorted((n[1], n[3]) for n in trans); tvt = [x[0] for x in tv]
    # score chords and same-pitch neighbours
    bys = collections.defaultdict(list)
    for i, n in enumerate(score): bys[round(n[1], 3)].append(i)
    byps = collections.defaultdict(list)
    for i, n in enumerate(score): byps[n[0]].append(i)
    adds = []
    for i, n in enumerate(score):
        if i in mi: continue
        s = n[1]
        if short and n[2] - n[1] < short: continue
        if ties:
            seq = byps[n[0]]; q = seq.index(i)
            if q > 0 and abs(score[seq[q - 1]][2] - s) < 0.005: continue
        if evidence:
            mates = [k for k in bys[round(s, 3)] if k != i]
            ok = bool(mates) and sum(1 for k in mates if k in mi) >= max(1, len(mates) * 2 // 3)
            if not ok:
                seq = byps[n[0]]; q = seq.index(i)
                prev = seq[q - 1] if q > 0 else None; nxt = seq[q + 1] if q + 1 < len(seq) else None
                ok = prev is not None and nxt is not None and prev in mi and nxt in mi and score[nxt][1] - score[prev][1] <= 1.0
            if not ok: continue
        k = bisect.bisect_left(ax, s)
        lo = [a for a in anchors[max(0, k - 8):k] if s - a[0] <= span]
        hi = [a for a in anchors[k:k + 8] if a[0] - s <= span]
        if len(lo) < need or len(hi) < need: continue
        pts = lo + hi
        xs = np.array([a[0] for a in pts]); ys = np.array([a[1] for a in pts])
        slope, icpt = np.polyfit(xs, ys, 1)
        if slope <= 0 or np.median(np.abs(ys - (slope * xs + icpt))) > tol: continue
        (x0, y0), (x1, y1) = lo[-1], hi[0]
        t = y0 + (s - x0) * (y1 - y0) / (x1 - x0) if x1 > x0 else y0
        lst = byp.get(n[0], [])
        a = bisect.bisect_left(lst, (t - guard, -1)); clash = False
        for tt, j in lst[a:]:
            if tt > t + guard: break
            if j not in mj or abs(tt - t) < 0.06: clash = True; break  # the key's own note, early or late
        if clash: continue
        a, b = bisect.bisect_left(tvt, t - 0.4), bisect.bisect_right(tvt, t + 0.4)
        vs = [v for _, v in tv[a:b]] or [64]
        if likely is not None:
            # Only where Transkun misses notes: a quick repeat or trill in the
            # score, or a soft passage in the transcription.
            seq = byps[n[0]]; q = seq.index(i)
            gap = min([abs(score[i][1] - score[seq[q + d]][1]) for d in (-1, 1) if 0 <= q + d < len(seq)] + [9])
            soft = np.median(vs) <= likely
            if not (gap < 0.3 or soft):
                continue
        adds.append((n[0], t, int(np.percentile(vs, 25))))
    return adds

perfs=sorted(p for p in glob.glob(ASAP + r'\**\*.mid', recursive=True) if not p.endswith('midi_score.mid'))[:LIM]
ALLV=[]
for label, kw in (('guard + evidence', dict()), ('+ no grace notes', dict(short=0.08)), ('+ no tie-like notes', dict(ties=True)), ('+ both', dict(ties=True, short=0.08)), ('both, no evidence', dict(ties=True, short=0.08, evidence=False))):
    rng=random.Random(7); tot=collections.Counter(); errs=[]; rk=collections.Counter(); dk=collections.Counter()
    for path in perfs:
        sp=os.path.join(os.path.dirname(path),'midi_score.mid')
        perf, score = notes_of(path), notes_of(sp)
        kept, dropped = simulate(perf, rng)
        adds = restore2(score, kept, **kw)
        right, rec, e = evaluate(adds, dropped, kept)
        tot['dropped']+=len(dropped); tot['added']+=len(adds); tot['right']+=right; errs+=e
    print(f"{label:26} added {tot['added']:5}, right {tot['right']:5} ({tot['right']/max(1,tot['added']):.0%}); recovered {tot['right']/max(1,tot['dropped']):.0%} of {tot['dropped']} dropped; timing median {np.median(errs) if errs else 0:.0f} ms")
