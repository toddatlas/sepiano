"""Notes from the score on real recordings: Transkun's transcription of the
owner's CDs, a free score (Mutopia), and Zenph's files as the answer key.
Notes the score says are missing are put back; optionally each one is kept
only where Kong's transcriber hears a strike starting at that key and time
(its frame-by-frame onset output, from kongframes.py). Scored against what
Transkun really missed."""
import collections
import json
import os
import sys
import warnings

import numpy as np

warnings.filterwarnings('ignore')
SCR = sys.argv[1]
sys.argv = [sys.argv[0], SCR, '0']
exec(open(SCR + '/restore3.py').read().split("A = ASAP")[0])
import pretty_midi  # noqa: E402

M = r'C:\Users\todd\sepiano\datasets\downloads\mutopia'
RACH = r'C:\Users\todd\sepiano\audio\_study\rach'
GOLD = r'C:\Users\todd\sepiano\audio\CDs\Johann Sebastian Bach; Glenn Gould - Johann Sebastian Bach_ Goldberg Variationen'
Z = {os.path.basename(k): v for k, v in json.load(open(SCR + '/zenph-notes.json')).items()}
KF = SCR + '/kongframes'

TRACKS = [('Prelude in C-sharp minor', 'rach-prelude-op3-no2', RACH + r'\02 - Prélude in C-sharp minor, op. 3 no. 2.transkun.notes.json',
           '02-Rachmaninoff19280404-Rachmaninoff_PreludeOp3_2-Steinway_SED133291.kb', '02 - Prélude in C-sharp minor, op. 3 no. 2')]
for i in range(9):
    nm = 'Aria' if i == 0 else f'Variation {i}'
    import glob as _g
    stem = os.path.basename(_g.glob(GOLD + f'\\0{i + 1} - *.notes.json')[0])[:-len('.notes.json')]
    TRACKS.append((f'Goldberg {nm}', 'bwv-988-aria' if i == 0 else f'bwv-988-v0{i}', GOLD + '\\' + stem + '.notes.json',
                   f'Gould19550616-Bach_GV0{i + 1}{"Aria" if i == 0 else "Var" + str(i)}-Steinway_SED519960-SE.kb', stem))


def best_shift(a, b):
    """The time shift that best lays b's onsets on a's (same keys)."""
    byp = collections.defaultdict(list)
    for n in a:
        byp[n[0]].append(n[1])
    d = []
    for n in b:
        for t in byp.get(n[0], []):
            if abs(t - n[1]) < 3:
                d.append(t - n[1])
    h, e = np.histogram(d, bins=np.arange(-3, 3.001, 0.01))
    c = e[np.argmax(h)] + 0.005
    near = [x for x in d if abs(x - c) < 0.03]
    return float(np.median(near))


def pair(a, b, tol=0.05):
    """One-to-one matches of a's notes to b's (same key, onsets within tol)."""
    byp = collections.defaultdict(list)
    for j, n in enumerate(b):
        byp[n[0]].append((n[1], j))
    used = set()
    out = {}
    for i, n in sorted(enumerate(a), key=lambda x: x[1][1]):
        best = None
        for t, j in byp.get(n[0], []):
            if j in used or abs(t - n[1]) > tol:
                continue
            if best is None or abs(t - n[1]) < abs(best[0] - n[1]):
                best = (t, j)
        if best:
            used.add(best[1])
            out[i] = best[1]
    return out


def kong_at(fr, key, t, half=3):
    """Kong's strongest onset reading for this key within +-30 ms of t."""
    if fr is None:
        return None
    k = key - 21
    if not 0 <= k < 88:
        return 0.0
    i = int(round(t * 100))
    seg = fr[max(0, i - half):i + half + 1, k]
    return float(seg.max()) if len(seg) else 0.0


RULES = []
for guard_label, near, octg in (('strict, guard 150 ms', 0.15, False), ('strict, guard 300 ms', 0.3, False), ('loose, guard 150 ms', -0.15, False), ('loose, guard 300 ms', -0.3, False)):
    for kl, thr in (('score alone', None), ('Kong 0.05', 0.05), ('Kong 0.1', 0.1), ('Kong 0.2', 0.2), ('Kong 0.3', 0.3)):
        RULES.append((guard_label + ', ' + kl, (near, octg, thr)))
for lo_thr, oct_thr in ((0.05, 0.3), (0.1, 0.3), (0.1, 0.5)):
    RULES.append((f'FINAL loose 300, Kong {lo_thr} ({oct_thr} under an octave), at Kong\'s strike', (-0.3, ('final', lo_thr, oct_thr), None)))
