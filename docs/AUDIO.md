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
  recordings". **Not yet tried with a real CD** (the drive arrives
  2026-11-29 afternoon).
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

## Later, if wanted

- Upload audio in the app, transcribed by the PC (the PC would need to
  run a small service the Pi can reach).
- The PC's Intel Arc graphics could run Transkun faster with PyTorch's
  XPU build; the processor is fast enough for a CD at a time.
