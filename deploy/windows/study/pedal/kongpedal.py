"""Kong's damper pedal against Transkun's, both scored against Zenph's exact
damper, on two CDs whose answer key is known: the Rachmaninoff CD (13
pieces, Zenph's files played on this piano) and Zenph's 2007 Goldberg (32
tracks). The notes are always Transkun's (what the converter plays); only
the pedal changes. For each note: when its sound stops (the key up, or with
the pedal down then, the pedal's lift; a new strike of the key ends it too),
against Zenph's. Cut off: 0.15 s or more early; blurred: 0.15 s or more late.
And the pedal itself: the share of time it is up or down as Zenph's, Zenph's
lifts found within 0.15 s, lifts with none of Zenph's within 0.3 s.

usage: python -I kongpedal.py SCRATCH STUDY_DIR [fit]
  SCRATCH holds zenph-notes.json, zenph-damper.json, zenph-damper-goldberg.json
  STUDY_DIR is audio\\_study (the *.pairs files)
  fit: also search each pedal's best press/lift shift on one CD, tried on the other
"""
import bisect, collections, json, os, sys
import numpy as np

S, STUDY = sys.argv[1], sys.argv[2]
FIT = len(sys.argv) > 3 and sys.argv[3] == 'fit'


def best_shift(a, b):
    """The time shift that best lays b's onsets on a's (same keys)."""
    byp = collections.defaultdict(list)
    for n in a:
        byp[n[0]].append(n[1])
    d = [t - n[1] for n in b for t in byp.get(n[0], []) if abs(t - n[1]) < 3]
    h, e = np.histogram(d, bins=np.arange(-3, 3.001, 0.01))
    c = e[np.argmax(h)] + 0.005
    return float(np.median([x for x in d if abs(x - c) < 0.03]))


def pair(a, b, tol=0.05):
    """One-to-one matches of a's notes to b's (same key, onsets within tol)."""
    byp = collections.defaultdict(list)
    for j, n in enumerate(b):
        byp[n[0]].append((n[1], j))
    used, out = set(), {}
    for i, n in sorted(enumerate(a), key=lambda x: x[1][1]):
        best = None
        for t, j in byp.get(n[0], []):
            if j in used or abs(t - n[1]) > tol:
                continue
            if best is None or abs(t - n[1]) < abs(best[0] - n[1]):
                best = (t, j)
        if best:
            used.add(best[1]); out[i] = best[1]
    return out


def intervals(samples, period, shift, thr=128):
    out, a = [], None
    for i, x in enumerate(samples):
        if x >= thr and a is None: a = i * period + shift
        if x < thr and a is not None: out.append((a, i * period + shift)); a = None
    if a is not None: out.append((a, len(samples) * period + shift))
    return out


def as_played(raw, later=0.010, earlier=0.040, least=0.060):
    """The Pi's damper timing for Transkun pieces: presses later, lifts earlier,
    no press shorter than `least` (centred)."""
    out = []
    for a, b in raw:
        a2, b2 = a + later, b - earlier
        if b2 - a2 < least: m = (a + b) / 2; a2, b2 = m - least / 2, m + least / 2
        out.append((a2, b2))
    out.sort()
    merged = []
    for a, b in out:  # a shift can make two presses overlap: one press
        if merged and a <= merged[-1][1]: merged[-1] = (merged[-1][0], max(b, merged[-1][1]))
        else: merged.append((a, b))
    return merged


class Ped:
    def __init__(self, ivs): self.ivs = sorted(ivs); self.st = [a for a, b in self.ivs]
    def lift_after(self, t):
        k = bisect.bisect_right(self.st, t) - 1
        if k >= 0 and self.ivs[k][0] <= t <= self.ivs[k][1]: return self.ivs[k][1]
        return None
    def down(self, ts):
        out = np.zeros(len(ts), bool)
        for a, b in self.ivs: out[(ts >= a) & (ts < b)] = True
        return out


