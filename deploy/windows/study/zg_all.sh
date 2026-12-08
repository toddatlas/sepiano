#!/bin/bash
# Transcribe Zenph's 2007 Goldberg (Sony's official uploads, both versions)
# with all three transcribers, once the other runs are done (so they do not
# share the processor). Study folder only; nothing goes to the piano.
set -u
T="$USERPROFILE/sepiano/tools/amt-compare"
B="$USERPROFILE/sepiano/audio/_study"
REPO="$USERPROFILE/sepiano/progress/sepiano"
TK="$USERPROFILE/sepiano/tools/wav2se/venv/Scripts/python.exe"
count() { ls "$1" 2>/dev/null | grep -c "\.$2\.notes\.json$"; }
while [ "$(count "$B/goldberg" kong)" -lt 32 ] || [ "$(count "$B/rach" kong)" -lt 26 ]; do sleep 60; done
for v in stereo binaural; do
  A="$B/zenph-goldberg-2007/$v"
  files=("$A"/[0-9][0-9]\ -\ *.wav)
  for f in "${files[@]}"; do
    b=$(basename "$f"); stem="${b%.wav}"
    out="$A/$stem.transkun.notes.json"
    [ -f "$out" ] || "$TK" "$REPO/cmd/sepianod/transkun_notes.py" "$f" "$out" 2>&1 | grep -v -i warning | tail -1
  done
  echo "transkun $v done"
  cd "$T"
  ./venv/Scripts/python.exe scripts/run_hft.py "$T/hft/hFT-Transformer-master" "$A" "${files[@]}" 2>&1 | grep -v -i "warning\|wav2feature" | tail -2
  ./venv/Scripts/python.exe scripts/run_kong.py "$T/kong/note_F1=0.9677_pedal_F1=0.9186.pth" "$A" "${files[@]}" 2>&1 | grep -v -i "warning\|segment" | tail -2
done
echo done
