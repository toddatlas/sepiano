# keyfix.py DIR TAG [PREV_JSON]: the player's level against the CD's, key by key
# (smoothed), as breakpoints to add to keyDb.
import json, sys, numpy as np
d, tag = sys.argv[1], sys.argv[2]
prev = json.load(open(sys.argv[3])) if len(sys.argv) > 3 else {}
diff = {}
for t in ['01', '02', '05', '07', '08']:
    a = json.load(open(f'{d}/t{int(t)}.json'))['notes']; b = json.load(open(f'{d}/{tag}-{t}.json'))['notes']
    rows = [(x['k'], y['l'] - x['l']) for x, y in zip(a, b) if x['h'] and y['h'] and x['r'] >= 6 and y['r'] >= 6]
    m = np.mean([v for k, v in rows])
    for k, v in rows: diff.setdefault(k, []).append(v - m)
keys = np.arange(21, 109)
raw = np.array([np.median(diff[k]) if len(diff.get(k, [])) >= 5 else np.nan for k in keys])
n = np.array([len(diff.get(k, [])) for k in keys])
# smooth over +-4 keys, weighted by notes; fill gaps from neighbours
sm = np.zeros(len(keys))
for i in range(len(keys)):
    lo, hi = max(0, i - 4), min(len(keys), i + 5)
    w = n[lo:hi].astype(float); v = np.nan_to_num(raw[lo:hi])
    sm[i] = (w * v).sum() / w.sum() if w.sum() > 0 else np.nan
idx = np.where(~np.isnan(sm))[0]
sm = np.interp(np.arange(len(keys)), idx, sm[idx])
# breakpoints every 6 keys; the correction is minus the difference, added to what was there
bp = {}
for k in range(21, 109, 6):
    i = k - 21
    bp[k] = round(float(prev.get(str(k), 0) - sm[i]), 1)
bp[108] = round(float(prev.get('108', 0) - sm[-1]), 1)
print(json.dumps(bp))
