import sys, os, json, collections, numpy as np, warnings
warnings.filterwarnings('ignore')
S=sys.argv[1]; sys.argv=[sys.argv[0], S, '0']
exec(open(S+'/restore3.py').read().split("A = ASAP")[0])
import xmlscore
P=r'C:\Users\todd\sepiano\audio\CDs\Keith Jarrett - Paris Concert'
for name, mxl, nj in (('October 17, 1988', S+r'\omr\october17\october171988.mxl', P+r'\01 - October 17, 1988.notes.json'),):
    ns = [n for n in xmlscore.read(mxl) if not n['tie_stop'] and not n['grace']]
    trans = sorted(((int(n[2]), float(n[0]), float(n[1]), float(n[3])) for n in json.load(open(nj, encoding='utf-8'))['notes']), key=lambda n: (n[1], n[0]))
    print(name, 'staves:', collections.Counter(n['staff'] for n in ns))
    res=[]
    q_end = max(n['on'] for n in ns)
    for shift in (0, 12):
        for T0 in range(0, 300, 5):
            for L in (90, 120, 150, 180, 240):
                qs = L / q_end
                score = sorted(((n['pitch'] + (shift if n['staff']=='2' else 0), n['on']*qs, (n['on']+max(n['dur'],0.1))*qs, 64) for n in ns), key=lambda n: (n[1], n[0]))
                tr=[n for n in trans if T0 <= n[1] < T0+L]
                if len(tr) < 30: continue
                mapf = dtw_map(score, tr)
                pairs=[]
                for W in (0.4, 0.2, 0.1):
                    pairs = match(score, tr, mapf, W); mapf = time_map(score, tr, pairs)
                res.append((2*len(pairs)/(len(score)+len(tr)), shift, T0, L, len(pairs)/len(score), len(pairs)/len(tr)))
    res.sort(reverse=True)
    for r in res[:3]:
        print(f'   bass staff {r[1]:+d}: {r[2]}-{r[2]+r[3]} s; written notes found {r[4]:.0%}, Transkun\'s notes in the writing {r[5]:.0%}')
