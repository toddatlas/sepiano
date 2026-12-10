"""Notes the piano lets go with the dampers on the strings while the
recording still sounds them: cut off. For version 2 of Sokolov's Op. 117
No. 2 as the Pi plays it (damper presses 10 ms later, lifts 40 ms earlier,
at least 60 ms), against Transkun's pedal as heard, and Kong's frame-by-
frame reading of which keys sound."""
import json, sys, collections, numpy as np
S = sys.argv[1]
v2 = r'C:\Users\todd\sepiano\audio\YouTube\Grigory Sokolov - Brahms Intermezzo Op. 117 No. 2 (corrected from the score)\01 - Brahms Intermezzo Op. 117 No. 2 (corrected from the score).notes.json'
v1 = r'C:\Users\todd\sepiano\audio\YouTube\Grigory Sokolov - Grigory Sokolov - Brahms Intermezzo Op. 117 No. 2\01 - Grigory Sokolov - Brahms Intermezzo Op. 117 No. 2.notes.json'
fr = np.load(S + r'\kongframes\01 - Grigory Sokolov - Brahms Intermezzo Op. 117 No. 2.kongframes.npz')
frame, onset = fr['frame'], fr['onset']
d = json.load(open(v2, encoding='utf-8'))
orig = {(round(n[0], 3), int(n[2])) for n in json.load(open(v1, encoding='utf-8'))['notes']}
N = 'C C# D Eb E F F# G Ab A Bb B'.split(); nm = lambda p: f'{N[p % 12]}{p // 12 - 1}'
raw = [tuple(x) for x in d['damper']]
played = []
for a, b in raw:
    a2, b2 = a + 0.010, b - 0.040
    if b2 - a2 < 0.060: m = (a + b) / 2; a2, b2 = m - 0.03, m + 0.03
    played.append((a2, b2))
def held(ivs, t): return any(a <= t <= b for a, b in ivs)
def sounds_on(k, r):
    """How long after r the recording still sounds key k (Kong's frames,
    0.5 or more), until it fades or the key is struck again."""
    i = int(round(r * 100)); c = 0
    while i + c < len(frame) and frame[i + c, k - 21] >= 0.5 and c < 300:
        if c > 2 and onset[i + c, k - 21] >= 0.5: break
        c += 1
    return c / 100
notes = sorted(d['notes'])
cut = []; why = collections.Counter()
for n in notes:
    t, r, k = n[0], n[1], int(n[2])
    if held(played, r): continue  # the pedal holds it on
    nxt = [m[0] for m in notes if int(m[2]) == k and m[0] > t]
    if nxt and min(nxt) - r < 0.08: continue  # the key is struck again at once
    more = sounds_on(k, r)
    if more < 0.15: continue  # the recording lets it go too
    if (round(t, 3), k) not in orig: c = 'a note I added (given 0.3 s)'
    elif held(raw, r): c = "Transkun's pedal held it; the Pi's shorter press does not"
    elif any(a - 0.15 <= r < a for a, b in raw): c = "released just before Transkun's next press (within 0.15 s)"
    else: c = "Transkun ends the key with no pedal down, yet it sounds on"
    why[c] += 1; cut.append((t, r, nm(k), round(more, 2), c))
print(f'{len(notes)} notes; cut off (the piano damps them, the recording sounds on 0.15 s or more): {len(cut)}')
for c, v in why.most_common(): print(f'   {v:4}  {c}')
print('the longest, to listen for:')
for t, r, k, more, c in sorted(cut, key=lambda x: -x[3])[:10]:
    print(f'   {int(t // 60)}:{t % 60:05.2f} {k:4} let go at {int(r // 60)}:{r % 60:05.2f}, sounds {more:.2f} s more in the recording: {c}')
gaps = [b2 - a2 for (a1, b1), (a2, b2) in zip(raw, raw[1:])]
print(f"\nTranskun's pedal: {len(raw)} presses; up between them for {np.median([raw[i+1][0]-raw[i][1] for i in range(len(raw)-1)])*1000:.0f} ms (median); as played {np.median([played[i+1][0]-played[i][1] for i in range(len(played)-1)])*1000:.0f} ms")
