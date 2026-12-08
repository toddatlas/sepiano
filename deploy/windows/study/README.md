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

## `listen-depth/`: the first listening test, in depth (2026-12-08)

docs/LISTEN.md, "In depth". From the Listen tab's result (`GET
/api/v1/listen/{id}`, saved as `ls1.json`), the 14 played pieces
(`/pieces/{id}/download`, unzipped, each dumped to `dump.json` by
`sedump/main.go.txt`) and the recording decoded to 22,050 Hz mono
float (`ffmpeg -i audio.m4a -ac 1 -ar 22050 -f f32le x.f32`). Run with
the `wav2se` venv's Python (NumPy), in this order:

| Script | What it does |
|---|---|
| `pairs.py SCRATCH PIECES` | matches each pair's notes (same key within 60 ms after the shift), joins the files' lengths and pedals; writes `pairs.pkl` |
| `loudness.py SCRATCH` | loud against soft, by register, within chords, key by key; writes `rows.pkl` |
| `timing.py SCRATCH` | onsets, chord spread, note lengths, the notes missing, the damper and soft pedal |
| `softpedal.py SCRATCH F32` | the same notes with the transcription's soft pedal down or up: level and tone (upper partials against the lower) |
| `sustain.py SCRATCH F32` | the sound's fall after pedal lifts, the quiet and loud moments, the envelopes |

The Go helpers (`sedump/*.go.txt`) are kept as text so the module does
not build them: copy one to a folder with a `go.mod` that has
`replace sepiano => <this repository>`.
