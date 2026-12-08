# Listening to the piano: audio analysis in the app (plan, 2026-12-08)

The owner: "audio analysis is going to be critical to this project and the
refinement of what this piano can do ... capture the details around the
key releases in audio ... make sure that our SE files are absolutely as
tight as they can be ... how an audio analysis tool might be built into
the app ... so that it is a seamless, repeatable, and regular process."
Ideally: record on the iPhone and send it to the Pi, or record on the Pi
itself; a new tab in the app.

Step A is built (2026-12-08, the owner: "Yes, build step A"); the rest
is the plan. See "Step A, as built" below.

## The idea it rests on: the piano knows what it was told

Every time the piano plays, the service knows the exact file: every note
(key, when, how loud, when it lets go) and every pedal sample, on the
piano's own 800 Hz clock. So a recording of the piano need not be
transcribed to be understood. It can be **checked against the file that
played**, note by note ("score-informed" analysis):

- **Did each note sound?** Energy rising at the note's own harmonics at its
  time (the measure tried on the Goldberg, docs/AUDIO.md).
- **When?** The attack's delay against the file: per key, the strike lead
  (section 1 of the table) as heard.
- **How loud?** The attack's level against the file's velocity: per key,
  the loudness the piano gives each velocity. That is the calibration and
  the voicing (docs/SETTINGS-EDITOR.md) measured by ear, for every key,
  from ordinary music.
- **When did it stop?** The decay when the damper lands, against the
  file's release: per key, the release timing (the key-sensor rail and
  the Key check's release findings, docs/RECORDING-EDITOR.md).
- **The pedals:** the sustain that follows the damper pedal, against the
  file's pedal: when the dampers really lift and land.

This is light work (Fourier transforms and sums, no neural network), so it
can run **on the Pi, in Go**, in about a minute for half an hour of music
(to be measured). Comparing two recordings with no file to check against
(a CD, another piano) still needs a transcriber; that stays on the PC
(Transkun), or runs on the Pi overnight.

## Recording: three ways in, one place to keep them

