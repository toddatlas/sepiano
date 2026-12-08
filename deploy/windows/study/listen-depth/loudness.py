"""Loudness: by level, register, chords and keys, original against transcription."""
import math
import pickle
import statistics as st
import sys

import numpy as np

SCR = sys.argv[1]
D = pickle.load(open(SCR + '/pairs.pkl', 'rb'))
pairs = D['pairs']
names = ['A', 'A#', 'B', 'C', 'C#', 'D', 'D#', 'E', 'F', 'F#', 'G', 'G#']


def nm(k):
    return names[(k - 21) % 12] + str((k - 12) // 12)


def loud_db(v):
    # the analysis' loud() is ln(640/v); in decibels of "file loudness" this
    # is only a scale. Keep natural units.
    return math.log(640 / max(v, 1))


def fit(x, y):
    x, y = np.asarray(x), np.asarray(y)
    s, i = np.polyfit(x, y, 1)
    return s, i, np.corrcoef(x, y)[0, 1]


rows = []  # matched, heard in both
for pi, p in enumerate(pairs):
    for i, j in p['m']:
        a, b = p['na'][i], p['nb'][j]
        rows.append(dict(p=pi, k=a['k'], la=a['l'], lb=b['l'], ha=a['h'], hb=b['h'],
                         va=a['v'], vb=b['v'], ona=a['on'], onb=b['on'], sh=p['sh'],
                         sa=a['s'], sb=b['s'], ra=a['r'], rb=b['r'],
                         fona=a.get('fon'), fonb=b.get('fon'), da=a['dur'], db=b['dur']))
H = [r for r in rows if r['ha'] and r['hb']]
print('matched', len(rows), 'heard in both', len(H))

# per-pair median difference removed (level differences between pairs are ~0 anyway)
pm = {}
for pi in range(len(pairs)):
    pm[pi] = st.median([r['lb'] - r['la'] for r in H if r['p'] == pi])

print('\n== A. Loud and soft: does the transcription squeeze or stretch the dynamics? ==')
la = np.array([r['la'] for r in H])
lb = np.array([r['lb'] - pm[r['p']] for r in H])
s, i, c = fit(la, lb)
print(f'heard: trans level against orig level: slope {s:.2f} (1 = same contrast), r {c:.2f}')
qs = np.quantile(la, [0, .1, .25, .5, .75, .9, 1])
for lo, hi in zip(qs[:-1], qs[1:]):
    sel = (la >= lo) & (la <= hi)
    print(f'  orig heard {lo:5.1f}..{hi:5.1f} dB: trans - orig median {np.median(lb[sel]-la[sel]):+5.2f} dB  (n {sel.sum()})')
# regression to the mean: same test the other way round
s2, _, _ = fit(lb, la)
print(f'  (the other way round: orig against trans slope {s2:.2f}; both below 1 = measurement noise, not squeezing)')
va = np.array([loud_db(r['va']) for r in rows])
vb = np.array([loud_db(r['vb']) for r in rows])
s, i, c = fit(va, vb)
print(f'files as played: trans loudness against orig: slope {s:.2f}, r {c:.2f}')
qs = np.quantile(va, [0, .1, .25, .5, .75, .9, 1])
for lo, hi in zip(qs[:-1], qs[1:]):
    sel = (va >= lo) & (va <= hi)
    vv = [r['va'] for r, ok in zip(rows, sel) if ok]
    ww = [r['vb'] for r, ok in zip(rows, sel) if ok]
    print(f'  orig velocity {min(vv):4}..{max(vv):4}: trans median velocity {st.median(ww):6.1f} vs orig {st.median(vv):6.1f}')

print('\n== B. By register (heard, trans - orig, pair median removed) ==')
for lo, hi, lab in [(21, 35, 'A0-B1'), (36, 47, 'C2-B2'), (48, 59, 'C3-B3'), (60, 71, 'C4-B4'),
                    (72, 83, 'C5-B5'), (84, 95, 'C6-B6'), (96, 108, 'C7-C8')]:
    d = [r['lb'] - pm[r['p']] - r['la'] for r in H if lo <= r['k'] <= hi]
    dv = [loud_db(r['vb']) - loud_db(r['va']) for r in rows if lo <= r['k'] <= hi]
    if d:
        print(f'  {lab:6} n {len(d):5}  heard {st.median(d):+5.2f} dB   files {st.median(dv):+5.3f} (ln units; 0.115 = one 12% step)')

print('\n== C. Chords: the balance of notes struck together ==')
# group original notes within 30 ms
groups = []
for pi, p in enumerate(pairs):
    mm = dict(p['m'])
    na = p['na']
    order = sorted(range(len(na)), key=lambda i: na[i]['on'])
    g = []
    for i in order:
        if g and na[i]['on'] - na[g[0]]['on'] > 0.03:
            groups.append((pi, g))
            g = []
        g.append(i)
    if g:
        groups.append((pi, g))
mean_a, mean_b, dev_a, dev_b, top_a, top_b, vdev_a, vdev_b, vtop_a, vtop_b = ([] for _ in range(10))
for pi, g in groups:
    p = pairs[pi]
    mm = dict(p['m'])
    hs = [(p['na'][i], p['nb'][mm[i]]) for i in g if i in mm and p['na'][i]['h'] and p['nb'][mm[i]]['h']]
    vs = [(p['na'][i], p['nb'][mm[i]]) for i in g if i in mm]
    if len(hs) >= 2:
        ma = st.mean(a['l'] for a, b in hs)
        mb = st.mean(b['l'] for a, b in hs)
        mean_a.append(ma)
        mean_b.append(mb - pm[pi])
        for a, b in hs:
            dev_a.append(a['l'] - ma)
            dev_b.append(b['l'] - mb)
        if len(hs) >= 3:
            top = max(hs, key=lambda ab: ab[0]['k'])
            rest = [ab for ab in hs if ab is not top]
            top_a.append(top[0]['l'] - st.mean(a['l'] for a, b in rest))
            top_b.append(top[1]['l'] - st.mean(b['l'] for a, b in rest))
    if len(vs) >= 2:
        ma = st.mean(loud_db(a['v']) for a, b in vs)
        mb = st.mean(loud_db(b['v']) for a, b in vs)
        for a, b in vs:
            vdev_a.append(loud_db(a['v']) - ma)
            vdev_b.append(loud_db(b['v']) - mb)
        if len(vs) >= 3:
            top = max(vs, key=lambda ab: ab[0]['k'])
            rest = [ab for ab in vs if ab is not top]
            vtop_a.append(loud_db(top[0]['v']) - st.mean(loud_db(a['v']) for a, b in rest))
            vtop_b.append(loud_db(top[1]['v']) - st.mean(loud_db(b['v']) for a, b in rest))
s, _, c = fit(mean_a, mean_b)
print(f'chord as a whole (heard; {len(mean_a)} chords): slope {s:.2f}, r {c:.2f}')
s, _, c = fit(dev_a, dev_b)
print(f'notes within a chord, against the chord (heard; {len(dev_a)} notes): slope {s:.2f}, r {c:.2f};'
      f' spread orig {np.std(dev_a):.2f} dB trans {np.std(dev_b):.2f} dB')
s, _, c = fit(vdev_a, vdev_b)
print(f'notes within a chord (files as played): slope {s:.2f}, r {c:.2f}; spread orig {np.std(vdev_a):.3f} trans {np.std(vdev_b):.3f}')
print(f'top note over the rest, chords of 3+: heard orig {np.mean(top_a):+.2f} dB, trans {np.mean(top_b):+.2f} dB (n {len(top_a)});'
      f' files orig {np.mean(vtop_a):+.3f} trans {np.mean(vtop_b):+.3f} (n {len(vtop_a)})')
print(f'  top note the loudest of its chord: heard orig {np.mean([x > 0 for x in top_a]):.0%}, trans {np.mean([x > 0 for x in top_b]):.0%}')

print('\n== D. Keys: does the transcription carry the piano\'s own key differences? ==')
# each key's heard difference, trans - orig
kd = {}
for r in H:
    kd.setdefault(r['k'], []).append(r['lb'] - pm[r['p']] - r['la'])
# the piano's own key offsets, from the originals only: level against file loudness, by key, against neighbours
xs = [loud_db(r['va']) for r in H]
ys = [r['la'] for r in H]
s, i, _ = fit(xs, ys)
kres = {}
for r in H:
    kres.setdefault(r['k'], []).append(r['la'] - (i + s * loud_db(r['va'])))
kmed = {k: st.median(v) for k, v in kres.items() if len(v) >= 8}
voicing = {}
for k in kmed:
    nb = [kmed[j] for j in range(k - 4, k + 5) if j != k and j in kmed]
    if len(nb) >= 3:
        voicing[k] = kmed[k] - st.median(nb)
kdm = {k: st.median(v) for k, v in kd.items() if len(v) >= 8}
# the transcription's own key differences against neighbours (so a register trend doesn't count)
kdn = {}
for k in kdm:
    nb = [kdm[j] for j in range(k - 4, k + 5) if j != k and j in kdm]
    if len(nb) >= 3:
        kdn[k] = kdm[k] - st.median(nb)
common = sorted(set(voicing) & set(kdn))
s, _, c = fit([voicing[k] for k in common], [kdn[k] for k in common])
print(f'{len(common)} keys: trans-orig difference against the key\'s own voicing offset: slope {s:.2f}, r {c:.2f}')
# also the files: does the transcription's velocity per key lean the same way?
kv = {}
for r in rows:
    kv.setdefault(r['k'], []).append(loud_db(r['vb']) - loud_db(r['va']))
kvm = {k: st.median(v) for k, v in kv.items() if len(v) >= 8}
kvn = {}
for k in kvm:
    nb = [kvm[j] for j in range(k - 4, k + 5) if j != k and j in kvm]
    if len(nb) >= 3:
        kvn[k] = kvm[k] - st.median(nb)
common2 = sorted(set(voicing) & set(kvn))
s, _, c = fit([voicing[k] for k in common2], [kvn[k] for k in common2])
print(f'files: trans velocity lean per key against the key\'s voicing offset: slope {s:.3f}, r {c:.2f}')
print('keys standing out (heard voicing offset |>=3 dB|), with the transcription\'s lean:')
for k in common:
    if abs(voicing[k]) >= 3:
        print(f'  {nm(k):4} voicing {voicing[k]:+5.1f} dB   trans-orig heard {kdn[k]:+5.1f} dB   files {kvn.get(k, float("nan")):+.3f}  n {len(kd[k])}')
# consistency of per-key trans-orig across pairs
cons = []
for k in kdm:
    per = []
    for pi in range(len(pairs)):
        d = [r['lb'] - pm[r['p']] - r['la'] for r in H if r['k'] == k and r['p'] == pi]
        if len(d) >= 4:
            per.append(st.median(d))
    if len(per) >= 4:
        cons.append((k, per))
print('keys with a trans-orig difference of the same sign in every piece (4+ pieces, |median| >= 1.5 dB):')
for k, per in cons:
    if (all(x > 0 for x in per) or all(x < 0 for x in per)) and abs(st.median(per)) >= 1.5:
        print(f'  {nm(k):4} {" ".join(f"{x:+.1f}" for x in per)}')
pickle.dump(dict(rows=rows, groups=groups, pm=pm), open(SCR + '/rows.pkl', 'wb'))
