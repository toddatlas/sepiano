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
| The audio and the MIDI files | `%USERPROFILE%\sepiano\audio\` (CDs, tests); never on the Pi |
| Shortcuts | the Desktop: "Piano - convert a CD", "Piano - convert recordings" |

`Install-AudioTools.ps1` installs all of it again on any Windows PC (it
needs FFmpeg first). Transkun's PyPI package depends on `ncls`, which has
no Windows build and is used only for its training and evaluation; the
installer puts Transkun in without its dependencies, adds what
transcription uses, and a small stand-in for `ncls`.

## How it works

- `sepianod audio [-server URL] [-album …] [-performer …] [-composer …]
  [-collection …] [-transcribe-only] FOLDER|FILE …` (`cmd/sepianod/audio.go`):
  each recording is decoded to WAV by FFmpeg if need be, transcribed by
  Transkun into a `.mid` beside it, then added to the piano with the same
  import as the big libraries (`importNew`): converted with the Disklavier
  curve, graded **transcribed**, captured on "Transcribed from audio",
  with album, track, pianist and composer. `album.json` beside the tracks
  (written by Convert-CD.ps1) gives what the names cannot.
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

## Later, if wanted

- Upload audio in the app, transcribed by the PC (the PC would need to
  run a small service the Pi can reach).
- The PC's Intel Arc graphics could run Transkun faster with PyTorch's
  XPU build; the processor is fast enough for a CD at a time.