tot = {r[0]: [0, 0] for r in RULES}
kong_only = collections.Counter()
missed_all = 0
rows = []
for title, sname, tpath, zname, stem in TRACKS:
    pm = pretty_midi.PrettyMIDI(os.path.join(M, sname + '.mid'))
    score = sorted(((n.pitch, n.start, n.end, 64) for i in pm.instruments for n in i.notes), key=lambda n: (n[1], n[0]))
    marks = [{'orn': ['grace'] if n[2] - n[1] < 0.08 else []} for n in score]
    trans = sorted(((int(n[2]), float(n[0]), float(n[1]), float(n[3])) for n in json.load(open(tpath, encoding='utf-8'))['notes']), key=lambda n: (n[1], n[0]))
    z = [(int(k), on, off, v) for k, on, off, v in Z[zname]]
    sh = best_shift(trans, z)
    truth = sorted(((k, on + sh, off + sh, v) for k, on, off, v in z), key=lambda n: (n[1], n[0]))
    m = pair(truth, trans)
    missed = [truth[i] for i in range(len(truth)) if i not in m]
    found_t = {m[i] for i in m}
    missed_all += len(missed)
    kp = os.path.join(KF, stem + '.kongframes.npz')
    fr = np.load(kp)['onset'] if os.path.exists(kp) else None
    cache = {}
    tb = collections.defaultdict(list)
    for n in trans:
        tb[n[0]].append(n[1])
    line = [title, len(truth), len(missed), 0]
    for label, (near, octg, thr) in RULES:
        if near not in cache:
            if near > 0:
                cache[near] = restore3(score, marks, trans, evidence=False, tol=0.02, near=near, steady=0.05, with_trills=False)
            else:  # loose: two matched notes each side within a second, any timing
                cache[near] = restore3(score, marks, trans, evidence=False, tol=0.2, need=2, span=1.0, near=-near, steady=None, with_trills=False)
        adds = cache[near]
        if isinstance(octg, tuple):
            if fr is None:
                line.append('-')
                continue
            _, lo_thr, oct_thr = octg
            keep = []
            for a in adds:
                under = any(abs(t - a[1]) < 0.05 for t in tb.get(a[0] - 12, []))
                k = a[0] - 21
                i = int(round(a[1] * 100))
                seg = fr[max(0, i - 3):i + 4, k]
                j = int(np.argmax(seg))
                if seg[j] >= (oct_thr if under else lo_thr):
                    keep.append((a[0], (max(0, i - 3) + j) / 100, a[2], a[3]))
        else:
          if octg:
            adds = [a for a in adds if not any(abs(t - a[1]) < 0.05 for d in (-12, 12) for t in tb.get(a[0] + d, []))]
          if thr is not None and fr is None:
            line.append('-')
            continue
          keep = [a for a in adds if thr is None or kong_at(fr, a[0], a[1]) >= thr]
        got = pair([(p, t) for p, t, v, s in keep], [(n[0], n[1]) for n in missed])
        tot[label][0] += len(keep)
        tot[label][1] += len(got)
        line.append(f'{len(got)}/{len(keep)}')
    if fr is not None:
        # Kong alone, no score: every onset peak where Transkun has no note.
        for thr in (0.1, 0.3):
            pk = []
            for k in range(88):
                col = fr[:, k]
                idx = np.where((col[1:-1] >= thr) & (col[1:-1] >= col[:-2]) & (col[1:-1] > col[2:]))[0] + 1
                pk += [(k + 21, i / 100) for i in idx]
            have = pair(pk, [(n[0], n[1]) for n in trans], tol=0.06)
            extra = [pk[i] for i in range(len(pk)) if i not in have]
            got = pair(extra, [(n[0], n[1]) for n in missed])
            kong_only[f'{thr} added'] += len(extra)
            kong_only[f'{thr} right'] += len(got)
    rows.append(line)

for r in rows:
    print(f'{r[0]:28} {r[1]:6} notes, {r[2]:3} missed; right/kept: ' + ' '.join(str(x) for x in r[4:]))
print(f'Transkun missed {missed_all} notes in all.')
for label, _ in RULES:
    k, g = tot[label]
    print(f'  {label:36} kept {k:5}, right {g:4} ({g / max(1, k):.0%}); {g / max(1, missed_all):.0%} of the missed back')
for thr in (0.1, 0.3):
    a, g = kong_only[f'{thr} added'], kong_only[f'{thr} right']
    if a:
        print(f'  Kong alone, no score, {thr} or more: added {a}, right {g} ({g / a:.0%})')
