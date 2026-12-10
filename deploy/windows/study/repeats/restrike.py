"""A re-strike detector, tried against Zenph's files: inside each note the
transcriber reports, a fresh attack at the same key's partials (where no
other note sharing them starts) is a second strike it missed.

Scores each setting on the Rachmaninoff CD's 26 tracks (and the Goldberg's
32, which have almost no fast repeats: what it adds there is mostly
wrong)."""
import json
import math
import os
import pickle
import subprocess
import sys

import numpy as np

SCR = sys.argv[1]
CDS = {'rach': r'C:\Users\todd\sepiano\audio\CDs\Zenph Sound Innovations - Rachmaninoff Plays Rachmaninoff_ Zenph Re-Performance',
       'goldberg': r'C:\Users\todd\sepiano\audio\CDs\Johann Sebastian Bach; Glenn Gould - Johann Sebastian Bach_ Goldberg Variationen'}
data = pickle.load(open(SCR + '/repeats.pkl', 'rb'))
SR, N, HOP = 22050, 1024, 128
FR = HOP / SR
win = np.hanning(N).astype(np.float32)
freqs = np.fft.rfftfreq(N, 1 / SR)


def key_masks():
    m = np.zeros((len(freqs), 88), np.float32)
    for k in range(88):
        f0 = 440 * 2 ** ((k + 21 - 69) / 12)
        for h in range(1, 7):
            f = h * f0 * math.sqrt(1 + 0.0004 * h * h)
            if f > SR / 2 - 200:
                break
            lo, hi = np.searchsorted(freqs, [f * 0.985, f * 1.015])
            lo, hi = min(lo, len(freqs) - 1), max(hi, lo + 1)
            m[lo:hi, k] = 1
    return m


MASK = key_masks()


def decode(path):
    raw = subprocess.run(['ffmpeg', '-nostdin', '-v', 'error', '-i', path, '-ac', '1', '-ar', str(SR), '-f', 'f32le', '-'], capture_output=True).stdout
    return np.frombuffer(raw, np.float32)


def key_energy(x):
    n = 1 + (len(x) - N) // HOP
    out = np.empty((n, 88), np.float32)
    step = 4096
    for s in range(0, n, step):
        idx = np.arange(s, min(n, s + step))[:, None] * HOP + np.arange(N)[None, :]
        fr = x[idx] * win
        p = np.abs(np.fft.rfft(fr, axis=1)) ** 2
        out[s:s + len(idx)] = p @ MASK
    return 10 * np.log10(out + 1e-12)


def kin(a, b):
    d = abs(a - b)
    return d in (0, 12, 19, 24, 28, 31, 36)


def candidates(E, notes, rise_db, gap=0.06, lead=0.07):
    """Second strikes inside the transcriber's notes: (key, time, rise)."""
    starts = {}
    for n in notes:
        starts.setdefault(int(n[2]), []).append(n[0])
    allstarts = sorted((n[0], int(n[2])) for n in notes)
    st_times = np.array([s for s, _ in allstarts])
    out = []
    for on, off, key, loud in notes:
        k = int(key) - 21
        if not 0 <= k < 88 or off - on < lead + 0.03:
            continue
        f0, f1 = int((on + lead) / FR), int(off / FR)
        if f1 >= len(E) - 2:
            f1 = len(E) - 3
        last = -1e9
        for f in range(max(f0, 3), f1):
            r = E[f, k] - E[f - 3:f, k].max()
            if r < rise_db or not (E[f, k] - E[f - 2, k] >= E[f + 1, k] - E[f - 1, k]):
                continue
            t = f * FR + N / SR / 2
            if t - last < gap:
                continue
            # Not another note sharing the key's partials starting about then.
            i0, i1 = np.searchsorted(st_times, [t - 0.04, t + 0.04])
            if any(kin(kk, int(key)) and abs(s - on) > 1e-6 for s, kk in allstarts[i0:i1]):
                continue
            out.append((int(key), t, r))
            last = t
    return out


def score(tracks, settings):
    res = {s: [0, 0, 0, 0] for s in settings}  # added, right, missed-repeats-recovered, missed-repeats
    for t in tracks:
        cd = CDS[t['set']]
        path = os.path.join(cd, os.path.splitext(t['audio'])[0] + '.wav')
        if not os.path.exists(path):
            path = os.path.join(cd, os.path.splitext(t['audio'])[0] + '.flac')
        E = key_energy(decode(path))
        z = t['zen']
        sh = t['shift']
        # Zenph's notes the transcriber missed, and all of Zenph's by key.
        byk = {}
        for n in t['notes']:
            byk.setdefault(int(n[2]), []).append(n[0] - sh)
        zk = {}
        missed = []
        for k, on, off, v in z:
            zk.setdefault(int(k), []).append(on)
            ts = byk.get(int(k), [])
            if not any(abs(x - on) <= 0.05 for x in ts):
                missed.append((int(k), on))
        for s in settings:
            cs = candidates(E, t['notes'], s)
            right = 0
            got = set()
            for k, tm, r in cs:
                tz = tm - sh
                hit = [i for i, (mk, mo) in enumerate(missed) if mk == k and abs(mo - tz) <= 0.04]
                if hit:
                    right += 1
                    got.add(hit[0])
            res[s][0] += len(cs)
            res[s][1] += right
            res[s][2] += len(got)
            res[s][3] += len(missed)
    return res


settings = [3, 4, 5, 6, 8, 10]
for name in ('rach', 'goldberg'):
    r = score(data[name], settings)
    print(name)
    for s in settings:
        a, right, got, miss = r[s]
        print(f'  rise >= {s:2} dB: added {a:5}, right {right:5} ({right / max(1, a):.0%}), Zenph notes missed by Transkun recovered {got}/{miss} ({got / max(1, miss):.0%})')
