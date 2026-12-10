"""Notes from the score: put back the written notes a transcription lacks.

Tried on ASAP's performances (MAESTRO's MIDI, every note the pianist
played) with Transkun's misses applied (dropmodel.json, measured on the
Rachmaninoff CD), then restored from ASAP's score (midi_score.mid), and
scored against what was dropped."""
import bisect
import collections
import glob
import json
import math
import os
import random
import sys

import numpy as np
import pretty_midi

SCR = sys.argv[1]
ASAP = r'C:\Users\todd\sepiano\datasets\downloads\asap\x\asap-dataset-master'
MODEL = json.load(open(SCR + '/dropmodel.json'))
LIMIT = int(sys.argv[2]) if len(sys.argv) > 2 else 10**9


def notes_of(path):
    m = pretty_midi.PrettyMIDI(path)
    out = []
    for ins in m.instruments:
        for n in ins.notes:
            out.append((n.pitch, n.start, n.end, n.velocity))
    out.sort(key=lambda n: (n[1], n[0]))
    return out


def kinds(notes):
    byk = collections.defaultdict(list)
    for p, s, e, v in notes:
        byk[p].append(s)
    vel = np.array([n[3] for n in notes])
    r = 1 - np.argsort(np.argsort(vel)) / max(1, len(vel) - 1)  # 0 loudest, 1 softest
    last = {}
    out = []
    for i, (p, s, e, v) in enumerate(notes):
        ioi = s - last.get(p, -1e9)
        last[p] = s
        kind = 'other'
        if ioi < 0.15:
            kind = 'repeat'
            for nb in (p - 2, p - 1, p + 1, p + 2):
                ts = byk.get(nb, [])
                j = bisect.bisect_left(ts, s - 0.12)
                if j < len(ts) and ts[j] < s + 0.12:
                    kind = 'trill'
                    break
        elif ioi < 0.3:
            kind = 'quick'
        out.append(f'{kind}/{min(3, int(r[i] * 4))}')
    return out


def simulate(perf, rng):
    kept, dropped = [], []
    for n, k in zip(perf, kinds(perf)):
        p = MODEL.get(k) or 0
        (dropped if rng.random() < p else kept).append(n)
    return kept, dropped


def pav(y):
    """Isotonic (non-decreasing) fit."""
    y = list(y)
    vals, wts, cnt = [], [], []
    for v in y:
        vals.append(v); wts.append(1.0); cnt.append(1)
        while len(vals) > 1 and vals[-2] > vals[-1]:
            w = wts[-2] + wts[-1]
            v2 = (vals[-2] * wts[-2] + vals[-1] * wts[-1]) / w
            c = cnt[-2] + cnt[-1]
            vals[-2:] = [v2]; wts[-2:] = [w]; cnt[-2:] = [c]
    out = []
    for v, c in zip(vals, cnt):
        out += [v] * c
    return out


def match(score, trans, mapf, W):
    """Each score note to the nearest unused same-pitch transcription note
    within W of where the map puts it."""
    byp = collections.defaultdict(list)
    for j, n in enumerate(trans):
        byp[n[0]].append((n[1], j))
    for p in byp:
        byp[p].sort()
    cands = []
    for i, n in enumerate(score):
        t = mapf(n[1])
        lst = byp.get(n[0], [])
        a = bisect.bisect_left(lst, (t - W, -1))
        for tt, j in lst[a:]:
            if tt > t + W:
                break
            cands.append((abs(tt - t), i, j))
    cands.sort()
    ui, uj, pairs = set(), set(), []
    for d, i, j in cands:
        if i in ui or j in uj:
            continue
        ui.add(i); uj.add(j)
        pairs.append((i, j))
    return pairs


def time_map(score, trans, pairs):
    """A monotone map from score time to the transcription's, through the
    matched pairs (isotonic, then linear between them)."""
    if len(pairs) < 2:
        a0, a1 = score[0][1], score[-1][1]
        b0, b1 = trans[0][1], trans[-1][1]
        return lambda x: b0 + (x - a0) * (b1 - b0) / max(1e-6, a1 - a0)
    pts = sorted((score[i][1], trans[j][1]) for i, j in pairs)
    xs = np.array([p[0] for p in pts])
    ys = np.array(pav([p[1] for p in pts]))
    ux, idx = np.unique(xs, return_index=True)
    uy = np.array([ys[xs == x].mean() for x in ux])
    return lambda x: float(np.interp(x, ux, uy, left=uy[0] + (x - ux[0]), right=uy[-1] + (x - ux[-1])))


