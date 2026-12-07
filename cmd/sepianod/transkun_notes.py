"""Transcribe a piano recording with Transkun and keep its notes as the
model gives them, before any MIDI (docs/AUDIO.md, "Straight to SE").

sepianod audio runs this with Transkun's own Python and turns the result
into SE files directly:

- times stay in seconds as Transkun found them, not on a MIDI grid;
- loudness is Transkun's weighted estimate over all 128 of its levels,
  with its fractions, not the single likeliest level that its MIDI writer
  keeps ("mse" in Transkun's code, against "hamming", the most likely);
- pedals are the intervals it found the damper and soft pedal down.

The note finding itself is Transkun's, unchanged.

usage: python transkun_notes.py AUDIO OUT.json [--device cpu|cuda]
"""

import argparse
import json
import os
import sys

import numpy as np
import torch
import moduleconf
import transkun
from transkun.transcribe import readAudio

FORMAT = "sepiano-transkun-notes"
VERSION = 1


def load_model(device):
    folder = os.path.join(os.path.dirname(transkun.__file__), "pretrained")
    conf_manager = moduleconf.parseFromFile(os.path.join(folder, "2.0.conf"))
    model_class = conf_manager["Model"].module.TransKun
    conf = conf_manager["Model"].config
    checkpoint = torch.load(os.path.join(folder, "2.0.pt"), map_location=device)
    model = model_class(conf=conf).to(device)
    state = checkpoint["best_state_dict"] if "best_state_dict" in checkpoint else checkpoint["state_dict"]
    model.load_state_dict(state, strict=False)
    model.eval()
    # Loudness: the weighted estimate (the mean over Transkun's 128 levels,
    # fractions kept) in place of the likeliest whole level.
    find = model.transcribeFrames

    def weighted(*args, **kwargs):
        kwargs["velocityCriteron"] = "mse"
        return find(*args, **kwargs)

    model.transcribeFrames = weighted
    return model


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("audio")
    ap.add_argument("out")
    ap.add_argument("--device", default="cpu")
    args = ap.parse_args()

    torch.set_grad_enabled(False)
    model = load_model(args.device)
    fs, audio = readAudio(args.audio)
    if fs != model.fs:
        import soxr
        audio = soxr.resample(audio, fs, model.fs)
    x = torch.from_numpy(np.ascontiguousarray(audio)).to(args.device)
    found = model.transcribe(x, stepInSecond=None, segmentSizeInSecond=None, discardSecondHalf=False)

    notes, damper, soft = [], [], []
    for n in found:
        start, end = float(n.start), float(n.end)
        if n.pitch > 0:
            notes.append([round(start, 6), round(end, 6), int(n.pitch), round(float(n.velocity), 4)])
        elif n.pitch == -64:
            damper.append([round(start, 6), round(end, 6)])
        elif n.pitch == -67:
            soft.append([round(start, 6), round(end, 6)])
    notes.sort(key=lambda n: (n[0], n[2]))
    damper.sort()
    soft.sort()
    result = {
        "format": FORMAT,
        "version": VERSION,
        "transcriber": "Transkun " + getattr(transkun, "__version__", "2.0"),
        "loudness": "weighted estimate on Transkun's 0-127 scale, fractions kept",
        "audio": os.path.basename(args.audio),
        "seconds": round(len(audio) / model.fs, 3),
        "notes": notes,  # start s, end s, key, loudness
        "damper": damper,  # start s, end s
        "soft": soft,
    }
    part = args.out + ".part"
    with open(part, "w", encoding="utf-8") as f:
        json.dump(result, f, separators=(",", ":"))
    os.replace(part, args.out)
    print(f"{len(notes)} notes, {len(damper)} damper and {len(soft)} soft pedal presses")


if __name__ == "__main__":
    sys.exit(main())
