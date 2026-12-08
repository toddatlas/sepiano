"""Note-by-note comparison of the listening test's seven pairs.

Joins the Listen result (levels heard on the iPhone, velocities as played)
with the SE files (durations, pedals). Writes pairs.pkl for later steps.
"""
import bisect
import json
import math
import pickle
import statistics as st
import sys

import numpy as np

SCR = sys.argv[1]
PIECES = sys.argv[2]
res = json.load(open(SCR + '/ls1.json'))['result']
tracks = res['tracks']
N = res['notes']
names = ['A', 'A#', 'B', 'C', 'C#', 'D', 'D#', 'E', 'F', 'F#', 'G', 'G#']


def nm(k):
    return names[(k - 21) % 12] + str((k - 12) // 12)


def loud(v):
    return math.log(640 / max(v, 1))


by_track = {}
for n in N:
    by_track.setdefault(n['t'], []).append(n)


def dump(i):
    d = json.load(open(f"{PIECES}/{tracks[i]['piece_id']}/dump.json"))
    return d


def attach(i):
    """Listen notes of track i, each with its file note (duration)."""
    ln = sorted(by_track[i], key=lambda n: n['on'])
    d = dump(i)
    fn = d['notes']
    byk = {}
    for j, x in enumerate(fn):
        byk.setdefault(int(x[0]), []).append((x[1], j))
    # offset: listen on - file on
    diffs = []
    for n in ln[:400]:
        c = byk.get(n['k'], [])
        if not c:
            continue
        best = min(c, key=lambda p: abs(p[0] - n['on']))
        if abs(best[0] - n['on']) < 2:
            diffs.append(n['on'] - best[0])
    off = st.median(diffs)
    out = []
    for n in ln:
        c = byk.get(n['k'], [])
        best = min(c, key=lambda p: abs(p[0] + off - n['on'])) if c else None
        x = dict(n)
        if best and abs(best[0] + off - n['on']) < 0.02:
            f = fn[best[1]]
            x['dur'] = f[2] - f[1] if f[2] >= 0 else None
            x['fv'] = f[3]
            x['fon'] = f[1]
        else:
            x['dur'] = None
        out.append(x)
    return out, off, d


pairs = []
for p in res['pairs']:
    a, b, c = p['a'], p['b'], p['compare']
    na, offa, da = attach(a)
    nb, offb, db = attach(b)
    sh = c['shift_s']
    byk = {}
    for j, n in enumerate(nb):
        byk.setdefault(n['k'], []).append((n['on'], j))
    for k in byk:
        byk[k].sort()
    used = set()
    m = []
    for i, n in enumerate(na):
        cand = byk.get(n['k'], [])
        x = n['on'] + sh
        ts = [q[0] for q in cand]
        lo = bisect.bisect_left(ts, x - 0.06)
        best = None
        for q in cand[lo:]:
            if q[0] > x + 0.06:
                break
            if q[1] in used:
                continue
            if best is None or abs(q[0] - x) < abs(best[0] - x):
                best = q
        if best:
            used.add(best[1])
            m.append((i, best[1]))
    pairs.append(dict(a=a, b=b, sh=sh, na=na, nb=nb, m=m, offa=offa, offb=offb,
                      lpa=da['lp'], lpb=db['lp'], spa=da['sp'], spb=db['sp'],
                      title=tracks[a]['title']))
    print(f"{tracks[a]['title'][:28]:28} matched {len(m)} of {len(na)}/{len(nb)}  file offsets {offa:.3f} {offb:.3f}"
          f"  durations found {sum(1 for n in na if n['dur'] is not None)}/{len(na)} {sum(1 for n in nb if n['dur'] is not None)}/{len(nb)}")

pickle.dump(dict(pairs=pairs, tracks=tracks, keys=res['keys']), open(SCR + '/pairs.pkl', 'wb'))