def restore(score, trans, near=0.08, tol=0.03):
    mapf = time_map(score, trans, [])
    pairs = []
    for W in (3.0, 1.5, 0.6, 0.25, 0.1):
        pairs = match(score, trans, mapf, W)
        mapf = time_map(score, trans, pairs)
    matched_score = {i for i, j in pairs}
    # Anchors in score order: (score time, transcription time).
    anchors = sorted((score[i][1], trans[j][1]) for i, j in pairs)
    ax = [a[0] for a in anchors]
    byp = collections.defaultdict(list)
    for n in trans:
        byp[n[0]].append(n[1])
    for p in byp:
        byp[p].sort()
    tv = sorted((n[1], n[3]) for n in trans)
    tvt = [x[0] for x in tv]
    adds = []
    for i, n in enumerate(score):
        if i in matched_score:
            continue
        s = n[1]
        k = bisect.bisect_left(ax, s)
        # Its neighbours in the score, matched, close on both sides.
        lo = [a for a in anchors[max(0, k - 6):k] if s - a[0] <= 1.0]
        hi = [a for a in anchors[k:k + 6] if a[0] - s <= 1.0]
        if len(lo) < 2 or len(hi) < 2:
            continue
        pts = lo + hi
        xs = np.array([a[0] for a in pts]); ys = np.array([a[1] for a in pts])
        slope, icpt = np.polyfit(xs, ys, 1)
        if slope <= 0:
            continue
        resid = np.abs(ys - (slope * xs + icpt))
        if np.median(resid) > tol:
            continue  # the timing around it is not steady enough to place it
        # Between its nearest neighbours, by score position.
        (x0, y0), (x1, y1) = lo[-1], hi[0]
        t = y0 + (s - x0) * (y1 - y0) / (x1 - x0) if x1 > x0 else y0
        # Not where the transcription has the key already.
        lst = byp.get(n[0], [])
        a = bisect.bisect_left(lst, t - near)
        if a < len(lst) and lst[a] <= t + near:
            continue
        a, b = bisect.bisect_left(tvt, t - 0.4), bisect.bisect_right(tvt, t + 0.4)
        vs = [v for _, v in tv[a:b]] or [64]
        adds.append((n[0], t, int(np.percentile(vs, 25))))
    return adds, len(pairs)


def evaluate(adds, dropped, kept):
    byp = collections.defaultdict(list)
    for idx, n in enumerate(dropped):
        byp[n[0]].append((n[1], idx))
    used, right, errs = set(), 0, []
    for p, t, v in adds:
        best = None
        for tt, idx in byp.get(p, []):
            if idx not in used and abs(tt - t) <= 0.06 and (best is None or abs(tt - t) < abs(best[0] - t)):
                best = (tt, idx)
        if best:
            used.add(best[1]); right += 1; errs.append(abs(best[0] - t) * 1000)
    return right, len(used), errs


rng = random.Random(7)
tot = collections.Counter()
errs_all = []
by_kind = collections.Counter()
perfs = [p for p in glob.glob(ASAP + r'\**\*.mid', recursive=True) if not p.endswith('midi_score.mid')]
perfs.sort()
for path in perfs[:LIMIT]:
    sp = os.path.join(os.path.dirname(path), 'midi_score.mid')
    if not os.path.exists(sp):
        continue
    perf, score = notes_of(path), notes_of(sp)
    kept, dropped = simulate(perf, rng)
    if not kept or not score:
        continue
    adds, anchors = restore(score, kept)
    right, rec, errs = evaluate(adds, dropped, kept)
    tot['perfs'] += 1; tot['notes'] += len(perf); tot['dropped'] += len(dropped)
    tot['added'] += len(adds); tot['right'] += right; tot['recovered'] += rec
    errs_all += errs
    # which kinds were recovered
    kd = dict(zip([(n[0], n[1]) for n in perf], kinds(perf)))
    for n in dropped:
        by_kind['dropped ' + kd[(n[0], n[1])].split('/')[0]] += 1
print(f"{tot['perfs']} performances, {tot['notes']:,} notes; dropped as Transkun would: {tot['dropped']:,} ({tot['dropped'] / tot['notes']:.1%})")
print(f"added from the score: {tot['added']:,}, right {tot['right']:,} ({tot['right'] / max(1, tot['added']):.0%}); recovered {tot['recovered']:,} of the dropped ({tot['recovered'] / max(1, tot['dropped']):.0%})")
if errs_all:
    print('timing of the right ones (ms): median %.0f, 90%% %.0f' % (np.median(errs_all), np.percentile(errs_all, 90)))
print(dict(by_kind))
