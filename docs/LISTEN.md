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


## The first listening test (2026-12-08, the owner's iPhone)

The owner played the listening play list (seven pieces, each Zenph's
`SED133291` original then our transcription of Zenph's CD of it) and
recorded it in one go with Voice Memos (39 minutes, 129 MB `.m4a`),
uploaded through Listen → Add a recording. Analysed on the Pi while it
waited; every figure below is from that result.

- **Lining up:** all 14 tracks found on their own (strength 9 to 31; the
  play started 32.9 s into the recording). The iPhone's clock and the
  piano's drifted 58 ms apart over 38 minutes (25 parts per million).
  Strike times within each piece: median −8 to +5 ms.
- **The seven pairs** (original against transcription, the notes both
  have, as heard):

  | Piece | Heard alike | Level | Range (orig / trans) | Original's notes the transcription has |
  |---|---|---|---|---|
  | Prelude, Op. 3 No. 2 | 0.89 | −0.4 dB | 21.3 / 21.8 dB | 97% (1,664 of 1,708) |
  | Daisies | 0.92 | −0.2 dB | 20.3 / 21.1 dB | 97% (723 of 745) |
  | Liebesleid | 0.92 | −0.5 dB | 22.5 / 22.7 dB | 98% (3,094 of 3,151) |
  | Flight of the Bumblebee | 0.92 | 0.0 dB | 24.0 / 23.0 dB | 98% (1,297 of 1,325) |
  | Lullaby, Op. 16 No. 1 | 0.93 | −0.1 dB | 27.0 / 26.9 dB | 99% (1,601 of 1,620) |
  | Étude-tableau, Op. 33 No. 2 | 0.87 | 0.0 dB | 22.7 / 22.6 dB | **83% (1,194 of 1,446)** |
  | Gigue (Bach–Rachmaninoff) | 0.91 | 0.0 dB | 20.8 / 20.1 dB | 98% (940 of 958) |

  Half the matched notes are within 1.3 to 1.8 dB of the original's
  level. For scale: the CD's two recordings of the very same file (other
  microphones) agreed at 0.83 and 0.7 dB.
- **What it says:** on this piano the transcriptions sound as loud as the
  originals, with the same range from soft to loud, and note by note as
  alike as the measurement can show yet. In all seven pairs the
  transcription's loudness numbers follow its sound a little better than
  the original's (0.29 against 0.25 … 0.55 against 0.47): they were
  measured from this piano's sound.
- **The one shortfall:** the Étude-tableau in C major, where the
  transcription leaves out 17% of the original's notes, softer than the
  rest (median velocity 275 against 164). The CD study had found the same
  piece weakest (82.5% and 84.0% of its notes found, every other piece
  93.5 to 98.8%): the app saw on its own what the study had measured.
- **Keys:** many keys are flagged 3 dB or more from their neighbours, but
  from one microphone in one place they are not to be trusted yet. Of the
  three that stood out on the CD, A5 agrees (−4.4 dB), A4 (−0.9) and F♯5
  (−0.2) do not. Strike times show a trend across the keyboard: about
  +15 to +25 ms around the middle (C♯3 to A4), −10 to −25 ms from C5 up;
  the measurement or the piano, to be told apart by a repeat.
- **Releases and pedal lifts:** too few measured to say anything (2 to 12
  releases a piece; damper lifts only in the Prelude, about half a
  second to the ringing stopping, alike in both).
- **Next for certainty:** the same list recorded again from the same
  place. Original against original then shows how much the measurement
  itself varies, and only keys flagged in both recordings are the piano's.

### In depth: what the recording shows about the transcriptions

