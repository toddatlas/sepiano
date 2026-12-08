"""Transcribe recordings with Sony's hFT-Transformer (ISMIR 2023), writing
NAME.hft.notes.json in OUT_DIR in the converter's notes format. Loudness is
the weighted estimate over its velocity levels 1-127 (its level 0 means no
note), with fractions, as for Transkun ("mse"); the notes are the ones its
own evaluation keeps (the second stage, thresholds 0.5). For the loudness
study (docs/AUDIO.md); nothing is added to the piano.

usage: python run_hft.py HFT_REPO OUT_DIR AUDIO [AUDIO ...]
"""
import io
import json
import os
import pickle
import sys
import time

import numpy as np
import torch


class _OnlyTheModel(pickle.Unpickler):
    """Unpickles the checkpoint allowing only what it holds: Sony's model
    classes, PyTorch's standard layers and tensors (read with PyTorch's safe
    loader, onto the processor). Anything else is refused."""

    def find_class(self, module, name):
        if module == "torch.storage" and name == "_load_from_bytes":
            return lambda b: torch.load(io.BytesIO(b), map_location="cpu", weights_only=True)
        if (module.startswith("model.") or module.startswith("torch.nn.modules.")
                or (module, name) in {("torch._utils", "_rebuild_parameter"), ("torch._utils", "_rebuild_tensor_v2"),
                                      ("collections", "OrderedDict")}):
            return super().find_class(module, name)
        raise pickle.UnpicklingError(f"the checkpoint asks for {module}.{name}, which is not allowed")


def load_model(path):
    with open(path, "rb") as f:
        m = _OnlyTheModel(f).load()
    # Its parts remember the graphics card it was trained on: the processor.
    for part in m.modules():
        if hasattr(part, "device"):
            part.device = "cpu"
    m.eval()
    return m


def main():
    repo, out_dir = sys.argv[1], sys.argv[2]
    sys.path.insert(0, repo)
    from model import amt  # the model's classes, from Sony's repository
    os.makedirs(out_dir, exist_ok=True)
    torch.set_num_threads(max(1, os.cpu_count() - 1))
    with open(os.path.join(repo, "corpus", "config.json"), encoding="utf-8") as f:
        config = json.load(f)
    A = amt.AMT(config, None)
    A.model = load_model(os.path.join(repo, "checkpoint", "MAESTRO-V3", "model_016_003.pkl"))
    n_frame, mb, mf = config["input"]["num_frame"], config["input"]["margin_b"], config["input"]["margin_f"]
    for path in sys.argv[3:]:
        stem = os.path.splitext(os.path.basename(path))[0]
        out = os.path.join(out_dir, stem + ".hft.notes.json")
        if os.path.exists(out):
            print("already done:", stem, flush=True)
            continue
        t0 = time.time()
        feat = np.array(A.wav2feature(path), dtype=np.float32)
        nb = config["feature"]["n_bins"]
        pad_f = int(np.ceil(feat.shape[0] / n_frame) * n_frame) - feat.shape[0]
        x = torch.from_numpy(np.concatenate([np.full([mb, nb], config["input"]["min_value"] if "min_value" in config["input"] else np.log(config["feature"]["log_offset"]), np.float32),
                                             feat,
                                             np.full([pad_f + mf, nb], config["input"]["min_value"] if "min_value" in config["input"] else np.log(config["feature"]["log_offset"]), np.float32)]))
        T = feat.shape[0] + pad_f
        onset = np.zeros((T, 88), np.float32)
        offset = np.zeros((T, 88), np.float32)
        mpe = np.zeros((T, 88), np.float32)
        vel = np.zeros((T, 88), np.float32)
        levels = torch.arange(128, dtype=torch.float32)
        with torch.no_grad():
            for i in range(0, feat.shape[0], n_frame):
                spec = x[i:i + mb + n_frame + mf].T.unsqueeze(0)
                o = A.model(spec)
                on_b, off_b, mpe_b, vel_b = o[5], o[6], o[7], o[8]  # the second stage
                onset[i:i + n_frame] = on_b.squeeze(0).numpy()
                offset[i:i + n_frame] = off_b.squeeze(0).numpy()
                mpe[i:i + n_frame] = mpe_b.squeeze(0).numpy()
                logits = vel_b.squeeze(0)  # [frames, 88, 128]
                arg = logits.argmax(2)
                p = torch.softmax(logits[..., 1:], dim=2)  # levels 1-127
                exp = (p * levels[1:]).sum(2)
                # Level 0 (no note) as the likeliest: kept 0, so the note is
                # dropped as the model's own evaluation drops it.
                vel[i:i + n_frame] = torch.where(arg > 0, exp, torch.zeros_like(exp)).numpy()
        # mpe2note reads loudness with int(): scaled by 1000 to keep fractions.
        notes = A.mpe2note(a_onset=onset, a_offset=offset, a_mpe=mpe, a_velocity=vel * 1000,
                           thred_onset=0.5, thred_offset=0.5, thred_mpe=0.5, mode_velocity="ignore_zero", mode_offset="shorter")
        out_notes = sorted([[round(n["onset"], 6), round(n["offset"], 6), n["pitch"], round(n["velocity"] / 1000, 4)] for n in notes])
        doc = {"format": "sepiano-transkun-notes", "version": 1, "transcriber": "hFT-Transformer (Sony, ISMIR 2023), MAESTRO v3 checkpoint",
               "loudness": "weighted estimate over velocity levels 1-127, fractions kept", "audio": os.path.basename(path),
               "seconds": round(feat.shape[0] * config["feature"]["hop_sample"] / config["feature"]["sr"], 3),
               "notes": out_notes, "damper": [], "soft": []}
        with open(out + ".part", "w", encoding="utf-8") as f:
            json.dump(doc, f)
        os.replace(out + ".part", out)
        print(f"{stem}: {len(out_notes)} notes in {time.time()-t0:.0f} s", flush=True)


main()
