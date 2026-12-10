import sys, os, json, collections, numpy as np, warnings
warnings.filterwarnings('ignore')
S=sys.argv[1]
src=open(S+'/realtest.py',encoding='utf-8').read().split("RULES = [")[0]
sys.argv=[sys.argv[0], S]
exec(src)
title, sname, tpath, zname, stem = TRACKS[0]
pm = pretty_midi.PrettyMIDI(os.path.join(M, sname + '.mid'))
score = sorted(((n.pitch, n.start, n.end, 64) for i in pm.instruments for n in i.notes), key=lambda n: (n[1], n[0]))
marks = [{'orn': []} for n in score]
trans = sorted(((int(n[2]), float(n[0]), float(n[1]), float(n[3])) for n in json.load(open(tpath, encoding='utf-8'))['notes']), key=lambda n: (n[1], n[0]))
z = [(int(k), on, off, v) for k, on, off, v in Z[zname]]
sh = best_shift(trans, z); truth = sorted(((k, on + sh, off + sh, v) for k, on, off, v in z), key=lambda n: (n[1], n[0]))
m = pair(truth, trans); missed = [truth[i] for i in range(len(truth)) if i not in m]
adds = restore3(score, marks, trans, evidence=False, tol=0.02, near=0.15, steady=0.05, with_trills=False)
got = pair([(p,t) for p,t,v,s in adds], [(n[0],n[1]) for n in missed])
c=collections.Counter()
for i,(p,t,v,s) in enumerate(adds):
    if i in got: c['right']+=1; continue
    dz=min([abs(n[1]-t) for n in truth if n[0]==p]+[9])
    dm=min([abs(n[1]-t) for n in missed if n[0]==p]+[9])
    oct=min([abs(n[1]-t) for n in truth if abs(n[0]-p)==12]+[9])
    if dm<0.3: c['a missed note 50-300 ms away (timing)']+=1
    elif dz<0.3: c['played and found, 50-300 ms away']+=1
    elif oct<0.05: c['he played it an octave away']+=1
    elif dz<2: c['played 0.3-2 s away']+=1
    else: c['not played (his own version)']+=1
print(dict(c))
# The missed notes: how loud, and are they in the score near there?
mapf = dtw_map(score, trans)
vz=np.array([n[3] for n in truth]); print('missed notes: SE velocity median', np.median([n[3] for n in missed]), 'all notes median', np.median(vz))
inscore=0
for n in missed:
    pass
print('missed by key range:', collections.Counter('bass' if n[0]<48 else 'middle' if n[0]<72 else 'treble' for n in missed))
pairs=[]
for W in (0.4,0.2,0.1): pairs=match(score, trans, mapf, W); mapf=time_map(score, trans, pairs)
mi={i for i,j in pairs}
un=[(score[i][0], float(mapf(score[i][1]))) for i in range(len(score)) if i not in mi]
c2=collections.Counter()
for n in missed:
    d=min([abs(t-n[1]) for p,t in un if p==n[0]]+[9])
    c2['score has it, within 60 ms' if d<=0.06 else 'within 60-200 ms' if d<=0.2 else 'within 0.2-1 s' if d<=1 else 'not in the score there']+=1
print('missed notes:', dict(c2))
