#!/bin/bash
# Transcribe the ripped Rachmaninoff CD with all three transcribers, into the
# study folder only (nothing is added to the piano).
set -u
T="$USERPROFILE/sepiano/tools/amt-compare"
C="$USERPROFILE/sepiano/audio/CDs/Zenph Sound Innovations - Rachmaninoff Plays Rachmaninoff_ Zenph Re-Performance"
S="$USERPROFILE/sepiano/audio/_study/rach"
mkdir -p "$S"
REPO="$USERPROFILE/sepiano/progress/sepiano"
TK="$USERPROFILE/sepiano/tools/wav2se/venv/Scripts/python.exe"
shopt -s nullglob
files=("$C"/[0-9][0-9]\ -\ *.wav "$C"/[0-9][0-9]\ -\ *.flac)
echo "${#files[@]} tracks"
for f in "${files[@]}"; do
  b=$(basename "$f"); stem="${b%.*}"
  out="$S/$stem.transkun.notes.json"
  [ -f "$out" ] && continue
  t0=$(date +%s)
  "$TK" "$REPO/cmd/sepianod/transkun_notes.py" "$f" "$out" 2>&1 | grep -v -i "warning" | tail -2
  echo "transkun $stem: $(( $(date +%s) - t0 )) s"
done
cd "$T"
./venv/Scripts/python.exe scripts/run_hft.py "$T/hft/hFT-Transformer-master" "$S" "${files[@]}" 2>&1 | grep -v -i "warning\|wav2feature"
./venv/Scripts/python.exe scripts/run_kong.py "$T/kong/note_F1=0.9677_pedal_F1=0.9186.pth" "$S" "${files[@]}" 2>&1 | grep -v -i "warning\|segment"
echo done
