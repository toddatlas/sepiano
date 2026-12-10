"""A corrected copy of Transkun's notes for Sokolov's Op. 117 No. 2: the
stray note before the music out; written notes Kong hears struck put back
(placed at Kong's strike, a held note of the key ended just before); notes
neither written nor heard by Kong out. Transkun's pitches kept where Kong
sides with them against the score reading."""
import json, sys, bisect, numpy as np
S, out = sys.argv[1], sys.argv[2]
nj = r'C:\Users\todd\sepiano\audio\YouTube\Grigory Sokolov - Grigory Sokolov - Brahms Intermezzo Op. 117 No. 2\01 - Grigory Sokolov - Brahms Intermezzo Op. 117 No. 2.notes.json'
fr = np.load(S + r'\kongframes\01 - Grigory Sokolov - Brahms Intermezzo Op. 117 No. 2.kongframes.npz')['onset']
doc = json.load(open(nj, encoding='utf-8'))
notes = [list(n) for n in doc['notes']]  # start, end, key, loudness
fixes = json.load(open(S + r'\sokolov\fixes.json'))
N = 'C C# D Eb E F F# G Ab A Bb B'.split()
key = lambda s: N.index(s[:-1].replace('-', '')) + 12 * (int(s[-1]) + 1) if s[-2] != '-' else None
def pitch(s):
    name, octv = s[:-1], int(s[-1])
    return N.index(name) + 12 * (octv + 1)
removed = added = 0
# 1. The stray note before the music (none of the piece within 8 s after it).
first = sorted(notes)[0]
if sum(1 for n in notes if first[0] < n[0] < first[0] + 8) < 2:
    notes.remove(first); removed += 1
# 2. Notes neither written nor heard.
for f in fixes:
    if f[1] == 'invented':
        p, t = pitch(f[2]), f[0]
        c = [n for n in notes if n[2] == p and abs(n[0] - t) < 0.01]
        if c: notes.remove(c[0]); removed += 1
# 3. Written notes Kong hears struck.
on = sorted((n[0], n[3]) for n in notes)
ont = [x[0] for x in on]
for f in fixes:
    if f[4] != 'add': continue
    p, t = pitch(f[3]), f[0]
    i = int(round(t * 100)); lo = max(0, i - 3); seg = fr[lo:i + 4, p - 21]; t = (lo + int(np.argmax(seg))) / 100
    a, b = bisect.bisect_left(ont, t - 0.4), bisect.bisect_right(ont, t + 0.4)
    vel = float(np.percentile([x[1] for x in on[a:b]] or [40], 25))
    end = t + 0.3
    for n in notes:  # a note of the key still held: it ends just before, and the new one takes its end
        if n[2] == p and n[0] < t - 0.03 and n[1] > t:
            end = n[1]; n[1] = t - 0.01
    nxt = [n[0] for n in notes if n[2] == p and n[0] > t]
    if nxt: end = min(end, min(nxt) - 0.01)
    notes.append([round(t, 6), round(max(end, t + 0.05), 6), p, round(vel, 4)]); added += 1
notes.sort()
doc['notes'] = notes
doc['corrected'] = f'Against the score (Breitkopf & Haertel, ca. 1930, read by Audiveris) with Kong\'s transcriber as the judge: {added} written notes put back where Kong hears them struck, {removed} notes taken out (one stray sound before the music, the rest neither written nor heard).'
json.dump(doc, open(out, 'w', encoding='utf-8'))
print(len(notes), 'notes;', added, 'added,', removed, 'removed')
