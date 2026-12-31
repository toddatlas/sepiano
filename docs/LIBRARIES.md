# Content libraries: importing, sorting, and fitting to this piano

ROADMAP idea 4. Free collections of piano performances, imported into the
library with where each piece comes from, converted with the right
curve, and fitted to this piano by ear.

## The collections

The owner's other session downloaded them on 2026-11-26 into
`C:\Users\todd\sepiano\datasets` on the owner's PC. That folder is outside
the repository. **Nothing from it may be committed.** Its `README.md`
lists the files.

| Collection | What | Imported as | Licence |
|------------|------|-------------|---------|
| **Vienna 4x22** | 22 pianists × 5 excerpts (Chopin Op. 38 twice, Op. 10 No. 3, Mozart K. 331, Schubert D. 783), 1999, Bösendorfer SE290 | the **native SE files**, as they are: grade Native SE. Five albums, one per excerpt, with a track per pianist | CC BY 4.0, Werner Goebl, doi:10.21939/4X22 |
| **Batik plays Mozart** | 12 sonatas, 36 movements, Roland Batik, Bösendorfer SE290 | MIDI exported by Bösendorfer's converter, turned back with **Bösendorfer's curve**: grade **SE, via MIDI**. An album per sonata | CC BY-NC-SA 4.0, Hu & Widmer, ISMIR 2023 |
| **MAESTRO v3** | 1,276 International Piano-e-Competition performances, 2004–2018, Yamaha Disklavier | MIDI converted with the **Disklavier curve**: grade Performance (MIDI). An album per year; composer and title from MAESTRO's catalogue | CC BY-NC-SA 4.0, Google LLC |
| **SUPRA Welte-Mignon rolls** (batch 2) | 456 red Welte-Mignon reproducing rolls (1905–1932): Carreño, Paderewski, Hofmann, d'Albert, Busoni, Grieg, Saint-Saëns and many more, from Stanford's archive | the "expressive" MIDI that SUPRA's emulator made from each roll scan, converted with the Disklavier curve: grade **Piano roll (MIDI)**. An album per pianist with 4 or more rolls (41), the rest in "Welte-Mignon rolls: more pianists" | CC BY-NC-SA 4.0, Shi & Sapp, Stanford University Piano Roll Archive |
| **ASAP** (batch 2) | 514 Piano-e-Competition performances that are not also in MAESTRO (the other 553 of ASAP's 1,067 are), Yamaha Disklavier | Disklavier curve: grade Performance (MIDI). An album per composer (14); titles tidied from ASAP's folder names; the pianist named from the file name, which is all ASAP gives | CC BY-NC-SA 4.0, Foscarin et al., ISMIR 2020 |
| **PiJAMA jazz transcriptions** (batch 2) | 2,777 tracks of solo jazz piano from 259 albums (Art Tatum 122, Oscar Peterson 56, Thelonious Monk 31, the Maybeck Recital Series …), transcribed by software from the recordings | the Kong et al. transcriptions (they have the damper pedal), Disklavier curve: grade **Transcribed from audio**. An album per original album; live tracks' venue and date in the notes, with how far two transcription methods agree | CC BY-NC 3.0, Edwards, Dixon & Benetos, TISMIR 2023 |

The Vienna Mozart and Schubert excerpts came without a soft-pedal file
(the pianists did not use it). The importer gives them an empty one.

What the batch 2 sources are like:
- **Rolls** keep the pianist's own timing, as punched while they played.
  Loudness comes from the roll's expression holes, rebuilt by SUPRA's
  emulator: at most 53 levels (MIDI 33–85), so a roll sounds narrower in
  dynamics than a recording until its fit is set. Both pedals are only on
  or off. Many follow a roll's speed changes (up to 156 tempo changes in
  a piece); the conversion follows them.
- **Transcriptions** have the player's timing but loudness guessed from
  the sound, the occasional wrong or missed note, and a damper pedal
  that is only on or off; no soft pedal.
- **ASAP** is like MAESTRO: real pedal depth, but faster moves than SE
  files (100–150 per sample in the pieces tried).

Every on/off pedal is slowed for this piano as it plays ("Pedals",
below).

## What each piece records

So the Library can sort and filter by it, every imported piece carries:
- **collection**: "Vienna 4x22", "Batik plays Mozart", "MAESTRO v3". The
  Library's **All collections** filter uses it;
- **captured on**: the instrument that recorded the playing ("Bösendorfer
  SE290", "Yamaha Disklavier");
- **licence**;
- **curve**: for a converted MIDI file, the velocity curve used;
- **grade**: Native SE, **SE via MIDI**, Performance (MIDI), **Piano roll
  (MIDI)**, **Transcribed from audio** or Sequenced (MIDI). The Library's
  **All sources** filter uses it. "SE via MIDI", "Piano roll" and
  "Transcribed" are set by the importer, because the data alone cannot
  tell them from a Disklavier performance;
- the usual title, composer (surnames, as in the rest of the library),
  performer, year, album and track, and a note naming the source.

A piece's page shows all of these.

## Velocity: two curves

MIDI loudness (1–127) has to become SE velocity (a hammer time, bigger is
softer), and how depends on what made the MIDI file:
- **Bösendorfer's curve** (`se.BosendorferCurve`). It was fitted from 66
  Vienna pairs of the same performance as native SE and as Bösendorfer's
  MIDI: SE ≈ 524.5·e^(−0.02696·MIDI). `TestBosendorferCurveOnVienna`
  checks it against the native files: 99.6% of notes match, and velocity
  is within 1.2% (median; 3.9% for 95% of notes). What is lost is MIDI's
  rounding to 127 steps. Use it for SE recordings exported as MIDI.
- **The Disklavier curve** (`se.DefaultCurve`), fitted from Zenph's paired
  Disklavier and SE renderings. Use it for MAESTRO and other Disklavier or
  general MIDI.

The two agree within about 10%. Uploading a MIDI file in the app uses the
Disklavier curve. `POST /pieces` takes `curve=bosendorfer` for the
other.

## Pedals

MIDI CC 0–127 maps to SE 0–255 in a straight line, for both sources.
Bösendorfer's own converter does exactly this (within 1, over 225,882
damper samples).

### Pedal speed: protecting the mechanism

This is a 1909 acoustic piano with a retrofitted pedal actuator, not a
MIDI instrument. A source whose sustain pedal is only ever "on" or "off"
asks the pedal to go from fully up to fully down in one 10 ms step, and
to drop back just as suddenly. That is a hard knock for the mechanism
(the owner, 2026-11-26). So **every converted piece is slowed to safe
pedal speeds as it plays** (`piano.SafePedals`, `api.safePedals`).

