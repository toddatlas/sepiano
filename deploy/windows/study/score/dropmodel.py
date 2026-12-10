"""Transkun's misses, as a model: the chance a note is missed by its kind
(a trill note, a quick repeat of its key, or other), how soon its key was
struck before, and how soft it is within its piece. From the Rachmaninoff
CD study against Zenph's files. Writes dropmodel.json."""
import bisect
import collections
import json
import pickle
import sys

import numpy as np

data = pickle.load(open(sys.argv[1] + '/repeats.pkl', 'rb'))


def features(notes):
    """notes: [(key, on, vel_rank)] sorted by on. Each note's kind and
    softness band."""
    byk = collections.defaultdict(list)
    for k, on, r in notes:
        byk[k].append(on)
    last = {}
    out = []
    for k, on, r in notes:
        ioi = on - last.get(k, -1e9)
        last[k] = on
        kind = 'other'
        if ioi < 0.15:
            kind = 'repeat'
            for nb in (k - 2, k - 1, k + 1, k + 2):
                ts = byk.get(nb, [])
                i = bisect.bisect_left(ts, on - 0.12)
                if i < len(ts) and ts[i] < on + 0.12:
                    kind = 'trill'
                    break
        elif ioi < 0.3:
            kind = 'quick'
        band = min(3, int(r * 4))  # 0 loudest quarter … 3 softest
        out.append((kind, band))
    return out


def ranks(vals, louder_smaller):
    order = np.argsort(np.argsort(vals))
    r = order / max(1, len(vals) - 1)
    return 1 - r if not louder_smaller else r  # 0 loud … 1 soft


counts = collections.defaultdict(lambda: [0, 0])
for t in data['rach']:
    sh = t['shift']
    byk = collections.defaultdict(list)
    for n in t['notes']:
        byk[int(n[2])].append(n[0] - sh)
    z = sorted(t['zen'], key=lambda n: n[1])
    vr = ranks(np.array([n[3] for n in z]), louder_smaller=True)  # SE: bigger is softer
    feats = features([(int(n[0]), n[1], vr[i]) for i, n in enumerate(z)])
    for (k, on, off, v), f in zip(z, feats):
        missed = not any(abs(x - on) <= 0.05 for x in byk.get(int(k), []))
        c = counts[f]
        c[0] += 1
        c[1] += missed
model = {}
for kind in ('trill', 'repeat', 'quick', 'other'):
    row = []
    for band in range(4):
        n, m = counts[(kind, band)]
        p = m / n if n >= 20 else None
        model[f'{kind}/{band}'] = p
        row.append(f'{m:4}/{n:5} ({p:.0%})' if p is not None else f'{m:4}/{n:5} (few)')
    print(f'{kind:7}', '  '.join(row))
json.dump(model, open(sys.argv[1] + '/dropmodel.json', 'w'), indent=1)
