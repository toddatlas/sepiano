#!/bin/bash
# When Zenph's 2007 Goldberg is transcribed by all three (both versions),
# compare each with Zenph's files and try the averages; results in
# zg-results.txt in the study folder. Nothing touches the piano.
set -u
S="$USERPROFILE/sepiano/audio/_study"
CMP="$1"
PY="$USERPROFILE/sepiano/tools/wav2se/venv/Scripts/python.exe"
ENS="$USERPROFILE/sepiano/tools/amt-compare/scripts/ensemble.py"
count() { ls "$S/zenph-goldberg-2007/$1" 2>/dev/null | grep -c "\.$2\.notes\.json$"; }
while [ "$(count binaural kong)" -lt 32 ]; do sleep 120; done
out="$S/zg-results.txt"
: > "$out"
for v in stereo binaural; do
  for m in transkun hft kong; do
    echo "== $v $m" >> "$out"
    "$CMP" compare -pairs "$(cygpath -w "$S/zg$v-$m.pairs")" -notes "$(cygpath -w "$S/zg$v-$m.notes.csv")" 2>&1 | grep -A12 "^All" >> "$out"
  done
  echo "== $v averages" >> "$out"
  "$PY" -I "$ENS" "transkun=$(cygpath -w "$S/zg$v-transkun.notes.csv")" "hft=$(cygpath -w "$S/zg$v-hft.notes.csv")" "kong=$(cygpath -w "$S/zg$v-kong.notes.csv")" >> "$out" 2>&1
done
echo done >> "$out"
cat "$out"
