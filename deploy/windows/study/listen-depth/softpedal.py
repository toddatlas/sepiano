"""Does the transcription's soft pedal change the sound? Same notes, same
moments of the music, original (no soft pedal) against transcription, split
by whether the transcription's soft pedal was down at that note."""
import base64
import math
import pickle
import statistics as st
import sys

import numpy as np

SCR, AUDIO = sys.argv[1], sys.argv[2]
SR = 22050
x = np.fromfile(AUDIO, dtype=np.float32)
D = pickle.load(open(SCR + '/pairs.pkl', 'rb'))
pairs, tracks = D['pairs'], D['tracks']
for p in pairs:
    for k in ('lpa', 'lpb', 'spa', 'spb'):
        if isinstance(p[k], str):
            p[k] = list(base64.b64decode(p[k]))

W = 4096
win = np.hanning(W)
freqs = np.fft.rfftfreq(W, 1 / SR)


def spectrum(t):
    i = int(t * SR)
    seg = x[i:i + W]
    if len(seg) < W:
        return None
    return np.abs(np.fft.rfft(seg * win)) ** 2


def partials(sp, k, ns):
    f0 = 440 * 2 ** ((k - 69) / 12)
    e = 0.0
    for n in ns:
        f = n * f0 * math.sqrt(1 + 0.0004 * n * n)
        if f > SR / 2 - 200:
            break
        lo, hi = np.searchsorted(freqs, [f * 0.985, f * 1.015])
        e += sp[lo:hi + 1].sum()
    return e


def loud(v):
    return math.log(640 / max(v, 1))


# the heard level against velocity, originals only, for the velocity correction
rows = []
for pi, p in enumerate(pairs):
    ta, tb = tracks[p['a']], tracks[p['b']]
    for i, j in p['m']:
        a, b = p['na'][i], p['nb'][j]
        if not (a['h'] and b['h']) or not (48 <= a['k'] <= 84):
            continue
        sidx = int((b['on']) / 0.02)
        soft = p['spb'][sidx] if sidx < len(p['spb']) else 0
        didx = int(b['on'] / 0.01)
        damp_b = p['lpb'][didx] if didx < len(p['lpb']) else 0
        damp_a = p['lpa'][int(a['on'] / 0.01)] if int(a['on'] / 0.01) < len(p['lpa']) else 0
        out = []
        for tr, n in ((ta, a), (tb, b)):
            t0 = tr['audio_start_s'] + n['on'] + 0.02
            sp = spectrum(t0)
            low = partials(sp, n['k'], range(1, 4))
            high = partials(sp, n['k'], range(4, 13))
            out.append(10 * math.log10((high + 1e-12) / (low + 1e-12)))
        rows.append(dict(p=pi, k=a['k'], soft=soft >= 128, da=damp_a, db=damp_b, la=a['l'], lb=b['l'],
                         va=a['v'], vb=b['v'], bra=out[0], brb=out[1]))

xs = [loud(r['va']) for r in rows]
ys = [r['la'] for r in rows]
slope, icpt = np.polyfit(xs, ys, 1)
print(f'{len(rows)} notes C3-C6 heard in both; heard level per unit of file loudness: {slope:.1f} dB')
for pi, p in enumerate(pairs):
    for soft in (False, True):
        sel = [r for r in rows if r['p'] == pi and r['soft'] == soft]
        if len(sel) < 20:
            continue
        lev = [(r['lb'] - r['la']) - slope * (loud(r['vb']) - loud(r['va'])) for r in sel]
        raw = [r['lb'] - r['la'] for r in sel]
        br = [r['brb'] - r['bra'] for r in sel]
        vel = [loud(r['vb']) - loud(r['va']) for r in sel]
        print(f"  {p['title'][:26]:26} soft {'DOWN' if soft else 'up  '}  n {len(sel):4}  heard trans-orig {st.median(raw):+5.1f} dB;"
              f" velocity says {st.median(vel) * slope:+5.1f} dB; so the soft pedal etc. {st.median(lev):+5.1f} dB;"
              f" brightness trans-orig {st.median(br):+5.1f} dB")
for soft in (False, True):
    sel = [r for r in rows if r['soft'] == soft]
    lev = [(r['lb'] - r['la']) - slope * (loud(r['vb']) - loud(r['va'])) for r in sel]
    br = [r['brb'] - r['bra'] for r in sel]
    print(f"ALL soft {'DOWN' if soft else 'up  '} n {len(sel)}: level beyond velocity {st.median(lev):+.1f} dB, brightness {st.median(br):+.1f} dB"
          f" (quartiles {np.round(np.quantile(br, [.25, .75]), 1)})")
pickle.dump(rows, open(SCR + '/soft.pkl', 'wb'))
