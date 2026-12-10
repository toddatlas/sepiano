import json, sys, numpy as np, collections
S=sys.argv[1]
nj=r'C:\Users\todd\sepiano\audio\YouTube\Grigory Sokolov - Grigory Sokolov - Brahms Intermezzo Op. 117 No. 2\01 - Grigory Sokolov - Brahms Intermezzo Op. 117 No. 2.notes.json'
fr=np.load(S+r'\kongframes\01 - Grigory Sokolov - Brahms Intermezzo Op. 117 No. 2.kongframes.npz')['onset']
ns=sorted(json.load(open(nj,encoding='utf-8'))['notes'])
N='C C# D Eb E F F# G Ab A Bb B'.split(); nm=lambda p: f'{N[p%12]}{p//12-1}'
def kong(p,t):
    k=p-21; i=int(round(t*100)); return float(fr[max(0,i-3):i+4,k].max()) if 0<=k<88 else 0.0
unheard=[(n[0],int(n[2]),n[3]) for n in ns if kong(int(n[2]),n[0])<0.1]
semi=[u for u in unheard if max(kong(u[1]-1,u[0]),kong(u[1]+1,u[0]))>=0.3]
octv=[u for u in unheard if max(kong(u[1]-12,u[0]),kong(u[1]+12,u[0]))>=0.3]
print(f'Transkun notes: {len(ns)}; Kong hears no strike begin at {len(unheard)} ({len(unheard)/len(ns):.0%}); of these Kong hears the key next door at {len(semi)}, an octave away at {len(octv)}')
print('   their loudness (0-127) median', np.median([u[2] for u in unheard]) if unheard else '-', 'against', np.median([n[3] for n in ns]))
# Kong's strikes Transkun lacks
tb=collections.defaultdict(list)
for n in ns: tb[int(n[2])].append(n[0])
extra=[]
for k in range(88):
    col=fr[:,k]; idx=np.where((col[1:-1]>=0.5)&(col[1:-1]>=col[:-2])&(col[1:-1]>col[2:]))[0]+1
    for i in idx:
        t=i/100
        if not any(abs(x-t)<0.06 for x in tb.get(k+21,[])): extra.append((t,k+21,float(col[i])))
print(f'Kong hears {len(extra)} clear strikes (0.5 or more) that Transkun lacks')
by=collections.Counter(int(t//30)*30 for t,p,v in extra+[(u[0],u[1],0) for u in unheard])
print('where the two disagree, per 30 s:', ' '.join(f'{k//60}:{k%60:02d} {v}' for k,v in sorted(by.items())))
for t,p,v in sorted(extra)[:15]: print(f'   Kong only: {int(t//60)}:{t%60:05.2f} {nm(p)} ({v:.2f})')
for t,p,v in sorted(unheard)[:15]: print(f'   Transkun only: {int(t//60)}:{t%60:05.2f} {nm(p)} loud {v:.0f}')
