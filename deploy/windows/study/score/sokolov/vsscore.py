"""Sokolov's Op. 117 No. 2: Transkun's notes against the score (Breitkopf,
read by Audiveris), with Kong's hearing at each disagreement."""
import sys, os, json, collections, numpy as np, warnings
warnings.filterwarnings('ignore')
S = sys.argv[1]; ARGS = list(sys.argv); sys.argv = [sys.argv[0], S, '0']
exec(open(S + '/restore3.py').read().split("A = ASAP")[0])
import xmlscore
N = 'C C# D Eb E F F# G Ab A Bb B'.split(); nm = lambda p: f'{N[p % 12]}{p // 12 - 1}'
nj = r'C:\Users\todd\sepiano\audio\YouTube\Grigory Sokolov - Grigory Sokolov - Brahms Intermezzo Op. 117 No. 2\01 - Grigory Sokolov - Brahms Intermezzo Op. 117 No. 2.notes.json'
fr = np.load(S + r'\kongframes\01 - Grigory Sokolov - Brahms Intermezzo Op. 117 No. 2.kongframes.npz')['onset']
def kong(p, t):
    k = p - 21; i = int(round(t * 100)); return float(fr[max(0, i - 3):i + 4, k].max()) if 0 <= k < 88 else 0.0
ns = [n for n in xmlscore.read(S + r'\omr\brahms117\Intermezzo Op 117 No 2.mxl') if not n['tie_stop']]
trans = sorted(((int(n[2]), float(n[0]), float(n[1]), float(n[3])) for n in json.load(open(nj, encoding='utf-8'))['notes']), key=lambda n: (n[1], n[0]))
# Each bar held to its written length (3/8 = 1.5 quarters): a bar whose
# rhythm was misread keeps its notes in order, spread in proportion.
mstart = {}
for n in ns: mstart[n['measure']] = min(mstart.get(n['measure'], 1e9), n['on'])
ms = sorted(mstart); NOM = 1.5
newstart = {}; pos = 0.0
for k, m in enumerate(ms):
    nxt = mstart[ms[k + 1]] if k + 1 < len(ms) else max(x['on'] + x['dur'] for x in ns if x['measure'] == m)
    L = max(nxt - mstart[m], 1e-6)
    nomL = min(NOM, L) if k == 0 else NOM
    newstart[m] = (pos, L, nomL); pos += nomL
if '--asread' not in ARGS:
    for n in ns:
        a, L, nomL = newstart[n['measure']]
        n['dur'] = n['dur'] * nomL / L
        n['on'] = a + (n['on'] - mstart[n['measure']]) * nomL / L
print('bars read longer or shorter than 3/8:', sum(1 for m in ms[1:] if abs(newstart[m][1] - NOM) > 0.01), 'of', len(ms) - 1)
# The music: from the first note with 8 more within 4 s, to the last with
# 8 before it within 4 s (a stray sound before or after is not the piece).
ons = [n[1] for n in trans]
t0 = next(t for k, t in enumerate(ons) if k + 8 < len(ons) and ons[k + 8] - t < 4)
t1 = next(t for k, t in reversed(list(enumerate(ons))) if k >= 8 and t - ons[k - 8] < 4)
print(f'the music: {t0:.2f} to {t1:.2f} s')
trans_all = trans
trans = [n for n in trans if t0 - 0.5 <= n[1] <= t1 + 3]
qe = max(n['on'] for n in ns); qs = (t1 - t0) / qe
score = sorted(((n['pitch'], t0 + n['on'] * qs, t0 + (n['on'] + max(n['dur'], 0.05)) * qs, 64, n['measure'] + 1, n['grace']) for n in ns), key=lambda n: (n[1], n[0]))
sc = [x[:4] for x in score]; bar = [x[4] for x in score]
mapf = dtw_map(sc, trans)
for W in (0.6, 0.3, 0.15):
    pairs = match(sc, trans, mapf, W); mapf = time_map(sc, trans, pairs)
mi = {i: j for i, j in pairs}; mj = {j: i for i, j in pairs}
print(f'score {len(sc)} notes, Transkun {len(trans)}; agree on {len(pairs)}: {len(pairs)/len(sc):.0%} of the written, {len(pairs)/len(trans):.0%} of Transkun\'s')
# bar of a time: nearest matched score note
mt = sorted((trans[j][1], bar[i]) for i, j in pairs)
mtt = [x[0] for x in mt]
import bisect
def bar_at(t):
    k = min(max(bisect.bisect_left(mtt, t), 0), len(mt) - 1); return mt[k][1]