def sound_ends(notes, ped):
    byk = collections.defaultdict(list)
    for i, n in enumerate(notes): byk[n[0]].append((n[1], i))
    ends = [0.0] * len(notes)
    for k, lst in byk.items():
        lst.sort()
        for q, (on, i) in enumerate(lst):
            off = notes[i][2]
            l = ped.lift_after(off)
            e = l if l is not None else off
            if q + 1 < len(lst): e = min(e, lst[q + 1][0]); off = min(off, lst[q + 1][0])
            ends[i] = max(e, off)
    return ends


def load(cd):
    Z = {os.path.basename(k): v for k, v in json.load(open(S + '/zenph-notes.json')).items()}
    ZD = {}
    for f in ('zenph-damper.json', 'zenph-damper-goldberg.json'):
        ZD.update({os.path.basename(k.replace('\\', '/')): v for k, v in json.load(open(S + '/' + f)).items()})
    pre = {'rach': 'rach', 'goldberg': 'zgstereo', 'binaural': 'zgbinaural'}[cd]
    rows = []
    kong = {l.split('\t')[0]: l.rstrip('\n').split('\t')[2] for l in open(f'{STUDY}/{pre}-kong.pairs', encoding='utf-8')}
    for line in open(f'{STUDY}/{pre}-transkun.pairs', encoding='utf-8'):
        tr, kb, nj = line.rstrip('\n').split('\t')
        if cd == 'rach' and int(tr) > 13: continue  # 14-26: the second disc, not Zenph's
        kbn = os.path.basename(kb.replace('\\', '/'))
        d = json.load(open(nj, encoding='utf-8')); k = json.load(open(kong[tr], encoding='utf-8'))
        tnotes = sorted(((int(n[2]), float(n[0]), float(n[1])) for n in d['notes']), key=lambda n: (n[1], n[0]))
        z = [(int(a), on, off) for a, on, off, v in Z[kbn]]
        sh = best_shift(tnotes, z)
        znotes = sorted(((a, on + sh, off + sh) for a, on, off in z), key=lambda n: (n[1], n[0]))
        zd = ZD[kbn]
        zped = Ped(intervals(zd['damper'], zd['period'], sh))
        m = pair([(n[0], n[1]) for n in tnotes], [(n[0], n[1]) for n in znotes])
        rows.append(dict(name=os.path.basename(nj).split('.')[0], tnotes=tnotes, znotes=znotes, zped=zped,
                         zend=sound_ends(znotes, zped), m=m,
                         transkun=[tuple(x) for x in d['damper']], kong=[tuple(x) for x in k['damper']]))
    return rows


def hybrid(tr, kong, mingap=0.08):
    """Transkun's pedal, with Kong's lifts added where Transkun's stays down."""
    tp = Ped(tr); tl = [y for x, y in tp.ivs]
    cuts = []
    for i, (a, b) in enumerate(kong):
        if tp.lift_after(b) is None: continue
        j = bisect.bisect_left(tl, b - 0.15)
        if j < len(tl) and tl[j] <= b + 0.15: continue
        gap = (kong[i + 1][0] - b) if i + 1 < len(kong) else 9
        cuts.append((b, b + max(gap, mingap)))
    out = []
    for a, b in tp.ivs:
        segs = [(a, b)]
        for x, y in cuts:
            if a < x < b:
                new = []
                for s0, e in segs:
                    if s0 < x < e: new += [(s0, x), (min(y, e), e)] if y < e else [(s0, x)]
                    else: new.append((s0, e))
                segs = [(s0, e) for s0, e in new if e - s0 > 0.03]
        out += segs
    return out


def pedal_of(r, which, later, earlier):
    if which == 'hybrid': return Ped(hybrid(as_played(r['transkun']), r['kong']))
    return Ped(as_played(r[which], later, earlier) if (later or earlier) else r[which])


