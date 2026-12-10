"""Against Zenph's exact key releases (the Rachmaninoff CD): when Transkun
ends a note shortly before its next damper press, did the pianist hold
the key into the pedal?"""
import json, sys, os, collections, numpy as np
S = sys.argv[1]
code = open(S + '/realtest.py', encoding='utf-8').read()
exec(code[code.index("def best_shift"):code.index("def kong_at")])
Z = {os.path.basename(k): v for k, v in json.load(open(S + '/zenph-notes.json')).items()}
res = collections.Counter(); per = []
for line in open(r'C:\Users\todd\sepiano\audio\_study\rach-transkun.pairs', encoding='utf-8'):
    tr, kb, nj = line.rstrip('\n').split('\t')
    if int(tr) > 13: continue
    d = json.load(open(nj, encoding='utf-8'))
    trans = sorted(((int(n[2]), float(n[0]), float(n[1]), float(n[3])) for n in d['notes']), key=lambda n: (n[1], n[0]))
    presses = sorted(a for a, b in d['damper'])
    ivs = sorted(tuple(x) for x in d['damper'])
    def down_at(x): return any(a <= x <= b for a, b in ivs)
    z = [(int(k), on, off, v) for k, on, off, v in Z[os.path.basename(kb)]]
    sh = best_shift(trans, z)
    truth = sorted(((k, on + sh, off + sh, v) for k, on, off, v in z), key=lambda n: (n[1], n[0]))
    m = pair(trans, truth)
    import bisect
    for i, j in m.items():
        t, r = trans[i][1], trans[i][2]
        k = bisect.bisect_right(presses, r)
        if k >= len(presses): continue
        p = presses[k]
        if not (0 < p - r < 0.15) or p <= t or down_at(r): continue
        zr = truth[j][2]
        res['all'] += 1
        res['the key held past the press (Zenph)' if zr > p + 0.02 else 'let go before the press (Zenph)'] += 1
        per.append(zr - r)
print(f"Transkun notes ending with the pedal up, within 0.15 s before Transkun's next damper press, matched to Zenph's: {res['all']}")
for k in ('the key held past the press (Zenph)', 'let go before the press (Zenph)'):
    print(f'   {res[k]:5} ({res[k]/max(1,res["all"]):.0%})  {k}')
print(f'   Zenph lets go later than Transkun by {np.median(per)*1000:.0f} ms (median), 10%-90%: {np.percentile(per,10)*1000:.0f} to {np.percentile(per,90)*1000:.0f} ms')
