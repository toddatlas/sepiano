import sys, glob, os, warnings, collections, numpy as np
warnings.filterwarnings('ignore')
S=sys.argv[1]
src=open(S+'/restore3.py').read().split("A = ASAP")[0]
sys.argv=[sys.argv[0], S, '0']
exec(src)
done=0; sc=m=0; per=[]
for xp in sorted(glob.glob(ASAP + r'\**\xml_score.musicxml', recursive=True)):
    if done>=80: break
    d=os.path.dirname(xp); score, marks = score_of(xp, os.path.join(d,'midi_score.mid'))
    if score is None: continue
    mscore = notes_of(os.path.join(d,'midi_score.mid'))
    for path in sorted(glob.glob(os.path.join(d,'*.mid'))):
        if path.endswith('midi_score.mid') or done>=80: continue
        done+=1; perf=notes_of(path)
        out=[]
        for sco in (score, mscore):
            mapf = dtw_map(sco, perf)
            for W in (0.4,0.2,0.1): pairs=match(sco, perf, mapf, W); mapf=time_map(sco, perf, pairs)
            out.append(len(pairs)/len(sco))
        per.append(out)
per=np.array(per)
print(f'{done} performances: written notes found in the playing: from MusicXML {per[:,0].mean():.1%} (median {np.median(per[:,0]):.1%}); from the score MIDI {per[:,1].mean():.1%} (median {np.median(per[:,1]):.1%})')
