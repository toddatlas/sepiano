"""Timing, chord spread, note lengths, missing notes and pedals."""
import pickle
import statistics as st
import sys

import numpy as np

SCR = sys.argv[1]
D = pickle.load(open(SCR + '/pairs.pkl', 'rb'))
pairs = D['pairs']
import base64
for _p in pairs:
    for _k in ('lpa', 'lpb', 'spa', 'spb'):
        if isinstance(_p[_k], str):
            _p[_k] = list(base64.b64decode(_p[_k]))
R = pickle.load(open(SCR + '/rows.pkl', 'rb'))
rows, groups = R['rows'], R['groups']
names = ['A', 'A#', 'B', 'C', 'C#', 'D', 'D#', 'E', 'F', 'F#', 'G', 'G#']


def nm(k):
    return names[(k - 21) % 12] + str((k - 12) // 12)


def q(x, ps=(0.5, 0.9, 0.99)):
    return ' '.join(f'{v:.0f}' for v in np.quantile(np.abs(x), ps))


print('== E. Timing (files): transcription onset minus original, after the overall shift ==')
for pi, p in enumerate(pairs):
    d = np.array([(p['nb'][j]['on'] - p['na'][i]['on'] - p['sh']) * 1000 for i, j in p['m']])
    d -= np.median(d)
    print(f"  {p['title'][:28]:28} |diff| median/90%/99%: {q(d)} ms   over 30 ms: {np.mean(np.abs(d) > 30):.1%}")
# heard: strike delays of matched notes
sd = [r['sb'] - r['sa'] for r in rows if r['sa'] > -999 and r['sb'] > -999]
print(f'  heard strike, trans minus orig (same notes): median {np.median(sd):+.1f} ms, half within {np.quantile(np.abs(np.array(sd)-np.median(sd)), .5):.0f} ms')

print('\n== F. Chords: how spread their notes are (first to last, ms) ==')
spa, spb = [], []
for pi, g in groups:
    p = pairs[pi]
    mm = dict(p['m'])
    gm = [i for i in g if i in mm]
    if len(gm) >= 3:
        a = [p['na'][i]['on'] for i in gm]
        b = [p['nb'][mm[i]]['on'] for i in gm]
        spa.append((max(a) - min(a)) * 1000)
        spb.append((max(b) - min(b)) * 1000)
spa, spb = np.array(spa), np.array(spb)
print(f'  {len(spa)} chords of 3+: spread median orig {np.median(spa):.0f} ms trans {np.median(spb):.0f} ms;'
      f' 90%: {np.quantile(spa, .9):.0f} / {np.quantile(spb, .9):.0f}; r {np.corrcoef(spa, spb)[0, 1]:.2f}')
# order of the notes in a rolled chord (spread >= 20 ms): same order?
same = tot = 0
for pi, g in groups:
    p = pairs[pi]
    mm = dict(p['m'])
    gm = [i for i in g if i in mm]
    if len(gm) >= 3:
        a = [p['na'][i]['on'] for i in gm]
        if max(a) - min(a) >= 0.02:
            b = [p['nb'][mm[i]]['on'] for i in gm]
            oa = np.argsort(a)
            ob = np.argsort(b)
            tot += 1
            same += oa[0] == ob[0]
print(f'  rolled chords (20 ms+): the same note first in {same} of {tot}')

print('\n== G. Note lengths (files) ==')


def pedal_at(lp, t):
    i = int(t / 0.01)
    return lp[i] if 0 <= i < len(lp) else 0


for pi, p in enumerate(pairs):
    ra, rb, up_short, up_long, dn = [], [], [], [], []
    for i, j in p['m']:
        a, b = p['na'][i], p['nb'][j]
        if a['dur'] and b['dur'] and a['dur'] > 0 and b['dur'] > 0:
            ped = pedal_at(p['lpa'], a['on'] + a['dur'])
            diff = (b['dur'] - a['dur']) * 1000
            (dn if ped >= 128 else up_short).append(diff)
    print(f"  {p['title'][:28]:28} pedal up at the release: trans-orig length median {np.median(up_short):+5.0f} ms "
          f"(half within {np.quantile(np.abs(np.array(up_short) - np.median(up_short)), .5):.0f})  n {len(up_short):4};"
          f"  pedal down: {np.median(dn) if dn else float('nan'):+5.0f} ms n {len(dn)}")

print('\n== H. Notes in one and not the other ==')
for pi, p in enumerate(pairs):
    mi = {i for i, j in p['m']}
    mj = {j for i, j in p['m']}
    miss = [p['na'][i] for i in range(len(p['na'])) if i not in mi]
    extra = [p['nb'][j] for j in range(len(p['nb'])) if j not in mj]
    # repeated notes: same key within 150 ms before
    def rep(n, ns):
        return any(m['k'] == n['k'] and 0 < n['on'] - m['on'] < 0.15 for m in ns)
    na = p['na']
    byk = {}
    for n in na:
        byk.setdefault(n['k'], []).append(n['on'])
    def prev_gap(n):
        ts = [t for t in byk[n['k']] if t < n['on'] - 1e-6]
        return n['on'] - max(ts) if ts else 99
    rr = sum(1 for n in miss if prev_gap(n) < 0.2)
    allr = sum(1 for n in na if prev_gap(n) < 0.2)
    print(f"  {p['title'][:28]:28} missing {len(miss):3} (soft: median vel {st.median([n['v'] for n in miss]) if miss else 0:5.0f} vs {st.median([n['v'] for n in na]):5.0f};"
          f" quick repeats {rr} = {rr / max(1, len(miss)):.0%} vs {allr / len(na):.0%} of all)  extra {len(extra)}")
    if pi == 5:
        ks = {}
        for n in miss:
            ks[nm(n['k'])] = ks.get(nm(n['k']), 0) + 1
        print('     most missed keys:', sorted(ks.items(), key=lambda x: -x[1])[:10])
        gaps = [prev_gap(n) for n in miss]
        print('     time since the same key before (s): quartiles', np.round(np.quantile([g for g in gaps if g < 99], [.25, .5, .75]), 3))

print('\n== I. Pedals (files) ==')


def changes(lp, thr=128):
    up, dn = [], []
    for i in range(1, len(lp)):
        if lp[i - 1] >= thr > lp[i]:
            up.append(i * 0.01)
        if lp[i - 1] < thr <= lp[i]:
            dn.append(i * 0.01)
    return up, dn


for p in pairs:
    a, b = np.array(p['lpa'], float), np.array(p['lpb'], float)
    sh = int(round(p['sh'] / 0.01))
    b2 = b[sh:] if sh >= 0 else np.concatenate([np.zeros(-sh), b])
    n = min(len(a), len(b2))
    agree = np.mean((a[:n] >= 128) == (b2[:n] >= 128))
    ua, da = changes(a[:n])
    ub, db = changes(b2[:n])
    def near(xs, ys):
        out = []
        for x in xs:
            if ys:
                y = min(ys, key=lambda y: abs(y - x))
                if abs(y - x) < 0.5:
                    out.append((y - x) * 1000)
        return out
    lu, ld = near(ua, ub), near(da, db)
    mins = n * 0.01 / 60
    sa, sb = np.array(p['spa'], float), np.array(p['spb'], float)
    print(f"  {p['title'][:28]:28} damper agrees {agree:.0%}; lifts orig {len(ua) / mins:4.0f}/min trans {len(ub) / mins:4.0f}/min;"
          f" lifts matched {len(lu)}/{len(ua)} trans later by {np.median(lu) if lu else 0:+4.0f} ms; presses later by {np.median(ld) if ld else 0:+4.0f} ms;"
          f" depth when down {np.median(a[a >= 128]):.0f}/{np.median(b[b >= 128]) if (b >= 128).any() else 0:.0f};"
          f" soft pedal down {np.mean(sa >= 64):.0%}/{np.mean(sb >= 64):.0%}")
