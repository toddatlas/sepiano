# The recording editor (piano roll)

The owner asked for it on 2026-11-23: "the recording editor (moving notes,
timing (on/off), release speed, pedals, etc) - essentially anything that
would be associated with the recording/playback", in piano-roll style. The
detailed work is done on a computer, in a browser, so the whole app also has
a layout for wide screens.

## What the first recording showed (2026-11-23)

The owner made one short test recording ("First Test", 64 notes, 34 s). It
seemed reliable, but releases seemed to come up out of sync where the owner
let go together. The owner thinks some key sensors are set too high (late)
or too low (early) against the point where the damper quiets the string.

From that recording (`GET /pieces/{id}/keys`, the Key check screen):

- **G3 let go 305 ms and 568 ms before the rest of its chords**, both times
  it was in one. It also recorded 35% softer (in hammer speed) than its
  neighbours. That fits a G3 sensor problem, but two chords are not proof.
- **Two notes have velocity 0** (A3 at 14.05 s, A4 at 14.43 s): the key
  went down, but the recorder measured no hammer speed. In `record.exe`, a
  press is written with velocity 0 on the path at 0405H–0421H (FW#12, then
  FW#13, then `B=FF, HL=0`), where no hammer timing is used. **On
  playback, velocity 0 is a silent press** (`play.exe` 1044H): the key goes
  down without sounding. (Corrected 2026-11-24: this doc first said the
  hardest strike.) If those two notes sounded when they were played, their
  hammer sensors missed them and they go missing on playback; "fill in"
  (below) gives them the loudness around them.
- The recorder has no per-key correction (docs/SUITE-PROGRAMS.md, "The
  recorder").

The formal tests at the piano, when it can make noise, will show whether
these repeat:

- each key a few times at the same loudness, for velocity;
- chords pressed and let go together, several times each, for releases.

## What can be edited

| | In the SE file | In the editor |
|---|---|---|
| When a note starts and ends | yes, to 1.25 ms | drag; ←/→; type a time; "Move" and "Release" by any ms |
| Which key | yes | drag up or down; ↑/↓ |
| Loudness (velocity) | 10 bits; bigger is softer | drag its stalk; Louder/Softer (5% hammer speed); type a value |
| Damper pedal | 0–255 every 10 ms | draw it |
| Soft pedal | 0–255 every 20 ms | draw it |
| Adding and deleting notes | yes | double-click; Delete |
| **Release speed** | **not in the file** | not possible per note |

**Release speed is not in the file.** A `.kb` release is only a time. How
fast a key comes up is set by the piano's own table, for each key and not
for each note:

- section 5 holds the release target times;
- section 6 holds the release levels;
- section 7 holds the free release time.

Changing those is a settings edit (docs/SETTINGS-EDITOR.md), not a recording
edit. What the editor can do is move a release earlier or later.

Not decoded yet: Stahnke's own `edit.exe` ("INTERACTIVE PERFORMANCE EDITOR",
docs/SUITE-PROGRAMS.md) has commands for sostenuto, cue marks, splice,
mask, mute and "uniform". Its file events for sostenuto are not known.

## How it works

- **Reading** (`GET /pieces/{id}/performance`, `edit.FromPerformance`).
  Each press is paired with the release that follows it on the same key, to
  make a note.
  - A press on a key that is already down ends the note before it.
  - A press with no release lasts to the end.
  - Events outside the keyboard are kept as they are. These are Zenph's
    marks on key 11 and the Bösendorfer's extra bass keys 12–20.

  All 350 performances in the owner's collection come back with the same
  notes and pedals after an unchanged save (`edit/corpus_test.go`).
- **Saving** (`POST /pieces/{id}/edits`, `edit.Doc.Performance`).
  - An original is never changed. Saving it makes an **edited copy** (origin
    `edited`, "Title (edited)", "Edited from …").
  - The copy has its own row in the library. Its metadata is locked from the
    original.
  - An edited copy is saved over (`replace`).
  - Notes on one key may not overlap: a note that starts while the one before
    it is still down ends that one. At the same tick, releases come first, so
    a repeated note is struck again.
- **Hearing it** (`POST /pieces/{id}/preview`). The edited version plays
  from the cursor, without saving.
  - It starts with one second for the pedals to take their places.
  - Notes already sounding at the cursor are left out.
  - Software voicing applies, as it does to every piece.
- **In the browser** (`web/editor.js`). One canvas holds the roll (keys up
  the side, time across), the Loudness, Damper and Soft lanes, and a strip of
  the whole piece.
  - Up to 100 steps of undo.
  - Unsaved work is kept while the app stays open, so leaving the screen
    loses nothing. Closing the page asks first.

## Using it

- Open a piece (Library, or a recording's "Edit" after it is saved), then
  **Piano roll → Open in the editor**.
- **Select**:
  - click a note;
  - drag a box;
  - Shift adds to the selection;
  - **click a key at the left for all its notes.**
- **Change**:
  - drag a note to move it, or its right end to move its release;
  - drag a stalk in Loudness;
  - draw in Damper or Soft;
  - the selection panel has buttons and number fields for exact changes.
- **Correct one key through a whole recording**: click the key at the left
  (for example G3), then "Release by 400 ms", or Louder/Softer.
- **Keys**:

  | Key | Does |
  |-----|------|
  | Space | play from the cursor, or stop |
  | Delete | remove |
  | ←/→ | move 10 ms (Shift: 100 ms) |
  | Alt+←/→ | move the releases |
  | ↑/↓ | change the key |
  | Ctrl+Z, Ctrl+Y | undo, redo |
  | Ctrl+S | save |
  | +, −, 0 | zoom in, zoom out, whole piece |
- **View**:
  - the wheel scrolls; Shift+wheel goes along the piece;
  - Ctrl+wheel (or a pinch) zooms;
  - Alt+wheel makes rows taller;
  - right-drag pans;
  - click the strip at the bottom to jump.

## On a computer

Any computer on the home network opens `http://raspberrypi.local/` in a
browser.

- **1000 pixels or wider**: the tab bar becomes a side bar and pages are
  wider.
- **The editor** uses the whole width.
- **1280 pixels or wider**: the selection panel sits beside the roll.

On a phone the editor works for looking, small changes and playing from a
point.

### Easier to grab (2026-11-27)

The owner asked for bigger handles. The areas that catch the pointer are
now bigger than what is drawn:
- **A note** catches the pointer in a band at least 14 pixels tall, centred
  on its row; on short rows, the nearest note wins. It also reaches 6
  pixels past its ends.
  - A full keyboard's rows are about 7 pixels, so the band roughly doubles.
  - Measured on a demo piece: 15 pixels, against its 10-pixel rows.
- **Length handles**: the end handle is up to 10 pixels wide, and on a
  short note it reaches past the note's end. The start handle is up to 8
  pixels.
- **Grips**: the note under the pointer shows a grip at each end, the one a
  drag would move drawn darker. The status line says "drag to change where
  it ends (or starts)".
- **Loudness stalks** catch the pointer within 10 pixels and have bigger
  heads.
- **The lanes are taller** by default: loudness 88, each pedal 60,
  sostenuto 24 (were 76, 46, 20). Each still has its own Taller and
  Shorter buttons.
- **The side panel** is wider (330 pixels) with larger text (15.5) and
  buttons (40 pixels tall). The status line, the time ruler and note names
  are a little larger too.

## Per-key corrections (built 2026-11-23, the owner's choice)

Corrections put right what this piano's sensors get wrong when it records.
They are kept in one list, `data/corrections.json` (`piano.Corrections`).

- **For each key**:
  - **Loudness**, in % hammer speed. +20 makes the key's notes 20% faster
    (velocity ÷ 1.2), so louder. The limits are −50 to +100.
  - **Press**, in ms. Plus goes down later. The limit is ±300. (Added
    2026-11-24, with the Key check's press timing.)
  - **Release**, in ms. Plus lets go later. The limit is ±1000.
  - A silent press (velocity 640 or more) keeps its velocity, so it stays
    silent. A softer correction stops at 639, so an audible note never
    becomes a silent press (software voicing does the same).
- **Fill in notes with no hammer reading.** The player plays a velocity-0
  press as a silent press. Where the key really sounded and its hammer
  sensor missed it, the note would be lost. With "fill in", a velocity-0
  press takes the median velocity of the notes within one second of it
  (silent presses left out), so it sounds. This is worked out after the
  keys are corrected, and from measured notes only. Leave it off for
  recordings with deliberate silent presses.
- **Where they apply.** When "on", corrections apply as a recording made
  on this piano plays (`Piece.NeedsCorrection`):
  - an origin `recorded`;
  - or an edited copy of one (`from_recording`) that is not `corrected`.

  They apply alone, in albums and play lists (`library.Join` takes a
  `Fix`), and in the editor's "Play from cursor". Now Playing shows
  "Recording corrections on".
- **The files never change.** The Key check therefore always reads what
  the sensors measured, and its suggestions stay true.
- **Putting them into a copy**:
  - "Save a corrected copy" on a recording's page (`POST
    /pieces/{id}/corrected`) makes "Title (corrected)", marked `corrected`;
  - in the editor, "Apply corrections" (`POST /corrections/apply`, the same
    code as playback) puts them into the notes as one undoable step, and a
    save marks the copy `corrected`.

  A `corrected` piece is never corrected again.
- **Suggestions**. A recording's Key check suggests corrections (`piano.Suggest`):
  - a key d% off its neighbours gets the speed that brings it back
    (1 / (1 + d) − 1);
  - a key that goes down or lets go early or late in its chords gets its typical
    difference the other way, rounded to 5 ms;
  - "fill in" is suggested when there are velocity-0 presses.

  Each suggestion has a checkbox. "Use the checked ones" replaces those
  keys' corrections. In an ordinary piece, many keys stand out only because
  of how they were played. The suggestions are only as good as the test
  recording behind them: each key several times at one loudness, and
  chords let go together.
- **Screens**:
  - Record → Corrections (`#/record/corrections`): on or off, fill-in,
    the keys, and the recordings made here;
  - the Key check;
  - a recording's page;
  - the editor.

From the first test recording, for example, "G3 loudness +54%, release
+435 ms" is suggested. That rests on only two notes and two chords.

## The sensor test and checking together (2026-11-24)

- **Record → Sensor test** guides two recordings:
  - loudness: each key four times at one loudness;
  - releases: chords pressed and let go together, three times each, up the
    keyboard.

  "Get ready" arms the recorder with a title ("Sensor test: loudness, …").
  When the recording is saved, its Key check opens by itself.
- **Several recordings checked together** (`GET /keycheck?pieces=a,b`;
  `#/keys/a,b`; ticked on the Sensor test or Corrections screen). The
  pieces are laid end to end, so no chord spans two; more takes give
  firmer suggestions.
- The Key check now also has **press timing** (`piano.CheckPresses`): each
  key's press against the middle press of its chord, flagged at 25 ms or
  more in two thirds of its chords.

## More editing tools (2026-11-24)

The editor's operations live in `web/edittools.js`.

- **Time ranges.** Drag along the time ruler; a click there moves the
  cursor. A range can be:
  - played on its own (the preview's `to`);
  - selected (its notes), copied (notes and pedals), deleted (the time
    removed), kept alone (cropped), or stretched (25% to 400%);
  - slowed down or sped up gradually (`tempoRamp`): time passes f0 times
    as long at the start and f1 at the end, easing between them. 100 to
    130 is a ritardando that ends 30% slower; 100 to 80 an accelerando.
    Notes, pedals and marks move together;
  - given a damper (down, half, up) or soft pedal.
- **At the cursor:**
  - insert silence;
  - paste, either mixed in or into a gap opened for it, with its pedals.

  The copy lasts while the app is open, so it can go into another piece.
- **On selected notes:**
  - copy, cut, duplicate;
  - start together and let go together, chord by chord (presses within
    70 ms);
  - a loudness ramp from one percentage to another (a crescendo or
    diminuendo);
  - even out (towards the median, 0 to 100%);
  - all one length; legato.
  - Selecting: all, velocity 0, silent presses, invert.
- **Silent presses stay silent.** The loudness tools (ramp, even out,
  Softer and Louder, dragging several notes in the Loudness lane) leave
  them alone, and keep every other note at 639 or less. The one note you
  drag, or a velocity you type, goes where you put it.
- **Time edits snap to 20 ms.** Inserting, deleting, copying and pasting
  time round to the pedals' common step (16 ticks: the soft pedal's
  period, two of the damper's), so the pedals move exactly as far as the
  notes and never drift from them.
- **Range previews keep the sostenuto paired**: down at the start if it
  was down there, and up at the end if it is still down
  (`edit.Doc.From`, `Until`).
- **Zoom buttons** (2026-11-26): **Time** zooms in and out across, every
  lane together, centred on the cursor when it is in view; **Notes** makes
  the rows taller or shorter. Each lane (loudness, damper, soft) has its
  own Taller and Shorter buttons at its top right (1, 1.5, 2, 3 or 4
  times; remembered per browser). A taller pedal lane gives finer control
  of the pedal's depth. The damper and soft lanes now have separate
  heights (`DAMP_H`, `SOFT_H`).
- **Size** (2026-11-26): the toolbar's menu, Comfortable, Large or Extra
  large, scales the rows, the text, the toolbar and the panel together
  (remembered in each browser). The lanes below keep about their size on
  screen, so the extra room goes to the notes. **Fit keys** (K) gives rows
  just for the keys the piece uses; **Full screen** (F, Esc to leave)
  hides the app's bars.
- **Note names** are drawn in notes when rows are tall enough (Alt+wheel).
- **Shortcuts:** Ctrl+C, X, V (Shift+V inserts), D duplicates, and Esc
  clears. Undo covers ranges too.

## Hammer readings lost (2027-01-01)

**Why.** Twice the piano's hammer sensors stopped reading some keys
altogether, in the upper half of the keyboard: on 2026-12-23 (A#5, G#5,
C#6, F#6, A5) and 2026-12-31 (D5, E5, D6). The recorder writes such a
press with velocity 0, and the player moves the key without sounding it:
the owner saw "the keys move, just not all the way to the bottom" and
missed soft notes. Both times the readings came back once the piano's own
system had been switched off and on. Nothing said so when the take was
made, so more could be recorded in the same state. The owner asked for a
warning.

**The rule** (`piano.LostReadings`). About 1 press in 100 has no reading
anyway, scattered over the keyboard, so the fault is told by the same key
failing again and again:
- one key has lost three readings or more, at least a third of its
  presses; or
- two keys have each lost two or more, at least half of theirs.

Then every key that lost at least half its presses is listed too. In the
owner's 30 sound recordings (12,000 presses) nothing comes to either; the
nearest is E2, 2 of 3, on 2026-11-29. Both faulty takes pass the first. A
short take with one or two lost notes is not noticed: that cannot be told
from the usual scatter.

**What it shows.** As a recording is saved:
- a message after "Saved the recording": which keys, how many notes, and
  to switch the piano's system off and on before recording again (also in
  the Pi's log);
- the same at the top of the Record screen, until the next take is armed;
- on the recording's page and its Key check, for old recordings too.

It only tells; the recording is saved as ever. Keys pressed silently on
purpose look the same, and the message says so. A copy whose notes were
given a loudness no longer warns.

Tested with the counts of the real recordings (`TestLostReadings`), and
through the simulator, whose recorder can lose keys (`Instrument.LostKeys`,
`TestRecordingLostReadings`).

## Recording details (2026-11-26)

The owner asked for recordings to carry what the library's catalogue
needs, with the pianist defaulting to the owner. The Record screen asks,
all optional:
- **Title**: what is played. Without one, it is "Recording" and the time.
- **Composer**: suggestions from the library's composers.
- **Pianist**: starts as Status → Settings → "Pianist for recordings" (set
  to the owner's name on the Pi). Another name is allowed for a guest, and
  "Make this the usual pianist" changes the setting.
- **Album or series** (for example "Practice, November 2026"). Takes with
  the same album are numbered in order, and the album is kept for the next
  take on that device.
- **Notes**: occasion, edition, tempo.
- **Add to favorites**.

How it works:
- The details are sent when the recorder is armed (`POST /record/arm`).
  While it waits or records they stay on screen, and changes go to the Pi
  as they are typed (`PUT /record/details`).
- When the recording is saved, `api.SaveRecording` puts them on the new
  piece, along with:
  - collection "Recorded on this piano";
  - captured on "This piano (1909 Steinway D, Stahnke SE)";
  - this piano's instrument (`Steinway_SED133291`, so it sorts with the
    Steinway files);
  - the date.
- The next take starts with no title, composer or notes; the pianist and
  album stay.
- The recorder's own file header (title and time) is unchanged.
- Everything can be changed later on the piece's page (Edit).

## Versions and replacing (proposed and built 2026-12-15)

The owner: "when we make an edit to a piece, we should ask if we should
'replace' the one in the playlist, and then simply save the older version
(so that the editor can manage save and version history, allowing us to
go backwards at any point), but the playlist only sees the latest and
greatest provided the 'replace' function is used."

### How it works now

- **Saving an original** ("Save a copy", `library.AddEdited`) makes a new,
  separate piece: titled "… (edited)", `edited_from` the original, its
  album and track cleared, its collection empty (so it is filed under
  "My SE files"), its own row in Pieces. Play lists (`playlists.json`
  holds piece ids), albums (pieces' `album` and `track`), favorites, Up
  next and the history all still point at the original. To hear the edit
  in its album or play list, it has to be added by hand.
- **Saving an edited copy again** ("Save", `ReplaceEdited`) writes over
  its files: the previous edit is gone. "Save as new copy" makes another
  copy. The piece page's Versions card lists the original and its copies.
- **A transcription loses its corrections when edited.** The Pi plays the
  owner's CD and YouTube transcriptions with corrections it applies as
  they play (`fitPiece`: Transkun's soft pedal let up, the treble
  softened, the damper retimed, the recording's own loudness scale), but
  the editor opens the notes as stored, without them, and an edited copy
  plays "as drawn" (`FromTranskun` is false once `edited_from` is set).
  So saving an edit of a transcription drops all four corrections, and
  "Hear here" plays the uncorrected notes. (Recordings made on this piano
  are handled: their corrections are applied in the editor or carried by
  the `corrected` flag.)

### The proposal

1. **One piece, many versions.** Every save makes a new version; nothing
   is ever written over. The original is version 1 and never changes.
2. **On save, a question**: "Use this version in your albums and play
   lists?" with **Replace** (suggested) and **Keep both**.
   - *Replace*: the new version takes the old one's place everywhere: its
     album track, every play list it is in, its star, Up next. The version
     it replaces leaves the lists (not deleted) and is kept under Versions.
     It keeps the piece's own title.
   - *Keep both*: a separate copy, as today.
3. **Go back at any point.** The piece page and the editor list the
   versions (date, time, a note of what changed): hear one ("Hear here"),
   play it on the piano, open it, compare it (drawn as outlines under the
   current one, as "Show the original" does), or **Use this version**,
   which puts it back everywhere in one step.
4. **What you edit is what plays.** A piece opens in the editor as the
   piano plays it (a transcription with its corrections already in the
   notes), and a saved version plays exactly as drawn: the editor, "Hear
   here" and the piano agree. Global settings (the level, software
   voicing) still apply to everything.
5. **The history keeps what played**: an entry for an older version still
   plays that version.

For the owner to decide: Replace as the suggested answer; whether older
versions stay out of the Pieces list (suggested: yes, shown under
Versions and with a "Older versions" filter, as hidden pieces are).

The owner: "Yes, build it".

### As built

- **The library** (`library/versions.go`): `SaveVersion` adds a version
  (`version_of` the original, `version` its number, `as_drawn`, the
  piece's details, collection and keywords kept; its note "Version N:
  what changed"); `Replace` moves the album and track, the star and every
  play-list entry to it and marks the old one `replaced_by`; `UseVersion`
  follows `replaced_by` to the version in use and puts the chosen one in
  its place; `Versions` lists the original and every version (copies
  saved before versions included, by their `edited_from`). The list query
  and the albums leave replaced versions out (`Query.Older` "only" lists
  just them; the page counts them). Files are never written over (the
  service no longer calls `ReplaceEdited`).
- **The service**: `GET /pieces/{id}/performance` gives the piece as the
  piano plays it (`loadAsPlayed`: `fitPiece` on the stored notes;
  `as_played`), and saving and preview start from the same, so pedals
  left unchanged are the corrected ones and preview does not correct
  twice; `POST /pieces/{id}/edits` saves a version (`replace`, `note`)
  and moves Up next with it; `GET /pieces/{id}/versions`;
  `POST /pieces/{id}/use`. A version (`as_drawn`) plays with no fit, map
  or transcription correction, only the guard and the pedal speed limits;
  a recording's corrections still apply until they are put in.
- **The app**: Save… asks "Save a new version" with "What did you
  change?", **Save and use it in this piece's place** and **Save as a
  separate copy**, then opens the new version; the editor's header says
  which version it is and that it opened as the piano plays it. A piece's
  page lists its versions (number, date, in use or not, the note) with
  Open, Edit, Play and **Use this version**, and a version not in use says
  so at the top. The Library's Sort and filter has "Show older versions".
- **Tested**: `TestVersionsReplace` (library: album, play list, star,
  lists, going back and forward, a separate copy, an unchanged save),
  `TestEditor` (service: Replace, the original unchanged, versions, use),
  `TestEditorOpensAsPlayed` (a transcription opens with Transkun's soft
  pedal let up, and its saved version keeps exactly that and plays as
  drawn); in the practice copy with Zimerman's Ballade (YouTube): the
  album, a play list and the star followed version 2, and came back with
  Use this version.

### Use this version for a separate copy (fixed 2026-12-18)

The owner saw the Ständchen twice in the list: the original and the copy
saved that afternoon, before versions. Both were "in use" (neither
replaced), and Use this version did nothing: it followed `replaced_by`
from the chosen version, and a separate copy (saved before versions, or
with "Save as a separate copy") has none, so it found no version to take
the place of. The app did not even offer the button, which it showed only
for a replaced version.

Now `UseVersion` puts the chosen version in the place of the version that
holds the piece's place: the original, or what replaced it, followed to
the end (`inPlace`). The versions list says which that is (`in_place`),
and the piece page shows each version as "in use", "a separate copy" or
"not in use", with Use this version on all but the one in use. A copy
titled "… (edited)" takes the piece's own title when it takes its place,
as a version saved with Replace does. Tested: `TestUseSeparateCopy` (a
copy saved the old way and a "Keep both" copy each take the album track,
play list and star in turn, then the original comes back), and in the
simulator on the piece page (one row left in the list, the album track
and star on the copy, its title without "(edited)").

### Copies saved before versions (fixed 2026-12-15, evening)

The owner's edited Ständchen (a YouTube transcription, saved that
afternoon with the old editor: a pedal change and the start trimmed)
sounded "prepared". The editor had shown and saved the stored notes, and
the copy then played them uncorrected:

- `Piece.FromTranskun` left out every edited copy, so Transkun's soft
  pedal stayed down and its loudness was not put on Zenph's scale;
- `AddEdited` did not keep the collection, so the copy took the loudness
  map of the converted pieces in no collection, measured from one
  unrelated piece (its soft notes stretched far softer).

Now `FromTranskun` covers copies too (only `as_drawn` versions skip the
corrections, as before), and the library gives a copy saved before
versions its original's collection, details and words as it opens
(`fillOldCopies`). The Ständchen copy then opens and plays like its
original (all 1,984 notes the same, the soft pedal let up) with the
owner's pedal change kept. On the Pi it is the only such copy; the other
edited copy, of a test recording, already had its collection. The
editor's header says "An edited copy" for such a copy (it had said "The
original"). Tested: `TestOldCopiesTakeTheirCollection`, and
`TestEditorOpensAsPlayed`, whose test phrase now really holds a soft
pedal (it had none, so its soft-pedal checks passed without testing
anything).

## Next steps, for the owner to choose

The editing tools and the decode of `edit.exe` listed here before are
built (above, and docs/STAHNKE-EDITOR.md).

1. **Formal tests at the piano** (velocity, press and release timing,
   playback), with Record → Sensor test, then the Key check and its
   suggested corrections.
2. **More editing**, if wanted: a velocity curve drawn across a
   passage, and markers with names. (Gradual tempo changes are built.)
3. **Writing trims to the piano** (`putlut`), deferred by the owner until
   the recordings show which keys need it.