def score(rows, which, later, earlier):
    c = collections.Counter(); c['pieces'] = []
    for r in rows:
        ped = pedal_of(r, which, later, earlier)
        tend = sound_ends(r['tnotes'], ped)
        e = np.array([tend[i] - r['zend'][j] for i, j in r['m'].items()])
        c['notes'] += len(e)
        for t in (0.1, 0.15, 0.3, 1):
            c[f'cut{t}'] += int((e < -t).sum()); c[f'ring{t}'] += int((e > t).sum())
        c['abs'] += float(np.abs(np.clip(e, -2, 2)).sum())
        c['pieces'].append(float(np.abs(np.clip(e, -2, 2)).mean()))
        t0, t1 = r['tnotes'][0][1], max(n[2] for n in r['tnotes'])
        ts = np.arange(t0, t1, 0.01)
        a, b = ped.down(ts), r['zped'].down(ts)
        c['time'] += len(ts); c['agree'] += int((a == b).sum())
        zl = [y for x, y in r['zped'].ivs]; tl = [y for x, y in ped.ivs]
        c['zlifts'] += len(zl); c['tlifts'] += len(tl)
        for y in zl:
            k = bisect.bisect_left(tl, y - 0.15)
            if k < len(tl) and tl[k] <= y + 0.15: c['found'] += 1
        for y in tl:
            k = bisect.bisect_left(zl, y - 0.3)
            if not (k < len(zl) and zl[k] <= y + 0.3): c['invented'] += 1
    return c


def line(label, c, base=None):
    worse = ''
    if base is not None:
        w = sum(x > y + 0.001 for x, y in zip(c['pieces'], base['pieces']))
        worse = f"  worse in {w} of {len(c['pieces'])}"
    return (f"  {label:40} cut off >0.1/0.3/1 s {c['cut0.1']:5} {c['cut0.3']:5} {c['cut1']:4}"
            f"  rings on >0.1/0.3/1 s {c['ring0.1']:5} {c['ring0.3']:5} {c['ring1']:4}"
            f"  mean {1000*c['abs']/c['notes']:3.0f} ms{worse}"
            f"  | pedal as Zenph's {100*c['agree']/c['time']:4.1f}%, lifts found {100*c['found']/max(1,c['zlifts']):3.0f}%,"
            f" invented {100*c['invented']/max(1,c['tlifts']):3.0f}%")


CDS = {cd: load(cd) for cd in ('rach', 'goldberg', 'binaural')}
NAMES = {'rach': 'Rachmaninoff CD (13 pieces, this piano)', 'goldberg': "Zenph's 2007 Goldberg (32 tracks, stereo)",
         'binaural': "Zenph's 2007 Goldberg (the binaural recording)"}
# (label, pedal, presses later by, lifts earlier by): the Pi's timing for Transkun is +10 ms, +40 ms
VARIANTS = [('Transkun, as the Pi plays it now', 'transkun', 0.010, 0.040),
            ('Transkun, as transcribed', 'transkun', 0, 0),
            ('Transkun, pressed 40 ms earlier', 'transkun', -0.040, 0.040),
            ('Kong, as transcribed', 'kong', 0, 0),
            ("Kong, with the Pi's timing", 'kong', 0.010, 0.040),
            ('Kong, pressed 40 ms earlier', 'kong', -0.040, 0.040),
            ("Transkun now, plus Kong's other lifts", 'hybrid', 0, 0)]
print('Each note\'s sound end against Zenph\'s; "worse in": pieces whose mean error is larger than now.')
for cd, rows in CDS.items():
    print(f"{NAMES[cd]}: {sum(len(r['m']) for r in rows)} notes matched to Zenph's")
    base = score(rows, 'transkun', 0.010, 0.040)
    for label, which, a, b in VARIANTS:
        c = score(rows, which, a, b)
        print(line(label, c, None if c['pieces'] == base['pieces'] else base))
    print()

if FIT:  # the cut-off and ringing counts at 0.15 s, as a fit would use them: see the doc for why it misleads
    grid = [(a / 1000, b / 1000) for a in range(-60, 101, 20) for b in range(-60, 141, 20)]
    for which in ('transkun', 'kong'):
        for train, test in (('rach', 'goldberg'), ('goldberg', 'rach')):
            best = min(grid, key=lambda g: (lambda c: c['cut0.15'] + c['ring0.15'])(score(CDS[train], which, *g)))
            c = score(CDS[test], which, *best)
            print(f"{which}: best on {train} presses {best[0]*1000:+.0f} ms later, lifts {best[1]*1000:+.0f} ms earlier; on {test}:"
                  f" cut off >0.15 s {c['cut0.15']}, rings on >0.15 s {c['ring0.15']}")
            print(line(f'{which} fitted on {train}', c))
