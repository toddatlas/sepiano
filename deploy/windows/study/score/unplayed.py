import sys, warnings, glob, os, numpy as np, collections
warnings.filterwarnings('ignore')
S=sys.argv[1]; sys.argv=[sys.argv[0], S, '0']
exec(open(S+'/restore.py').read().split("rng = random.Random(7)")[0])
exec(open(S+'/dtwmap.py').read())
perfs=sorted(p for p in glob.glob(ASAP + r'\**\*.mid', recursive=True) if not p.endswith('midi_score.mid'))[:120]
c=collections.Counter(); n_un=0; n_all=0
for path in perfs:
    perf, score = notes_of(path), notes_of(os.path.join(os.path.dirname(path),'midi_score.mid'))
    mapf = dtw_map(score, perf)
    for W in (0.4, 0.2, 0.1): pairs = match(score, perf, mapf, W); mapf = time_map(score, perf, pairs)
    mi={i for i,j in pairs}
    byp=collections.defaultdict(list)
    for i,n in enumerate(score): byp[n[0]].append(i)
    pp=collections.defaultdict(list)
    for n in perf: pp[n[0]].append(n[1])
    for i,n in enumerate(score):
        n_all+=1
        if i in mi: continue
        n_un+=1
        dur=n[2]-n[1]
        seq=byp[n[0]]; q=seq.index(i)
        prev=score[seq[q-1]] if q>0 else None
        tie = prev is not None and abs(prev[2]-n[1])<0.005
        t=mapf(n[1]); near=min([abs(x-t) for x in pp.get(n[0],[])]+[9])
        if tie: c['joined to the note before it (a tie?)']+=1
        elif dur<0.08: c['very short in the score (grace note, ornament)']+=1
        elif near<0.3: c['played, 0.1-0.3 s away (timing, arpeggio)']+=1
        elif near<1.5: c['played within 1.5 s, not here']+=1
        else: c['not played near at all']+=1
print(f'unmatched written notes {n_un:,} of {n_all:,} ({n_un/n_all:.1%})')
for k,v in c.most_common(): print(f'  {v:5} {v/n_un:5.0%}  {k}')
