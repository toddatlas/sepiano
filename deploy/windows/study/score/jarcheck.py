import sys, os, json, collections, numpy as np, warnings
warnings.filterwarnings('ignore')
S=sys.argv[1]; sys.argv=[sys.argv[0], S, '0']
exec(open(S+'/restore3.py').read().split("A = ASAP")[0])
import xmlscore
P=r'C:\Users\todd\sepiano\audio\CDs\Keith Jarrett - Paris Concert'
for name, mxl, nj in (('The Wind', S+r'\omr\thewind\thewind.mxl', P+r'\02 - The Wind.notes.json'), ('October 17, 1988', S+r'\omr\october17\october171988.mxl', P+r'\01 - October 17, 1988.notes.json')):
    ns = xmlscore.read(mxl)
    struck = [n for n in ns if not n['tie_stop'] and not n['grace']]
    score = [(n['pitch'], n['on']*0.5, (n['on']+max(n['dur'],0.1))*0.5, 64) for n in struck]
    trans = sorted((int(n[2]), float(n[0]), float(n[1]), float(n[3])) for n in json.load(open(nj, encoding='utf-8'))['notes'])
    print(f'{name}: score read {len(struck)} notes in {max(n["measure"] for n in ns)+1} measures, {sum(1 for n in ns if n["orn"])} with ornaments; pitches {min(n[0] for n in score)}-{max(n[0] for n in score)}; recording {len(trans)} notes, {trans[-1][1]:.0f} s')
    best=None
    for T in list(range(20, int(trans[-1][1])+20, 10)):
        tr=[n for n in trans if n[1] < T]
        if len(tr) < 20: continue
        mapf = dtw_map(score, tr)
        pairs=[]
        for W in (0.4, 0.2, 0.1):
            pairs = match(score, tr, mapf, W); mapf = time_map(score, tr, pairs)
        f1 = 2*len(pairs)/(len(score)+len(tr))
        if best is None or f1 > best[0]: best=(f1, T, len(pairs)/len(score), len(pairs)/len(tr))
    print(f'   best fit: the first {best[1]} s of the recording; {best[2]:.0%} of the written notes found in Transkun\'s, {best[3]:.0%} of Transkun\'s notes in the writing')