**Native SE files play exactly as recorded** (the owner, 2026-12-07: "we
don't want to manipulate Wayne's files since they were designed and
encoded SE native ... real human performances"): Wayne Stahnke's own
recordings, Zenph's, Vienna's and the recordings made on this piano go to
the piano with their pedals untouched: no speed limit, no gentle start or
ending. Only a start or end the app makes itself (playing from a point,
"Play only", the editor's "Play from cursor") eases the pedals in or out
(`piano.GentleStart`, `piano.GentleEnding`), as those cuts are not in the
file. Tested: `TestNativePedalsAsRecorded`.

**The speeds come from Wayne's own recordings**, the SE system's designer
(the owner: "look at the fastest of all of Wayne's SE files"). Measured
on his 486 recordings in the owner's folder (Zenph's files there left
out), damper:

| | Wayne Stahnke (486) | Zenph (296) |
|---|--:|--:|
| largest move in one 10 ms sample | 255 (twice: "African Ripples", d'Albert's Scherzo); next 196 | 60 |
| 99.9% / 99.99% of moves at most | 90 / 115 | 60 |
| a full release (down to up), quickest 10% / median | 60 / 110 ms | 50 / 80 ms |
| a full press, quickest 10% / median | 70 / 100 ms | 50 / 90 ms |
| files beginning with the damper down | some (47 of the folder's files, a pedal of either kind) | none |

For converted pieces (MIDI performances, transcriptions, rolls):
- **No pedal moves more than 115 (of 255) per sample** (`PedalStep`;
  10 ms for the damper, 20 ms for the soft pedal): as fast as 99.99% of
  Wayne's moves. (His very fastest, a full stroke in one sample, would be
  no limit at all.) A pedal moving within that plays as recorded.
- **A binary pedal, or any faster jump, moves at 32 per sample**
  (`OnOffPedalStep`): a full stroke in about 80 ms (damper) or 160 ms
  (soft pedal), between Wayne's quickest tenth and his median.
- **The ramp lands on time.** It is centred on the moment the file gives:
  it begins 30 ms before and ends 40 ms after, half-way (128 of 255) at
  that moment, which is the middle of the band where the dampers leave
  and meet the strings (about 96 to 159). So the dampers lift and land
  when the binary pedal says, and the sound is that of the binary
  pedal, without the solenoid's knock (`se.Pedal.LimitSteps`;
  `TestPedalRampsLandOnTime`).