| | How | Good for | Needs |
|---|---|---|---|
| **1. Upload** | In the app, "Add a recording": choose the file (the iPhone's Files, after Voice Memos' Share → Save to Files; or the PC), and say what was playing (the app suggests the play history's entry at that time) | works now, any microphone | nothing new |
| **2. A microphone on the Pi** | A USB measurement microphone on a stand at a fixed place near the piano, plugged into the Pi. The Listen tab's Record button plays the chosen piece or play list and records it, already lined up with the piano's clock. Optionally it records everything the piano plays | the regular, repeatable process: the same microphone, the same place, every time; no phone, no transfer; calibrated | a USB measurement microphone (for example miniDSP's UMIK-1, about $100, with its own calibration file) and a stand; ALSA capture on the Pi |
| **3. The iPhone in the app** | The Listen tab on the iPhone records with the phone's microphone while the piano plays, and sends it to the Pi as it records | a second position, a quick check from anywhere in the room | the app served over HTTPS (iPhones only let a web page use the microphone on a secure connection): a certificate for the Pi, installed once on the iPhone |

Recommended: **2 for the regular process**, 1 straight away (it needs
nothing new), 3 later if wanted.

**Storage on the Pi:** FLAC, mono, 48 kHz: about 3 MB a minute (190 MB an
hour; the Pi has 44 GB free: some 200 hours). Kept in their own folder
beside the library (`listen/`), each with what was playing and when; in
the library part of the backups (only new files go each time), not the
small data part. **The Pi's load:** recording is trivial for it;
analysis waits until the piano is idle, as the loudness measuring does.

## The Listen tab

1. **Record** (with the Pi's microphone) or **Add a recording** (upload):
   choose what plays (a piece, an album, a play list such as "Listening
   test: Zenph original, then transcription", or a calibration test);
   start; the piano plays and the app records, or the upload is matched to
   what played.
2. **Recordings:** each with what it is a recording of, when, which
   microphone, and its result.
3. **A recording's result:**
   - the loudness over time, the recording's against what the file asked
     for;
   - for a play list, piece by piece;
   - **an 88-key strip** (as the Piano tab's): each key's loudness error,
     strike delay and release delay, coloured, with the notes behind each
     figure; keys out of line with their neighbours marked;
   - the pedal: when the dampers were heard to lift and land, against the
     file;
   - notes that did not sound (a key that failed) or sounded without
     being asked (a stuck key).
4. **Compare two recordings:** the Zenph original against its
   transcription, before and after a voicing change, this month against
   last (the PC tool's measures: loudness over time, tone by octave band,
   note by note).
5. **Calibration test** (later): a test file the app makes (every key at
   several loudnesses, then held and let go, then pedal moves), recorded
   the same way every month or so; per key, a trend over time (regulation,
   humidity, wear), and suggestions: software voicing trims, per-key
   corrections, a key for the technician. Nothing is written to the piano
   without the owner's OK (CLAUDE.md, Hard rules).
6. **Recordings made here, checked by ear** (later): the audio recorded
   together with an SE recording (`record.exe`), and the two compared:
   notes the sensors missed, loudness they misread, releases out of time.
   That is "capture the details around the key releases in audio for
   future recordings", and it feeds the Key check and the corrections
   already built (docs/RECORDING-EDITOR.md).

## In steps

| Step | What | Needs |
|---|---|---|
| **A** | Upload in the app; recordings kept on the Pi; lined up with what played (the attacks against the file's notes); the score-informed result (loudness, per-key strip, pedal); compare two | nothing new; build, then the owner's iPhone recordings of the listening play list |
| **B** | The microphone on the Pi: Record in the Listen tab, lined up to the piano's clock; optional recording of everything played | the microphone and a stand; the owner's OK to install ALSA's tools and FLAC on the Pi |
| **C** | The calibration test and trends; suggestions for voicing and corrections | B |
| **D** | Audio with SE recordings; the recorder's sensors checked by ear | B |
| (E) | The iPhone records in the app (HTTPS) | a certificate on the Pi and the iPhone |

## Until then

The listening play list ("Listening test: Zenph original, then
transcription (Rachmaninoff)", starred: seven pieces, each Zenph's
original for this piano then our transcription of Zenph's CD of it, 38
minutes) can be recorded on the iPhone in one go with Voice Memos and
put on the PC; the PC tool (`listen_compare.py`) compares the pairs, and
step A will take the same recording.

## Step A, as built (2026-12-08)

**The Listen tab** (`web/listen.js`), between Record and Piano:
- **Add a recording**: what was playing (the starred play lists, what
  played lately, the starred albums; an album or play list from track N),
  the file (any audio or video FFmpeg reads: Voice Memos' `.m4a`, `.wav`,
  `.flac`, a phone video), a note on where and how it was recorded. It
  uploads with a progress bar; the Pi analyses it once the piano is idle,
  in seconds, and the page updates by itself.
- **A recording's result**: the audio to listen to; in short (notes heard,
  how the loudness follows the files, pieces found); **pairs** (two tracks
  of the same performance, an original and its conversion, compared at
  once); piece by piece (where found, heard, loudness, strike, release,
  pedal landing; "Compare with…"); **key by key** (an 88-key strip:
  loudness, strike, release or heard, each against the key's neighbours,
  keys out of line outlined and listed in words); the loudness over the
  recording with each piece's start marked. Analyse again; Delete.
- **Compare**: any two tracks (of one recording or two), note by note.

**On the Pi** (`listen/`, `api/listen.go`): recordings in
`/var/lib/sepiano/listen/ID/` (`audio.*` as uploaded, `recording.json`,
`result.json`); the audio left out of backups (large; the owner keeps the
originals), the rest in the data backups. FFmpeg (already on the Pi)
decodes; the analysis is Go:
- the recording's spectrum (2048-point frames every 11.6 ms at
  22.05 kHz), each key's energy at its first six partials;
- **lining up**: the attacks against the file's notes, the whole first,
  then piece by piece from where the last one ended (a pause between
  pieces does not matter), then any drift; a piece is found when its
  place stands out, or (music that repeats itself) when most of its notes
  land on attacks;
- **each note**: the energy it adds at its harmonics over what was
  sounding (its level), heard or not, the strike (the steepest rise,
  against the recording's median), and where it can be heard cleanly (a
  key with dampers, the pedal up, nothing sharing its partials) the
  release: from the file's let-go to the sound dropping 12 dB;
- **the damper pedal**: from its lift in the file to the ringing of the
  notes it held dropping 10 dB, where nothing new hides it;
- **key by key**: each key's notes against the recording's loudness fit,
  then against its neighbours (four either side); flagged when 3 dB, 15 ms
  of strike or 40 ms of release out of line, or heard far less often;
- **pairs and comparisons**: notes matched one to one (the same key at the
  same moment once the files are lined up), their levels compared.

`sepianod listen-check RECORDING FILE.kb|FILE.notes.json …` does the same
on the PC.

**Checked on real recordings of this piano** (Zenph's CD, recorded on it
playing Zenph's `SED133291` files): Liebesleid found 0.13 s in (strength
21.5), 88% of 3,151 notes heard, loudness following the file at 0.76
within keys; the Prelude in C-sharp minor at 0.90 and Daisies at 0.81,
each found in a recording of both played one after the other; the CD's
two recordings of the Prelude back to back found as a pair (1,664 of
1,708 notes matched, heard alike 0.83, 0.7 dB apart). Some keys stood out
the same way in three different pieces (A4 and A5 about 5 dB softer than
their neighbours, F♯5 7 to 8 dB louder): the piano's voicing as recorded
in 2009, or the microphones; the owner's own recordings will tell.
Seven and a half minutes of recording take about a second to analyse on
the PC, and 5.7 s on the Pi with the decoding (measured 2026-12-08,
outside the service): the 38-minute listening play list, about half a
minute.

**Tests:** `listen/listen_test.go` (synthetic recordings with a key that
strikes 30 ms late, one 6 dB loud, one whose damper lands 80 ms late, and
a piece played twice: each found and flagged; a recording of another tune
not found); `api/listen_test.go` (upload, analysis, list, compare,
audio, delete); `backup` (the audio left out).

**Installed on the Pi** 2026-12-08 15:15 (69c3cb1): a test upload of the
CD's Liebesleid (46 MB) took 5 s, its analysis 3.2 s, with the same
figures as on the PC; then deleted.

**Not yet:** pedal lifts heard (only landings), the soft pedal, the
microphone on the Pi (step B), the calibration test (C), audio with SE
recordings (D).

