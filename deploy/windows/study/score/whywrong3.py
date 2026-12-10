import sys, glob, os, warnings, collections, random, bisect, numpy as np
warnings.filterwarnings('ignore')
S=sys.argv[1]; sys.argv=[sys.argv[0], S, '0']
exec(open(S+'/restore3.py').read().split("A = ASAP")[0])
rng=random.Random(7); done=0; c=collections.Counter(); per=collections.defaultdict(lambda:[0,0])
for xp in sorted(glob.glob(ASAP + r'\**\xml_score.musicxml', recursive=True)):
    if done>=160: break
    d=os.path.dirname(xp); score, marks = score_of(xp, os.path.join(d,'midi_score.mid'))
    if score is None: continue
    for path in sorted(glob.glob(os.path.join(d,'*.mid'))):
        if path.endswith('midi_score.mid') or done>=160: continue
        done+=1; perf=notes_of(path); kd=kinds(perf)
        kept, dropped = [], []
        for n,k in zip(perf,kd): (dropped if rng.random()<(MODEL.get(k) or 0) else kept).append(n)
        adds=restore3(score, marks, kept, evidence=False, tol=0.02, with_trills=False)
        pp=collections.defaultdict(list)
        for n in perf: pp[n[0]].append(n[1])
        dp=collections.defaultdict(list)
        for n in dropped: dp[n[0]].append(n[1])
        key=os.path.relpath(d, ASAP).split(os.sep)[0]
        for p,t,v,src in adds:
            per[key][0]+=1
            dd=min([abs(x-t) for x in dp.get(p,[])]+[9])
            if dd<=0.06: per[key][1]+=1; c['right']+=1; continue
            dn=min([abs(x-t) for x in pp.get(p,[])]+[9])
            if dd<=0.15: c['a dropped note 60-150 ms away (placed late/early)']+=1
            elif dn<=0.15: c['played (kept) within 150 ms: the guard let it by']+=1
            elif dn<=0.5: c['played 150-500 ms away (other timing)']+=1
            elif dn<=2: c['played 0.5-2 s away']+=1
            else: c['not played near (left out or changed)']+=1
tot=sum(c.values())
for k,v in c.most_common(): print(f'{v:6} {v/tot:5.0%}  {k}')
print('by composer:', '  '.join(f'{k} {a[1]}/{a[0]} ({a[1]/max(1,a[0]):.0%})' for k,a in sorted(per.items())))
