"""Ringing: does the transcription's damper let the sound ring more?
Same moments of the music, original against transcription."""
import base64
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
HOP, W = 441, 2048  # 20 ms
win = np.hanning(W)
fr = np.fft.rfftfreq(W, 1 / SR)
band = (fr > 60) & (fr < 5000)


def env(t0, t1):
    i0, i1 = int(t0 * SR), int(t1 * SR)
    seg = x[i0:i1 + W]
    n = (len(seg) - W) // HOP
    fr_ = np.lib.stride_tricks.sliding_window_view(seg, W)[::HOP][:n]
    s = (np.abs(np.fft.rfft(fr_ * win, axis=1)) ** 2)[:, band].sum(1)
    return 10 * np.log10(s + 1e-12)


print('pedal lifts in the original (from down to up): the sound\'s fall from just before to 0.3 s after, dB')
for p in pairs:
    ta, tb = tracks[p['a']], tracks[p['b']]
    dur = min(ta['end_s'] - ta['start_s'], tb['end_s'] - tb['start_s'] - p['sh'])
    ea = env(ta['audio_start_s'], ta['audio_start_s'] + dur)
    eb = env(tb['audio_start_s'] + p['sh'], tb['audio_start_s'] + p['sh'] + dur)
    n = min(len(ea), len(eb))
    ea, eb = ea[:n], eb[:n]
    lpa = np.array(p['lpa'])
    lifts = [i * 0.01 for i in range(1, len(lpa)) if lpa[i - 1] >= 128 > lpa[i]]
    onsets = sorted(m['on'] for m in p['na'])
    fa, fb = [], []
    for t in lifts:
        # keep lifts with no new note from 0.05 s before to 0.35 s after (a clean decay)
        if any(t - 0.05 < o < t + 0.35 for o in onsets):
            continue
        i0, i1 = int((t - 0.06) / 0.02), int((t + 0.3) / 0.02)
        if i1 + 2 >= n or i0 < 0:
            continue
        fa.append(ea[i0] - ea[i1])
        fb.append(eb[i0] - eb[i1])
    # the whole piece: level in the quiet moments (lowest 20% of each 2 s) and the loud ones
    q_a, q_b, l_a, l_b = [], [], [], []
    for s0 in range(0, n - 100, 100):
        a, b = ea[s0:s0 + 100], eb[s0:s0 + 100]
        q_a.append(np.quantile(a, .2))
        q_b.append(np.quantile(b, .2))
        l_a.append(np.quantile(a, .9))
        l_b.append(np.quantile(b, .9))
    dq = np.median(np.array(q_b) - np.array(q_a))
    dl = np.median(np.array(l_b) - np.array(l_a))
    cc = np.corrcoef(ea, eb)[0, 1]
    print(f"  {p['title'][:26]:26} clean lifts {len(fa):3}: fall orig {np.median(fa) if fa else 0:4.1f} dB trans {np.median(fb) if fb else 0:4.1f} dB |"
          f" whole piece: loud moments trans-orig {dl:+4.1f} dB, quiet moments {dq:+4.1f} dB; envelopes alike r {cc:.2f}")
