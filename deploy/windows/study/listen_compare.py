"""Compare two recordings of the piano playing the same piece: an original
(say Zenph's file) and its conversion (say our transcription of a CD),
each recorded from the same spot with an iPhone (docs/AUDIO.md, "Listening
tests").

What it reports:
- how the two line up (the offset between the recordings, and any drift);
- loudness over time (100 ms windows): how alike the two curves are, the
  overall level difference, and each one's dynamic range;
- tone: the level in each octave band, the conversion against the
  original once the overall level is taken out;
- note by note (unless --no-notes): both recordings transcribed by
  Transkun and compared as the converter's notes are (sepianod compare):
  notes found, timing, loudness agreement, the damper pedal;
- a chart of the two loudness curves (loudness.png).

usage: python listen_compare.py ORIGINAL CONVERTED [-o OUTDIR] [--no-notes]
       (any audio FFmpeg reads: .m4a from Voice Memos, .mov, .wav, .flac)
"""
import argparse
import json
import os
import subprocess
import sys

import librosa
import numpy as np
import scipy.signal
import soundfile

HOME = os.environ.get("USERPROFILE", os.path.expanduser("~"))
TRANSKUN_PY = os.path.join(HOME, "sepiano", "tools", "wav2se", "venv", "Scripts", "python.exe")
NOTES_SCRIPT = os.path.join(HOME, "sepiano", "progress", "sepiano", "cmd", "sepianod", "transkun_notes.py")
COMPARE = os.path.join(HOME, "sepiano", "tools", "amt-compare", "sepianod-compare.exe")

SR = 22050
HOP = 256


def decode(path, sr):
    out = subprocess.run(["ffmpeg", "-nostdin", "-v", "error", "-i", path, "-ac", "1", "-ar", str(sr), "-f", "f32le", "-"],
                         stdin=subprocess.DEVNULL, capture_output=True, check=True).stdout
    return np.frombuffer(out, np.float32).copy()


def envelope(y):
    e = librosa.onset.onset_strength(y=y, sr=SR, hop_length=HOP)
    return (e - e.mean()) / (e.std() + 1e-9)


def lag_of(a, b):
    """Frames by which b runs after a (b[i + lag] ~ a[i])."""
    c = scipy.signal.correlate(b, a, mode="full", method="fft")
    k = int(np.argmax(c))
    return k - (len(a) - 1), float(c[k] / (np.sqrt((a * a).sum() * (b * b).sum()) + 1e-9))


