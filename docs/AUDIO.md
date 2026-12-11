# CDs and recordings to the piano (2026-11-29)

The owner asked for a converter that takes CD recordings and makes them
something the piano can play, built beside the app, with the audio kept on
the PC rather than the Pi (ROADMAP, idea 5). It is installed on the
owner's PC.

## Using it

- **A CD:** put it in the CD drive, then open **Piano - convert a CD** on
  the Desktop. A window shows each step:
  1. the CD's table of contents is read;
  2. MusicBrainz is asked what the CD is (only its track lengths are
     sent), for the album, the pianist and the track titles;
  3. the tracks are ripped to WAV files in
     `%USERPROFILE%\sepiano\audio\CDs\<pianist> - <album>\`;
  4. each track is transcribed and added to the piano as a track of that
     album, in the collection **My CDs (transcribed)**.
- **Recordings that are not on a CD** (WAV, FLAC, MP3, M4A, OGG …): open
  **Piano - convert recordings** and choose the folder. The folder's name
  is the album ("Pianist - Album" gives both); names starting with a
  number give the track order ("03 - Ballade No. 1.wav").
- On the piano: Library → Albums. The first time a collection grows, the
  Pi measures its loudness and pedals while idle (a few seconds), so the
  pieces play at this piano's loudness.
- Run either again to finish something interrupted: a track already
  transcribed is not transcribed again, and a piece already on the piano
  is not added twice.
- The pianist, composer or album can be given by hand:
  `powershell -ExecutionPolicy Bypass -File %USERPROFILE%\sepiano\Convert-CD.ps1 -Performer "Claudio Arrau" -Composer Chopin`.
  MusicBrainz often credits a classical CD to the pianist, or to the
  composer and the pianist together; the composer can also be set in the
  app afterwards.

**Time:** transcription runs on the PC's processor at about 3.5 times the
speed of the music (the 5:17 test piece took 1:30), so a 70-minute CD
takes some 20 minutes, plus a few minutes to rip.

**Rights:** use CDs and recordings you own or may use. The audio and the
transcriptions stay on the PC; the pieces on the Pi are for your own
listening.

## What is installed, and where

| What | Where |
|---|---|
| The commands | `%USERPROFILE%\sepiano\Convert-CD.ps1`, `Convert-Audio.ps1`, `Install-AudioTools.ps1` (from `deploy/windows/`), and `sepianod.exe` built for Windows |
| Transkun (transcription) | `%USERPROFILE%\sepiano\tools\wav2se\venv` (Python 3.12, PyTorch for the processor, Transkun 2.0.1 with its pretrained model) |
| fre:ac (CD ripping) | WinGet, `enzo1982.freac` 1.1.7 |
| FFmpeg | already installed (`Gyan.FFmpeg`) |
| yt-dlp (audio from YouTube) | WinGet, `yt-dlp.yt-dlp` (2026.11.23 when installed) |
| The audio (FLAC once transcribed) and the transcriptions (`.notes.json`; older ones `.mid`) | `%USERPROFILE%\sepiano\audio\` (CDs, YouTube, tests); never on the Pi, and not in the nightly backup |
| Shortcuts | the Desktop: "Piano - convert a CD", "Piano - convert recordings", "Piano - convert from YouTube" |

`Install-AudioTools.ps1` installs all of it again on any Windows PC (it
needs FFmpeg first). Transkun's PyPI package depends on `ncls`, which has
no Windows build and is used only for its training and evaluation; the
installer puts Transkun in without its dependencies, adds what
transcription uses, and a small stand-in for `ncls`.

## How it works

- `sepianod audio [-server URL] [-album …] [-performer …] [-composer …]
  [-collection …] [-transcribe-only] FOLDER|FILE …` (`cmd/sepianod/audio.go`):
  each recording is decoded to WAV by FFmpeg if need be, transcribed by
  Transkun into a `.notes.json` beside it (since 2026-12-07; before, a
  `.mid`: see "Straight to SE" below), made into SE files directly, then
  added to the piano with the same import as the big libraries
  (`importNew`): graded **transcribed**, captured on "Transcribed from
  audio", with album, track, pianist and composer. `album.json` beside the
  tracks (written by Convert-CD.ps1) gives what the names cannot.
- **Why Transkun:** the best published accuracy on MAESTRO among open
  tools (ROADMAP, idea 5); the PERiScoPe collection on the piano was made
  with it. Its pedals come out down or up, pressed and lifted as a foot
  does (the test piece: 34 presses a minute, presses of 1 to 1.5 s, no
  10 ms gaps), so the pedal map leaves them alone; the speed limit makes
  each change gentle. Its loudness is estimated from the sound, and the
  Pi's loudness map brings it to this piano's own.
- **Ripping:** fre:ac first (it reads CDs with error checking); its
  command-line CD options appear only with a drive connected, so the
  script tries its usual ones (`-cd N -t all`). If they produce no tracks,
  FFmpeg's CD reader (`-f libcdio`) rips each track from the table of
  contents. If neither can read the CD, the window says to rip it with
  Windows Media Player (format WAV) into the CD's folder and use "convert
  recordings". **Tried with a real CD** on 2026-11-29 (a Dell USB
  DVD drive): all 32 tracks of Gould's 1955 Goldberg Variations ripped.
- **MusicBrainz:** a lookup by the table of contents
  (`/ws/2/discid/-?toc=…`), with a plain User-Agent and nothing about the
  owner. Tried with MusicBrainz's own example CD.

## Tried (2026-11-29)

- A public-domain recording (Musopen, CC0, from the Internet Archive):
  Chopin's Nocturne in F minor, Op. 55 No. 1, 5:17. Transcribed in 1:30:
  1,380 notes over the right range of the keyboard, MIDI velocities 10 to
  101 (median 66), 178 pedal presses. Added to the simulator and played
  there; added to the Pi as **Converter test: Chopin Nocturne (Musopen)**,
  collection "Audio transcriptions (tests)". Its loudness measured on the
  Pi: loudest 28/31/37, middle 94, softest 1% 275, close to this piano's
  own 24/35/43/91/288 already.
- `Install-AudioTools.ps1` run through on the PC; the shortcuts made.
- `Convert-CD.ps1` without a drive: says so and stops.

## Gould 1955: the converter against Zenph (2026-11-29)

The owner's CD of Glenn Gould's 1955 Goldberg Variations is the very
recording Zenph re-performed for the owner's SE files ("Bach: The
Goldberg Variations (Glenn Gould, 1955)", rendered for a Steinway), so it
gives the converter an answer key. The CD is the true mono original (its
left and right channels differ by 62 dB less than the music: the same
signal), not Sony's 2006 stereo recording of Zenph's files.

- Ripped and transcribed through "Piano - convert a CD" with the owner's
  new USB drive (a Dell DVD+/-RW): fre:ac or FFmpeg read all 32 tracks,
  MusicBrainz named them ("Johann Sebastian Bach: Goldberg Variationen",
  credited to "Johann Sebastian Bach; Glenn Gould", set by hand afterwards
  to Glenn Gould, Bach, 1955). 38 minutes of music transcribed in about
  18. The collection's loudness measured on the Pi: 28/37/43/86/232
  against this piano's 24/35/43/91/288.
- **`sepianod compare REFERENCE TEST`** (`cmd/sepianod/compare.go`)
  reads both albums from the service, lines each pair of tracks up (the
  best of the strongest onset-shift peaks, tried by how many notes they
  match, then a fitted shift and scale) and matches notes of the same key
  within 50 ms. Checked against itself (every note, exactly) and against
  Zenph's other rendering of the same performance, IP-5005 (the same
  17,850 notes; loudness correlation 0.91, for a different piano).

| All 32 tracks | |
|---|---|
| Zenph's notes found | 99.7% (17,850) |
| Notes the converter invented | 0.6% |
| F1 (the usual single score) | 0.995 |
| Octave slips | 1 |
| Onset error, median per track | 4 ms (90% of notes within 9–24 ms) |
| Release error, median per track | 25 ms (Variation 25: 149 ms) |
| Loudness correlation, median per track | 0.67 (0.36 to 0.88) |
| Loudness spread (SE, matched notes, 1/50/99%) | Zenph 56/91/220, converter 43/86/232 |
| Damper down, Zenph / converter | mostly alike; more pedal from the converter in Variations 4, 15, 16, 21, 22, 28–30 and the Aria (Variation 30: 1% / 42%) |

So, for a clean solo piano recording, even a 1955 mono tape, the notes
and their timing come out nearly as Zenph's experts made them. Loudness
follows the overall shape (its spread matches Zenph's once the loudness
map has worked) but less so note by note. The pedal is the weak part:
the converter hears the recording's resonance as pedal where Gould used
little.

To hear at the piano: the same variation from both albums, "Bach: The
Goldberg Variations (Glenn Gould, 1955)" (Zenph) and "Johann Sebastian
Bach: Goldberg Variationen" (the CD, transcribed): the Aria, Variation 25
(slow, sustained) and Variation 30 (where the pedal differs most).

**The owner's verdict at the piano** (Variation 30 from both albums,
2026-11-29): the converter's pedal is not a real problem. Its loudness is
more dynamic, a little more volatile or erratic, but with an excitement
that may be truer to the recording than Zenph's polished, expert-cleaned
version; overall "impressive … very usable and very useful", better than
expected, though not as clean, polished and musical as the recording or
Zenph's files. Two things make it more dynamic: the converter estimates
each note's loudness from the sound alone (correlation 0.67 with Zenph's,
note by note), and the loudness map brings a collection to the range of
the owner's 305 Zenph files, wider than this gentle Goldberg (the
converter's softest 1%, 232, maps to 288; Zenph's Gould has 220). No
change for now: a pedal calibration from one recording would not carry
over to others (the owner), and Zenph's pedal was itself inferred from
the same audio.

## Sets of several CDs, and Gould's Well-Tempered Clavier (2026-11-29)

- **Several CDs:** MusicBrainz lists every disc of a set. The CD in the
  drive is the disc of the right track count whose track lengths are
  closest to it; its tracks carry on the numbering of the discs before it
  ("25 - …" for the first track of a second disc of 24), in the same
  album and folder, so a set becomes one album. Tried offline with two
  made-up 24-track discs (out of order): disc 2 chosen, tracks 25 to 48,
  the right titles. Each disc is converted on its own: insert the next
  one and open the shortcut again.
- **`sepianod compare -pieces REFERENCE TEST …`** compares single pieces
  (several versions against one reference).
- **Gould's Well-Tempered Clavier, Book I (1962–65):** the library has no
  polished version of that recording. Its one Zenph Gould prelude
  (No. 1 in C, dated 6 July 1962, rendered for a Steinway) is another
  performance: 160 s of music and 629 notes, against 140.6 s and about
  550 in the CD's recording, which ATEPP's and PERiScoPe's transcriptions
  of it agree on with each other (F1 0.98). Zenph's "Fugue in E-flat"
  (1963) was made from a YouTube video of a broadcast. So the Goldberg
  test cannot be repeated for it; converting the CD still gives all 48
  preludes and fugues (the library holds about 29 from ATEPP and 17 from
  PERiScoPe).
- **Check the details before ripping** (the owner, 2026-11-29: a Ligeti
  CD came out unnamed). A box shows album, pianist, composer and one
  title a line, as MusicBrainz found them or "Track 1 …", all
  changeable; **Find** searches MusicBrainz by the words typed (album,
  pianist, composer) for a release holding a run of tracks with these
  lengths, so a disc that is part of a bigger release is named too
  (Aimard's Musica ricercata, tracks 15 to 25 of Ligeti Edition 3,
  within 0.3 s a track). "Rip and convert" goes on; Cancel rips nothing.
  `-NoConfirm` skips the box. Tried invisibly (the box at no opacity,
  Find and the button pressed by a timer).
- **Composer and pianist** are split from "composer; pianist" credits
  (a well-known composer, else the first name the library knows as a
  composer); of the editions holding a disc, the smallest set; replies
  read as UTF-8. The scripts stay plain ASCII: Windows PowerShell 5.1
  reads a script without a byte-order mark in the old Windows code page.

## A damaged CD, and the checks before the piano plays a rip (2026-11-30)

The owner's rip of Keith Jarrett's *Paris Concert* was silent in track 1
("October 17, 1988") from 5:21 to 5:50.

- **What the rip holds there:** three stretches of exact digital zero,
  5:19.4–5:29.0, 5:29.0–5:31.1 and 5:31.2–5:49.4 (29.9 s). Each ends on a
  CD sector boundary (a sector is 1/75 s) and is followed by the same
  sample value held for a moment. That is the mark of sectors the drive
  could not read, which the ripper filled with zeros. It is not the
  recording: a live recording's quietest moments still hold the hall's
  noise, never exact zeros in the middle of the music. Tracks 2 and 3 are
  clean. A CD is read from the centre outwards, so the damage (or dirt)
  is about a sixth of the way out from the centre.
- **Read again** with FFmpeg's strictest error correction (cdparanoia,
  "full"): it read the first 5:18 and then stayed at the damaged place
  for six minutes without getting further. **A second fre:ac rip** of the
  track (19 minutes, against 5 the first time: the drive retrying) was
  worse: silent in other places between 5:05 and 5:48, and past the
  damage it lost its place on the disc. From about 6:05 to the end it
  runs 6.56 s ahead, and its last 6.56 s are the opening of track 2. The
  first rip is in the right place: it agrees sample for sample with the
  second up to 5:05 and, allowing for the slip, from 6:05 to the end; its
  end runs straight into track 2; only its 29.9 s are missing. The drive cannot read 5:05–5:50 of this disc as
  it is. Both reads are kept, set aside.

**The checks** (`sepianod audio`, `cmd/sepianod/audio.go`), so a damaged rip
never becomes a piece:

1. **Before transcribing** a ripped WAV (`unreadableGaps`): exact-zero
   stretches of a second or more once the music has begun, and the same
   sound held unchanged for 20 ms or more (a stuck read). A track with
   either is renamed `… .unreadable.wav`, not transcribed, and the window
   says where and to clean the CD and convert it again. "Piano - convert
   a CD" then rips only the tracks that are missing (fre:ac's `-t`), so
   the set-aside track alone is read again. A later read that fails too
   is kept beside the first (`… .read2.unreadable.wav`), never over it:
   two reads of a damaged disc fail differently.
2. **Before adding** a transcription to the piano (`noteBurst`): the most
   notes that start within a tenth of a second. Damaged audio (clicks,
   bursts of noise) can transcribe as a storm of notes no pianist plays,
   which would hammer the action. More than 30 and the piece is not added
   (`-force` adds it anyway). On the owner's CDs the densest real moment
   is 11.
3. **`sepianod audio -check FOLDER …`** reviews ripped tracks and their
   transcriptions and changes nothing: "audio clean" or where it could not
   be read, and the densest burst of notes.

**What the owner can do** for the Paris track 1: clean the disc (a soft
cloth, straight strokes from the centre outwards, a little water or
isopropyl alcohol) and look at it under a light about a sixth of the way
out from the centre, then run "Piano - convert a CD" again; or try another
CD drive; or use the album from another source (a download, through
"Piano - convert recordings"). The first transcription, with its 30-second
hole, is hidden on the Pi and can be shown again meanwhile: the hole plays
as silence, nothing worse.

**After the owner cleaned the disc** (the same afternoon): a fre:ac rip of
track 1 took 3.5 minutes and had sound in the old hole, ending exactly into
track 2. But it was not right:
- every read since the cleaning has a new error once per turn of the disc
  (every 0.133 s at 5 minutes), from the start out to about minute 16,
  which the two rips before the cleaning did not have: most likely a
  streak or fine line from the cleaning, running out from the centre.
  Each read gets 15–25% of the sectors near 5:00 wrong, and slowing the
  drive (`-speed 1`, `-speed 4`) did not help;
- in the old hole the drive loses its place: reads land one turn of the
  disc (133 ms) or several turns (up to about 4 s) early or late, and some
  stay a turn off to the end of the read.

Tried on eight reads of 4:50–6:15 (kept beside the album in `_reads of
4-50 to 6-15 (2026-11-30)` with the analysis scripts): a sector-by-sector
vote (where 4 of 6 reads agreed they were right in all 599 known sectors,
but only 17% of the hole's sectors reach that) and following the music
from read to read as cdparanoia does (it stalled at 5:18.4: past there the
reads hold no common continuation). So the hole cannot be verified from
the disc as it is. The new rip is set aside too (`… .read3.unreadable.wav`).
Next: wash the disc (lukewarm water and a drop of washing-up liquid,
rubbed gently with fingertips from the centre outwards, rinsed, blotted
dry with a lint-free cloth, never wiped in circles) and rip again; or a
bought download of the album; or, as the owner offered, the missing half
minute from another recording of the same concert, matched in level and
time and joined at the edges.

**Washed, and done** (the same evening): the owner washed the disc. A
fre:ac rip of track 1 took 3 minutes. Its once-per-turn errors in the
early minutes remain, but the old hole now holds the right sound. The
referee was the official YouTube upload of the same recording ("October
17, 1988 (Live)", 38:24, on the artist's channel): only 5:00–6:10 of it
was taken. It is the same master as the CD (correlation 0.997, 7 ms apart,
no speed difference), so wherever a rip correlates with it at 0.99 or more
the rip holds the right sound (Opus coding keeps it from 1.0).
- The washed rip matched it every second from 5:19 to 5:52, but for
  50 ms at 5:33.05, where the third rip matched instead.
- It also showed the first rip wrong from 5:49.4 to 5:52.5: misplaced
  sound after the silence, which no check of the rips alone had caught.

The track now on the piano is the first rip, with 5:18.70–5:52.60 from the
washed rip (and that 50 ms from the third). No YouTube sound is in it. From
5:15 to 5:56 every 50 ms correlates with YouTube at 0.98 or more, with no
silence and nothing held. The splice scripts (`paris-fill.py`,
`paris-best.py`, `paris-ytcheck.py`) are kept with the reads.

**One row per track** (found the same day): the converter left a piece's
performance to its file name, so the tracks of CDs that MusicBrainz could
not name ("02 - Track 2" of the Ligeti CD and of the first Well-Tempered
Clavier disc) were taken for two renderings of one performance and folded
into one row of the Pieces list (the albums were right). Each converted
track is now its own performance (`perf_key` "audio|pianist|album|track",
set through `PATCH /pieces/{id}`, a field added for this); running the
converter again on a folder corrects pieces added before.

Run over every CD converted so far (Goldberg, both Well-Tempered Clavier
discs, Ligeti, Köln, Paris): only the Paris track 1 is flagged. Its first
transcription, made before the checks, was hidden on the Pi (nothing
deleted); the silent stretch had simply given no notes. Beyond these
checks, every piece that plays still goes through the strike limits and
the pedal speed limits (docs/LIBRARIES.md).

## From YouTube (2026-11-30)

The owner asked to be able to take recordings from YouTube for the piano,
to be used sparingly: YouTube's terms do not allow downloading.

- **Piano - convert from YouTube** (Desktop; `Convert-YouTube.ps1`): paste
  a link, either a video or a playlist for a whole album (a link already
  copied is filled in). The details are read with yt-dlp (title, artist,
  album; a playlist's videos as tracks) and shown in a box to check and
  change, like the CD's. Each video's audio (the best YouTube offers,
  usually Opus at about 140 kbit/s) goes as WAV to
  `%USERPROFILE%\sepiano\audio\YouTube\<pianist> - <album>\`, then
  `sepianod audio` transcribes and adds it in the collection **From YouTube
  (transcribed)**. Each piece's notes carry its link (`album.json`'s
  `source` and `sources`).
- **Single videos into one album:** type the same album and pianist for
  each video; each one after the first joins the album as its next track
  (`Merge-Album`), and a video already in it is not added again.
- The CD drive's check for unreadable stretches is off for YouTube
  (`sepianod audio -gaps=false`): a video of several pieces may hold real
  digital silence between them. The check for bursts of notes, which
  protects the piano's action, stays on.
- **Recording it as it plays** (the owner's idea, so that it feels like
  playing rather than downloading) was considered. It would take the same
  audio as yt-dlp, so it stands no differently with YouTube's terms, and it
  would be slower and lose quality through the PC's sound. So the audio is
  taken directly.
- **Tried** with Musopen's own upload of Chopin's Fantaisie-Impromptu
  (public domain, 5:30): details read and the box shown (confirmed by a
  timer, as in the CD box's test), the audio taken as 44.1 kHz WAV,
  transcribed in 1:31, checked (densest moment 6 notes in 0.1 s), added to
  "Audio transcriptions (tests)" with its link in the notes. A video
  without music details gives the channel as pianist ("Musopen"): the box
  is where to correct it.
- yt-dlp is installed with WinGet (`yt-dlp.yt-dlp`, by
  `Install-AudioTools.ps1`). YouTube changes often; when it stops working:
  `winget upgrade yt-dlp.yt-dlp`.

### The pianist's name from YouTube (2026-12-09)

Jeremy Denk's Brahms came onto the piano with "WQXR" (the channel) as its
pianist. The box keeps whatever is typed in any field (checked: both
converters' boxes, every field, `deploy/windows/Test-ConvertBoxes.ps1`), and
the details file showed the album and composer as typed; the pianist field
had been left as the box filled it in, from the channel's name. So:
- a video with no artist named takes the pianist, composer and piece from
  its title when the title says who plays ("Jeremy Denk Performs Brahms
  'Intermezzo in B minor, Op 119, No 1'", "Yuja Wang plays Chopin: Ballade
  No. 1"; `Read-Title`), and leaves titles that do not alone;
- otherwise a pianist that is only the channel's name is shown in yellow,
  with "type the pianist's own" above it, until it is changed;
- the window says what is saved ("Saving as: pianist …").

`Test-ConvertBoxes.ps1` runs both boxes unseen (transparent, closing
itself after 5 s) and the title reading; run it after changing either
script. The PC's `Convert-YouTube.ps1` was replaced (the old one kept as
`Convert-YouTube.before-20261209.ps1`).

### Only part of a video (2026-12-10)

The owner: "transcribe only certain portions ... setting the start and
end time. It should default to all, but allow me to change them."
- For one video, the details box has **Part: from ... to ...** under the
  composer, filled in with the whole video (0:00 to its length). Typing
  other times takes only that stretch: minutes and seconds (1:35),
  seconds (95) or hours too (1:02:03), with a fraction if wanted (1:35.5).
  A start past the end, an end past the video or before the start keeps
  the box open, saying why in red at the top. A playlist has no part
  (each video whole). From the command line: `-Start 1:35 -End 4:10`.
- The whole audio is taken into a temporary folder of its own, then cut
  on the PC to that stretch, to the sample, with 20 ms fades so the cut
  makes no click (`Cut-Audio`, FFmpeg); only the stretch goes into the
  album's folder.
- The track's link records the part, and so does the piece's notes:
  "Audio from https://www.youtube.com/watch?v=...&t=95s (from 1:35 to
  4:10)." The link opens the video at the start. Another part of the same
  video, given the same album and pianist, joins the album as another
  track; the same part again is not taken twice.
- Tested (`Test-ConvertBoxes.ps1`, unseen, all 37 checks pass): a part
  typed is kept, the box left as filled in takes the whole video, an end
  before the start keeps the box open; times read and written; a part
  written into a link and read back; a 10-second tone made on the PC cut
  from 2.5 to 5.5 s comes out 3.0 s. Nothing was downloaded for the test.
  The PC's `Convert-YouTube.ps1` was replaced (the old one kept as
  `Convert-YouTube.before-20261210.ps1`).

## Straight to SE, no MIDI (2026-12-07)

The owner: "We absolutely need to skip MIDI and go directly to SE … if we
have the capability of capturing the results earlier in the process and
creating SE files directly before it's become MIDI, then that is a much
superior result."

What Transkun does inside (read in its code, `ModelTransformer.py`):
- It listens in frames of 1024 samples (23 ms), then places each note's
  start and end inside its frame: the times come out to a fraction of a
  millisecond. Its MIDI writer then put them on a grid of 0.52 ms (960
  ticks a beat at 120 a minute), and our MIDI import rounded them again
  to the SE clock's 1.25 ms.
- For loudness it gives every note a probability for each of 128 levels
  (its scale is the Disklavier recordings' MIDI velocity, which it learned
  from), then kept only the likeliest level ("hamming"). Our import took
  that whole number through the Disklavier curve to the SE scale and
  rounded it again.
- Pedals: it finds the damper and the soft pedal down or up, nothing in
  between (written as 127 or 0).

Now (`cmd/sepianod/transkun_notes.py`, embedded in `sepianod` and run with
Transkun's own Python; `se.FromFound`):
- the notes are taken as Transkun finds them, before its MIDI writer, and
  kept beside the recording as `NAME.notes.json` (start and end in
  seconds, key, loudness), in place of the `.mid`;
- loudness is Transkun's weighted estimate over all 128 levels, with its
  fractions (its own "mse" choice), in place of the likeliest whole level;
- each time is rounded once, to the SE clock; each loudness goes through
  the Disklavier curve and is rounded once, on the SE scale; each pedal
  goes down and up at the nearest SE pedal sample (10 ms damper, 20 ms
  soft);
- the SE files go to the piano; no MIDI file is written or stored.

The note finding is Transkun's own, unchanged: the same notes are found.

**Gould 1955 converted again this way** (2026-12-07, from the rip kept on
the PC; 22 minutes for the 32 tracks), measured against Zenph's
re-performance as before (`sepianod compare`'s measures):

| | through MIDI (2026-11-29) | straight to SE |
|---|---|---|
| notes found / invented | 99.7% / 0.6% | the same notes |
| onset error, median per track | 4 ms | 4 ms |
| loudness correlation with Zenph, median per track | 0.67 | 0.68 |
| loudness levels in the Aria (SE values used) | 57 | 177 |
| the same note's time, the two versions | | within 0.26 ms |
| the same note's loudness, weighted against likeliest | | 0.32 of a level on average, at most 1.8 |

So Transkun is rarely unsure between levels: its weighted estimate lies
close to its likeliest level, and the loudness steps are now fine, but
the agreement with Zenph's loudness hardly changes. The "a little
erratic" loudness the owner heard is Transkun's own estimate, not the
rounding. Nothing is thrown away any more, so any better estimate of
loudness (a better model, or one taught on this piano's own recordings)
reaches the piano whole.

**The rips are kept, as FLAC** (the owner's choice, 2026-12-07: "Go with
FLAC - we can always do a disk cleanup later"). Keeping the audio is what
let the Goldberg be transcribed again without the CD; a better
transcriber one day needs it too. Once a recording is transcribed,
`sepianod audio` compresses its WAV to FLAC beside it (FFmpeg, level 8)
and removes the WAV only after both decode to the very same samples
(`keepAsFLAC`; `-flac=false` keeps WAVs). About 300 MB a CD instead of
600. Convert-CD and Convert-YouTube count a track's FLAC as already
there, so nothing is ripped or downloaded again. The set-aside reads of a
damaged track are kept the same way. Done for every rip on 2026-12-07:
4.7 GB of WAV became 1.7 GB of FLAC (112 files, each checked); the
Goldberg, a mono recording, went from 389 to 118 MB. The one WAV left is
an untranscribed test download (`audio\test\YouTube`).

**`sepianod audio -replace`** converts a recording already on the piano
again: the new piece takes the earlier one's details as corrected on the
piano (title, track, pianist, composer, performance, and the notes after
their first sentence), found by album and source file in the collection;
the earlier one moves to "ALBUM (old conversion, through MIDI)", hidden,
never deleted. For a folder whose own album name differs from the
piano's, give `-album` as the piano names it.

On the Pi: the new version is the album "Johann Sebastian Bach: Goldberg
Variationen" (collection "My CDs (transcribed)"); the 32 pieces made
through MIDI were moved to "… (old conversion, through MIDI)" and hidden,
not deleted (Library → Pieces → Hidden shows them). Their `.mid` files
are still beside the rip on the PC; the new `.notes.json` files sit with
them. `album.json` there now names Glenn Gould and Bach, as the pieces on
the Pi were corrected by hand.

## Better loudness from audio: three transcribers, two answer keys (2026-12-07)

The owner asked whether the converter's loudness could be better ("as
good as it can be out of the gate"), and approved trying two more
transcribers. A first idea, evening each note's loudness 30% toward the
notes around it, was dropped: "this is classical piano for the most part
... these sudden changes or tonality differences could be an important
part of the interpretation." It cannot tell an accent from an error, and
it would pull a melody toward its accompaniment. It survives only as a
measure (`sepianod compare -even`).

**The transcribers** (on the PC, in `%USERPROFILE%\sepiano\tools\amt-compare`,
apart from the converter; scripts there):
- Transkun 2.0 (the converter's);
- Kong et al.'s high-resolution transcription (ByteDance, 2021; the model
  behind ATEPP and GiantMIDI; `piano_transcription_inference`, its 172 MB
  model from Zenodo), its loudness kept with fractions;
- Sony's hFT-Transformer (ISMIR 2023, the best published loudness scores
  on MAESTRO; its 20 MB model from Sony's GitHub, loaded through a
  restricted unpickler), loudness its weighted estimate as Transkun's.
  Aria-AMT was left out: it needs an NVIDIA graphics card.

**The answer keys.** `sepianod compare -pairs` compares a transcription's
notes (as the converter would make them) with SE files on the PC:
- **Zenph's Rachmaninoff Plays Rachmaninoff** (the owner's CD, 26 tracks:
  the 13 pieces twice, two recordings of the same playing), recorded on
  the owner's own piano playing Zenph's files; the owner's 13
  `…Steinway_SED133291.kb` files are what played. The exact answer.
- **Gould's 1955 Goldberg** (the owner's CD) against Zenph's re-performance
  of it: Zenph's file is itself a reading of the 1955 tape.

| | Rachmaninoff (exact) | Goldberg 2007 stereo | Goldberg 2007 binaural | Goldberg 1955 |
|---|--:|--:|--:|--:|
| Transkun: loudness agreement, note by note (median track) | **0.946** | **0.866** | **0.849** | 0.674 |
| Kong | 0.918 | 0.821 | 0.784 | 0.653 |
| Sony hFT | 0.886 | 0.830 | 0.786 | 0.638 |
| Transkun + Kong, averaged | 0.944 | 0.863 | 0.839 | 0.670 |
| all three, averaged / middle value | 0.934 / 0.934 | 0.863 / 0.860 | 0.830 / 0.820 | 0.665 / 0.659 |
| the transcribers with each other | 0.94–0.96 | 0.92–0.93 | 0.90–0.92 | 0.92–0.93 |
| notes found / invented: Transkun, Kong, hFT | 96% / 0.3%, 94% / 3.2%, 94% / 1.2% | 99.7% / 0.1%, 99.4% / 0.7%, 99.6% / 0.7% | 99.7% / 0.1%, 99.4% / 0.9%, 99.5% / 2.0% | |
| notes an octave off: Transkun, Kong, hFT | 16, 116, 73 | 0, 4, 0 | 0, 1, 2 | |
| release error, median: Transkun, Kong, hFT | 19, 131, 109 ms | 6, 8, 7 ms | 6, 8, 7 ms | |
| loudness jumps note to note: the reference, Transkun | 17%, 19% | 8%, 11% | 8%, 10% | 8%, 13% |

The 2007 Goldberg is Zenph's re-performance (the same files as the 1955
column's reference) played on another piano in Toronto's Glenn Gould
Studio and recorded well: Sony Classical's official upload, compressed
for YouTube, against Zenph's Steinway rendering. With a good modern
recording the same notes agree at 0.87 instead of 0.67.

What it says:
- **Transkun is the best of the three on every measure**, and averaging it
  with the others does not help. The converter stays as it is.
- **On a modern recording of this piano its loudness is close to the
  truth**: 0.95 note by note, the same in both recordings of each piece
  (0.96 and 0.95); onsets within 2 ms; the Disklavier curve lands on this
  piano's own scale (median 119 against Zenph's 111; loudest 1% 43
  against 51; softest 1% 277 against 273).
- **The jumps from note to note are the music.** Rachmaninoff's own
  playing jumps 17% from a note to the one before it in its voice; the
  transcription 19%. Evening them out would have flattened the playing.
- **The Goldberg's weak agreement is mostly Zenph's reading of the 1955
  tape**: the three transcribers agree with one another at 0.92, far more
  than any of them with Zenph. What remains to gain is in old or poor
  recordings, where no answer key exists.

**The damper pedal's timing** (`sepianod compare` now reports it: each
time the reference's damper passes the middle, 128, where the dampers
leave or meet the strings, the test's nearest pass the same way):

| Damper changes against Zenph's files | found within 0.3 s | presses | releases | typical offset | invented | agree (time) |
|---|--:|--:|--:|--:|--:|--:|
| Rachmaninoff (this piano), Transkun | 84% | 12 ms early | 32 ms late | 27 ms | 3% | 94% |
| Rachmaninoff, Kong | 91% | 11 ms early | 29 ms late | 28 ms | 11% | 94% |
| Goldberg 2007 (stereo), Transkun | 72% | 11 ms late | 10 ms late | 23 ms | 0% | 98% |
| Goldberg 1955 tape, Transkun / Kong | 75% / 85% | 13 / 26 ms late | 65 / 66 ms late | 84 / 81 ms | 70% / 75% | 86% / 82% |

On a modern recording Transkun's pedal is right 94–98% of the time and
almost never invents a change; the light changes it misses are mostly
brief touches. Its releases come 10–30 ms late (depending on the
recording; a fixed correction would be a guess) and its presses within
about 12 ms. Kong finds more changes but invents more: no better overall.
The 1955 tape's resonance is heard as pedal, by both. (Zenph's files are
played with the damper 22 ticks early, section 11 word 2, so the pedal's
sound is where the file puts it.)

Zenph's 2007 Goldberg was taken from Sony Classical's official uploads of
the re-performance (stereo and binaural, downloaded with the owner's OK to
the study folder only). The binaural version (two microphones in a
dummy head) gives a little less than the stereo one for every
transcriber, and the order is the same everywhere: on four recordings,
Transkun first, no average better.
Nothing in this study was added to the piano; everything lives in
`%USERPROFILE%\sepiano\audio\_study`.

## Listening tests: the piano recorded with an iPhone (prepared 2026-12-08)

The owner: "doing some audio (iPhone) recording and comparisons could
prove useful - simply audio analysis". The best pair to compare: a Zenph
original for this piano, and our transcription of Zenph's own CD of it,
recorded on this piano. The CD's sound came from those files on this
piano, so the two should sound the same; whatever differs is what the
converter loses.

**On the piano** (added 2026-12-08, with the owner's OK; nothing
replaced): the album "Listening test: Rachmaninoff Plays Rachmaninoff
(transcribed from Zenph's CD)", collection "Listening tests", 13 tracks:
Transkun's transcription of the CD's first recording of each piece (the
same notes measured above, 0.95 against Zenph's). The originals are the
album "Rachmaninoff" (Zenph's `…Steinway_SED133291` files, rendered for
this piano). Good pieces to start with: the Prelude in C-sharp minor
(3:45, from a whisper to the loudest chords), Daisies (2:16, delicate),
Liebesleid (4:23, singing).

**Recording, for each piece both versions, one after the other:**
1. The same volume for both (Now Playing's level "As recorded"; leave it).
2. The iPhone on a stand or a chair about 2 m from the piano, at ear
   height, its bottom edge (the microphone) toward the piano; it stays
   exactly there for both takes, and so does the lid.
3. Voice Memos, with Settings → Voice Memos → Audio Quality: Lossless.
4. Start recording, wait two seconds, start the piece in the app, let it
   finish and ring out, stop. A quiet room; no talking.
5. Name them, e.g. "Prelude original" and "Prelude transcribed", and put
   them on the PC (Voice Memos → Share → Save to Files → OneDrive, e.g.
   Desktop\Listening tests).

The converted piece plays as any converted CD does: with its
collection's loudness map (measured once the album was added) and the
pedal ramps. For a second round, the map can be switched off for
"Listening tests" (Piano → Fit by collection) to hear the transcription
as it is.

**The comparison** (`%USERPROFILE%\sepiano\tools\amt-compare\scripts\listen_compare.py`,
run with that folder's Python):
`python listen_compare.py "Prelude original.m4a" "Prelude transcribed.m4a"`
lines the two recordings up by their attacks (and checks they keep the
same speed), then reports loudness over time in 100 ms windows (how alike
the curves are, the overall level difference, each one's dynamic range,
the 5-second stretches that differ most), the tone in each octave band,
and, note by note, both recordings transcribed by Transkun and compared
as above (notes, timing, loudness agreement, the damper pedal); a chart
(`loudness.png`) and the report go in a `comparison` folder beside the
recordings.

**A baseline, from the CD itself:** its two recordings of the same
Liebesleid performance (tracks 1 and 14, two microphone set-ups) compared
with the tool. Lined up 0.26 s apart, no drift; loudness curves agree at
0.914, 2.1 dB apart overall, dynamic ranges 19.6 and 21.4 dB; the tone up
to 6 dB different by octave band (63 Hz, 2 to 8 kHz): the microphones
alone. Note by note: 99.2% of the notes found, loudness agreement 0.979,
95% of the damper changes within 17 ms typically. So between the original
and the transcription, recorded from one fixed place, differences beyond
these are the converter's. (Checked first on a copy shifted 3.2 s and
6 dB quieter: −3.20 s, −6.0 dB, 0.999, the tone identical; a copy 0.1%
faster is flagged as drifting.)

The study's scripts (the two other transcribers' runners, the averaging
analysis, this comparison, and the batch scripts) are kept in
`deploy/windows/study/`; on the PC they run from
`%USERPROFILE%\sepiano\tools\amt-compare\scripts`.

## What the piano's own recording showed about transcription (2026-12-08)

The first listening test (docs/LISTEN.md, "In depth") played Zenph's
originals and our transcriptions of Zenph's CD on this piano and
recorded them. Four consistent problems in the transcriptions, all
correctable at playback or conversion except the second:

1. Transkun's **soft pedal** is invented: 35% of the Rachmaninoff CD
   where the files had 0.1%, 43% of the Goldberg where Zenph's Steinway
   files have none, never at the same moments; and it is heard (duller,
   a little softer). Every conversion here has it (14–74%).
2. **Fast repeated notes** on a key still sounding are merged (the
   Étude-tableau Op. 33 No. 2 loses 17% of its notes). All three
   transcribers do this.
3. The **treble** is struck harder than the rest (13–37% from C5 up),
   heard +0.3 to +1.5 dB; in both CD studies and with all three
   transcribers.
4. The **damper** is held longer (lifts 30–55 ms late, presses 10–30 ms
   early, 10–25% of lifts missed) and always fully down.

**Put right as they play** (2026-12-09, the owner: "Yes, all three";
`piano/transkun.go`, in `api.fitPiece` after the loudness map): pieces
`sepianod audio` made (`library.Piece.FromTranskun`: grade transcribed,
"(Transkun)" in the grade's reason or the notes' first line; not edited
copies, not the datasets' transcriptions) play with
- the soft pedal let up throughout;
- the treble softened, `TrebleFactor` on the SE velocity: 1 below B4, a
  ramp at B4 and C5, ×1.094 from C♯5 to C6, then 1.5% more a key, at most
  ×1.39 (C7 ×1.31). Fitted key by key to both CD studies (ln of Zenph's
  velocity over Transkun's, against the middle octave: +0.08 to +0.11 from
  C5 to B5 on both, then +0.11, +0.16, +0.19, +0.23, +0.27 by thirds to
  D7); the bass is left as it is (the two CDs disagree there);
- the damper retimed: each lift 40 ms earlier and each press 10 ms later
  (a press kept at least 60 ms; only an on-or-off damper, as Transkun's
  is). Against Zenph's damper on 58 pieces (the 26 Rachmaninoff tracks
  and the 32 Goldberg variations) that agrees best: Transkun's lifts are
  18 to 47 ms late, 31 typically, its presses 15 ms early; agreement
  91.6 → 93.4% on the Rachmaninoff, 84.1 → 85.6% on the Goldberg.

Each has a switch on Piano → Fit by collection ("Transcriptions of your
recordings"; `PUT /loudness` `audio`), so the owner can hear before and
after. Missed repeated notes cannot be put back at playback.

**Loudness on Transkun's own scale** (2026-12-09, the owner: Jarrett's
Over the Rainbow from YouTube "has some very jabby notes that don't sound
right"). The cause was the loudness map: it moves each converted
collection's spread of loudness onto the Zenph files' (docs/LIBRARIES.md),
which suits a source with its own scale (a Disklavier, a roll). "From
YouTube (transcribed)" is four quiet Jarrett pieces: its middle (SE 168)
went to the Zenph files' middle (91), nearly twice the hammer speed, and
its loudest notes to 24, the piano's loudest: in Over the Rainbow 23 notes
played louder than 99% of the Zenph files' notes. Yet Transkun's loudness
is Zenph's already, note for note: on the Rachmaninoff CD (57,590 notes
matched) Transkun's 68, 86, 115, 146, 187, 243 are Zenph's 67, 85, 108,
134, 177, 230; only its loudest run louder (37 for Zenph's 48, 48 for 54).
So the owner's transcriptions now skip their collection's map and take
`piano.TranskunVelocity` (those figures, on a log scale), the same for all
of them: Over the Rainbow's middle stays at 154, its loudest at 44, one
note above fortissimo. A switch, "Loudness as recorded", keeps the map
instead. Gould's Goldberg agrees in the middle (85 → 88, 112 → 115) and has
its loud end softer still (50 → 66), from a 1955 tape.

## Notes the transcribers miss: repeats and trills (2026-12-10)

The owner asked for research into "recovering the quick re-strikes that
every transcriber misses", with the idea of using the sheet music.
Scripts: `deploy/windows/study/repeats/` (run with the `amt-compare`
venv's Python; Zenph's notes dumped with `notesdump.go.txt`).

**What is missed.** Against Zenph's files, on both CDs (the Rachmaninoff,
recorded on this piano, 26 tracks; Gould's Goldberg, 32), by how soon the
same key was struck before:

| Same key struck … before | Transkun | Kong | hFT |
|---|---|---|---|
| under 0.10 s | 49% found (487 of 996) | 53% | 45% |
| 0.10 to 0.15 s | 87% | 86% | 83% |
| 0.15 to 0.20 s | 93% | 90% | 88% |
| 0.5 s or more | 98% | 96% | 97% |

(the Rachmaninoff; the Goldberg has almost no such repeats). No
transcriber does better: changing transcriber does not help.

**What they are.** Of the quick repeats missed, most are **trills**: two
neighbouring keys alternating. The Étude-tableau Op. 33 No. 2's 448
missed notes of this kind are a pianissimo trill, C5 and C♯5 each struck
every 0.09 s (22 notes a second), at velocity 275 (as soft as the piano's
own files go); Transkun catches a few C♯5s and almost no C5s. Daisies:
31 more. Repeats of one key matter mostly in Mendelssohn's Scherzo (76),
Liebesfreud (25) and the Moment musical (24). The other misses (about
1,400) are soft notes inside dense, fast passages.

**Why the sound cannot give them back.** At the true moment of a missed
re-strike the key's partials rise 0.6 dB (median) against 2.3 dB for the
notes found; in the trill passage the keys' sound shows no more 6–16 Hz
pulsing than in passages without a trill. Two detectors were tried and
scored against Zenph's files:
- a fresh attack at the key's partials inside or between its notes (no
  other note sharing them starting then): at most 1% of what it added
  was right;
- completing a figure (a gap of twice the key's quick step holds a
  missed strike): 14% right, 10% of the missed repeats found.
Neither is usable. The notes are nearly silent in the recording: soft
strikes of strings that are still sounding, under the pedal.

**The way that can work: the score** (the owner's idea). A trill or a
repeated note is written in the score; the recording gives the timing
and loudness around it. Plan, not built:
1. a public-domain machine-readable score for the piece (ASAP's 235
   MusicXML scores are on the PC already; Mutopia, KernScores and the
   PDMX collection hold many more; IMSLP's PDFs only through optical
   reading, less reliable);
2. the score lined up with the transcription (as `align/` lines a piece
   up within a set);
3. a written note the transcription lacks put back where its neighbours
   place it, at their loudness, when the recording does not contradict
   it (some sound at the key then); a written trill played at the speed
   the transcription's own notes show; restored notes marked, with a
   switch to hear without them.
The owner's caution stands: a performer may not play as written (a
trill's speed and its first note, an ornament left out). Only what is
written and not contradicted would be added, at the performer's timing;
dynamics from the recording, not the markings. No machine-readable score
of the Rachmaninoff CD's pieces is on the PC yet, so the first test needs
one (the Étude-tableau Op. 33 No. 2, published 1914, is in the public
domain).

## Notes from the score: first results (2026-12-10)

The owner: "Yes, start it". Scripts: `deploy/windows/study/score/` (the
`amt-compare` venv's Python: pretty_midi, librosa).

**The test, with nothing downloaded.** ASAP (on the PC) holds 235 scores
and 1,067 recorded performances of them (MAESTRO's: every note the
pianist played). Transkun's misses were measured as a model on the
Rachmaninoff CD (`dropmodel.json`: by kind and softness; the softest
quarter of notes: trill notes 51% missed, quick repeats 19%, after a
short gap 14%, others 6%; the loudest quarter: 0 to 13%), applied to 120
performances (3,283 notes dropped of 126,556, 2.6%), then put back from
the score and scored against what was dropped.

**Lining the score up.** Matching notes by a running time map found only
64% of the written notes in the playing; dynamic time warping on onset
piano rolls (librosa) finds 97.5% (a typical performance 98.4%), in 0.3 s
a piece. The scores and the playing agree closely; the 2.5% that do not
are mostly the score files' own: notes held over by a tie written as a
second note (51%), grace notes and ornaments (21%); then the pianist's
timing (5%) and notes played elsewhere or not at all (23%).

**Putting notes back** (a written note the transcription lacks, placed
between its matched neighbours; not beside an unmatched note of its key
within 0.25 s, which is it played early or late; tie-like and grace
notes skipped):

| Rule | Added | Right | Dropped notes recovered |
|---|---|---|---|
| neighbours only | 4,981 | 56% | 86% |
| + chord-mates or the key's neighbours found | 3,432 | 63% | 66% |
| + no tie-like or grace notes | 2,341 | **80%** | 57% |
| the same, without the neighbours rule | 2,930 | 79% | 71% |

Right ones land 9 ms (median) from where the pianist played them. By
kind: soft notes in dense passages 64 to 80% recovered, notes after a
short gap 54 to 66%; **trills and the fastest repeats almost none**: the
score files hold a trill as one note with its sign, and the tie rule
skips real repeats.

**What it needs next.**
1. The scores as MusicXML, not their MIDI: ties, grace notes and trill
   signs are marked there (ASAP has them), so tied notes are never struck
   again, real repeats are kept, and a written trill is played out at the
   speed the transcription's own notes show. Testable on ASAP as above.
2. A real test with a recording: a piece with Zenph's notes, its CD and a
   score. The Goldberg has the first two; the Open Goldberg Variations'
   score is public domain (CC0) but its editable files are on
   MuseScore.com (an account; reported damaged from variation 26). The
   Étude-tableau's score is a PDF (IMSLP, Musopen): optical reading first.
   The recording should then confirm each restored note (some sound at
   its key), which the simulation cannot.
3. Then into the converter, for pieces whose score is found: restored
   notes marked, with a switch.

## Notes from the score: the full scores (MusicXML) (2026-12-10)

The owner: "Yes, continue". `xmlscore.py` reads ASAP's MusicXML scores:
each struck note, repeats and first and second endings played out, and
what the MIDI copies lose: a tie's continuation (never struck again),
grace notes, and trill, mordent, turn and tremolo signs (106 of ASAP's
scores have written trills, 5 tremolos). Played out, 83 scores give the
same notes as ASAP's MIDI copies within 0.5%, 136 within 10%; the rest
differ in the repeats taken. Lined up with the playing, they find as many
written notes as the MIDI copies (98.4% against 98.6%).

**Tried as before** (Transkun's misses applied, then put back; 160
performances, 283,056 notes, 8,342 dropped; `restore3.py`, `same160.py`,
`tight3.py`):

| | Right | Dropped notes recovered |
|---|---|---|
| the score MIDI, tie-like and grace notes skipped | 47% | 47% |
| MusicXML (ties and grace notes known) | 49% | 66% |
| MusicXML, without Balakirev's Islamey | 71% | 73% |
| the same, timing rules tighter | 76% | 59% |

The 80% of the first results was that set of pieces, not the method: by
composer here, Bach 76 to 80% right, Beethoven 63 to 70%, Islamey 23 to
29% (its fast repeated notes; the score and the playing slip apart).
MusicXML brings back far more of the quick repeats (65%) and soft inner
notes (75 to 85%), since real repeats are no longer mistaken for ties.

**Why the wrong ones are wrong** (`whywrong3.py`): the pianist played
that note 0.15 to 0.5 s from where it was put (22% of all added: the
timing between matched notes is not even in fast passages), 0.5 to 2 s
away (15%, mostly Islamey), a kept note close by (6%), or not at all
(6%: a pianist's change).

**Written trills played out** from the transcription's own trill notes
(their rate and phase): 19% within 60 ms. Not usable; the trill notes
Transkun keeps are too few to set the phase.

**What this means.** The score alone gets about three in four added
notes right on most music; the owner's target is nine in ten or better.
The remaining step needs the recording: a note the score says is there,
confirmed where a second transcriber (Kong's, whose onset threshold can
be lowered) hears even a weak strike at that key and time. That is
"score-informed transcription", and it needs a real test: a recording,
its score, and an answer key. None of the owner's CD pieces with Zenph's
notes has an ASAP score (the Rachmaninoff CD's pieces are not in ASAP;
the Goldberg is not). Candidates: the Goldberg (Zenph's notes, both CDs;
a score from Mutopia or IMSLP, a download for the owner to approve), or
the Rachmaninoff Étude-tableau Op. 33 No. 2 (448 missed trill notes; its
score only as a PDF).

## Notes from the score: the first real test (2026-12-10)

The owner chose "Real score test" and approved the download: ten score
files from the Mutopia Project (CC BY-SA; 52 KB, kept in
`datasets\downloads\mutopia`, never in this repository): Rachmaninoff's
Prelude in C-sharp minor, Op. 3 No. 2, and the Goldberg's Aria and
Variations 1 to 8 (Mutopia has no more of it). Each against Transkun's
transcription of the owner's CD, with Zenph's files as the answer key:
the Prelude on the Rachmaninoff CD (recorded on this piano from Zenph's
files: exact), the Goldberg on Gould's 1955 CD. Scripts: `realtest.py`
(with `kongframes.py`, Kong's transcriber kept frame by frame: how
strongly it hears a strike begin at each key, 100 times a second).

**What there was to find.** Transkun missed 44 of the Prelude's 1,708
notes and 4 of the Goldberg tracks' 4,573. The score holds 41 of the
Prelude's 44 where they were missed, so it could supply nearly all;
Kong hears only 25 of them at all (the rest are too soft for either).
Missed notes are rarely a note held where it should have been struck
again (7% of Transkun's 2,205 misses on the whole Rachmaninoff CD,
`heldover.py`); most are simply absent: soft inner notes, quiet trills.

| Rule | Added | Right | Missed notes back |
|---|---|---|---|
| the score alone (as in the ASAP tests) | 43 | 35% | 31% |
| the score alone, looser | 100 | 34% | 71% |
| Kong alone, no score (its weak strikes) | 135 to 286 | 9 to 15% | 42 to 54% |
| **the score, confirmed by Kong** | **12** | **100%** | **25%** |

The last rule: a written note the transcription lacks, with two matched
neighbours on each side within a second, no note of its key in the
transcription within 0.3 s, and Kong hearing a strike begin there (0.1
or more; 0.3 when the transcription has the note an octave below at that
moment, whose overtone Kong otherwise takes for it), placed where Kong
hears the strike (timing 7 ms from Zenph's, median, against 14 ms
placed between neighbours). Kong's loudness for it agrees with Zenph's
as well as the neighbours' does.

On the Goldberg, where nothing was missing, it added **nothing** in any
of the nine tracks (the score alone added 5 to 25 wrong notes); on the
Prelude, 12 notes, all right. Without the score, Kong's weak strikes are
mostly wrong; without Kong, the score's notes are mostly the pianist's
own changes (Rachmaninoff spreads chords, moves hands apart and changes
octave doublings in his 1928 recording).

(A first version of these scripts handed the notes to the line-up in
key order rather than time order, so it started at the wrong moment;
corrected the same day. The final rule's results above are unchanged by
it; the score alone then adds more wrong notes in the Goldberg, 16 in the
ornamented Aria, all of them refused by Kong.)

**Not yet enough to build.** The owner's standard: only what improves
every piece and harms none. Two pieces, 12 notes, is a start, not that
proof. More test pieces need a recording, its exact notes and its score
together; the datasets on the PC have notes and scores but no audio. A
note put back inside a held note must also end the held one (the key
has to rise to strike again); built into the integration, not tested.

## Jarrett's Paris Concert: human transcriptions as a second opinion (2026-12-10)

The owner: published transcriptions of Jarrett's concerts, "a human doing
the work by ear ... worth a comparison". Downloaded with the owner's OK
(kept in `datasets\downloads\jarrett`, never in this repository): two
fan transcriptions from KeithJarrett.org, "October 17, 1988" by Erik
Bruchez (3 pages, the first 2 minutes) and an excerpt of "The Wind" by
Eirik Bakke (2 pages, from 0:36 to about 3:15). The Köln Concert has no
free file (Schott's authorized edition is sold in print; MuseScore needs
an account).

**Reading PDF scores.** Audiveris 5.11 (free, open source, from its
GitHub releases; the owner's OK) unpacked into
`%USERPROFILE%\sepiano\tools\audiveris\app` without running its
installer: `Audiveris.exe -batch -export -output DIR FILE.pdf` writes
compressed MusicXML (`.mxl`, read by `xmlscore.py`) in about 25 s for two
pages. On "The Wind" it read key signature, clefs and notes right, but
not the small "8" over the bass clef (the bass sounds an octave higher)
nor the time signature; both matter only for lining up.

**Lined up with Transkun** (`jarcheck2.py`, `jarbars.py`): "October 17"
from the start, 78% of the written notes in Transkun's and two thirds of
Transkun's written; "The Wind" from 0:36, 52% and 42%. Human
transcriptions of an improvisation simplify: voicings, inner notes,
rhythms.

**Second opinion** (`jarrestore.py`, the final rule of the real test):
the transcribers wrote 73 and 66 notes, in places the rule accepts, that
Transkun lacks; Kong hears a strike begin at only 3 of them (The Wind
1:06.5 C4, inside a note Transkun held; October 17 0:28.4 G2 and 1:48.3
G5). Transkun's notes that neither the transcriber wrote nor Kong hears
begin: 7 and 10, softer than the rest. So these transcriptions mostly
differ from the recording, not from Transkun: they would not improve the
converter, and they are not an answer key. The Rachmaninoff CD, whose
answer key is exact, stays the yardstick.

## Sokolov's Brahms Op. 117 No. 2 against its score (2026-12-10)

The owner: "A nice Sokolov performance from YouTube was butchered by the
translater - please check the score from the Brahms - we need to find a
way to fix the wrong notes, and add the missing notes." The score: a
Breitkopf & Haertel edition of about 1930 (rowy.net), downloaded by the
owner (IMSLP now puts a "verify you are human" check in front of every
download, which only a person may pass), read by Audiveris. Scripts:
`deploy/windows/study/score/sokolov/`.

**Ruled out first.**
- *Tuning.* The recording plays 15 to 45 cents sharp (an old tape run
  fast, or a sped-up upload), at times nearly half a semitone. Slowed
  back by 20 and 35 cents and transcribed again, Transkun's notes did not
  change (1,189 of 1,194 the same, none moved a semitone): it copes with
  tuning by itself (`retune_compare.py`).
- *Loudness.* Played through `TranskunVelocity`, the notes span the same
  range as the Rachmaninoff Etude-tableau (middle 136 against 137; almost
  none too soft to sound).
- *Transkun's pitches.* Kong's transcriber, heard independently, agrees:
  it hears no strike at only 24 of Transkun's notes, and Transkun lacks
  only 28 of Kong's clear strikes (`twohear.py`).

**Reading the score.** Audiveris read the key, clefs and notes, but the
rhythm wrong in 56 of the 85 bars (32nd-note arpeggios, grace notes,
notes across the staves), and it missed some of the right hand's changes
into bass clef (bars 32 to 34 read more than an octave low). Each bar is
now held to its written 3/8 with its notes spread in proportion, and the
line-up starts at the first real music (a stray sound at 0:08.5 had put
bar 1 ten seconds early): Transkun then agrees with 69% of the written
notes, and in the 61 bars read well with 85 to 100% in most.

**Where Transkun and the score disagree**, Kong decides (`vsscore.py`):
- a semitone apart: Kong hears Transkun's pitch 38 times of 39 (the
  reading's double flats and accidentals were wrong, not Transkun);
  an octave apart: Transkun's 10 of 12;
- written notes Transkun lacks that Kong hears struck: 37, and one
  re-strike inside a note Transkun held;
- Transkun's notes neither written nor heard by Kong: 9, and the stray
  loud F-sharp at 0:08.5 before the music (Kong hears nothing there);
- **written notes neither transcriber hears**: 106 in the bars read well
  (12% of their notes), mostly soft middle-register notes inside chords
  and arpeggios under the pedal. This is the "missing notes" the owner
  hears, the same weakness as the Rachmaninoff Etude-tableau's; only the
  score can supply them, and nothing in the recording can confirm them.

**A corrected copy** (`correct.py`): the stray note and the 9 out, the 38
in (at Kong's strike, loudness from the notes around, a held note of the
key ended just before), Transkun's pitches kept. Prepared as the album
"Grigory Sokolov - Brahms Intermezzo Op. 117 No. 2 (corrected from the
score)" beside the first in `audio\YouTube\`, to compare by ear; checked
with `sepianod audio -check` (densest moment 6 notes in 0.1 s).

**On the piano** (the owner: "Yes, replace what is there with the
corrected copy"): the corrected piece (`8x6dnyy5`) took the first one's
title, album, track and performance; the first (`yq7vdmbm`) moved to
"... (before the score correction)", hidden. Nothing deleted. (`sepianod
audio -replace` only replaces conversions made through MIDI, so this was
done by hand through the API.)

**The 106 soft inner notes** (the owner: "doesn't the score reveal more
that is missing?"): yes; they were held back only because nothing in the
recording confirms them, and a misread score adds wrong notes. Screened
(`vsscore.py`): 29 left out whose sharp or flat clashes with what is
played around them (a misread accidental, about one note in 25 here), 16
inside a note held (a tie missed), 12 with a note of the key within
0.3 s, 2 without matched neighbours close by. The other 47 go between
their matched neighbours at the soft end of the loudness around them
(`addscore.py`), as a second copy, "... (with inner notes from the
score)", prepared on the PC and checked (6 notes in 0.1 s at most).
Added to the piano as its own album to compare by ear (the owner: "Add
it to compare"; `cru9x48j`, its own row): searching "sokolov 117" lists
it beside the corrected copy (`8x6dnyy5`).

**Heard at the piano: worse.** The owner: "the new version is worse -
the inside chords are not right, made up notes are present. So, whatever
has happened overall is worse." The inner notes taken from the score
alone are wrong too often: a score read by a program (here an old,
dense engraving: one accidental in 25 misread, ties and clef changes
missed, the rhythm misread in 56 of 85 bars) cannot be trusted note by
note, and the screens for misread accidentals and ties did not catch
enough. That version is hidden (`cru9x48j`, kept). **Lesson: a note is
never added on a score's word alone.** Only notes the recording itself
confirms (Kong hearing the strike) can be considered, and even that rule
waits for the exact test on the Rachmaninoff CD before it goes into the
converter.

**The corrected copy, heard at the piano: better than the original**
(the owner, 2026-12-10 evening, played from the app at their request:
"Better than original"). It is the original with the stray note before
the music and 9 notes neither written nor heard taken out, and 38
written notes Kong hears struck put back; nothing from the score alone.
It stays in the album (`8x6dnyy5`); the original (`yq7vdmbm`) and the
inner-notes version (`cru9x48j`) stay hidden. The first evidence by ear
that the rule "the score proposes, the recording confirms" helps; the
exact test on the Rachmaninoff CD decides whether it goes into the
converter.

## Notes cut off at a pedal change (2026-12-10)

The owner, on Sokolov's Op. 117 No. 2 (the corrected copy): "a couple
notes got cut off abruptly - this is likely due to them not being caught
cleanly under the pedal - I'm wondering what manipulations may be
happening at the Pi, or on translation". What changes the timing between
the recording and the piano: Transkun's key releases and damper (heard
from the sound); on the Pi, the damper correction for transcriptions
(each press 10 ms later, each lift 40 ms earlier, at least 60 ms;
`retimeDamper`), and the speed limit, which ramps an on-or-off pedal over
about 80 ms centred on the change.

**Found** (`deploy/windows/study/score/sokolov/cutoff.py`): of 1,222
notes, 16 are let go by the piano with the dampers on the strings while
the recording sounds them on for 0.15 s or more (by Kong's frame-by-frame
reading), up to 2.6 s: 9 end just before Transkun's next damper press
(within 0.15 s: not caught under the pedal), 4 are held by Transkun's
pedal but not by the Pi's shorter press, 3 end with no pedal down at all.
None is a note added from the score. Transkun's pedal is up between
presses for 141 ms (median), 191 ms as the Pi plays it.

**"Hold the key until the pedal catches it" is not the rule.** On the
Rachmaninoff CD (`catchcheck.py`, against Zenph's exact key releases),
of 2,044 notes Transkun ends with the pedal up just before its next
press, the pianist let go before the press 87% of the time (Zenph lets go
3 ms after Transkun, median): clearing a note before the pedal comes back
is part of the pedalling. Holding every such note would blur far more
than it saves. The safe rule is the same as for missing notes: hold a
note into the pedal only where the recording shows it still sounding.

**Tested, and not built** (the owner: "Yes, build and test it";
`pedalcatch.py`). On the Rachmaninoff CD, each note's sound end on the
piano (the key up, or, the dampers lifted then, the pedal's lift; a new
strike ends it too) against Zenph's exact keys and damper (dumped from
the `.lp` files; down at 128 or more), 28,600 notes matched:

| As the piano would play it | Cut off (0.15 s or more early) | Blurred (0.15 s or more late) |
|---|---|---|
| as the Pi plays it now | 562 (2.0%) | 3,293 (11.5%) |
| without the Pi's damper shift | 364 | 3,618 |
| caught: on to where Kong hears the note end | 300 | 3,578 |
| caught: held into a press within 0.15 s, Kong 0.7 for 150 ms | 380 | 3,450 |
| the same, Kong 0.9 for 300 ms | 517 | 3,332 |
| the lift early, but never before a key let go then | 561 | 3,363 |

Every catch trades about one cut-off for one new blur: Kong's "still
sounding" cannot tell a key held into the pedal from the hall's sound
after the dampers fall. The Pi's damper shift (presses 10 ms later,
lifts 40 ms earlier) gives 198 more cut-offs and 325 fewer blurs than
none, the best balance found. So nothing changes; the 16 Sokolov notes
stay as they are. The larger error is the other way: 11.5% of notes ring
on too long against Zenph's, from Transkun's damper (held longer, lifted
late) and late key releases.

## Kong's damper pedal against Transkun's (2026-12-10)

The owner: "Yes, test it". Kong's transcriber reads the damper too
(`run_kong.py` keeps it in each `.kong.notes.json`). The same notes
(always Transkun's, what the converter plays) were scored with each pedal,
against Zenph's exact keys and damper, on two CDs with an answer key: the
Rachmaninoff CD (13 pieces, this piano, 28,728 notes matched) and Zenph's
2007 Goldberg (32 tracks, 17,793 notes; its stereo and its binaural
recording, which agree). Zenph's Goldberg damper was dumped from the `.lp`
files like the Rachmaninoff's, with a temporary program never committed.
Each note's sound end on the piano is compared with Zenph's: cut off or
ringing on by more than 0.1, 0.3 or 1 s, and the mean error (each capped
at 2 s). "Worse in" counts pieces whose mean error is larger than now.
Script: `deploy/windows/study/pedal/kongpedal.py`.

| Rachmaninoff CD | Cut off >0.1 / 0.3 / 1 s | Rings on >0.1 / 0.3 / 1 s | Mean error | Worse in |
|---|---|---|---|---|
| Transkun, as the Pi plays it now | 663 / 400 / 78 | 3,843 / 2,143 / 531 | 96 ms | |
| Kong, with the Pi's timing | 1,518 / 874 / 136 | 2,183 / 1,048 / 254 | 75 ms | 4 of 13 |
| Kong, pressed 40 ms earlier | 654 / 370 / 74 | 2,932 / 1,415 / 299 | 72 ms | 2 of 13 |
| Transkun now, plus Kong's other lifts | 1,158 / 720 / 128 | 2,505 / 1,152 / 244 | 73 ms | 2 of 13 |
| Transkun, pressed 40 ms earlier | 201 / 99 / 31 | 4,456 / 2,512 / 600 | 99 ms | 8 of 13 |

| Goldberg 2007 (stereo) | Cut off >0.1 / 0.3 / 1 s | Rings on >0.1 / 0.3 / 1 s | Mean error | Worse in |
|---|---|---|---|---|
| Transkun, as the Pi plays it now | 284 / 105 / 2 | 231 / 93 / 24 | 20 ms | |
| Kong, with the Pi's timing | 325 / 110 / 7 | 209 / 66 / 10 | 19 ms | 6 of 32 |
| Kong, pressed 40 ms earlier | 240 / 70 / 4 | 271 / 94 / 15 | 18 ms | 3 of 32 (binaural: 6) |
| Transkun now, plus Kong's other lifts | 318 / 114 / 4 | 188 / 66 / 13 | 18 ms | 0 of 32 (binaural: 1) |
| Transkun, pressed 40 ms earlier | 218 / 67 / 2 | 281 / 121 / 27 | 20 ms | 2 of 32 |

What it shows:
- **Kong hears more of the pianist's lifts, and invents more.** It finds
  89% of Zenph's lifts on the Rachmaninoff (Transkun 79%), 72-76% on the
  Goldberg (62-67%), but 11-16% of its lifts are not Zenph's (Transkun's
  4-6%). With the Pi's timing it cuts off twice as many notes.
- **Kong's presses come late.** Pressed 40 ms earlier, it is the best pedal
  found: on the Rachmaninoff the mean error falls from 96 to 72 ms, notes
  ringing on 0.3 s or more from 2,143 to 1,415, with cut-offs about the
  same. On the Goldberg, which has little pedal, it is about even: fewer
  cut-offs, a few more notes ringing on. Eleven of the 77 recordings come
  out a little worse (on the Rachmaninoff the Étude-tableau in E-flat and
  the Partita's Gigue). The 40 ms was chosen looking at these same
  recordings.
- **Only Kong's extra lifts, added to Transkun's pedal:** about 65% of them
  are real, and nothing tells them apart (the gap before the next press,
  how long the pedal was down, chords struck just before). Cut-offs nearly
  double on the Rachmaninoff.
- **Dropping Transkun's lifts that Kong does not hear** changes nothing:
  there are 9 on the Rachmaninoff, 2 on the Goldberg. Where Transkun
  invents a lift, Kong hears one too.
- **The press time is the knob between the two faults.** Transkun's own
  pedal pressed 40 ms earlier (now 10 ms later) cuts off far fewer notes
  (0.3 s or more: 400 to 99 on the Rachmaninoff; no piece has more cut
  off by 0.1 s or more) but
  more ring on (2,143 to 2,512), with the mean error about the same: a
  trade, not a fix.
- **A trap in the measure:** a fit on the counts at 0.15 s chose lifting
  80-140 ms early. That cuts thousands of notes short by just under the
  line (5,643 by more than 0.05 s, against 999 now), so they were not
  counted. Hence the several sizes and the mean error above.

**Not built.** Kong's pedal, pressed 40 ms earlier, is a clear gain on the
Rachmaninoff but not on every piece, so it fails the owner's bar
(improve every piece, harm none). It would also mean running a second
transcriber on the PC for every recording. Nothing on the piano changed.

**The owner's decision** (2026-12-10, on the offer to hear it at the
piano): "we shouldn't do that if it's not improving a known problem in
all instances ... I am looking for a consistent path". So neither Kong's
pedal nor an earlier press goes to the piano, and neither is offered for
listening. A change is made only when it fixes a known problem, is
measured against an exact answer key on several different pieces, and
makes none of them worse. Listening at the piano comes after that, not
instead of it. The pedal stays as the Pi plays it now.

## Recording age and dynamic range (the owner, 2026-12-10)

The owner: "The older the recording, the less dynamic range will be
exhibited ... the translation can and should know the approximate
recording date ... we could interpret the recording based on its
expected quality based on age."

**First measurement, already possible:** Gould's 1955 Goldberg is one
performance recorded twice: the 1955 mono tape (the owner's Columbia CD)
and Zenph's re-performance of it on a piano in 2007 (stereo and
binaural). Transkun on each, against Zenph's reading (`era.py`; SE
scale, smaller is louder):

| Recording | Spread (10% to 90%) | Loudest 1% | Middle | Softest 1% |
|---|---|---|---|---|
| Zenph's reading (the answer key) | 2.15× | 56 | 91 | 220 |
| 1955 mono tape | 2.47× | 44 | 87 | 232 |
| 2007 stereo | 2.21× | 60 | 99 | 235 |
| 2007 binaural | 2.14× | 64 | 106 | 235 |

The 1955 tape is not compressed: Transkun hears a slightly *wider* range
there than in 2007 (and its loud notes louder). Within a track it follows
the loudness less closely (0.86 against 1.04), the tape's noise and
resonance. So the year alone would have misled here: 1950s studio tape
was already good. The owner's idea should hold for the oldest
recordings (acoustic and early electrical 78s, before about 1950, and
some live and broadcast recordings), and modern remasters can compress
too.

**Plan, if the owner chooses it:**
1. Keep the recording's year: the details box (CD and YouTube) gets a
   "Recorded" field, filled from MusicBrainz's recording dates and the
   YouTube description ("recorded in 1928", "(1942)"); `recorded_on` on
   the piece already exists.
2. Measure each recording rather than trust the year: the spread of
   Transkun's loudness, the noise floor and the top end's frequency
   limit; the year decides only when a quiet piece and a compressed
   recording look alike.
3. Calibrate with real pairs: Rachmaninoff's own 1921 to 1942 recordings
   (the very performances on Zenph's Rachmaninoff CD, whose files are the
   answer key) and Gershwin's 1926 to 1934 (Zenph files on the Desktop
   too). With the original discs' transfers, Transkun's reading against
   Zenph's gives the compression of each era exactly. Then album
   Contrast (built: 50 to 200%) is set from it for old recordings.

## Later, if wanted

- Upload audio in the app, transcribed by the PC (the PC would need to
  run a small service the Pi can reach).
- The PC's Intel Arc graphics could run Transkun faster with PyTorch's
  XPU build; the processor is fast enough for a CD at a time.
