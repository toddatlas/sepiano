# The loudness study's scripts (2026-12-07/08)

docs/AUDIO.md, "Better loudness from audio: three transcribers" and
"Listening tests". On the owner's PC they run from
`%USERPROFILE%\sepiano\tools\amt-compare\scripts`, with that folder's
Python (PyTorch for the processor, `piano_transcription_inference`,
librosa); the models are not kept here:

- Kong et al.'s checkpoint: Zenodo record 4034264, in `amt-compare\kong\`;
- Sony's hFT-Transformer: github.com/sony/hFT-Transformer (code, and the
  `ismir2023` release's checkpoint), in `amt-compare\hft\`.

| Script | What it does |
|---|---|
| `run_kong.py` | transcribes recordings with Kong's model into the converter's `.notes.json` format |
| `run_hft.py` | the same with Sony's hFT-Transformer (loaded through a restricted unpickler) |
| `ensemble.py` | several transcribers against a reference, note by note, alone and averaged |
| `listen_compare.py` | two recordings of the piano (iPhone) compared: line-up, loudness, tone, notes |
| `rach_all.sh`, `zg_all.sh`, `zg_compare.sh` | the batch runs for the Rachmaninoff CD and Zenph's 2007 Goldberg |

Nothing here adds anything to the piano. `sepianod compare -pairs` does
the comparing against SE files.
