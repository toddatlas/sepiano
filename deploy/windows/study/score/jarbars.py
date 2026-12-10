import sys, os, json, collections, numpy as np, warnings
warnings.filterwarnings('ignore')
S=sys.argv[1]; sys.argv=[sys.argv[0], S, '0']
exec(open(S+'/restore3.py').read().split("A = ASAP")[0])
import xmlscore
P=r'C:\Users\todd\sepiano\audio\CDs\Keith Jarrett - Paris Concert'
ns = [n for n in xmlscore.read(S+r'\omr\thewind\thewind.mxl') if not n['tie_stop'] and not n['grace']]
trans = sorted(((int(n[2]), float(n[0]), float(n[1]), float(n[3])) for n in json.load(open(P+r'\02 - The Wind.notes.json', encoding='utf-8'))['notes']), key=lambda n: (n[1], n[0]))
qs=0.83
score = sorted(((n['pitch'] + (12 if n['staff']=='2' else 0), 36.0 + n['on']*qs, 36.0+(n['on']+max(n['dur'],0.1))*qs, 64, n['measure']) for n in ns), key=lambda n: (n[1], n[0]))
sc=[x[:4] for x in score]; meas=[x[4] for x in score]
tr=[n for n in trans if 30 <= n[1] < 36+max(x[1]-36 for x in sc)/1+20]
mapf = dtw_map(sc, tr)
for W in (0.4,0.2,0.1):
    pairs = match(sc, tr, mapf, W); mapf = time_map(sc, tr, pairs)
mi={i:j for i,j in pairs}
per=collections.defaultdict(lambda:[0,0])
for i,m in enumerate(meas): per[m][0]+=1; per[m][1]+= i in mi
print('found per bar:', ' '.join(f'{m+1}:{a[1]}/{a[0]}' for m,a in sorted(per.items())))
print(f'all: {len(pairs)}/{len(sc)} written notes found; window {tr[0][1]:.0f}-{tr[-1][1]:.0f} s')
# where does bar k land?
for m in (1,5,10,15,20,25,30,35,40):
    idx=[i for i in range(len(sc)) if meas[i]==m and i in mi]
    if idx: print(f'  bar {m+1} at {tr[mi[idx[0]]][1]:.1f} s')
