# Compare the player's renderings with Zenph's CD of this piano, note by note.
# usage: compare.py DIR TAG  (DIR has t01.json... from the CD and TAG-01.json... from the player)
import json, sys, math, glob, os
import numpy as np
d, tag = sys.argv[1], sys.argv[2]
tracks = ['01', '02', '05', '07', '08']
def load(p):
    return json.load(open(p))
def slope(rows):
    keys = sorted(set(k for k, v, l in rows)); ki = {k: i for i, k in enumerate(keys)}
    X = np.zeros((len(rows), len(keys) + 1)); y = np.array([l for k, v, l in rows])
    for j, (k, v, l) in enumerate(rows): X[j, ki[k]] = 1; X[j, -1] = math.log10(v)
    b, *_ = np.linalg.lstsq(X, y, rcond=None)
    return -b[-1]
cd_all, sy_all, both = [], [], []
rel_cd, rel_sy = [], []
curve_r, ranges, landing = [], [], []
for t in tracks:
    a = load(f'{d}/t{int(t)}.json'); b = load(f'{d}/{tag}-{t}.json')
    na, nb = a['notes'], b['notes']
    if len(na) != len(nb):
        print('note counts differ', t, len(na), len(nb)); continue
    for x, y in zip(na, nb):
        if x['h']: cd_all.append((x['k'], x['v'], x['l']))
        if y['h']: sy_all.append((y['k'], y['v'], y['l']))
        if x['h'] and y['h']: both.append((t, x['k'], x['v'], x['l'], y['l'], x['r'], y['r']))
        if x['re'] > -999 and y['re'] > -999: rel_cd.append((x['k'], x['re'])); rel_sy.append((y['k'], y['re']))
    # loudness curves, lined up by where each recording's track starts
    ca, cb = np.array(a['curve']), np.array(b['curve'])
    sa, sb = a['tracks'][0]['audio_start_s'], b['tracks'][0]['audio_start_s']
    ta, tb = ca[:, 0] - sa, cb[:, 0] - sb
    last = max(n["on"] for n in na) + 1.0  # the music only, not the silence after it
    grid = np.arange(0, min(ta.max(), tb.max(), last), 0.25)
    ia, ib = np.interp(grid, ta, ca[:, 1]), np.interp(grid, tb, cb[:, 1])
    curve_r.append(np.corrcoef(ia, ib)[0, 1])
    ranges.append((np.percentile(ia, 95) - np.percentile(ia, 5), np.percentile(ib, 95) - np.percentile(ib, 5)))
    landing.append((a['tracks'][0].get('pedal_landing_ms', a['tracks'][0].get('landing_ms')), b['tracks'][0].get('pedal_landing_ms', b['tracks'][0].get('landing_ms'))))
print(f'notes heard: CD {len(cd_all)}, player {len(sy_all)}, both {len(both)}')
print(f'loudness slope (dB per tenfold velocity): CD {slope(cd_all):.1f}, player {slope(sy_all):.1f}')
B = np.array([(r[3], r[4]) for r in both])
# per track, centred
cen = []
for t in tracks:
    sel = np.array([(r[3], r[4]) for r in both if r[0] == t])
    if len(sel): cen.append(sel - sel.mean(axis=0))
C = np.vstack(cen)
r = np.corrcoef(C[:, 0], C[:, 1])[0, 1]
fit = np.polyfit(C[:, 0], C[:, 1], 1)[0]
diff = C[:, 1] - C[:, 0]
print(f'note by note: correlation {r:.3f}, player dB per CD dB {fit:.2f}, spread of the difference {diff.std():.1f} dB')
# the same between notes struck alone
alone = [i for i, row in enumerate(both) if row[5] >= 6 and row[6] >= 6]
print(f'  notes clearly heard in both ({len(alone)}): correlation {np.corrcoef(C[alone,0], C[alone,1])[0,1]:.3f}')
# by register: the player's level against the CD's, after the overall offset
regs = [(21, 36), (36, 48), (48, 60), (60, 72), (72, 84), (84, 96), (96, 109)]
off = diff.mean()
print('by register (player minus CD, dB, after the overall offset):')
keys = np.array([row[1] for row in both])
for lo, hi in regs:
    m = (keys >= lo) & (keys < hi)
    if m.sum() > 20: print(f'   keys {lo}-{hi-1}: {m.sum():5d} notes, {np.mean(diff[m]) - off:+.1f}')
if rel_cd:
    rc = np.array([v for k, v in rel_cd]); rs = np.array([v for k, v in rel_sy])
    print(f'release (12 dB drop after key-up, dampers down): {len(rc)} notes, CD median {np.median(rc):.0f} ms, player {np.median(rs):.0f} ms')
print('loudness curves over time: correlation', ' '.join(f'{x:.2f}' for x in curve_r))
print('  range (5-95%, dB) CD/player:', ' '.join(f'{a:.1f}/{b:.1f}' for a, b in ranges))
print('  pedal landing ms CD/player:', landing)
