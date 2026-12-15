import json, sys, numpy as np
d = sys.argv[1]
ids = {'01': 'vcc6v83i', '02': 'hsut683y', '05': 'ijkzxcza', '07': 'a79wpins', '08': '9smam2wk'}
for tag in sys.argv[2:]:
    out = []
    for t, pid in ids.items():
        a = json.load(open(f'{d}/t{int(t)}.json')); b = json.load(open(f'{d}/{tag}-{t}.json'))
        perf = json.load(open(f'{d}/perf-{pid}.json'))
        # sounding: a key held, or within 1 s of a note's start
        spans = [(n[1] / 800, max(n[2] / 800, n[1] / 800 + 1)) for n in perf['notes']]
        ca, cb = np.array(a['curve']), np.array(b['curve'])
        ta, tb = ca[:, 0] - a['tracks'][0]['audio_start_s'], cb[:, 0] - b['tracks'][0]['audio_start_s']
        last = max(s for s, e in spans) + 1
        g = np.arange(0.5, min(ta.max(), tb.max(), last), 0.25)
        snd = np.zeros(len(g), bool)
        for s, e in spans:
            snd[(g >= s) & (g <= e)] = True
        ia, ib = np.interp(g, ta, ca[:, 1]), np.interp(g, tb, cb[:, 1])
        out.append(f'{np.corrcoef(ia[snd], ib[snd])[0, 1]:.2f} ({snd.mean():.0%} of the time)')
    print(f'{tag:4s} loudness over time while music sounds:', '  '.join(out))