Asked by the owner ("are there consistent issues … I would expect the
audio recording to be quite revealing"). The 10,513 notes the pairs
share, the 14 files themselves, and the recording's sound, compared at
the same moments of the music (scripts: `deploy/windows/study/listen-depth/`).

**Consistent problems, largest first:**

1. **A soft pedal nobody pressed.** Transkun holds the soft pedal down
   for long stretches: 45% of Liebesleid and Daisies, 64% of the Gigue,
   66% of the Bumblebee, 72% of the Lullaby. Zenph's originals use it
   0–2% of the time, and Zenph's CD was recorded from this piano playing
   them, so here the truth is known. The recording shows it working:
   the same notes under it come out duller (upper partials about 2 dB
   down against the lower ones, compared with the same notes when it is
   up) and about half a decibel softer, in all six pieces that use it.
   On the Goldberg, Transkun holds it 43% of the time where Zenph's
   Steinway files (`SED519960`) have none, never at the same moments.
   Every audio conversion has it: Gould's Goldberg 44%, WTC Book I 24%,
   Ligeti 50%, Köln 25%, Paris 14%, the two YouTube pieces 55% and 74%.
   Kong's and Sony's models give no soft pedal.
2. **Fast repeated notes merged.** Of the 252 notes the Étude-tableau
   Op. 33 No. 2 lacks, 94% are quick repeats of a key still sounding
   (about 0.09 s after the last; C5 131, C♯5 57, D5 48): the shimmering
   repeated-note figure becomes held notes. Also 82% of Daisies' 22 and
   half the Bumblebee's 28. Kong (1,201 of 1,446) and hFT (1,162) miss
   them too.
3. **The treble a little louder.** In all seven pieces the transcription
   strikes the top harder, relative to the rest: velocity about 6–14%
   harder below C5, 13–26% from C5, up to 37% from C6. Heard: −0.2 to
   −0.7 dB below C4, +0.3 to +0.8 dB from C5, up to +1.5 dB from C6 (the
   top octave +3 dB on few notes). The same lean is in the CD studies:
   the Rachmaninoff and Gould's Goldberg, with all three transcribers
   (9–18 SE steps softer numbers from C5 than in the middle octave): the
   transcribers', not one recording's.
4. **The damper held longer, and always fully down.** It agrees with
   the original 77–96% of the time, but misses 10–25% of the lifts (the
   Prelude 37 a minute against 50), lifts 30–55 ms late and presses
   10–30 ms early; Transkun's damper is on or off, so it always goes to
   255, where Zenph half-pedals (a median depth of 170–190 in four of the
   pieces). Heard: small. The sound's shape over each piece agrees at
   0.86–0.97 and its quiet moments within 0.4 dB; after the Prelude's 35
   clean lifts the sound falls 4.1 dB in 0.3 s against 5.4.

**Not problems:** onsets (median 1–4 ms apart, 99% within 9–16 ms; the
Étude 33 ms); chords (spread 14 ms against 11; the same note first in
234 of 260 rolled chords); the balance within chords (the same spread,
4.3 dB, the top note as prominent); the whole-piece loudness and range;
note lengths (a few ms shorter); extra notes (0–5 a piece). The
transcription neither copies nor adds key-by-key differences (its
per-key lean against the piano's: r −0.27, slope −0.05), so the key
flags belong to the piano, the room or the microphone, the same for both.

**The iPhone as a measuring instrument.** Against the CD's microphones on
the same performance (Liebesleid), it shows about 12 dB from the soft
notes to the loud where the CD shows 14–15: the room lifts the soft
notes, and contrast reads about 15–20% smaller. Four samples clipped in
39 minutes. Good enough to compare two plays; a better microphone (step
B) would read contrast truer. Key flags that alternate between
neighbours (E5 +11 dB, D♯5 −7.5, C5 −7.7, D6 −7.9) look more like the
room and shared partials than voicing; the Voicing screen's test notes
and a second recording will tell.

**Acted on** (2026-12-09): problems 1, 3 and 4 are put right as the
transcriptions play, each with a switch (docs/AUDIO.md, "What the piano's
own recording showed"). The next recording of the listening play list
measures them: the Listen tab's expected notes are what was played,
corrections included.

## The calibration test, as built (2026-12-09)

The owner chose it next ("Calibration test"). Step C of the plan, brought
forward: recorded with the iPhone and uploaded, as the listening test was,
rather than waiting for the Pi's microphone (step B).

**The test** (`listen.CalibrationTest`, version 1; 6 min 19 s): every key
alone, A0 to C8, at five loudnesses (SE velocity 35, 60, 100, 170, 280:
ff, f, mf, p, pp, from about the Zenph files' loudest 0.1% to their
softest 1%), each held 0.4 s and let go with the pedal up, the next 0.70
to 0.82 s later (uneven, so the recording lines up one way only); then
chords in five registers (bass, tenor, middle, upper, treble), twice, each
held by the damper pedal (down and up in 80 ms ramps, 32 a sample) and let
go by its lift. Notes are kept within each key's strike limit (from the
newest table backup). Single notes, one at a time: the room and shared
partials cannot blur a key the way they do in music.

**In the app** (Listen → Calibration test): what it does, four steps (the
level at "As recorded", warned if not; the iPhone in the same place as
every test; play the test; stop recording a few seconds after the end and
add it), "Play the test" (`POST /listen/calibration` makes the piece,
hidden in the collection "Calibration tests", then plays it, asking
before it takes over), "Add its recording" (chooses the test in the form),
and the tests so far.

**The result** (`listen.Calibrate`, kept in the result as `calibration`),
for each key: the level heard at each loudness, against its neighbours
(four either side) and the median of that (`even_db`); how many dB it
gains for each doubling of the hammer speed (`slope`); its strike (against
the recording's median, and its neighbours); its release (the sound 12 dB
down after the key is let go; keys with dampers). Flags: `uneven` (3 dB or
more from the neighbours at most loudnesses, the same way), `strike`
(15 ms), `release` (40 ms), `silent` (not heard at a loudness both
neighbours were). For an uneven key, a software voicing trim that would
even it at mezzo-forte (piano.Voicing steps; only a suggestion). By
register, the level at each loudness and the span from ff to pp; the
dampers as the pedal lifts, register by register. Since the last test (the
newest earlier recording of it): keys that moved 2 dB, 10 ms (strike) or
30 ms (release). The screen: a keyboard strip with four views (Loudness,
Strike, Release, Since last), the register table, the dampers, the keys
out of line and what changed.

**Tested:** `listen/calibration_test.go` (the test's notes, limits,
length and pedal speed; a synthetic recording with a key 6 dB loud, one
striking 30 ms late, one whose damper lands 80 ms late and one silent:
each found, eight keys flagged at most, the registers in order, every lift
measured; the loud key fixed in a second recording reported as changed);
`api/listen_test.go` `TestCalibrationAPI` (made once, hidden; recorded
twice; C4 silent; the second compared with the first). In the simulator
at 390 px: the card, Play the test (6:19), two synthetic recordings
uploaded and analysed (3 and 2 keys flagged, D3 "softer by 6.0 dB" since
the first), Add its recording.

**Not yet:** a real recording at the piano. The figures include the room
and the iPhone, so they matter most from one test to the next, from the
same place.

## In depth, in the app (2026-12-09)

What was worked out by hand from the first listening test (above, "In
depth") is now part of every analysis (`listen/depth.go`), for each pair
found (an original and its transcription):
- **notes**: the original's notes the transcription lacks, the share of
  them that strike a key again within 0.2 s, how much softer they were
  asked; the transcription's extra notes;
- **timing**: half and nine in ten of the matched notes' onsets; each
  one's chords, first note to last;
- **loudness by register** (below C4, C4 to B4, C5 to B5, C6 up): heard,
  beyond the pair's overall difference, and hammer speed asked;
- **chords**: their notes' spread around the chord's level, the top note
  over the rest;
- **tone**: each note's upper partials (4 to 10) against the lower (1 to
  3), 20 to 113 ms after its strike (`noteTone`, a Goertzel filter at each
  partial: no more spectrum kept), the transcription against the
  original from C3 to C6, and again where its soft pedal was down; each
  soft pedal's share of the time;
- **the sound over time**: how alike the level is (a value every 20 ms),
  the quiet and loud moments, and how far it falls in 0.3 s after the
  original's damper lifts.

The result page's pairs open to these in words, with the pairs together
at the top ("Across the 7 pairs"). On the owner's recording of 8 December
(`sepianod listen-check` on the PC, the files as they played then) it
finds what the hand analysis found: the Étude-tableau's 252 missing notes,
94% quick repeats (Daisies 82%, the Bumblebee 50%); the treble louder in
every pair (C5 to B5 +0.2 to +0.8 dB, C6 up to +1.5 dB); the notes under
the transcriptions' soft pedal 1.4 to 1.8 dB duller; the sound alike 0.92
to 0.97; after the Prelude's 35 clean lifts the transcription's sound
falling 0.7 dB in 0.3 s against the original's 3.1.

**What played is kept with the recording.** A recording was checked
against the pieces as they play now, so after playback changed (the
corrections of 2026-12-09) the recording of 8 December was being checked
against performances it never heard. Now the joined performance and its
tracks are kept with the recording at its first analysis
(`listen/ID/played.*`, small, in the data backups) and used every time
after; a recording added before the corrections began (2026-12-09 20:45
EST, `transkunFixesSince`) is worked out as the pieces played then (their
collection's loudness map, no corrections). `TestListenKeepsWhatPlayed`.
Analysis results are version 3, so every recording is analysed once more.

Tested: `listen/depth_test.go` (a piece and its "transcription" without
its quick repeats, its treble asked 43% harder: every repeat missing, the
treble +3 dB heard and +43% asked, nothing else), and in the simulator
with the owner's real recording (each pair opening on a phone).