un_s = [i for i in range(len(sc)) if i not in mi]
un_t = [j for j in range(len(trans)) if j not in mj]
# written notes Transkun lacks
cs = collections.Counter(); badbars = collections.Counter(); rows = []
for i in un_s:
    p = sc[i][0]; t = float(mapf(sc[i][1]))
    near = [trans[j] for j in un_t if abs(trans[j][1] - t) < 0.12]
    held = any(n[0] == p and n[1] < t - 0.05 and n[2] > t + 0.05 for n in trans)
    if any(n[0] == p for n in near): k = 'there, but more than 0.15 s off'
    elif any(abs(n[0] - p) == 1 for n in near): k = 'Transkun has the key next door'
    elif any(abs(n[0] - p) == 12 for n in near): k = 'Transkun has it an octave away'
    elif held: k = 'inside a note Transkun held (not struck again)'
    elif score[i][5]: k = 'a grace note'
    elif kong(p, t) >= 0.1: k = 'missing; Kong hears it'
    else: k = 'missing; Kong does not hear it either'
    cs[k] += 1; badbars[bar[i]] += 1; rows.append((t, 'written, missing', nm(p), k, bar[i]))
print(f'\nwritten notes Transkun lacks: {len(un_s)}')
for k, v in cs.most_common(): print(f'   {v:4}  {k}')
ct = collections.Counter()
for j in un_t:
    p, t = trans[j][0], trans[j][1]
    near = [sc[i] for i in un_s if abs(float(mapf(sc[i][1])) - t) < 0.12]
    if any(n[0] == p for n in near): k = 'written there, more than 0.15 s off'
    elif any(abs(n[0] - p) == 1 for n in near): k = 'a semitone from a written note (wrong key)'
    elif any(abs(n[0] - p) == 12 for n in near): k = 'an octave from a written note'
    elif kong(p, t) < 0.1: k = 'not written, and Kong hears no strike (invented?)'
    else: k = 'not written, but Kong hears it too (played? or misread score)'
    ct[k] += 1; badbars[bar_at(t)] += 1; rows.append((t, 'Transkun only', nm(p), k, bar_at(t)))
print(f'\nTranskun notes not in the score: {len(un_t)}')
for k, v in ct.most_common(): print(f'   {v:4}  {k}')
print('\nbars with the most disagreement:', ', '.join(f'bar {b} ({v})' for b, v in badbars.most_common(12)))
json.dump(sorted(rows), open(S + r'\sokolov\disagreements.json', 'w'))
per = collections.defaultdict(lambda: [0, 0]); first = {}
for i in range(len(sc)):
    per[bar[i]][0] += 1; per[bar[i]][1] += i in mi
    if i in mi: first.setdefault(bar[i], trans[mi[i]][1])
print('\nper bar, share of written notes found (and where the bar is heard):')
print(' '.join(f'{b}:{per[b][1]*100//max(1,per[b][0])}%' + (f'@{first[b]:.0f}s' if b in first and b % 5 == 1 else '') for b in sorted(per)))
if '--show' in ARGS:
    a, b = float(ARGS[ARGS.index('--show') + 1]), float(ARGS[ARGS.index('--show') + 2])
    print(f'\nTranskun {a}-{b} s (* = matched to the score; Kong in brackets):')
    print(' '.join(f"{nm(n[0])}@{n[1]:.2f}{'*' if j in mj else ''}[{kong(n[0], n[1]):.1f}]" for j, n in enumerate(trans) if a <= n[1] < b))
    print('score mapped there (bar:note@time, * = matched):')
    print(' '.join(f"{bar[i]}:{nm(sc[i][0])}@{float(mapf(sc[i][1])):.2f}{'*' if i in mi else ''}" for i in range(len(sc)) if a - 1 <= float(mapf(sc[i][1])) < b + 1))
# Arbitration: each kind of fix, decided by Kong.
fixes = []
used_t = set()
for i in un_s:
    p = sc[i][0]; t = float(mapf(sc[i][1]))
    near = [j for j in un_t if abs(trans[j][1] - t) < 0.12 and j not in used_t]
    sub = [j for j in near if abs(trans[j][0] - p) in (1, 12)]
    if sub:
        j = min(sub, key=lambda j: abs(trans[j][1] - t)); q = trans[j][0]; tt = trans[j][1]
        kw, kt = kong(p, tt), kong(q, tt)
        used_t.add(j)
        kind = 'semitone' if abs(q - p) == 1 else 'octave'
        verdict = 'written' if kw >= 0.3 and kw > kt + 0.1 else ('Transkun' if kt >= 0.3 and kt > kw + 0.1 else 'unclear')
        fixes.append((tt, kind, nm(q), nm(p), verdict, round(kw, 2), round(kt, 2), bar[i]))
        continue
    held = [n for n in trans if n[0] == p and n[1] < t - 0.05 and n[2] > t + 0.05]
    k = kong(p, t)
    if held and k >= 0.1: fixes.append((t, 're-strike', '', nm(p), 'add', round(k, 2), 0, bar[i]))
    elif not held and k >= 0.1 and not score[i][5]: fixes.append((t, 'missing', '', nm(p), 'add', round(k, 2), 0, bar[i]))
