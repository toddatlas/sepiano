import csv, sys, numpy as np, collections
D=sys.argv[1]
def load(f):
    rows=[r for r in csv.DictReader(open(D+'/'+f)) if r['ref_index'] not in ('','-1')]
    t=np.array([float(r['vel']) for r in rows]); r=np.array([float(r['ref_vel']) for r in rows]); tr=np.array([int(r['track']) for r in rows])
    ok=(t>0)&(r>0)&(t<640)&(r<640)
    return np.log(t[ok]), np.log(r[ok]), tr[ok]
print('Transkun on each recording against Zenph\'s reading of the same performance (SE scale, log)')
for name,f in (('1955 mono tape (Columbia CD)','goldberg-transkun.notes.csv'),('2007 stereo (Zenph re-performance CD)','zgstereo-transkun.notes.csv'),('2007 binaural','zgbinaural-transkun.notes.csv')):
    lt,lr,tr=load(f)
    slope=np.polyfit(lr,lt,1)[0]
    sp=lambda x: np.exp(np.percentile(x,90)-np.percentile(x,10))
    per=[np.polyfit(lr[tr==k],lt[tr==k],1)[0] for k in sorted(set(tr)) if (tr==k).sum()>100]
    q=lambda x,p: np.exp(np.percentile(x,p))
    print(f'{name:40} notes {len(lt):6}  spread (10-90%, ratio) test {sp(lt):.2f} ref {sp(lr):.2f}  slope {slope:.2f} (per track median {np.median(per):.2f})  loud 1%: {q(lt,1):.0f} vs {q(lr,1):.0f}, soft 99%: {q(lt,99):.0f} vs {q(lr,99):.0f}, middle {q(lt,50):.0f} vs {q(lr,50):.0f}')
