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

## The plan

1. Fetch `NoSus` and `Rel` (33.2 MB) into the practice copy, with the
   owner's OK; later `Sus` for the laptop.
2. The player: "Hear it here" beside "Play from cursor" (and Space with a
   choice of where to play), the playhead following the sound, a range
   or a selection heard alone.
3. Tried on the laptop and a phone layout; then the same files fetched
   onto the Pi at the next install.
