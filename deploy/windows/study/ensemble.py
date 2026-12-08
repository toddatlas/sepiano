"""Several transcribers' loudness against a reference, note by note, alone
and averaged (docs/AUDIO.md, "Better loudness from audio").

Each input is the CSV from `sepianod compare -pairs ... -notes FILE` for one
transcriber of the same recordings (columns track, key, on, dur, vel,
ref_vel, ref_index, ref_on). Notes are joined on the reference note they
matched. Before averaging, each transcriber's loudness (log SE velocity) is
brought to the first one's spread over the whole album (mean and standard
deviation): that uses no reference, so it could be done for any recording.

usage: python -I ensemble.py NAME=FILE.csv NAME=FILE.csv [...]
"""
import csv
import itertools
import sys
from collections import defaultdict

import numpy as np


def load(path):
    rows = {}
    for r in csv.DictReader(open(path, encoding="utf-8")):
        if not r["ref_index"]:
            continue
        rows[(int(r["track"]), int(r["ref_index"]))] = (float(r["ref_on"]), int(r["key"]), np.log(int(r["vel"])), np.log(int(r["ref_vel"])))
    return rows


def corr(a, b):
    a, b = a - a.mean(), b - b.mean()
    d = np.sqrt((a * a).sum() * (b * b).sum())
    return float((a * b).sum() / d) if d > 0 else 0.0


def jitter(on, key, v):
    o = np.argsort(on)
    on, key, v = on[o], key[o], v[o]
    ds = []
    for i in range(len(on)):
        best = -1
        j = i - 1
        while j >= 0 and on[i] - on[j] <= 0.8:
            if on[i] - on[j] >= 0.05 and abs(key[i] - key[j]) <= 7 and (best < 0 or abs(key[i] - key[j]) < abs(key[i] - key[best])):
                best = j
            j -= 1
        if best >= 0:
            ds.append(abs(v[i] - v[best]))
    return float(np.exp(np.median(ds)) - 1) if ds else 0.0


def main():
    names, data = [], []
    for arg in sys.argv[1:]:
        name, path = arg.split("=", 1)
        names.append(name)
        data.append(load(path))
    common = sorted(set.intersection(*[set(d) for d in data]))
    print(f"{len(common)} reference notes found by all of {', '.join(names)} "
          f"(each found {', '.join(str(len(d)) for d in data)})")
    # Bring each transcriber to the first one's spread, over the album.
    first = np.array([data[0][k][2] for k in common])
    cal = []
    for d in data:
        x = np.array([d[k][2] for k in common])
        cal.append((first.mean(), first.std() / x.std(), x.mean()))
    def value(i, k):
        m0, s, m = cal[i]
        return m0 + s * (data[i][k][2] - m)

    tracks = defaultdict(list)
    for k in common:
        tracks[k[0]].append(k)

    def score(members, how="mean"):
        pcs, sq, n, js = [], 0.0, 0, []
        for t, ks in tracks.items():
            if len(ks) < 20:
                continue
            ref = np.array([data[0][k][3] for k in ks])
            vals = np.array([[value(i, k) for i in members] for k in ks])
            p = vals.mean(1) if how == "mean" else np.median(vals, 1)
            pcs.append(corr(p, ref))
            on = np.array([data[0][k][0] for k in ks])
            key = np.array([data[0][k][1] for k in ks])
            js.append(jitter(on, key, p))
        return float(np.median(pcs)), float(np.median(js)), pcs

    on_all = [np.array([data[0][k][0] for k in ks]) for ks in tracks.values()]
    ref_j = np.median([jitter(np.array([data[0][k][0] for k in ks]), np.array([data[0][k][1] for k in ks]),
                              np.array([data[0][k][3] for k in ks])) for ks in tracks.values() if len(ks) >= 20])
    print(f"reference: loudness jumps note to note by {100*ref_j:.1f}% (median per track)")
    print(f"{'':28s} {'agreement (median per track)':>30s} {'jumps':>7s} {'worst track':>12s}")
    rows = []
    for r in range(1, len(names) + 1):
        for members in itertools.combinations(range(len(names)), r):
            c, j, pcs = score(members)
            label = " + ".join(names[i] for i in members) + (" (average)" if r > 1 else "")
            rows.append((label, c, j, min(pcs)))
            if r == 3:
                c2, j2, pcs2 = score(members, "median")
                rows.append((" / ".join(names[i] for i in members) + " (middle value)", c2, j2, min(pcs2)))
    for label, c, j, w in rows:
        print(f"{label:28s} {c:30.3f} {100*j:6.1f}% {w:12.2f}")
    # How alike the transcribers are with each other (if they agree with
    # each other far more than with the reference, they share their errors).
    print("between transcribers (median per track):")
    for a, b in itertools.combinations(range(len(names)), 2):
        cs = [corr(np.array([value(a, k) for k in ks]), np.array([value(b, k) for k in ks])) for ks in tracks.values() if len(ks) >= 20]
        print(f"  {names[a]} with {names[b]}: {np.median(cs):.3f}")


main()
