"""Which of Zenph's notes the transcribers miss, by how soon the same key
was struck before. Both CD studies: the Rachmaninoff (this piano) and
Gould's Goldberg. Writes repeats.pkl (aligned tracks) for later steps."""
import bisect
import csv
import json
import os
import pickle
import statistics as st
import sys

SCR, STUDY = sys.argv[1], sys.argv[2]
zen = {os.path.basename(k): v for k, v in json.load(open(SCR + '/zenph-notes.json')).items()}


def load_tracks(name, tr_name):
    out = []
    pairs = [l.rstrip('\n').split('\t') for l in open(f'{STUDY}/{name}-{tr_name}.pairs', encoding='utf-8')]
    rows = list(csv.DictReader(open(f'{STUDY}/{name}-{tr_name}.notes.csv', encoding='utf-8')))
    for tr, ref, nj in pairs:
        z = zen.get(os.path.basename(ref))
        if z is None:
            continue
        rr = [r for r in rows if r['track'] == tr and r['ref_on']]
        if not rr:
            continue
        sh = st.median([float(r['on']) - float(r['ref_on']) for r in rr]) - 1.0  # the SE file's 1 s lead-in
        found = json.load(open(nj, encoding='utf-8'))
        out.append(dict(set=name, track=tr, ref=os.path.basename(ref), zen=z, notes=found['notes'], damper=found.get('damper') or [],
                        audio=found.get('audio'), shift=sh, nj=nj))
    return out


def ioi_before(z):
    """For each Zenph note: seconds since the same key was last struck (inf)."""
    last, out = {}, []
    for k, on, off, v in z:
        out.append(on - last.get(k, -1e9))
        last[k] = on
    return out


def found(z, notes, sh, tol=0.05):
    by = {}
    for n in notes:
        by.setdefault(int(n[2]), []).append(n[0] - sh)
    for k in by:
        by[k].sort()
    hit = []
    for k, on, off, v in z:
        ts = by.get(int(k), [])
        i = bisect.bisect_left(ts, on - tol)
        hit.append(i < len(ts) and ts[i] <= on + tol)
    return hit


bins = [(0, 0.1), (0.1, 0.15), (0.15, 0.2), (0.2, 0.3), (0.3, 0.5), (0.5, 1e9)]
data = {}
for tr_name in ('transkun', 'kong', 'hft'):
    for name in ('rach', 'goldberg'):
        try:
            tracks = load_tracks(name, tr_name)
        except FileNotFoundError:
            continue
        tot = {b: [0, 0] for b in bins}
        for t in tracks:
            z = sorted(t['zen'], key=lambda n: n[1])
            t['zen'] = z
            ib = ioi_before(z)
            h = found(z, t['notes'], t['shift'])
            for x, hh in zip(ib, h):
                for b in bins:
                    if b[0] <= x < b[1]:
                        tot[b][0] += 1
                        tot[b][1] += hh
        print(f'{tr_name:9} {name:8}', '  '.join(f'{"<" if b[1] < 1e8 else ">="}{b[1] if b[1] < 1e8 else b[0]:.2f}s: {tot[b][1]}/{tot[b][0]} ({tot[b][1] / max(1, tot[b][0]):.0%})' for b in bins))
        if tr_name == 'transkun':
            data[name] = tracks
pickle.dump(data, open(SCR + '/repeats.pkl', 'wb'))
