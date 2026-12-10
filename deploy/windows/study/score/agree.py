import sys, warnings, glob, os, numpy as np
warnings.filterwarnings('ignore')
sys.argv=[sys.argv[0], sys.argv[1], '0']
exec(open(sys.argv[1]+'/restore.py').read().split("rng = random.Random(7)")[0])
perfs=sorted(p for p in glob.glob(ASAP + r'\**\*.mid', recursive=True) if not p.endswith('midi_score.mid'))[:120]
sc=pf=m=0; per=[]
for path in perfs:
    perf, score = notes_of(path), notes_of(os.path.join(os.path.dirname(path),'midi_score.mid'))
    mapf = time_map(score, perf, [])
    for W in (3.0, 1.5, 0.6, 0.25, 0.1): pairs = match(score, perf, mapf, W); mapf = time_map(score, perf, pairs)
    sc+=len(score); pf+=len(perf); m+=len(pairs); per.append(len(pairs)/len(score))
print(f'written notes {sc:,}, played {pf:,}; written notes found in the playing {m/sc:.1%} (per performance: median {np.median(per):.1%}, worst tenth {np.percentile(per,10):.1%})')
