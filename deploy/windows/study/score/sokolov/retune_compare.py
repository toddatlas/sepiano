"""Transkun on the Sokolov recording as it is and slowed by 20 and 35
cents: how many notes change key, and how many fall outside B-flat minor."""
import json, sys, collections, numpy as np
S = sys.argv[1]
orig = r'C:\Users\todd\sepiano\audio\YouTube\Grigory Sokolov - Grigory Sokolov - Brahms Intermezzo Op. 117 No. 2\01 - Grigory Sokolov - Brahms Intermezzo Op. 117 No. 2.notes.json'
N = 'C C# D Eb E F F# G Ab A Bb B'.split()
KEY = {10, 0, 1, 3, 5, 6, 8, 9}  # B-flat minor, natural and harmonic: Bb C Db Eb F Gb Ab A
def load(p, scale=1.0):
    return sorted((float(n[0]) * scale, int(n[2]), float(n[3])) for n in json.load(open(p, encoding='utf-8'))['notes'])
base = load(orig)
def stats(ns):
    out = sum(1 for t, p, v in ns if p % 12 not in KEY)
    return len(ns), out / len(ns)
print(f'as recorded:  {stats(base)[0]} notes, {stats(base)[1]:.1%} outside the key')
for c in (20, 35):
    f = 2 ** (c / 1200)  # slowed: times are longer by f
    ns = load(f'{S}/down{c}.notes.json', 1 / f)
    n, out = stats(ns)
    # Match by time (within 50 ms): same key, a semitone apart, or not matched.
    byt = collections.defaultdict(list)
    for i, (t, p, v) in enumerate(base): byt[round(t * 20)].append(i)
    used = set(); same = semi = 0; moved = collections.Counter()
    for t, p, v in ns:
        cand = [i for k in (round(t * 20) - 1, round(t * 20), round(t * 20) + 1) for i in byt.get(k, []) if i not in used and abs(base[i][0] - t) < 0.05]
        hit = [i for i in cand if base[i][1] == p]
        if hit: used.add(hit[0]); same += 1; continue
        hit = [i for i in cand if abs(base[i][1] - p) == 1]
        if hit:
            used.add(hit[0]); semi += 1; moved[(N[base[hit[0]][1] % 12], N[p % 12])] += 1
    print(f'slowed {c} cents: {n} notes, {out:.1%} outside the key; {same} the same, {semi} moved a semitone '
          f'({sum(1 for (a, b), k in moved.items() for _ in range(k) if (N.index(a) - N.index(b)) % 12 == 1)} down), {n - same - semi} new, {len(base) - len(used)} gone')
    print('   commonest moves:', ', '.join(f'{a}->{b} {k}' for (a, b), k in moved.most_common(6)))
