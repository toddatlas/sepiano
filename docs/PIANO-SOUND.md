# Hearing edits away from the piano: a piano sound in the browser

The owner (2026-12-12, travelling): "is there a lightweight synth that can
emulate the sound of the piano ... that would playback the SE file ... this
would allow remote editing away from the piano having to spool up
mechanically each time we try to identify the notes that are problems";
"the playback simulator/synth is pretty important". It should be of
reasonable quality, lightweight, and could run in the browser on the
laptop or phone rather than on the Pi.

Researched the same day (web pages only; nothing downloaded). Not built
yet: the samples need the owner's OK to download.

## The recommendation

**A small player of our own in the editor (plain JavaScript, Web Audio),
playing VCSL's "Grand Piano, Steinway B" samples (CC0, public domain).**

- **No conversion to MIDI.** The editor already holds every note (key,
  start, end, SE velocity) and the damper, soft and sostenuto curves; the
  player schedules them directly. Corrections, fits and voicing that the
  Pi applies at playback are not in the editor's notes, so the browser
  plays the notes as drawn (the editor's own preview on the piano does
  apply them).
- **The pedals as the piano has them.** None of the ready-made players
  handles a continuous damper: FluidSynth and SpessaSynth treat sustain
  as on or off at 64; @tonejs/piano's pedal is on or off; smplr only
  picks sample regions by it. Our own player decides each note's end from
  its key-up and the damper's depth at that moment (half pedal: a slower
  fade), holds the notes caught by the sostenuto, and plays una corda as
  a little less loudness and a softer tone (a low-pass filter).
- **Loudness** follows the editor's own scale (`loud()`, the log of the
  SE velocity), chosen between VCSL's four loudness layers and scaled
  within them; VCSL's layers are normalised, so the curve is ours.
- **No AudioWorklet** (plain buffer sources), so it also works from the
  Pi's plain-HTTP address, not only from the laptop's `localhost`.

## The samples

VCSL (Versilian Community Sample Library, github.com/sgossner/VCSL):
"This collection is under a Creative Commons 0 license" (checked
2026-12-12). A copy converted to m4a and ogg, with a `files.json` per
folder, is served at
`https://smpldsnds.github.io/sgossner-vcsl/Chordophones/Zithers/Grand%20Piano%2C%20Steinway%20B/`
(the mapping in `Grand Piano, Steinway B.sfz` beside the folders):

| Folder | What | Files | Size (m4a) |
|---|---|--:|--:|
| `NoSus/` | each note, pedal up; 4 loudness layers (`vl1`–`vl4`), every other key | 126 | 31.5 MB |
| `Rel/` | the key-release noises | 99 | 1.7 MB |
| `Sus/` | each note with the pedal down (string resonance); optional | 126 | 44.9 MB |

The sizes are from the repository's file list (not downloaded). m4a,
not ogg: iPhone Safari decodes ogg only from iOS 18.4.

- **Kept out of this public repository anyway** (as the other content
  is): fetched once by a script, with checksums, into the data folder
  (the Pi's `/var/lib/sepiano/sounds/`, the laptop's practice copy), and
  served by `sepianod` at `/sounds/`.
- **A Steinway B, not this piano's D**, sampled every other key (most
  notes shifted by up to a semitone). It is for hearing which notes,
  when, and how loud relative to each other, not the piano's own voice.

Alternatives weighed:
- smplr with "SplendidGrandPiano" (quick to start, 4 layers, 22.7 MB;
  its public-domain status is second-hand);
- @tonejs/piano with Salamander (a Yamaha C5, up to 16 layers, CC BY with
  a credit, on/off pedal, needs Tone.js);
- SoundFont players (SpessaSynth, js-synthesizer: heavier, General MIDI
  quality pianos, need HTTPS for their audio threads);
- physical models (none usable in a browser).

The smallest fallback is Salamander's one-layer set used by Tone.js
(30 mp3, 1.9 MB, CC BY 3.0).

## Phones

- Decoded audio takes about 0.38 MB a second (stereo, 48 kHz). All of
  `NoSus` decoded would be several hundred MB, more than iPhone Safari
  allows a page. So the player decodes one file at a time, mixes to mono,
  cuts each sample at about 10 s with a fade, and loads only the keys and
  layers the piece uses: an estimated 150–200 MB at most, less for most
  pieces.
- Sound starts only from a tap; the phone's silent switch mutes web audio
  unless the page asks for playback audio (`navigator.audioSession`,
  newer Safari).