def rms_db(y, sr, win=0.1, hop=0.05):
    w, h = int(win * sr), int(hop * sr)
    n = max(0, 1 + (len(y) - w) // h)
    frames = np.lib.stride_tricks.sliding_window_view(y, w)[::h][:n]
    return 10 * np.log10((frames ** 2).mean(axis=1) + 1e-12)


def bands_db(y, sr, keep):
    """Mean level in each octave band (63 Hz to 8 kHz), over the frames kept."""
    S = np.abs(librosa.stft(y, n_fft=4096, hop_length=int(0.05 * sr))) ** 2
    f = librosa.fft_frequencies(sr=sr, n_fft=4096)
    n = min(S.shape[1], len(keep))
    S, k = S[:, :n], keep[:n]
    out = {}
    for c in (63, 125, 250, 500, 1000, 2000, 4000, 8000):
        sel = (f >= c / np.sqrt(2)) & (f < c * np.sqrt(2))
        out[c] = 10 * np.log10(S[sel][:, k].sum(axis=0).mean() + 1e-12)
    return out


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("original")
    ap.add_argument("converted")
    ap.add_argument("-o", "--out", default=None, help="folder for the report, chart and transcriptions (default: beside the converted recording)")
    ap.add_argument("--no-notes", action="store_true", help="skip the note-by-note comparison (no transcribing)")
    a = ap.parse_args()
    out = a.out or os.path.join(os.path.dirname(os.path.abspath(a.converted)), "comparison")
    os.makedirs(out, exist_ok=True)
    lines = []

    def say(s=""):
        print(s, flush=True)
        lines.append(s)

    A, B = decode(a.original, SR), decode(a.converted, SR)
    say(f"original:  {a.original} ({len(A)/SR:.1f} s)")
    say(f"converted: {a.converted} ({len(B)/SR:.1f} s)")

    # Line them up by their attacks; then check for drift: the first and
    # last thirds lined up on their own.
    ea, eb = envelope(A), envelope(B)
    lag, strength = lag_of(ea, eb)
    shift = lag * HOP / SR
    third = len(ea) // 3

    def local_lag(s, e, win=200):
        seg = ea[s:e]
        lo, hi = max(0, s + lag - win), min(len(eb), e + lag + win)
        if hi - lo <= len(seg):
            return None
        c = scipy.signal.correlate(eb[lo:hi], seg, mode="valid")
        return lo + int(np.argmax(c)) - s

    # Stretches of the original that the converted recording covers.
    first = max(0, -lag) + 250
    last = min(len(ea), len(eb) - lag) - 250
    l1 = local_lag(first, first + third // 2) if last - first > third else None
    l2 = local_lag(last - third // 2, last) if last - first > third else None
    drift_ms = 1000 * (l2 - l1) * HOP / SR if l1 is not None and l2 is not None else None
    say(f"lined up: the converted recording runs {shift:+.2f} s after the original (match strength {strength:.2f})"
        + (f"; drift between halves {drift_ms:+.0f} ms" if drift_ms is not None else ""))
    if drift_ms is not None and abs(drift_ms) > 50:
        say("  WARNING: the two play at different speeds; the loudness is compared on one offset, so it blurs where they drift apart")
    if strength < 0.3:
        say("  WARNING: the two recordings do not line up well: are they the same piece, recorded the same way?")

    # Common stretch, on the original's clock.
    off = int(round(shift * SR))
    if off >= 0:
        a0, b0 = A, B[off:]
    else:
        a0, b0 = A[-off:], B
    n = min(len(a0), len(b0))
    a0, b0 = a0[:n], b0[:n]

    la, lb = rms_db(a0, SR), rms_db(b0, SR)
    m = min(len(la), len(lb))
    la, lb = la[:m], lb[:m]
    floor = max(la.max(), lb.max()) - 45
    keep = (la > floor) | (lb > floor)
    # The music: from the first to the last window above the floor.
    idx = np.where(keep)[0]
    if len(idx) == 0:
        say("no music found above the noise")
        return 1
    span = slice(idx[0], idx[-1] + 1)
    ka, kb = la[span], lb[span]
    k = keep[span]
    corr = float(np.corrcoef(ka[k], kb[k])[0, 1])
    diff = kb[k] - ka[k]
    say()
    say(f"loudness over time ({k.sum()*0.05:.0f} s of music, 100 ms windows):")
    say(f"  the curves agree: correlation {corr:.3f}")
    say(f"  level: the converted is {np.median(diff):+.1f} dB against the original (median; half the time within {np.percentile(np.abs(diff - np.median(diff)), 50):.1f} dB of that)")
    for name, x in (("original", ka[k]), ("converted", kb[k])):
        p5, p50, p95 = np.percentile(x, [5, 50, 95])
        say(f"  {name:9s}: dynamic range {p95 - p5:.1f} dB (soft 5% {p5 - p50:+.1f}, loud 5% {p95 - p50:+.1f} dB around its middle)")
    # Where they differ most, in 5-second stretches.
    sec = 5
    per = int(sec / 0.05)
    worst = []
    for s in range(0, len(diff) - per, per // 2):
        d = diff[s:s + per]
        worst.append((abs(np.median(d) - np.median(diff)), s))
    worst.sort(reverse=True)
    t0 = idx[0] * 0.05
    say("  the stretches that differ most (relative to the overall level difference):")
    for v, s in worst[:3]:
        say(f"    {t0 + s*0.05:6.1f}-{t0 + (s+per)*0.05:6.1f} s into the original: {v:+.1f} dB")

    ba = bands_db(a0, SR, keep)
    bb = bands_db(b0, SR, keep)
    lev = np.median(diff)
    say()
    say("tone, level in each octave band (converted against original, overall level taken out):")
    say("  " + "  ".join(f"{c if c < 1000 else str(c//1000)+'k':>4} Hz" for c in ba))
    say("  " + "  ".join(f"{bb[c]-ba[c]-lev:+6.1f} " for c in ba))

    # The chart.
    try:
        import matplotlib
        matplotlib.use("Agg")
        import matplotlib.pyplot as plt
        t = t0 + np.arange(len(ka)) * 0.05
        fig, ax = plt.subplots(2, 1, figsize=(12, 6), sharex=True, gridspec_kw={"height_ratios": [3, 1]})
        # Smoothed over half a second, so passages show rather than notes.
        def smooth(x):
            return 10 * np.log10(np.convolve(10 ** (x / 10), np.ones(10) / 10, mode="same") + 1e-12)
        ax[0].plot(t, smooth(ka), lw=1.0, color="#1f5fbf", label="original")
        ax[0].plot(t, smooth(kb - lev), lw=1.0, color="#e07b00", label=f"converted ({-lev:+.1f} dB to match)")
        ax[0].set_ylabel("loudness, dB")
        ax[0].set_ylim(floor - 5, max(ka.max(), (kb - lev).max()) + 3)
        ax[0].legend(loc="lower right")
        dd = kb - lev - ka
        ax[1].plot(t, np.convolve(np.where(k, dd, 0), np.ones(20) / 20, mode="same"), lw=0.8, color="#555555")
        ax[1].axhline(0, color="black", lw=0.5)
        ax[1].set_ylabel("difference, dB")
        ax[1].set_xlabel("seconds into the original")
        fig.tight_layout()
        fig.savefig(os.path.join(out, "loudness.png"), dpi=110)
        say()
        say(f"chart: {os.path.join(out, 'loudness.png')}")
    except Exception as e:
        say(f"(no chart: {e})")

    if not a.no_notes:
        say()
        say("note by note (both recordings transcribed by Transkun):")
        paths = []
        for name, y in (("original", a0), ("converted", b0)):
            full = decode(a.original if name == "original" else a.converted, 44100)
            o = int(round(shift * 44100))
            if name == "original":
                full = full[-o:] if o < 0 else full
            else:
                full = full[o:] if o >= 0 else full
            wav = os.path.join(out, f"{name}.wav")
            soundfile.write(wav, full, 44100)
            notes = os.path.join(out, f"{name}.notes.json")
            if not os.path.exists(notes):
                subprocess.run([TRANSKUN_PY, NOTES_SCRIPT, wav, notes], check=True, stdin=subprocess.DEVNULL,
                               stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            paths.append(notes)
        pairs = os.path.join(out, "pair.txt")
        with open(pairs, "w", encoding="utf-8") as f:
            f.write(f"1\t{paths[0]}\t{paths[1]}\n")
        r = subprocess.run([COMPARE, "compare", "-pairs", pairs], capture_output=True, text=True, stdin=subprocess.DEVNULL)
        on = False
        for line in r.stdout.splitlines():
            if line.startswith("All "):
                on = True
            if line.startswith("Loudness (SE velocity"):
                on = False
            if on:
                say("  " + line.strip())
    with open(os.path.join(out, "report.txt"), "w", encoding="utf-8") as f:
        f.write("\n".join(lines) + "\n")
    return 0


sys.exit(main())
