import sys, os, json, collections, numpy as np, warnings
warnings.filterwarnings('ignore')
S=sys.argv[1]
src=open(S+'/realtest.py',encoding='utf-8').read().split("TRACKS = [")[0]
sys.argv=[sys.argv[0], S]
exec(src)
exec(open(S+'/realtest.py',encoding='utf-8').read().split("def best_shift")[1].join(["def best_shift",""]).split("def kong_at")[0]) if False else None
code=open(S+'/realtest.py',encoding='utf-8').read()
exec(code[code.index("def best_shift"):code.index("def kong_at")])
tot=collections.Counter()
for line in open(r'C:\Users\todd\sepiano\audio\_study\rach-transkun.pairs',encoding='utf-8'):
    tr, kb, nj = line.rstrip('\n').split('\t')
    zn=os.path.basename(kb)
    if zn not in Z: tot['no zenph dump']+=1; continue
    trans=sorted(((int(n[2]),float(n[0]),float(n[1]),float(n[3])) for n in json.load(open(nj,encoding='utf-8'))['notes']), key=lambda n:(n[1],n[0]))
    z=[(int(k),on,off,v) for k,on,off,v in Z[zn]]
    sh=best_shift(trans,z); truth=sorted(((k,on+sh,off+sh,v) for k,on,off,v in z), key=lambda n:(n[1],n[0]))
    m=pair(truth,trans); missed=[truth[i] for i in range(len(truth)) if i not in m]
    tb=collections.defaultdict(list)
    for n in trans: tb[n[0]].append(n)
    c=collections.Counter()
    for n in missed:
        held=any(x[1] < n[1]-0.03 and x[2] > n[1]+0.03 for x in tb[n[0]])
        c['held over' if held else 'not there at all']+=1
    tot['missed']+=len(missed); tot['held over']+=c['held over']; tot['notes']+=len(truth)
    print(f'track {tr:>2}: {len(truth):5} notes, {len(missed):4} missed, {c["held over"]:4} of them inside a note Transkun held ({c["held over"]/max(1,len(missed)):.0%})')
print(f'all: {tot["notes"]} notes, {tot["missed"]} missed, {tot["held over"]} held over ({tot["held over"]/max(1,tot["missed"]):.0%}); tracks without a dump: {tot["no zenph dump"]}')
