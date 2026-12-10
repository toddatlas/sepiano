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
kf = np.load(os.path.join(KF, stem + '.kongframes.npz')); on_=kf['onset']; vel_=kf['velocity']
adds = restore3(score, marks, trans, evidence=False, tol=0.2, need=2, span=1.0, near=0.3, steady=None, with_trills=False)
def peak(p,t):
    k=p-21; i=int(round(t*100)); lo=max(0,i-3); seg=on_[lo:i+4,k]; j=int(np.argmax(seg)); return float(seg[j]), (lo+j)/100, float(vel_[lo+j,k])*128
# Transkun velocity (0-127) to SE like the truth? compare in Transkun's scale via TranskunVelocity is in Go; use rank comparisons instead.
hist=collections.Counter()
for n in missed:
    v=peak(n[0],n[1])[0]
    hist['Kong under 0.05' if v<0.05 else 'Kong 0.05-0.3' if v<0.3 else 'Kong 0.3 or more']+=1
print('the 44 missed notes, as Kong hears them at the true time:', dict(hist))
print('their loudness (SE, bigger is softer): median', np.median([n[3] for n in missed]), '; the piece median', np.median([n[3] for n in truth]))
