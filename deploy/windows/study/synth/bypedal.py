import json, sys, numpy as np
d, tag = sys.argv[1], sys.argv[2]
ids = {'01': 'vcc6v83i', '02': 'hsut683y', '05': 'ijkzxcza', '07': 'a79wpins', '08': '9smam2wk'}
for t, pid in ids.items():
    a = json.load(open(f'{d}/t{int(t)}.json')); b = json.load(open(f'{d}/{tag}-{t}.json'))
    perf = json.load(open(f'{d}/perf-{pid}.json'))
    damper, dp = np.array(perf['damper']), perf['damper_period']
    ons = np.array(sorted(n[1] for n in perf['notes'])) / 800.0
    ca, cb = np.array(a['curve']), np.array(b['curve'])
    ta, tb = ca[:, 0] - a['tracks'][0]['audio_start_s'], cb[:, 0] - b['tracks'][0]['audio_start_s']
    last = ons.max() + 1
    g = np.arange(0.5, min(ta.max(), tb.max(), last), 0.25)
    ia, ib = np.interp(g, ta, ca[:, 1]), np.interp(g, tb, cb[:, 1])
    diff = (ib - ib.mean()) - (ia - ia.mean())
    ped = np.array([damper[min(len(damper) - 1, int(x * 800 / dp))] if len(damper) else 0 for x in g])
    since = np.array([x - ons[ons <= x].max() if (ons <= x).any() else 9 for x in g])
    def m(sel): return f'{diff[sel].mean():+5.1f} ({sel.sum():4d})' if sel.sum() > 5 else '   -     '
    print(f'{t}: pedal down {m(ped >= 160)}  pedal up {m(ped < 96)}  | within 0.3 s of a note {m(since < 0.3)}  0.3-1 s {m((since >= 0.3) & (since < 1))}  1 s+ {m(since >= 1)}')
