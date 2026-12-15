import json, glob, math, sys, collections
import numpy as np
rows = []
for f in sorted(glob.glob(sys.argv[1] + '/t*.json')):
    r = json.load(open(f))
    notes = r['notes']
    ons = sorted((n['on'], n['k']) for n in notes)
    times = np.array([o for o, _ in ons])
    for n in notes:
        if not n['h'] or n['v'] <= 0 or n['v'] >= 640:
            continue
        # neighbours: other notes struck within 150 ms
        lo, hi = np.searchsorted(times, n['on'] - 0.15), np.searchsorted(times, n['on'] + 0.15)
        rows.append((f[-7:-5], n['k'], n['v'], n['l'], n['r'], hi - lo - 1))
print('heard notes', len(rows))
def fit(sel, label):
    keys = sorted(set(k for _, k, *_ in sel))
    ki = {k: i for i, k in enumerate(keys)}
    X = np.zeros((len(sel), len(keys) + 1)); y = np.zeros(len(sel))
    for j, (t, k, v, l, rr, nb) in enumerate(sel):
        X[j, ki[k]] = 1; X[j, -1] = math.log10(v); y[j] = l
    b, *_ = np.linalg.lstsq(X, y, rcond=None)
    res = y - X @ b
    slope = b[-1]
    # the shape: mean residual + linear part by velocity band
    bands = [(0, 40), (40, 64), (64, 100), (100, 160), (160, 250), (250, 400), (400, 640)]
    shape = []
    for a, c in bands:
        idx = [j for j, s in enumerate(sel) if a <= s[2] < c]
        if len(idx) >= 20:
            mv = np.median([sel[j][2] for j in idx])
            shape.append((a, c, len(idx), round(float(np.mean(res[idx]) + slope * math.log10(mv) - slope * math.log10(100)), 1)))
    print(f'{label}: {len(sel)} notes, {slope:.1f} dB per tenfold velocity (SE 24->400 = {abs(slope)*math.log10(400/24):.1f} dB), residual sd {np.std(res):.1f} dB')
    for s in shape:
        print(f'    vel {s[0]:3d}-{s[1]:3d}: {s[2]:5d} notes, level vs vel 100: {s[3]:+5.1f} dB')
fit(rows, 'all heard')
fit([r for r in rows if r[4] >= 6], 'clear rise (6 dB+)')
fit([r for r in rows if r[5] == 0 and r[4] >= 3], 'struck alone')
