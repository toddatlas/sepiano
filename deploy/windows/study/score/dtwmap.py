"""Score to performance by dynamic time warping on onset piano rolls."""
import numpy as np, librosa
HOPS = 0.05
def roll(notes, t0, t1):
    n = int((t1 - t0) / HOPS) + 2
    r = np.zeros((12 * 2, n), np.float32)  # pitch class, and pitch class weighted by register for some octave sense
    for p, s, e, v in notes:
        f = int((s - t0) / HOPS)
        for d in range(4):  # an onset, decaying over 0.2 s
            if 0 <= f + d < n:
                r[p % 12, f + d] += 1.0 / (1 + d)
                r[12 + p % 12, f + d] += (p / 108) / (1 + d)
    r += 1e-3
    return r / np.linalg.norm(r, axis=0, keepdims=True)
def dtw_map(score, perf):
    s0, s1 = score[0][1], max(n[2] for n in score)
    p0, p1 = perf[0][1], max(n[2] for n in perf)
    A, B = roll(score, s0, s1), roll(perf, p0, p1)
    C = 1 - A.T @ B
    D, wp = librosa.sequence.dtw(C=C, step_sizes_sigma=np.array([[1, 1], [1, 0], [0, 1], [2, 1], [1, 2]]), weights_add=np.array([0, 0.3, 0.3, 0, 0]))
    wp = wp[::-1]
    xs = s0 + wp[:, 0] * HOPS; ys = p0 + wp[:, 1] * HOPS
    ux, idx = np.unique(xs, return_index=True)
    uy = np.array([ys[xs == x].mean() for x in ux])
    uy = np.maximum.accumulate(uy)
    return lambda x: float(np.interp(x, ux, uy))
