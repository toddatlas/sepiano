"""Transcribe recordings with Kong et al.'s high-resolution piano
transcription (ByteDance, 2021), writing NAME.kong.notes.json in OUT_DIR in
the converter's notes format (start, end, key, loudness on the 0-127 scale
with fractions). For the loudness study (docs/AUDIO.md); nothing is added to
the piano.

usage: python run_kong.py CHECKPOINT OUT_DIR AUDIO [AUDIO ...]
"""
import json
import os
import sys
import time

import librosa
import numpy as np
import torch
from piano_transcription_inference import PianoTranscription, sample_rate
from piano_transcription_inference.utilities import RegressionPostProcessor


def keep_fractions(self, est):
    # The package rounds loudness down to a whole level; keep it whole.
    return [{"onset_time": float(e[0]), "offset_time": float(e[1]), "midi_note": int(e[2]),
             "velocity": float(e[3] * self.velocity_scale)} for e in est]


RegressionPostProcessor.detected_notes_to_events = keep_fractions


def main():
    ckpt, out_dir = sys.argv[1], sys.argv[2]
    os.makedirs(out_dir, exist_ok=True)
    torch.set_num_threads(max(1, os.cpu_count() - 1))
    pt = PianoTranscription(device="cpu", checkpoint_path=ckpt)
    for path in sys.argv[3:]:
        stem = os.path.splitext(os.path.basename(path))[0]
        out = os.path.join(out_dir, stem + ".kong.notes.json")
        if os.path.exists(out):
            print("already done:", stem, flush=True)
            continue
        t0 = time.time()
        audio, _ = librosa.load(path, sr=sample_rate, mono=True)
        res = pt.transcribe(audio, None)
        notes = [[round(e["onset_time"], 6), round(e["offset_time"], 6), e["midi_note"], round(e["velocity"], 4)]
                 for e in res["est_note_events"]]
        notes.sort()
        damper = [[round(float(p["onset_time"]), 6), round(float(p["offset_time"]), 6)] for p in res["est_pedal_events"]]
        doc = {"format": "sepiano-transkun-notes", "version": 1, "transcriber": "Kong et al. high-resolution (piano_transcription_inference 0.0.6)",
               "loudness": "regressed velocity on the 0-127 scale, fractions kept", "audio": os.path.basename(path),
               "seconds": round(len(audio) / sample_rate, 3), "notes": notes, "damper": damper, "soft": []}
        with open(out + ".part", "w", encoding="utf-8") as f:
            json.dump(doc, f)
        os.replace(out + ".part", out)
        print(f"{stem}: {len(notes)} notes in {time.time()-t0:.0f} s", flush=True)


main()
