"""Completing fast repeated-note figures: where a key is being repeated
quickly (its transcribed notes nearby come a steady d apart, d under
0.15 s), a gap of about 2d or 3d holds one or two strikes the transcriber
missed; they are put back evenly. Scored against Zenph's files."""
import bisect
import collections
import pickle
import sys

import numpy as np

data = pickle.load(open(sys.argv[1] + '/repeats.pkl', 'rb'))


def complete(notes, d_max=0.15, around=1.5, need=2, tol=0.22, max_fill=3):
    """notes: [on, off, key, loud] (transcriber's). Returns the strikes to
    add: (key, time, loud)."""
    byk = collections.defaultdict(list)
    for n in notes:
        byk[int(n[2])].append(n)
    adds = []
    for k, ns in byk.items():
        ns.sort(key=lambda n: n[0])
        on = [n[0] for n in ns]
        iois = np.diff(on)
        for i, g in enumerate(iois):
            # The figure's step: this key's quick intervals nearby.
            lo, hi = bisect.bisect_left(on, on[i] - around), bisect.bisect_right(on, on[i] + around)
            near = [x for x in iois[max(lo, 0):max(hi - 1, 0)] if x < d_max]
            if len(near) < need:
                continue
            d = float(np.median(near))
            m = round(g / d)
            if m < 2 or m > max_fill + 1 or abs(g - m * d) > tol * d:
                continue
            for j in range(1, m):
                adds.append((k, on[i] + j * g / m, ns[i][3]))
    return adds


def score(tracks, **kw):
    added = right = got = missed_rep = missed_all = 0
    for t in tracks:
        sh = t['shift']
        zl = {}
        miss = []
        last = {}
        byk = collections.defaultdict(list)
        for n in t['notes']:
            byk[int(n[2])].append(n[0] - sh)
        for k, on, off, v in t['zen']:
            rep = on - last.get(k, -1e9) < 0.15
            last[k] = on
            if not any(abs(x - on) <= 0.05 for x in byk.get(int(k), [])):
                miss.append((int(k), on, rep))
        missed_all += len(miss)
        missed_rep += sum(1 for m in miss if m[2])
        used = set()
        for k, tm, loud in complete(t['notes'], **kw):
            added += 1
            tz = tm - sh
            best = None
            for idx, (mk, mo, rep) in enumerate(miss):
                if mk == k and abs(mo - tz) <= 0.04 and idx not in used:
                    best = idx
                    break
            if best is not None:
                used.add(best)
                right += 1
        got += len(used)
    return added, right, got, missed_rep, missed_all


for name in ('rach', 'goldberg'):
    for kw in (dict(), dict(need=3), dict(tol=0.15), dict(d_max=0.2), dict(need=1)):
        a, r, g, mr, ma = score(data[name], **kw)
        print(f'{name:8} {str(kw):18} added {a:4}, right {r:4} ({r / max(1, a):.0%}); missed repeats {mr}, recovered {g} ({g / max(1, mr):.0%} of the repeats; all missed {ma})')