- Offline: on the laptop (`localhost`) the browser's Cache API keeps the
  samples; over the Pi's plain HTTP, IndexedDB does. Safari clears stored
  files after 7 days without a visit.

## As built (2026-12-12 to 12-15)

The owner approved the download ("Yes, download them"): `NoSus` (126
files) and `Rel` (99 files), 34 MB, fetched in 89 s into the practice
copy's `simdata/data/sounds/steinway-b/` with no failures. The notes are
every other key from A♯0 to G♯7 (MIDI 22 to 104, middle C = C4) at three
loudnesses (`vl2`, `vl3`, `vl4`; no `vl1`); the releases cover A♯0 to D6.
Each layer is recorded at the same peak (about −3 dB), so the player sets
the loudness; the releases are quiet (about −45 dB).

- **Service** (`api/sounds.go`): `GET /api/v1/sounds` lists the sets in
  the data folder's `sounds/` (none until fetched); `GET
  /sounds/{set}/{NoSus|Rel}/{file}` serves the audio only, read-only,
  kept by browsers for a year. Backups leave `sounds/` out (fetched
  again). `TestSounds`.
- **Player** (`web/pianosound.js`): Web Audio buffer sources scheduled
  1.5 s ahead; each note from the nearest sampled key (pitch-shifted) and
  the layer for its loudness; its end from the key-up and then the
  damper's depth (below 96 damped at once, 96 to 160 a slow fade, 160 and
  up ringing on; F6 and up undamped); the sostenuto holding the keys down
  as it goes down; the soft pedal a little softer and duller; the
  dampers' sound at each damping; the same key struck again cutting the
  earlier sound; bass to the left, treble to the right; a small room
  echo; a limiter. Samples are made mono and cut at 14 s (8 s on a
  phone), loaded four at a time (one on a phone).
- **Editor**: "Play on piano" (was "Play from cursor"), **"Hear here"**
  (shown when the server has the samples; plays from the cursor or the
  marked range, the playhead following), Stop for either, Space as last
  chosen, H to hear here. Leaving the editor stops the sound.

**First checked by measurement** (the sound cannot be heard here; the
browser's output was recorded in 43 ms windows):
- a note's key-up: −38.5 dB before, −65.6 dB just after (damped); held by
  the pedal: −46.8 dB after key-up, −55.2 dB later, −72.8 dB once the
  pedal lifts;
- louder for louder; but to make medium notes audible the range was
  squeezed to 26 dB (21 dB per tenfold). The owner corrects loudness in
  the editor, so that was wrong: the next section replaces it with this
  piano's measured range.

## Calibrated against this piano (2026-12-15)

The owner: the 26 dB range "is not enough, since one of the corrections
I'm trying to make is around volume - can we have the simulator perform
this accurately"; and "the two main things I'm going to be working on
inside the editor is volume corrections as well as pedal corrections".
So both are now measured against this piano, not chosen.

**The answer key**: Zenph's Rachmaninoff CD was recorded on this piano,
and the owner has Zenph's SE files for the same performances, every
note's velocity and every pedal movement. The listening analysis
(`sepianod listen-check`, package `listen`) lines a recording up with its
SE file and measures each note's level at its key, the release after
key-up, the dampers' landing after a pedal lift and the loudness over
time. The player renders a piece silently (`render()`, an
OfflineAudioContext, a stretch at a time) and its rendering goes through
the same analysis, note by note against the CD. Five of the CD's pieces
(the C-sharp minor Prelude, Liebesleid, the Étude-tableau Op. 33 No. 2,
the Moment musical Op. 16 No. 2, Daisies; about 8,400 notes heard in
both). For a ceiling, the CD's own second recording of the same
performances went through the same comparison. Scripts:
`deploy/windows/study/synth/`.

**This piano's loudness**: on the CD it plays 28.4 dB louder for each
tenfold step of SE velocity over all the notes heard (11 pieces, 20,922
notes), 31.1 dB for notes struck alone (770, each within 1.3 dB of the
line): about 35 dB from velocity 400 to 24, nearly a straight line. The
first player (26 dB) had squeezed exactly what the owner corrects.

Three rounds of render, measure and correct:

| | First (31.1 dB, no key balance, dampers 0.07 s) | Calibrated | The CD's 2nd recording |
|---|---|---|---|
| dB per tenfold velocity (CD 28.4) | 30.6 | **28.8** | 28.6 |
| note by note, notes clearly heard in both | 0.77 | **0.82** | 0.75 |
| spread of the level difference | 4.6 dB | **4.1 dB** | 4.8 dB |
| registers (player minus CD) | bass −1.4 to −2.5, treble +1.6 to +5.3 dB | **−1.3 to +0.6 dB** (top octave +3.5, 53 notes) | −0.7 to +1.3 dB (top −4.8) |
| a note's fall of 12 dB after key-up, dampers down (CD 231 ms) | 115 ms | **224 ms** | 198 ms |
| the dampers' landing after a pedal lift (Prelude; CD 519 ms) | 450 ms | **450 ms** | 399 ms |
| loudness over time while music sounds | | **0.93–0.97** | 0.91–0.97 |

So, note by note and in its dynamics, the player is as close to the CD
as a second recording of this piano is. What it does not imitate: the
CD's hall and hiss in the silences (with the pedal up after notes end, or
in rests, the CD stays 10 to 38 dB above the player's quiet; over a whole
piece, silences included, the loudness curves agree at 0.74–0.85).

What was changed: 28.9 dB per tenfold (it measures 28.8); a level for
each key (`KEY_DB`, breakpoints, from `keyfix.py`: the bass and middle up
2 to 4 dB, around C6 down 2 dB); the dampers' time constant 0.14 s (0.07
let notes stop twice too fast); the output level set so the loudest
piece (the Prelude) peaks at −0.8 dB, the browser's limiter catching only
what would clip. More room reverberation made no difference. Rendering a
whole piece takes about 10 to 25 s on the laptop.

**Not yet heard by the owner.** Whether it sounds right, the pedal and the
soft pedal included, is theirs to judge on the laptop. On the Pi it needs
the new `sepianod` and the samples copied into `/var/lib/sepiano/sounds/`
(owned by the `sepiano` user) at an install. The optional `Sus` set
(pedal-down resonance, 44.9 MB) is not fetched.

## The dampers' sound follows the note (2026-12-15, evening)

The owner, on an edited copy of Buniatishvili's Ständchen (a YouTube
transcription): "it almost sounds like the piano is prepared, with
extraneous and goofy sounds". Two faults together:

- **The piece itself played wrong**, in the editor and at the piano: a
  copy saved before versions had lost its collection and its playback
  corrections (docs/RECORDING-EDITOR.md, "Copies saved before versions"),
  so Transkun's invented soft pedal stayed down 93% of the time and the
  loudness map of the converted pieces in no collection (measured from
  one unrelated piece) stretched its soft notes much softer: median
  velocity 380 instead of 212, 943 notes softer than 400.
- **The player's dampers' sound was at full level for every note.**
  VCSL's release samples (the dampers stopping the strings) keep their
  recorded level, 40 to 60 dB under its notes, which are each brought to
  the same peak; the player played them as for the loudest note, whatever
  the note's own loudness. For a note at velocity 380 that is about 35 dB
  too loud: in what the owner heard, the dampers' sound was within 6 dB of
  the notes 12% of the time, and louder than them 5% (about 20 s, in
  bursts at each damper landing). Now it plays at the note's own level as
  the dampers land.

Checked against the CD as before (renderings `g`, the old sound, and `h`,
the new, of the same five pieces; `deploy/windows/study/synth/`):

| | Old sound | New sound | The CD's 2nd recording |
|---|---|---|---|
| dB per tenfold velocity (CD 28.4) | 28.8 | 28.9 | 28.6 |
| note by note, notes clearly heard in both | 0.820 | 0.821 | 0.753 |
| spread of the level difference | 4.1 dB | 4.0 dB | 4.8 dB |
| registers | | the same within 0.1 dB | |
| loudness over time while music sounds | 0.93–0.97 | 0.93–0.97 | 0.91–0.97 |
| a note's fall of 12 dB after key-up (18 notes, paired) | 224 ms | 282 ms | |

The fall after key-up is measured on only 18 notes. 16 moved by at
most two analysis frames (±23 ms), one by −46 ms, and one soft D♯4 in
Liebesleid (velocity 226) from 136 to 519 ms (the CD: 125). By the sound
it now fades about 40 ms more slowly than before; it reaches −11 dB at
150 ms, just before the next note, so its −12 dB crossing is found much
later. The full-level damper sample had raised the level at key-up that
the fall is measured from. Without that note, the average distance from
the CD is the same (104 ms before, 103 after).