- **A pedal the pedal map redrew** (ATEPP's, below) moves at most 60 a
  sample, as the owner heard and approved it: its 80 ms lifts are made
  for that speed, and the 80 ms ramps would eat them (`MappedPedalStep`).
- **It starts from rest** (`GentleStart`): a pedal down at a piece's first
  sample rises at the gentle rate. **And ends gently** (below). The
  piano's own player eases the pedals in at the start of every piece too
  (0.64 s for a full damper stroke) and eases them to rest on stop,
  restart, quit and the end (about 0.13 s): only a program error drops
  them at once (docs/SUITE-PROGRAMS.md, "The player's pedals"). During
  play it sends the file's values as they are, so the speed limit here is
  what keeps a binary pedal off the solenoid.
- It applies everywhere the app plays converted pieces: single pieces,
  albums, play lists, Up next, playing from a point, and the editor's
  previews. The files never change.

`sepianod pedals -mapped -check` plays every piece of a library or import
manifest through the same steps and checks the result
(`piano.CheckPlayedPedal`). Run on 2026-12-07 over the import's 41,484
transcriptions (ATEPP, Aria-MIDI, GiantMIDI, PiJAMA, PERiScoPe) and 10,690
other converted files (ASAP, the e-Competition originals, SUPRA's and
Terry Smythe's rolls) and MAESTRO's 1,276: every one within the limits
as it plays (28 of the rolls' files could not be read at all).

What the sources hold (largest move in one sample):

| Source | Pedal | Largest step | Slowed? |
|---|---|---|---|
| Zenph's SE files | depth | 60 | never (native) |
| Wayne Stahnke's SE recordings | depth | 255 (rarely; 99.99% at most 115) | never (native) |
| Vienna 4x22 (SE, from a Bösendorfer) | depth | 127 | never (native) |
| MAESTRO (Disklavier) | depth, often on/off | 255 (about 4,200 moves of 200 or more) | its jumps, at the gentle rate |
| SUPRA Welte-Mignon rolls | on/off only | 255, every change | yes, the gentle rate |
| PiJAMA jazz transcriptions | on/off only | 255 | yes, the gentle rate |

Stahnke's own MIDI players (Tools → "MIDI file player", "MIDI input")
send pedals as the file or the input has them; the slowing does not
apply there. For a file with an on/off pedal, play the converted piece
from the Library instead.

### A gentle ending (2026-11-27)

The owner heard the sustain pedal come up "super noisy and abrupt" at
the end of a MAESTRO piece. Two things happen at the end of many MIDI
recordings:
- **A pedal dropped with the last notes.** In that piece the damper sat
  at 194, then fell to 0 in one sample as the recording stopped (the
  Disklavier's reset, not a foot). Even slowed to 60 per sample it came
  up in 40 ms, with the strings still ringing.
- **A pedal still down when the file ends.** Its soft pedal was still at
  255, and the piano lets a pedal go all at once when a piece ends. 386 of
  MAESTRO's pieces end with the damper down; 5 of the owner's 350 files
  do.

So every converted piece now gets a gentle ending (`piano.GentleEnding`,
part of `SafePedals`; since 2026-12-07 native SE files end as recorded):
- from a quarter of a second before the last note's release, a pedal
  comes up no faster than a full stroke in 1.5 s;
- no pedal is left down: the piece is made longer by what the release
  needs (at most about 1.5 s; that MAESTRO piece by 2.5 s for both
  pedals).

It acts only on an ending with a jump faster than Wayne Stahnke's own
recordings make (more than 115 in one sample; it was 60, Zenph's fastest,
until 2026-12-07) or with a pedal left down. About 990 MAESTRO pieces get
a gentler ending. Native SE files never do, even the few that end with a
pedal down or drop one in a single step (Oscar Peterson's "Who Can I Turn
To", Zenph): the piano lets those go as the original player would.


### A gentle stop (2026-11-29)

The owner heard the pedals drop "abruptly with a bang" on Stop and Next.
When the player quits, the piano lets both pedals go at once from
wherever they are. The player holds 8 s of pedal samples ahead of what
it plays (docs/SE-SERIAL-PROTOCOL.md, "A play session"), so the service
cannot slip a slow release in front of it, and the player has no key
for the pedals.

So a stop (Stop, Next, choosing another piece, a seek) now waits for the
piece's own next pedal lift: the deck looks ahead in the piece's pedal
samples from the piano's clock, finds the first moment when both pedals
are at 64 or less (the foot resting, the dampers on the strings) for at
least 50 ms, keeps playing to it, and quits the player there
(`deck/gentle.go`, `QuietPoint`; `Config.GentleStop`, 4 s in sepianod).
Nothing is left to drop. Pianists change the pedal every second or two,
so a stop usually waits well under a second. With no lift within 4 s (a
pedal held through), it waits for the damper's own lift (the soft pedal of
a transcription is often held for many seconds: Arrau's "Tristesse" at the
piano, 2026-11-29; the dampers falling on the strings are the bang), and
with none, it quits where the pedals are lowest in that time.
Now Playing says "Stopping as the pedals come up" while it waits. A
second Stop does not cut it short. Tested: `TestGentleStop` (the
simulated player reports the clock it quit at).

Next and Previous no longer stop the piano at every press either
(api/skip.go): each press moves a choice of track, shown at once, while
the piece plays on, and the piano takes the chosen track 1.5 s after the
last press, with one gentle stop and one load.
### Pedal depth: the pedal map (2026-11-29)

The owner played Claudio Arrau's Chopin Études from ATEPP and found the
damper pedal "way too shallow": at 100% it half-pedalled and cut notes
short that Arrau held. Raising ATEPP's damper fit to 110% "felt much
better". The owner asked for the Zenph Steinway files to be the
reference, every collection's pedals compared with them, and each piece
looked at on its own, starting with Arrau.

**The tool.** `sepianod pedals` measures how pieces use the damper and
soft pedal (`piano.MeasurePedal`): how much of the time it is down, how
often it is pressed, how long presses and the lifts between them last,
how deep it goes, and where it rests while held still. It reads a
library folder by collection (`-library`, with the Zenph Steinway files
as the reference), an import manifest's MIDI files by source
(`-manifest`), or single files; `-collection`, `-performer`, `-composer`
and `-by-performer` narrow it; `-csv` writes every piece's figures;
`-mapped` measures the pedals as they play (after the map and the speed
limit). 41,484 imported MIDI files take about four minutes on the PC.

**What the Zenph files do.** Held still, their damper rests either
lightly (16 to 95 of 255: the foot on the pedal, the dampers still on the
strings; 30% of the resting time) or well down (160 and deeper; 67%,
most of it 240 to 255), and almost never between (3%). That middle band
is where the dampers are only part lifted. Their lifts between presses
last 40 ms at the least for a tenth of them and 120 ms typically.

| (resting share by depth) | 16–95 light | 96–159 part lifted | 160–255 down |
|---|--:|--:|--:|
| Zenph Steinway (305) | 30% | 3% | 67% |
| Arrau's Chopin, ATEPP (126) | 1% | 61% | 38% |
| ATEPP, all (8,545) | 5% | 66% | 29% |
| MAESTRO, ASAP, e-Competition | about 5% | 8–9% | about 86% |
| on/off sources (PiJAMA, PERiScoPe, Aria, GiantMIDI, rolls) | 0 | 0 | 100% |
| Vienna 4x22 (native, a Bösendorfer) | 11% | 27% | 62% |

**Arrau, the case study.** ATEPP's damper is not a foot's: it is flat
steps at made-up depths (the transcription model's), 118 to 186 for
Arrau's Chopin (median 148, inside the part-lifted band), with each pedal
change marked by a single 10 ms drop to 0. 99% of its lifts are that
short (Zenph: 5%). In ATEPP's Chopin a third of the presses are shorter
than 150 ms and sit between two such drops: one pedal change split in two by the
transcription (0.1% of Zenph's presses, none of MAESTRO's). And the speed
limit that protects the mechanism turns each 10 ms drop into a dip only
part way up (158 → 98 → 158), so the dampers never reach the strings and
every pedal change is lost. Together: dampers that drag on the strings
all the time (the cut notes), and harmonies that never clear. The 110%
fit lifted the resting depth to about 165, just past the band, which is
why it sounded better.

Its soft pedal is drawn the same way: down 43% of the time (about what
the Disklavier players use, 40–46%) but changed 44 times a minute (they
change it about 3 times), at 74 to 200.

**Every piece.** 8,535 of ATEPP's 8,545 dampers and 8,005 of its soft
pedals are drawn in steps; no other collection's are. Each ATEPP piece's
own typical depth lies between 112 and 154 for most of them. Recorded
pedals differ piece by piece too: 62 MAESTRO, 49 e-Competition and 28
ASAP performances hold the damper mostly in the part-lifted band, which
may well be the pianist's half-pedalling, and Vienna's Bösendorfer
pedals rest there 27% of the time.

**The pedal map** (`piano.MapPedals`, `piano/pedalmap.go`), as each
piece plays, worked out from the piece's own pedal, for converted MIDI
whose pedal is drawn in steps (most of its lifts 20 ms or shorter):
- a pedal change split in two becomes one lift; every other such lift
  is made 80 ms long by putting the next press down later, so the
  dampers reach the strings and rest on them for a moment;
- the soft pedal's brief gaps are filled (lifting it for 20 ms only moves
  the action);
- both are deepened in proportion until they rest, held down, at the
  Zenph files' depth (248), at most twice as deep; 0 stays 0 and the
  order of depths stays.

Then the collection's fit (by ear), then the speed limit and the gentle
ending. Recorded pedals (Disklavier, rolls, on/off sources) and native
SE files play as recorded.

As they play, measured with `-mapped`:

| | rests at | part lifted | lifts ≤ 20 ms | presses a minute | soft presses a minute |
|---|--:|--:|--:|--:|--:|
| Zenph Steinway | 248 | 3% | 5% | 29 | 0.3 |
| Arrau's Chopin, as recorded | 150 | 61% | 99% | 122 | 44 |
| Arrau's Chopin, mapped | 250 | 1% | 1% | 94 | 3.0 |
| ATEPP, all, mapped | 247 | 3% | 2% | 105 | 2.9 |

Each Arrau piece's own depth goes from 122–158 to 233–250. Everything
else measures the same mapped as recorded.

**On the Pi.** Each converted collection's pedals are measured with its
loudness while the piano is idle (`loudness.json`, `pedals`), and Piano →
**Fit by collection** shows them beside the Zenph files' figures, with a
**Pedal map** switch per collection and one for all. ATEPP's damper fit
of 110% now only takes 250 to 255: it can go back to 100%.

**To listen for at the piano:** an Arrau étude with the map on and off
(the switch on ATEPP's card): with it on, held notes should ring through
the pedal, and each harmony should clear at the pedal change.

## Fitting to this piano

Files from other pianos come out a little "all over the place" here:
- SE velocity is a hammer speed, but a Bösendorfer's action and hammers
  are not this Steinway's. That is why Zenph made a separate rendering for
  each instrument;
- a Disklavier's MIDI loudness and pedal depth are its own.

So each collection has a **fit** (Piano → **Fit by collection**). It is
set by ear and applied as the collection's pieces play, albums included.
The files never change:
- **Loudness**, in % hammer speed: +10 is a little louder. Silent presses
  stay silent, and audible notes stay audible;
- **Damper pedal depth** and **soft pedal depth**, in % of the recorded
  depth (after the pedal map, for a transcription's stepped pedal): 80
  lifts the dampers less, 120 more, up to fully.

"Play a piece from it" tries the fit. Now Playing says **"Fitted to this
piano"** while a fit applies. The editor's previews use it too. The fits
are saved in `fits.json` and kept in backups. For converted MIDI the fit
comes after the collection's loudness map ("The loudness map", below),
for fine tuning by ear.

Later, if needed: fits per performer or per piece. The pedal depth
threshold is now known from the Zenph files ("Pedal depth", above).

## Favorites and "Best first" (2026-11-26)

The owner asked for a favorites star, and for search to favor native SE
files, Steinway ones above all.
- **A star** on every piece, album and play list (in lists and on their
  pages). A piece keeps it in its `.json`; albums and play lists keep
  theirs in `favorites.json`. Both are kept in backups.
- **Zenph's Steinway renderings start starred**: SE files whose instrument
  is a Steinway. It happens once, when the library first opens with
  `metaVersion` 9, and again for new ones as they are imported. Un-starring
  one is never undone.
- **Favorites first** (a chip, on by default, remembered on each device)
  lists the starred ones first in Pieces, Albums and Play lists.
- **Best first**, the default order, goes by how good the data is for this
  piano:
  1. SE files for a Steinway;
  2. other SE files;
  3. SE via MIDI;
  4. performances;
  5. rolls;
  6. transcriptions;
  7. sequenced files.

  "A to Z" and "Newest first" remain.
- **Favorites**, a section of the Library, lists the starred pieces,
  albums and play lists, with its own search.
- Among a piece's renderings, a starred one is the one shown and the one
  an album plays.
- **Quality first** (2026-12-06). The owner found Best first "simply not
  placing the Steinway Zenph files at the tops of the lists": with
  Favorites first on, every starred piece came before everything else,
  and the competition's 1st-prize performances had been starred
  automatically, so a search for "beethoven" opened with eleven Disklavier
  recordings. Now:
  - with Best first, the tiers lead and a star lifts a piece only within
    its tier (`Query.FavoritesFirst`); without Best first, favorites lead;
  - among other native SE, Steinway renderings come first, then files that
    name no instrument (Wayne's catalogue), then Bösendorfer (`rank`);
  - prizes are no longer starred (the importers star none); the 135 stars
    the importers had set were taken off on the Pi, their list kept in
    `~/sepiano-data/backups/prize-stars-removed-20261206.tsv`. A prize
    keeps its gold label, and prize-winning performances keep their tier,
    above every other MIDI performance and transcription.
  - Stars are the owner's: the Zenph Steinway files, and the native SE
    files from Wayne that the owner chooses. The holiday pieces lost
    their stars on 2026-12-07 (the owner: "Once we are out of the
    holidays, the stars will make no sense"); search finds them by their
    keywords instead (see "The holiday collection").

## Finding a work by any of its names (2026-12-06)

The owner: search must find the "Moonlight Sonata" and the "Raindrop
Prelude", with the opus, Köchel and other numbers cross-referenced, and
every file given its common name. `library/catalogue.go` and
`library/works.go` group the library's pieces into works, worked out with
the list index (0.13 s for 49,656 pieces on the PC); nothing is written to
the pieces.
- **Catalogue numbers** are read from each title, however a source writes
  them: Op. (with No., "/2", or a set's item after a colon: "Kinderszenen,
  Op.15: 7." is Op. 15 No. 7), K. and Mozart's newer K. numbers ("K. 331
  (300i)"), BWV, Hob., WoO, HWV, Sz., and, for their composers only, D.
  (Schubert), S. (Liszt), L. (Debussy, Scarlatti), M. (Ravel), TH
  (Tchaikovsky). A range ("BWV 870-893") is a collection, not a work.
- **The library teaches itself the rest**:
  - two catalogues in one title link ("Op.142, D.935: No.1"; each number
    to the one most often beside it, when both agree);
  - a kind and number beside a catalogue number ("Piano Sonata No.14 …
    Op.27 No.2") let titles with only "Piano Sonata No. 14: II" find
    their work (at least two titles and three quarters agreeing; a number
    that lands on a whole set is dropped);
  - a kind and key do the same when one work alone has them ("Prelude in
    C sharp minor" by Rachmaninoff; three titles, 85% agreeing);
  - a name in quotes in one title ("Moonlight") belongs to the work in
    every title; shown once two titles agree.
- **`library/works.txt`** adds what titles seldom say: the famous
  nicknames (Raindrop, Minute Waltz, Black Key, Alla Turca, Für Elise),
  English names of French and German titles (The Sunken Cathedral),
  Beethoven's, Mozart's and Chopin's own numberings, and the newer Köchel
  numbers. A name marked `~` is searched, not shown.
- **Search**: a catalogue number in a search ("op 27 no 2", "K331", "d
  899", "BWV 988") must be the work's, and "Op. 27" finds No. 1 and No. 2;
  so must a kind and number ("sonata no 14"); other words may be in the
  piece's own text or among its work's names. So "moonlight sonata" finds
  Schnabel's Zenph "Op. 27 No. 2, Movement 1".
- **Shown**: lists give a line under the title with the work's name and
  nickname where the title does not say them; a piece's page has Work,
  Catalogue and Also called.
- On the Pi's titles: 41,220 of the 45,986 pieces with a composer belong to
  a work, in 2,894 works. "Moonlight Sonata" finds 502 pieces, "Raindrop
  Prelude" 134, "Für Elise" 104. Pieces without a composer (most rolls,
  PiJAMA) are found by their own titles only.
- `TestWorksOnLibraryTSV` and `TestWorksSampleTSV` run over a dump of the
  library's names (`SE_LIBRARY_TSV`; never committed).

### Browsing by composer and work (2026-12-06)

The owner: in 50,000 pieces, finding things had become difficult, with
scrolling in several directions (on a phone, rows of library buttons and
filters that scroll sideways above a list of 48,000 that scrolls down).
With the works known, the Library has a way in by composer and work:
- **Composers** (a Library section, `GET /composers`): every composer,
  spellings brought together ("Albeniz", "Albéniz", "Albéniz / Godowsky"),
  the most pieces first or A to Z, with a box to find one.
- **A composer's page** (`#/composer/KEY`, `GET /works?composer=KEY`): their
  works grouped by kind (Sonatas, Études, Preludes …), each in the order of
  its numbers, with its nickname and how many pieces; shortcuts to each
  kind at the top; then the pieces whose work is not known.
- **A work's page** (`#/work/ID`, `GET /works/{id}`, `GET
  /pieces?view=rows&work=ID`): name, nickname, catalogue numbers, the sets
  it belongs to and, for a set, its works; then every performance, best
  first, playing one by one with Next and Previous through the list.
- **Search** lists the works a search names (the 8 most recorded) above the
  pieces.
- **The piece inside a set** (the owner: whole-set recordings such as "24
  Preludes, Op. 28" should be found by a piece in them, and the piece
  highlighted): a search or a work's list finds the recordings of a whole
  set that hold the piece, marked "Holds Prelude in D-flat major, Op. 28
  No. 15 · “Raindrop”" (`Row.inside`). Only a title that names a set counts
  ("24 Preludes", "Études", "Two Preludes from Op. 28"; not "Sonata in
  E-flat major, Op. 27", which is pinned to Op. 27 No. 1 by its key), and a
  part of a set holds only the numbers its title gives ("Nos. 15 and 24",
  "Nos. 13-24", "Nos. 1, 2, 3, and 4", and the Duo-Art rolls' "Nos. 14 eb;
  15 Db"); one whose numbers can't be read ("Nos. l C; 2 a") holds none.
  A set's recording whose own title answers the search ("… 15 Db
  "Raindrop"") is marked with the piece that answers it too.
- **Playing just the piece inside a set** (2026-12-07; the owner: "Holds
  No. 15" should play from there): under the "Holds …" tag, a button
  "Play only “Raindrop” · 19:30 to 24:57" plays that stretch of the
  recording alone (a second's pause for the pedals, its first note, and on
  until it stops sounding, the pedals let up gently), asking first while
  the piano plays (Play now, next, or Up next). A set's own piece page lists the pieces it holds, each with its
  times and a play button. While it plays, Now Playing names the piece
  ("Prelude in D-flat major, Op. 28 No. 15 · “Raindrop”", then "In
  “Preludes, Op. 28” · 21:43 to 28:28"), its bar runs over the piece alone
  (0:00 to 6:44), and a seek stays inside it and stops at its end. The
  History page keeps it as its own row ("In “…” · 21:43 to 28:28"), apart
  from plays of the whole recording, and its play button plays the piece
  again (`TrackRef.Part`, `historyEntry.Part`; `TestPlayPart`). The Pi finds the place by comparing the notes
  with the best recording of the piece alone (Best first; `package align`,
  `GET /pieces/{id}/inside/{work}`): pitch classes over the whole set first
  (subsequence DTW), then the chords around the likely place; the share of
  notes found both ways is the confidence, and under 0.6 nothing is
  offered ("Could not find “Winter Wind” in this recording": MAESTRO's
  "12 Etudes, Op. 25" file holds only Nos. 1 to 10). The start goes back,
  and the end on, to the silence between pieces when the music on the way
  is the piece's own (an opening bar played again, a repeat taken). On
  MAESTRO's whole sets (`MAESTRO_ZIP`, `align/maestro_test.go`): 35 of 35
  pieces found, confidence 0.83 to 0.98, each between silences and in the
  order of its number; none of 32 pieces a set does not hold offered (at
  most 0.20); 2 to 12 ms a search on a PC. Worked out when first asked for
  and kept in memory; nothing is written to the data folder.
- Work ids are the composer and main number ("beethoven|op27.2"), the same
  from one change of the library to the next.

## Who is playing: the Piano-e-Competition's pianists (2026-11-26)

MAESTRO names no pianists, and ASAP only short codes. The owner asked for
the competitors' names, and for the winners to be marked.
- The competition's own pages (piano-e-competition.com/midi_YYYY.asp,
  archived by the Wayback Machine) list every competitor's repertoire with
  the competition's MIDI file names.
- A helper matched MAESTRO's 1,276 files to them, by year, competitor
  number and title. Four were checked by comparing the MIDI itself.
  - 1,197 are confirmed by the repertoire lists, ASAP or a content check.
  - 79 are very likely (same competitor number; the title is missing from
    the list). Their notes say so.
  - Labels published by another project (PID-CNN) turned out wrong on 137 files,
    mostly 2008, and were not used.
- ASAP's codes are the competition's file names: 465 of its 514 extra
  performances got full names.
- **Prizes** come from the competition's winners history. A piece's
  `award` reads, for example, "1st prize, Piano-e-Competition 2009". It
  shows as a gold label in lists and on the piece's page, and search finds
  it. Each year's 1st-prize performances were starred at first; the
  owner had them unstarred (2026-12-06, "Quality first" above): their
  tier keeps them above other MIDI.
- The tables are in `DOWNLOADS/ecomp/` with a README (names and prizes are
  public facts, but the folder stays with the downloads).
  `sepianod datasets -details -only maestro,asap DOWNLOADS` puts them on
  pieces already in the library, without uploading anything.

## Notes too loud for this piano (2026-11-27)

A note louder than its key can strike stops Stahnke's player with
"PROGRAM ERROR AT ADDRESS BEDA". The firmware is asked for a strike level
of 0, which it refuses (docs/SUITE-PROGRAMS.md, the section of that name).
- **Which sources have such notes:**
  - MIDI sources reach far louder than SE files: MIDI 127 becomes SE
    velocity 12 through the Disklavier curve;
  - about 400 of MAESTRO's 1,276 pieces, 40% of ASAP's extra pieces, half
    of the competition originals and 10% of the Ampico rolls have at least
    one such note;
  - PiJAMA, SUPRA and the owner's Zenph files never do.
- **The fix.** sepianod keeps every note within its key's limit as the
  piano reads it (`piano.StrikeLimits`, `deck.SetStrikeLimits`).
  - The limits come from the newest backup of the piano's table, with one
    step of margin. They are recomputed after every new backup.
  - A too-loud note plays at the loudest the key can strike: barely
    different to the ear.
  - The Zenph files are untouched.
- **Where to see it.** A piece's Workload line says how many of its notes
  are too loud.

## The loudness map (2026-11-28)

**Why.** Converted collections are far louder at the top than this
piano's own recordings. The owner's 305 Zenph Steinway files (542,595
audible notes; SE velocity, smaller is louder) never go past 24; MIDI 127
becomes 12 through the Disklavier curve. The owner approved a map
(2026-11-28: "Yes, approve it") so converted MIDI never plays louder than
the native recordings.

| (SE velocity) | loudest | top 0.1% | top 1% | median | softest 1% |
|---|--:|--:|--:|--:|--:|
| **Native (Zenph Steinway, the target)** | **24** | **35** | **43** | **91** | **288** |
| MAESTRO v3 (1,276 pieces) | 12 | 20 | 27 | 94 | 338 |
| ASAP (513) | 12 | 20 | 27 | 94 | 338 |
| Piano-e-Competition originals (1,279) | 12 | 18 | 25 | 91 | 347 |
| PiJAMA (2,777) | 17 | 28 | 36 | 91 | 240 |
| SUPRA Welte-Mignon rolls (456) | 56 | 56 | 56 | 124 | 232 |
| Terry Smythe rolls (52, holiday) | 18 | 23 | 33 | 116 | 296 |

Measured by sepianod from the library's own files on a copy of the Pi's
data (2026-11-28): the native row is exactly the conversions session's
figures, the others within a few units of theirs (they measured from the
source MIDI). The figures used are always the library's own.

Measured on the Pi after the 2026-11-28 imports (in 17 s, the files
already in memory):

| (SE velocity) | pieces | loudest | top 0.1% | top 1% | median | softest 1% |
|---|--:|--:|--:|--:|--:|--:|
| PERiScoPe | 26,561 | 12 | 23 | 28 | 98 | 296 |
| ATEPP | 8,545 | 17 | 24 | 30 | 98 | 301 |
| Aria-MIDI | 2,694 | 13 | 20 | 29 | 98 | 330 |
| GiantMIDI-Piano | 2,066 | 15 | 20 | 25 | 84 | 275 |
| Ampico rolls (Terry Smythe) | 713 | 13 | 21 | 40 | 120 | 214 |
| Duo-Art rolls (Terry Smythe) | 585 | 13 | 20 | 25 | 116 | 338 |
| Welte rolls (Terry Smythe) | 133 | 15 | 20 | 24 | 124 | 330 |

Every converted collection's map is on, SUPRA's off (by ear).

**How it works** (`piano/loudness.go`, `api/loudness.go`):
- **Per converted collection**, a smooth, order-preserving map applied as
  a piece plays. Its loudest note, loudest 0.1% and 1%, median and
  softest 1% go onto 24, 35, 43, 91 and 288, with straight lines between
  on a log scale (an SE velocity is a time, the inverse of hammer speed:
  equal ratios stay equal ratios), and the end segments' slopes beyond.
  Where figures coincide (ATEPP's loudest 0.1% are all at 12; SUPRA's
  56 three times) the softer target is taken. Notes stay audible (at most
  639) and silent presses stay silent.
- **Only converted MIDI**: grades performance, transcribed, roll and
  sequenced. Native SE (Zenph, Vienna, recordings made here) and Batik
  (`se-midi`) are never touched. Edited copies are left out of the
  measuring. Converted pieces in no collection (uploads) are one group of
  their own, "MIDI files in no collection".
- **SUPRA's rolls are decided by ear**: their loudness is modelled from
  the roll's expression system, so their map starts off; Piano → Fit by
  collection switches it on to compare.
- **Measured once per collection**, on the Pi, from every piece's `.kb`,
  only while the piano is idle (it waits while anything plays, records
  or runs), and kept in `loudness.json` (in the data backups). Again only
  when the collection has grown by more than a tenth (an import; the Pi
  waits for 10 quiet minutes after the library last changed), or when
  the owner taps **Measure again**. Until a collection is measured, the
  guard alone applies to it.
- **The order at playback**: the map, the collection's fit (`piano/fit.go`,
  kept for fine tuning by ear), the level (`deck.Subdue`), the guard (no
  converted note louder than 24, no audible note at 640 or more), and the
  per-key strike limits last (`piano.StrikeLimits` in `deck.openPerf`).
  The guard is applied with the fit, before the level: the level only
  ever makes notes softer and keeps them audible, so the result is the
  same, never louder. Albums and play lists apply it piece by piece, and
  the editor's previews too.
- **The files never change**: they stay a faithful conversion, and
  nothing is converted again.
- **Where to see it**: Piano → Fit by collection has the map of each
  converted collection (its figures and where they go, on or off, Measure
  again) and one switch for all; Now Playing says "Fitted to this piano".
- **Stahnke's own MIDI players** in Tools (playmidi, midiin, playeseq)
  play the MIDI themselves and bypass all of this; their descriptions
  say so.

Tested against the simulator (`TestLoudnessMapAtPlayback`): a converted
piece is measured, played, and the velocities the simulated piano
receives are mapped and never louder than 24; with its map off, the guard
alone; a native piece as recorded. Not yet heard at the piano.

### The loudness check (2026-12-23)

**Why.** The owner found the Köln Concert "simply too loud out of the
gate" and right at the volume's −5, then asked that "any album should be
checked against a benchmark upon import and conversion, to ensure that
nothing is too loud, or otherwise requires an album adjustment". A
transcription is as loud as its recording was mastered, so some come out
louder than anything recorded for this piano.

**The measure** (`piano/benchmark.go`): how many volume steps (6% hammer
speed) louder than Zenph's recordings an album is, as it plays before its
shaping and the level: the mean of its middle note (Zenph's median: SE
velocity 94) and its loud notes (Zenph's loudest tenth: 60). Zenph's
figures are one Steinway rendering of each of the owner's 250
performances, 415,525 notes; recordings made on this piano are left out.
- The Köln Concert measures 4.9; the owner had chosen −5 by ear.
- The two CDs whose exact answer is known measure as Zenph's own files of
  the same performances do: Gould's Goldberg −0.1 against −0.7,
  Rachmaninoff −3.1 against −3.0.

**The limits** are what 19 in 20 of Zenph's own stay under:
- 40 minutes of music or more: 2.8 (stretches of one pianist);
- less: 4.8. Single pieces differ far more, and a loud piece is not a
  fault: 15 captured performances of Chopin's Ballade No. 1 run from −2.6
  to +3.2.

| Verdict | When | What happens |
|---|---|---|
| too loud | over the limit | the album's Loudness is set: 40 minutes or more, to Zenph's middle (minus the steps); less, only to their loud end (3.2) |
| loud | 9 in 10 of Zenph's are softer | left; the suggested step is shown |
| in range | | left |
| quiet | 19 in 20 are louder (−4.6 long, −8.2 short) | left: a quiet recording stays quiet |

**A loud single piece keeps most of its loudness** (2026-12-26). The first
piece the check caught on the piano was Horowitz's *Stars and Stripes
Forever* (YouTube, 4 minutes): 5.9, set to −6, the middle of all of
Zenph's recordings. The owner had played it without touching the volume.
Over a long album loud and quiet music even out and what is left is the
recording's level; one loud piece is mostly loud music. So a shorter one
is brought only to where 9 in 10 of Zenph's are softer: −3 here.

**When.** `sepianod audio` (a CD, recordings, YouTube) asks for it once it
has added tracks to an album (`POST /albums/{name}/loudness`) and prints
the answer. Tracks added later work it out again. An album whose shaping
the owner has set by hand, or put back with Reset, is never changed
(`Shape.Auto`, `Shapes.AsIs`). The album page's **Shape the sound** shows
the result (`GET`, which changes nothing).

**Where the owner's albums stand** (2026-12-23): Köln 4.9 (set to −5 by
the owner), Paris Concert 2.9 (set to −4, then −6 on 2026-12-30, the owner's choice), Zimerman's
Ballade No. 1 4.1 and Horowitz's Carmen Variations 2.9 (single pieces,
within the range), Gould's Well-Tempered Clavier 0.8, Ligeti 0.1, Gould's
Goldberg −0.2; the other YouTube pieces are quieter than Zenph's middle.
The big imported libraries were not checked album by album: each is
already brought to Zenph's figures as a collection (the loudness map).

Tested: `TestCheckLoudness`, `TestShapesByHand`,
`TestLoudnessCheckOnImport`, `TestLoudnessCheckLine`; the owner's four
Köln tracks through the check in the simulator came out at −5.

### Shaping an album (2026-12-07)

**Why.** The owner's request of 2026-12-06: "simple controls, like a
photo's contrast and exposure: dynamic range (wider or narrower) and
overall loudness, for a whole album from a CD, YouTube or MIDI", to use
while comparing transcriptions by ear at the piano (Zenph's 1955
Goldberg against the transcription of the CD).

**Where.** An album's page has **Shape the sound** when the album holds
pieces converted from a CD, YouTube or MIDI: two sliders showing their
values, **Reset**, and either **Replay this track** (a piece of the album
is playing: the current track again from its start, nothing taken over)
or **Play the album** (which asks first if anything else plays, as every
play button does). A change is saved a moment after the slider stops.
Now Playing shows **"Shaped: its album's contrast and loudness"**, a link
to the album, while a shaped track plays.

**The two controls** (`piano/shape.go`):
- **Contrast**, 50% to 200% in steps of 5 (100% as it is): the dynamic
  range around the album's middle loudness, wider (soft notes softer, loud
  notes louder) or narrower.
- **Loudness**, −8 to +8 steps (0 as it is): everything louder or softer.
  A step is 6% hammer speed, the same as a step of the volume.

They work on the loudness map's scale: an SE velocity is a time, the
inverse of hammer speed, so on its logarithm equal ratios stay equal. A
note at velocity *v* becomes

    v' = m · (v / m)^(c / 100) / 1.06^L

where *m* is the album's middle, *c* the contrast in % and *L* the
loudness in steps. Then three limits, each keeping the notes' order:
- no note is made softer than 400 (the softest this piano's calibration
  covers, as with the volume), or than it was if softer already, so quiet
  notes still sound;
- the guard: no note louder than 24, the native recordings' loudest;
- audible notes stay audible (1 to 639); silent presses (0, or 640 and
  more) are never touched.

At 100% and 0 nothing changes at all.

**The album's middle** is the median velocity of the audible notes of
its converted tracks (the renderings the album plays), measured from
their files when a shape is first set (kept in `shapes.json`, measured
again if the album's converted tracks change in number, such as a second
disc added later). Each piece compares it on its own footing: through
its collection's loudness map and fit, as its notes are (`piano.AsPlayed`).

**Which pieces.** Every converted piece (grades performance,
transcribed, roll, sequenced) whose album is shaped, wherever it plays:
alone, as the album, in a play list, Up next, from the History page, and
the editor's previews. Albums are known by their name (`library.Piece.Album`,
the key `favorites.json` uses too). Native SE files (Zenph, Vienna,
recordings made here) are never shaped, even in a shaped album; an album
of SE recordings only has no panel, and the service refuses to shape it.

**The order at playback**: the loudness map, the pedal map, the fit and
the guard (in the files the piano reads; `api.fitLoudness`), software
voicing, then, as each note is sent (`deck.openShaped`): the shaping and
the guard again, the level (`deck.Subdue`) and the strike limits. Because
the deck asks for each note's shape as it sends the key stream
(`deck.Shaper`, as it does the level), **a change made while the album
plays reaches the notes not yet sent**: heard within a few seconds, as the
piano reads ahead. Otherwise it is heard the next time a piece of the
album plays.

**Stored** in `shapes.json` in the data folder: in the data backups
(`GET /backup?part=data`), and restored only on a Pi that has none
(docs/BACKUPS.md). The files never change.

**API**: `GET` and `PUT /api/v1/albums/{name}/shape` (`contrast`,
`loudness`; either may be left out; 100 and 0 remove the shape),
`GET /api/v1/shapes` (the shaped albums). `Status.shaped` and
`shaped_album` say whether the track playing now is shaped, and follow
changes made while it plays (`deck.Reshape`).

Tested: `piano/shape_test.go` (no change at 100% and 0, the order and the
limits kept for every setting, silent presses untouched, the formula),
`deck/shape_test.go` (a change reaches the notes not yet sent; the
status), and against the simulator (`api/shape_test.go`): what the piano
receives for the album, a track alone, the SE recording in it (as
recorded), a play list, after a measured loudness map; a change while it
plays; reset; refusals; `shapes.json` in the data backup and restored
only when absent. Tried in the simulator's app on a computer and a phone
layout. Not yet heard at the piano.

## How hard a piece works the piano (2026-11-26)

Each key the player holds down is a solenoid kept powered, which makes
heat and wear. Every piece's page now has a **Workload** line
(`piano.MeasureWork`, `GET /pieces/{id}/work`), measured from its files:
- keys held at once on average;
- the most held together for a second, and for ten seconds;
- the longest single hold;
- a level.

Silent presses count, since they hold a key too.

The level compares with what this piano usually plays: the owner's 350
Zenph SE files.
- **light**: within their usual range (average under 2.8 keys, at most one
  key held 10 s, no hold past 10 s);
- **moderate**: up to the most they ever do (average 4.1, five keys for
  10 s, a 19 s hold);
- **heavy**: up to about twice that;
- **very heavy**: beyond.

Measured on samples of each source (average keys held at once: middle
and top tenth; longest hold: middle):

| Source | Average held (p50 / p90) | Longest hold (p50) | Levels |
|---|---|---|---|
| The owner's Zenph SE files (350) | 1.9 / 2.7 | 2.6 s | almost all light |
| Vienna SE (69) | 2.2 / 3.4 | 3.5 s | light to moderate |
| Competition (Disklavier, 150) | 2.0 / 2.6 | 5.6 s | mostly light |
| SUPRA Welte rolls (150) | 2.6 / 3.1 | 4.1 s | light and moderate |
| PiJAMA transcriptions (150) | 4.4 / 6.3 | 6.0 s | mostly moderate and heavy |
| Ampico rolls (150) | 4.5 / 7.0 | 5.4 s | moderate to very heavy |
| 88-note rolls (150) | 4.1 / 5.1 | 1.8 s | mostly moderate |
| Organ rolls, 176-note (60) | 4.3 / 7.0 | 12 s | up to very heavy (a 65 s hold) |

**The 11 holiday organ rolls** (`sepianod work FILES` measures files
outside the library):
- light: Nutcracker "Dance of the Automatons";
- moderate: Noel and Variations, Waltz of the Flowers, Christmas Bells;
- heavy: For Unto Us a Child Is Born, Hallelujah Chorus, Silent Night, He
  Shall Feed His Flock;
- very heavy: O Holy Night, O Little Town of Bethlehem, The First Noel.
  These hold about 9–10 keys down on average, and 10–11 together for over
  10 s.

The figure also measures how much holding a full damper pedal makes
unnecessary (`pedal_free_s`). Under a pedal at 90% or more, a held key
changes nothing in the sound. That is the room the "cool-running
playback" idea could use (docs/ROADMAP.md, idea 2): about 5% of holding
in the Zenph files, but 25–40% in rolls and transcriptions. It needs a
listening test before it is used.

## The competition's original files (2026-11-26)

The owner chose these next. They are the Piano-e-Competition's own
Disklavier PRO recordings, 2002–2018, which the other session found on a
mirror of the competition's site (`DOWNLOADS/ecompetition/`, 2,730
files). MAESTRO is a stripped-down subset of them.
- **Only what MAESTRO lacks is imported**: 1,279 performances, 170 hours,
  including all of 2002. MAESTRO often cuts or joins the competition's
  files differently, so an original counts as new only if:
  - its opening doesn't match a MAESTRO file (the other session's
    catalogue);
  - its entry wasn't matched to a MAESTRO piece by title;
  - none of three 16-note stretches (start, middle, three quarters in) is
    in a MAESTRO file of its year with the same timing, within 15 ms. The
    same piece by another pianist has the same notes but not the same
    timing. This last test removed 344 more.
- **Named from the competition's pages**: pianist (with nationality),
  round, composer and title, for all but 7. Those 7 are missing from the
  archived lists, so their pianist is guessed from the file name and
  their notes say so.
- **Prizes as for MAESTRO**: 136 carry an award, and the 40 by first-prize
  winners are starred (Mei-Ting Sun 2002, Peter Friis Johansson 2014 and
  others).
- Albums "Piano-e-Competition YEAR (originals)", one per year, with
  tracks by pianist. Collection "Piano-e-Competition originals", grade
  Performance (MIDI), the Disklavier curve.
- **What the originals add over MAESTRO is set aside for now**:
  - note-on loudness is the same 7-bit MIDI;
  - the real release speeds have no place in the SE format;
  - the key-position data (polyphonic aftertouch on keys that aren't
    sounding) is not understood well enough to use.

  So there is no gain in re-sourcing the MAESTRO pieces from these.
- `sepianod datasets -only ecomp DOWNLOADS` (`cmd/sepianod/ecomporig.go`);
  it needs `DOWNLOADS/ecomp/` for the names.

## Terry Smythe's reproducing rolls (2026-11-28)

The owner chose "Reproducing rolls only" from Terry Smythe's archive
(`datasets/downloads/terrysmythe/`, personal enjoyment only): the Ampico,
Duo-Art and Welte scans, whose expression is worked out into MIDI
velocities (about 36 to 115, some 70 levels, with pedals). Left out: the
88-note rolls (4,216, one loudness), the organ rolls (226; the owner
already left organ rolls out for the solenoids) and the A-Rolls (210, not
described). Terry Smythe calls the scans "a very close approximation" of
the rolls.

`sepianod rolls -n` surveys all 1,578 (`datasets/import/smythe_reproducing_survey.csv`):

| | Ampico | Duo-Art | Welte |
|---|--:|--:|--:|
| rolls | 755 | 656 | 167 |
| scanned twice (the copy with fewer details left out) | 21 | 57 | 9 |
| already in the library (holiday collection: kept as they are) | 21 | 6 | 1 |
| the same roll as SUPRA's (same number, title and pianist) | | | 24 |
| very heavy for the solenoids | 26 | | |
| **to import** (with the very heavy ones) | **713** | **593** | **133** |

- **Details** come from the text Terry Smythe put in each file (/title,
  /composer, /performer "Surname, First", /roll_number, /roll_type), else
  from the file name (939 of the 1,578 have the text; the rest, torn
  leaders or older scans, have the title and roll number in the name).
- **One collection per system** ("Ampico rolls (Terry Smythe)", "Duo-Art
  rolls (Terry Smythe)", "Welte rolls (Terry Smythe)"), so each gets its
  own loudness map: their expression systems differ. Grade "roll".
- **The 24 Welte twins**: SUPRA's copies stay (the owner's choice); the
  matches were checked by hand (Paderewski's Erl King, Hofmann's
  Polonaise Op. 44, Busoni's La Campanella …).
- **The 26 very heavy Ampico rolls** (Celeste Aida, Kamennoi Ostrow,
  Magic Fire Scene, Hungarian Rhapsody No. 13 …; holding 5 to 9 keys on
  average) come in too, the owner's choice (`-heavy`); each piece's page
  says "Workload: very heavy". Play them sparingly. Over all 1,578: 617
  light, 503 moderate, 431 heavy, 27 very heavy.
- **Imported into the Pi** (2026-11-29, 01:02–01:05): 1,431 added, 8
  already there (the same scan as a holiday one), none failed: Ampico 713,
  Duo-Art 585, Welte 133. Composers given as "Donaldson, Walter" were put
  to the surname (180) and four rolls with two pianists named properly;
  `sepianod rolls` now does both itself.

## The holiday collection (2026-11-26)

The owner asked (through the other session) for holiday music first, in a
collection or play list, starred. `sepianod holiday -server
http://raspberrypi.local "C:\Users\todd\sepiano\datasets"` imports the
other session's catalogue (`holiday/holiday_catalog.csv`):
- 141 distinct pieces, about 12 hours:
  - Christmas 102, Nutcracker 25, Winter 14;
  - sources: Terry Smythe's Ampico, Duo-Art and Welte rolls and 88-note
    rolls; ATEPP, Aria-MIDI and GiantMIDI transcriptions; PiJAMA jazz;
    MAESTRO's Pletnev Nutcracker suites.
- Pieces already in the library keep their details and only get the
  keywords.
- The play lists "Holiday: Christmas", "Holiday: Nutcracker", "Holiday:
  Winter" and "Holiday: everything" hold them, best sources first.
- **Keywords, not stars** (the owner, 2026-12-07: "instead of the holiday
  music having stars, they should simply be nick-named with the song name
  and keywords like "holiday" and "christmas" that can be a result? Once
  we are out of the holidays, the stars will make no sense"). Each piece
  has the keywords "holiday" and "Christmas", and "Nutcracker" or
  "winter" by its category (`Piece.Keywords`: more words search finds a
  piece by, shown on its page as "Also found by", editable in Edit
  details). Its title is the song's name. Until then every piece and the
  four play lists were starred; the stars were taken off.
- **The 11 organ rolls (176-note) are left out**: the owner's decision
  (2026-11-27), once their workload was measured. Written for a pipe
  organ, they hold many keys down for a long time. `sepianod holiday`
  never imports them.
- Running it again adds nothing twice and refreshes the play lists.

## Importing

On the PC, with the service running:

```
sepianod datasets -server http://raspberrypi.local "C:\Users\todd\sepiano\datasets\downloads"
```

- `-only vienna,batik,maestro,supra,asap,pijama` chooses collections
  (all six by default), `-n` lists without importing, and `-limit N`
  imports at most N of each.
- Running it again adds nothing twice (the library knows each file) and
  sets the details again.
- Batch 2 expects `supra/catalog.csv` and `supra/x/SUPRA-master/`,
  `asap/new_performances.csv` and `asap/x/asap-dataset-master/`, and
  `pijama/pijama.csv`, `pijama/shortened-names.txt` and
  `pijama/x_kong/midi_kong/`, as the other session unpacked them.

Code: `cmd/sepianod/datasets.go` and `datasets2.go` (the importer), `se.BosendorferCurve` and
`se.Curves`, `library.AddMIDIWith` and `AddFilesWith` (the curve), the
`Piece` provenance fields, `piano/fit.go` and `api/fits.go` (fits).

## Still to do

- A listening test at the piano: a Vienna piece played native, then
  converted from its own MIDI with Bösendorfer's curve.
- Set each collection's fit by ear (after the technician's work).
- More sources, if wanted (Yamaha's free e-Competition files, Saarland
  Music Data), with their own curve if their MIDI differs.
