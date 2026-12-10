import sys, warnings, glob, os, numpy as np, time
warnings.filterwarnings('ignore')
S=sys.argv[1]; sys.argv=[sys.argv[0], S, '0']
exec(open(S+'/restore.py').read().split("rng = random.Random(7)")[0])
exec(open(S+'/dtwmap.py').read())
perfs=sorted(p for p in glob.glob(ASAP + r'\**\*.mid', recursive=True) if not p.endswith('midi_score.mid'))[:120]
sc=m=0; per=[]; t0=time.time()
for path in perfs:
    perf, score = notes_of(path), notes_of(os.path.join(os.path.dirname(path),'midi_score.mid'))
    mapf = dtw_map(score, perf)
    for W in (0.4, 0.2, 0.1): pairs = match(score, perf, mapf, W); mapf = time_map(score, perf, pairs)
    sc+=len(score); m+=len(pairs); per.append(len(pairs)/len(score))
print(f'DTW: written notes found in the playing {m/sc:.1%} (median {np.median(per):.1%}, worst tenth {np.percentile(per,10):.1%}); {time.time()-t0:.0f} s for {len(perfs)}')