for j in un_t:
    if j in used_t: continue
    p, t = trans[j][0], trans[j][1]
    if kong(p, t) < 0.1 and not any(abs(float(mapf(sc[i][1])) - t) < 0.12 and sc[i][0] == p for i in un_s):
        fixes.append((t, 'invented', nm(p), '', 'remove', 0, round(kong(p, t), 2), bar_at(t)))
stray = [n for n in trans_all if n[1] < t0 - 0.5 or n[1] > t1 + 3]
c = collections.Counter((f[1], f[4]) for f in fixes)
print('\nFixes, with Kong deciding:')
for (kind, v), k in sorted(c.items()): print(f'   {kind:10} {v:10} {k}')
print(f'   stray notes before or after the music: {len(stray)} ' + ' '.join(f'{nm(n[0])}@{n[1]:.1f}s' for n in stray))
json.dump(fixes, open(S + r'\sokolov\fixes.json', 'w'))
good = {b for b in per if per[b][0] and per[b][1] / per[b][0] >= 0.6}
gm = [i for i in un_s if bar[i] in good and kong(sc[i][0], float(mapf(sc[i][1]))) < 0.1 and not score[i][5]]
held = [i for i in gm if any(n[0] == sc[i][0] and n[1] < float(mapf(sc[i][1])) - 0.05 and n[2] > float(mapf(sc[i][1])) + 0.05 for n in trans)]
print(f'\nbars read well (60%+ agreement): {len(good)} of {len(per)}, holding {sum(per[b][0] for b in good)} written notes')
print(f'   written notes there that neither transcriber hears: {len(gm)} ({len(gm)/sum(per[b][0] for b in good):.1%} of those bars\' notes); inside a held note: {len(held)}')
reg = collections.Counter('bass (below C3)' if sc[i][0] < 48 else 'middle (C3-B4)' if sc[i][0] < 72 else 'treble (C5 up)' for i in gm)
print('   by register:', dict(reg))
# how far each is from a heard note: inner voice of a chord, or a lone note?
lone = sum(1 for i in gm if not any(abs(trans[j][1] - float(mapf(sc[i][1]))) < 0.08 for j in range(len(trans))))
print(f'   with no other note sounding at that moment (a gap in a run): {lone}; beside other notes (inside a chord or figure): {len(gm) - lone}')
print('   for example:', ' '.join(f'bar {bar[i]} {nm(sc[i][0])} @{float(mapf(sc[i][1])):.1f}s' for i in gm[:12]))
# The score's word alone: written notes neither transcriber hears, in the
# bars read well, screened for misread accidentals and missed ties.
so = []; why = collections.Counter()
for i in gm:
    p = sc[i][0]; t = float(mapf(sc[i][1]))
    around = [n for n in trans if abs(n[1] - t) < 1.5]
    pcs = collections.Counter(n[0] % 12 for n in around)
    if pcs[p % 12] == 0 and (pcs[(p + 1) % 12] or pcs[(p - 1) % 12]): why['accidental clashes with what is played around it'] += 1; continue
    if any(n[0] == p and n[1] < t - 0.03 and n[2] > t for n in trans): why['inside a note held (a tie missed?)'] += 1; continue
    if any(n[0] == p and abs(n[1] - t) < 0.3 for n in trans): why['a note of the key within 0.3 s'] += 1; continue
    k = bisect.bisect_left(mtt, t)
    if k == 0 or k >= len(mtt) or mtt[k] - mtt[k - 1] > 2.0: why['no matched neighbours close by'] += 1; continue
    end = float(mapf(sc[i][2]))
    so.append((round(t, 3), p, round(max(end, t + 0.1), 3), bar[i]))
print(f'\nscore-only notes to put back: {len(so)} of {len(gm)}; left out:', dict(why))
json.dump(so, open(S + r'\sokolov\scoreonly.json', 'w'))
