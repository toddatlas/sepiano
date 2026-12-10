import sys, warnings, collections, random, glob, os, numpy as np
warnings.filterwarnings('ignore')
S=sys.argv[1]; LIM=120
src=open(S+'/restore2.py').read().split("perfs=sorted(")[0]
sys.argv=[sys.argv[0], S, str(LIM)]
exec(src)
perfs=sorted(p for p in glob.glob(ASAP + r'\**\*.mid', recursive=True) if not p.endswith('midi_score.mid'))[:LIM]
for label, kw in (('both', dict(ties=True, short=0.08)), ('both, no evidence', dict(ties=True, short=0.08, evidence=False))):
    rng=random.Random(7); drop=collections.Counter(); got=collections.Counter()
    for path in perfs:
        perf, score = notes_of(path), notes_of(os.path.join(os.path.dirname(path),'midi_score.mid'))
        kd = kinds(perf)
        kept, dropped = [], []
        for n, k in zip(perf, kd):
            (dropped if rng.random() < (MODEL.get(k) or 0) else kept).append((n, k.split('/')[0]))
        adds = restore2(score, [n for n, k in kept], **kw)
        byp=collections.defaultdict(list)
        for idx,(n,k) in enumerate(dropped): byp[n[0]].append((n[1],idx,k)); drop[k]+=1
        used=set()
        for p,t,v in adds:
            for tt,idx,k in byp.get(p,[]):
                if idx not in used and abs(tt-t)<=0.06: used.add(idx); got[k]+=1; break
    print(label, '  '.join(f'{k}: {got[k]}/{drop[k]} ({got[k]/max(1,drop[k]):.0%})' for k in ('trill','repeat','quick','other')))
