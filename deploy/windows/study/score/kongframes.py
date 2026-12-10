"""Kong's transcriber, keeping its frame-by-frame outputs (100 a second, 88
keys): the onset regression (how strongly a strike is heard starting near
each frame) and the frame activity, saved as NAME.kongframes.npz."""
import os, sys, time
import librosa, numpy as np, torch
from piano_transcription_inference import PianoTranscription, sample_rate
ckpt, out_dir = sys.argv[1], sys.argv[2]
torch.set_num_threads(max(1, os.cpu_count() - 1))
pt = PianoTranscription(device="cpu", checkpoint_path=ckpt)
for path in sys.argv[3:]:
    stem = os.path.splitext(os.path.basename(path))[0]
    out = os.path.join(out_dir, stem + ".kongframes.npz")
    if os.path.exists(out):
        continue
    t0 = time.time()
    audio, _ = librosa.load(path, sr=sample_rate, mono=True)
    res = pt.transcribe(audio, None)
    od = res["output_dict"]
    np.savez_compressed(out, onset=od["reg_onset_output"].astype(np.float32), frame=od["frame_output"].astype(np.float32),
                        velocity=od["velocity_output"].astype(np.float32))
    print(f"{stem}: {time.time()-t0:.0f} s", flush=True)
