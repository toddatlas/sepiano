import sys, glob, os, warnings, collections, random, numpy as np
warnings.filterwarnings('ignore')
S=sys.argv[1]; sys.argv=[sys.argv[0], S, '0']
exec(open(S+'/restore3.py').read().split("A = ASAP")[0])
for label, kw in (('as before', dict()), ('kept note within 150 ms blocks', dict(near=0.15)), ('+ every anchor within 50 ms of the line', dict(near=0.15, steady=0.05)), ('+ within 35 ms', dict(near=0.15, steady=0.035))):
    rng=random.Random(7); done=0; per=collections.defaultdict(lambda:[0,0,0])
    for xp in sorted(glob.glob(ASAP + r'\**\xml_score.musicxml', recursive=True)):
        if done>=160: break
        d=os.path.dirname(xp); score, marks = score_of(xp, os.path.join(d,'midi_score.mid'))
        if score is None: continue
        key=os.path.relpath(d, ASAP).split(os.sep)[0]
        for path in sorted(glob.glob(os.path.join(d,'*.mid'))):
            if path.endswith('midi_score.mid') or done>=160: continue
            done+=1; perf=notes_of(path); kd=kinds(perf)
            kept, dropped = [], []
            for n,k in zip(perf,kd): (dropped if rng.random()<(MODEL.get(k) or 0) else kept).append(n)
            adds=restore3(score, marks, kept, evidence=False, tol=0.02, with_trills=False, **kw)
            dp=collections.defaultdict(list)
            for idx,n in enumerate(dropped): dp[n[0]].append((n[1],idx))
            used=set(); per[key][2]+=len(dropped)
            for p,t,v,src in adds:
                per[key][0]+=1
                for tt,idx in dp.get(p,[]):
                    if idx not in used and abs(tt-t)<=0.06: used.add(idx); per[key][1]+=1; break
    a=sum(x[0] for x in per.values()); r=sum(x[1] for x in per.values()); dr=sum(x[2] for x in per.values())
    nb=[x for k,x in per.items() if k!='Balakirev']; a2=sum(x[0] for x in nb); r2=sum(x[1] for x in nb); d2=sum(x[2] for x in nb)
    print(f'{label:42} all: {r/a:.0%} right, {r/dr:.0%} back | without Islamey: {r2/max(1,a2):.0%} right, {r2/max(1,d2):.0%} back | ' + '  '.join(f'{k} {x[1]/max(1,x[0]):.0%}/{x[1]/max(1,x[2]):.0%}' for k,x in sorted(per.items())))
