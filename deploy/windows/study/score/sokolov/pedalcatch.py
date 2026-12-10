"""When each note's sound stops on the piano (the key up, or, the pedal
down then, the pedal's lift; a new strike of the key ends it too), as the
Pi plays Transkun's transcription, against Zenph's exact keys and damper
(the Rachmaninoff CD, recorded on this piano from Zenph's files). Cut off:
the piano stops it 0.15 s or more early; blurred: 0.15 s or more late.
Then the catch rule: a note let go with the dampers down (as played)
whose sound Kong still hears goes on to where Kong hears it end."""
import json, sys, os, bisect, collections, numpy as np
S = sys.argv[1]
code = open(S + '/realtest.py', encoding='utf-8').read()
exec(code[code.index("def best_shift"):code.index("def kong_at")])
Z = {os.path.basename(k): v for k, v in json.load(open(S + '/zenph-notes.json')).items()}
ZD = {os.path.basename(k): v for k, v in json.load(open(S + '/zenph-damper.json')).items()}
KF = S + '/kongframes'

def intervals(samples, period, shift, thr=128):
    out = []; a = None
    for i, x in enumerate(samples):
        if x >= thr and a is None: a = i * period + shift
        if x < thr and a is not None: out.append((a, i * period + shift)); a = None
    if a is not None: out.append((a, len(samples) * period + shift))
    return out

def as_played(raw, later=0.010, earlier=0.040, least=0.060, releases=None):
    out = []
    for a, b in raw:
        a2, b2 = a + later, b - earlier
        if releases is not None:  # never lift before a key let go in the moved stretch
            k = bisect.bisect_left(releases, b - earlier)
            if k < len(releases) and releases[k] <= b: b2 = b
        if b2 - a2 < least: m = (a + b) / 2; a2, b2 = m - least / 2, m + least / 2
        out.append((a2, b2))
    return out

class Ped:
    def __init__(self, ivs): self.ivs = sorted(ivs); self.st = [a for a, b in self.ivs]
    def lift_after(self, t):
        """The pedal down at t: when it lifts; else None."""
        k = bisect.bisect_right(self.st, t) - 1
        if k >= 0 and self.ivs[k][0] <= t <= self.ivs[k][1]: return self.ivs[k][1]
        return None

def sound_ends(notes, ped):
    """notes: (key, on, off). Each note's sound end."""
    byk = collections.defaultdict(list)
    for i, n in enumerate(notes): byk[n[0]].append((n[1], i))
    for k in byk: byk[k].sort()
    ends = [0.0] * len(notes)
    for k, lst in byk.items():
        for q, (on, i) in enumerate(lst):
            off = notes[i][2]
            l = ped.lift_after(off)
            e = l if l is not None else off
            if q + 1 < len(lst): e = min(e, lst[q + 1][0])
            ends[i] = max(e, off if q + 1 >= len(lst) else min(off, lst[q + 1][0]))
    return ends

def catch(notes, ped, frame, onset, mode, thr=0.5, least=15, window=None):
    out = []
    byk = collections.defaultdict(list)
    for n in notes: byk[n[0]].append(n[1])
    for k in byk: byk[k].sort()
    for key, on, off in notes:
        if ped.lift_after(off) is not None or not (21 <= key <= 108):
            out.append((key, on, off)); continue
        lst = byk[key]; j = bisect.bisect_right(lst, on)
        nxt = lst[j] if j < len(lst) else 1e9
        i = int(round(off * 100)); c = 0
        while i + c < len(frame) and frame[i + c, key - 21] >= thr and c < 600:
            if c > 2 and onset[i + c, key - 21] >= 0.5: break
            c += 1
        if c < least: out.append((key, on, off)); continue
        heard_end = off + c / 100
        if mode == 'to where Kong hears it end':
            new = heard_end
        else:  # into the next pedal press, if Kong hears it sound until then
            k2 = bisect.bisect_right(ped.st, off)
            new = off
            if k2 < len(ped.st) and ped.st[k2] < heard_end and (window is None or ped.st[k2] - off <= window): new = ped.st[k2] + 0.05
        out.append((key, on, min(max(off, new), nxt - 0.01)))
    return out

RUNS = [('as the Pi plays it now', 'pi', None, {}), ('lift early, but not before a key let go then', 'careful', None, {}), ('the Pi without its damper shift', 'raw', None, {})]

tot = {r[0]: collections.Counter() for r in RUNS}
for line in open(r'C:\Users\todd\sepiano\audio\_study\rach-transkun.pairs', encoding='utf-8'):
    tr, kb, nj = line.rstrip('\n').split('\t')
    if int(tr) > 13: continue
    d = json.load(open(nj, encoding='utf-8'))
    tnotes = sorted(((int(n[2]), float(n[0]), float(n[1])) for n in d['notes']), key=lambda n: (n[1], n[0]))
    stem = os.path.basename(nj)[:-len('.transkun.notes.json')]
    kf = np.load(os.path.join(KF, stem + '.kongframes.npz')); frame, onset = kf['frame'], kf['onset']
    z = [(int(k), on, off, v) for k, on, off, v in Z[os.path.basename(kb)]]
    sh = best_shift([(n[0], n[1], n[2], 0) for n in tnotes], z)
    znotes = sorted(((k, on + sh, off + sh) for k, on, off, v in z), key=lambda n: (n[1], n[0]))
    zd = ZD[os.path.basename(kb)]
    zped = Ped(intervals(zd['damper'], zd['period'], sh))
    zend = sound_ends(znotes, zped)
    m = pair([(n[0], n[1]) for n in tnotes], [(n[0], n[1]) for n in znotes])
    raw = [tuple(x) for x in d['damper']]
    for label, pedmode, cmode, kw in RUNS:
        rel = sorted(n[2] for n in tnotes)
        ped = Ped(as_played(raw) if pedmode == 'pi' else as_played(raw, releases=rel) if pedmode == 'careful' else raw)
        ns = catch(tnotes, ped, frame, onset, cmode, **kw) if cmode else tnotes
        tend = sound_ends(ns, ped)
        c = tot[label]
        base = tot['as the Pi plays it now']
        for i, j in m.items():
            dd = tend[i] - zend[j]
            c['notes'] += 1
            if dd < -0.15: c['cut'] += 1
            elif dd > 0.15: c['blur'] += 1
            if ns[i][2] != tnotes[i][2]:
                c['changed'] += 1
                c['right'] += abs(dd) <= 0.15
print('13 pieces of the Rachmaninoff CD; each note\'s sound end on the piano against Zenph\'s exact performance:')
for label, *_ in RUNS:
    c = tot[label]
    print(f'   {label:50} cut off {c["cut"]:4}  blurred {c["blur"]:5}  lengthened {c["changed"]:4}, of them now right {c["right"]:4}')
