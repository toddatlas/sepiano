import sys, glob, os, warnings, collections, random, numpy as np
warnings.filterwarnings('ignore')
S=sys.argv[1]; sys.argv=[sys.argv[0], S, "0"]
exec(open(S+'/restore2.py').read().split("perfs=sorted(")[0])
sys.argv=[sys.argv[0], S, '0']
exec(open(S+'/restore3.py').read().split("A = ASAP")[0])
def run(label, fn):
    rng=random.Random(7); done=0; add=right=drop=0
    for xp in sorted(glob.glob(ASAP + r'\**\xml_score.musicxml', recursive=True)):
        if done>=160: break
        d=os.path.dirname(xp); score, marks = score_of(xp, os.path.join(d,'midi_score.mid'))
        if score is None: continue
        mscore=notes_of(os.path.join(d,'midi_score.mid'))
        for path in sorted(glob.glob(os.path.join(d,'*.mid'))):
            if path.endswith('midi_score.mid') or done>=160: continue
            done+=1; perf=notes_of(path); kd=kinds(perf)
            kept, dropped = [], []
            for n,k in zip(perf,kd): (dropped if rng.random()<(MODEL.get(k) or 0) else kept).append(n)
            trans=kept; adds=fn(score, marks, mscore, trans)
            byp=collections.defaultdict(list)
            for idx,n in enumerate(dropped): byp[n[0]].append((n[1],idx))
            used=set(); drop+=len(dropped)
            for a in adds:
                p,t=a[0],a[1]; add+=1
                for tt,idx in byp.get(p,[]):
                    if idx not in used and abs(tt-t)<=0.06: used.add(idx); right+=1; break
    print(f'{label:40} added {add:6}, right {right:6} ({right/max(1,add):.0%}); recovered {right/max(1,drop):.0%} of {drop}')
run('score MIDI, ties + grace skipped', lambda sc,mk,ms,tr: restore2(ms, tr, ties=True, short=0.08))
run('MusicXML, no evidence, tol 20 ms', lambda sc,mk,ms,tr: restore3(sc, mk, tr, evidence=False, tol=0.02, with_trills=False))
