"""The human transcriptions of the Paris Concert as a second opinion: notes
the transcriber wrote that Transkun lacks, put back by the final rule
(Kong must hear a strike begin there). No answer key: these are
candidates to listen to, not scored results."""
import sys, os, json, collections, numpy as np, warnings
warnings.filterwarnings('ignore')
S=sys.argv[1]; sys.argv=[sys.argv[0], S, '0']
exec(open(S+'/restore3.py').read().split("A = ASAP")[0])
import xmlscore
P=r'C:\Users\todd\sepiano\audio\CDs\Keith Jarrett - Paris Concert'
N='C C# D Eb E F F# G Ab A Bb B'.split()
nm=lambda p: f'{N[p%12]}{p//12-1}'
for name, mxl, nj, kf, t0, t1, bass in (
        ('The Wind', r'\omr\thewind\thewind.mxl', r'\02 - The Wind.notes.json', '02 - The Wind', 30, 197, 12),
        ('October 17, 1988', r'\omr\october17\october171988.mxl', r'\01 - October 17, 1988.notes.json', '01 - October 17, 1988 (first 5 min)', 0, 125, 0)):
    ns = [n for n in xmlscore.read(S + mxl) if not n['tie_stop'] and not n['grace']]
    qe = max(n['on'] for n in ns)
    qs = (t1 - t0 - 10) / qe
    score = sorted(((n['pitch'] + (bass if n['staff'] == '2' else 0), n['on'] * qs, (n['on'] + max(n['dur'], 0.1)) * qs, 64) for n in ns), key=lambda n: (n[1], n[0]))
    marks = [{'orn': []} for _ in score]
    alltr = sorted(((int(n[2]), float(n[0]), float(n[1]), float(n[3])) for n in json.load(open(P + nj, encoding='utf-8'))['notes']), key=lambda n: (n[1], n[0]))
    trans = [n for n in alltr if t0 <= n[1] < t1]
    fr = np.load(S + '/kongframes/' + kf + '.kongframes.npz')['onset']
    adds = restore3(score, marks, trans, evidence=False, tol=0.2, need=2, span=1.0, near=0.3, steady=None, with_trills=False)
    tb = collections.defaultdict(list)
    for n in alltr: tb[n[0]].append(n)
    keep = []
    for p, t, v, s in adds:
        under = any(abs(x[1] - t) < 0.05 for x in tb.get(p - 12, []))
        k = p - 21; i = int(round(t * 100)); seg = fr[max(0, i - 3):i + 4, k]; j = int(np.argmax(seg))
        if seg[j] >= (0.3 if under else 0.1):
            tt = (max(0, i - 3) + j) / 100
            held = any(x[1] < tt - 0.03 and x[2] > tt + 0.03 for x in tb[p])
            keep.append((tt, p, float(seg[j]), held))
    # Transkun's notes in the stretch that neither the transcriber wrote nor Kong hears begin
    mapf = dtw_map(score, trans)
    for W in (0.4, 0.2, 0.1):
        pairs = match(score, trans, mapf, W); mapf = time_map(score, trans, pairs)
    mj = {j for i, j in pairs}
    lone = []
    for j, n in enumerate(trans):
        if j in mj: continue
        k = n[0] - 21; i = int(round(n[1] * 100)); v = float(fr[max(0, i - 3):i + 4, k].max())
        if v < 0.05: lone.append(n)
    print(f'{name}: {t0}-{t1} s, {len(trans)} Transkun notes, {len(score)} written; {len(pairs)} agree.')
    print(f'  written, missing from Transkun, put back by the rule: {len(adds)}; Kong hears {len(keep)} of them ({sum(h for *_, h in keep)} inside a note Transkun held)')
    for tt, p, v, h in sorted(keep):
        print(f'     {int(tt // 60)}:{tt % 60:05.2f}  {nm(p):4} Kong {v:.2f}{"  (inside a held note)" if h else ""}')
    print(f'  Transkun notes neither written nor heard by Kong: {len(lone)} (soft? invented?), median loudness {np.median([n[3] for n in lone]) if lone else 0:.0f} of 127 against {np.median([n[3] for n in trans]):.0f}')
