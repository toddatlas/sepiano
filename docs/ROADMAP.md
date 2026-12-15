# Roadmap: the next stage (2026-11-26)

The owner's six ideas, researched, with what is already known, what each
needs, and a suggested order. Tick items off as they are done. The owner
decides the order; "Suggested priority" is advice.

**Where things stand.** Playback, recording, the Key check, corrections,
every suite program and the piano-roll editor are built. Fine-tuning
playback and recording accuracy now waits for a piano technician: the
action needs work first. So this stage is about the app, the content, and
understanding the hardware.

## Suggested priority

| # | Work | Why now | Needs the owner? |
|--:|------|---------|------------------|
| 1 | **Volume in the app** (idea 2), and backups of the library | Protects the piano and the recordings; small | One listening test |
| 2 | **Hardware picture for the designer** (ideas 6 and 1) | He is engaged now; the sensor answer lies in the hardware | Board photos; send the questions |
| 3 | **Bigger, easier editor** (idea 3) | Usable now; no piano needed | Feedback afterwards |
| 4 | **Libraries of good content** (idea 4) | Biggest gain in what the piano can play | Choose sources; download |
| 5 | **Audio to the piano** (idea 5) | Builds on 4's converter | A PC with Python; rights to the audio |
| 6 | **After the technician:** recalibrate, repair notes that fail, re-measure the sensors, then corrections | Only meaningful once the action is regulated | At the piano |

Items 1, 3 and most of 4 can be built in one go without stopping to ask.

---

## Idea 1: the key sensors (release timing that varies by key)

**Question:** do the key sensors have a calibration stored inside the
instrument, which software could adjust?

**Answer so far (2026-11-26, from the firmware already read):** no setting
for the sensors exists anywhere software can reach.

- The 2 KB EEPROM is fully mapped (14 sections, docs/SUITE-PROGRAMS.md).
  None of it is about the key sensors: it holds the strike, lead-time,
  release and silent-press calibration of the *actuators*, the trims and
  the player's constants.
- The firmware does not measure the sensors itself. A separate
  sensor-scanning circuit hands the computer finished events through ports
  28H–2FH (FW#3–#15):
  - a key number (7 bits, port 2BH), added to the lowest key;
  - the kind of event, as status bits in port 2AH (bits 4–7). Which bit
    is key down, key up or hammer is not fully traced yet;
  - for hammer events, a **10-bit timing count** (port 29H plus two bits
    of 2AH). This is very likely the SE velocity itself: a time, which is
    why bigger is softer;
  - port 28H holds status bits: the keyboard interlock (bit 3), events
    waiting (bit 0), an error (bit 2).
- **Nothing ever writes to the sensor circuit.** No firmware routine and
  none of the 24 suite programs sends it anything (every program reaches
  the hardware only through the firmware's routines). So the height at
  which a key counts as "up" is set in the sensor hardware. It may be fixed
  by components, or adjustable with trim pots on the sensor boards.

**What this means:**
- [ ] **Look at the sensor boards** in the photos for trim pots, DIP
      switches, or a chip with its own program (an EPROM or
      microcontroller). Trim pots would mean a technician can set each
      sensor's sensitivity, with no new parts.
- [ ] **Ask the designer** (questions below). He will know how the scanner
      decides "up" and "down", and whether it can be adjusted.
- [ ] **Software can still compensate** after recording. The Key check
      measures each key's release against its chord neighbours, and the
      per-key release corrections (built) shift them. A sensor set too
      high or too low gives a time error that depends on how fast the key
      rises. Keys mostly rise freely at their own speed (section 7 of the
      table measures it), so a fixed per-key offset should correct most of
      it. To do after the technician's work: re-run the Sensor test, then
      apply the suggested release corrections.
- [ ] Optional: trace FW#11–#15's event bits fully, by recording while
      watching which bits arrive (with `record.exe`'s own code as the
      guide). Needs no new hardware.

**Other storage that shapes playback and recording** (the owner's
question):

| Where | What | Can we read or change it? |
|-------|------|---------------------------|
| EEPROM, 2 KB | the actuator calibration, trims, player constants, settings | Read (backups) and write (restore), done |
| Firmware ROM, CPU board | boot loader, monitor, hardware routines (V43.47, 2009) | Read 2026-11-23; not changeable from software |
| **The programs uploaded each time** (`play.exe`, `record.exe`) | All the logic of playing and recording: scheduling, holds, releases, the level | They come from the PC (now the Pi) every session. A modified copy *could* change behaviour, used privately from the owner's own copy. Not planned; noted as a possibility |
| Sensor scanner boards | where "key down/up" and hammer timing are decided | Hardware: photos and the designer |
| Actuator driver boards | per-key mode and value registers, set at every note | Volatile, set by the player; maybe current settings on the boards |

**Questions for the designer** (draft to send):
1. How does the key-sensor scanner decide a key is up or down: a fixed
   threshold, one per board, or one per key? Is it adjustable (trim pots,
   jumpers, a programmable part)?
2. Is the hammer value a time between two positions? Which positions, and
   at what clock?
3. The reflective sensors vary key to key, and LEDs age. Is there a
   recommended way to restore them evenly: re-aiming, cleaning,
   component changes?
4. Owners report overheating when the player's level is lowered. Is that
   known, and what causes it?
5. Is there a newer firmware, player or recorder than V43.47 / V50.45 /
   V30.44?
6. What would he most like in a schematic: the sensor boards first?

## Idea 2: volume (does the app use the piano's level command?)

**Answer: yes, today it does.** The app's − and + press the player's own
Down and Up keys, exactly as the old suite did ("LEVEL=-1" … "-16").

What the decoded player does with it: before each note, `play.exe` scales
the note's velocity by a factor from section 11 of the table, then looks up
the strike as usual (docs/SUITE-PROGRAMS.md, "How the player drives a
key"). It changes nothing else that the code shows: holds and releases are
the same. So nothing in the decoded code explains the overheating owners
report. It may lie in the drive hardware, or in a different version.

Either way, **doing the volume in the app is easy, and removes the
question**: the piano's level stays at 0 and never changes.

- [x] **Both methods, side by side** (built 2026-11-26, the owner's
      wish): "Volume set by: On the Pi | Piano's own" on the volume card
      and in Settings, remembered on the Pi. A switch while a piece plays
      applies from the next piece. Compare them; refine the Pi's curve
      before dropping the piano's own.
- [x] **App volume** (built 2026-11-26): scale each note's velocity on the Pi as the piece is
      sent, using the same machinery as software voicing (already built,
      already used for every piece). The player's level stays at 0.
  - The piano reads a few seconds ahead, so a change takes a few seconds
    to be heard (as now, roughly).
  - Silent presses stay silent, and audible notes stay audible (capped at
    639, as voicing does).
  - The curve can be gentler than the player's: for example, quiet
    passages quieter without the loud ones losing their shape.
- [x] **A "solenoid work" figure per piece** (built 2026-11-26): the
      Workload line on each piece's page, rated against the owner's Zenph
      files (docs/LIBRARIES.md, "How hard a piece works the piano").
      `sepianod work` measures files outside the library.
- [ ] **Idea: cool-running playback.** While the damper pedal is fully
      down, a key held down does nothing for the sound: the pedal is
      already holding its damper up. If a note ends before the pedal next
      comes up, the key can be let go as soon as it has struck. The sound is
      the same, and the solenoids work far less, which means less heat and
      less wear. It needs a listening test, and only fully pressed pedal
      counts.

## Idea 3: a bigger, easier editor

Everything is drawn small, even on a laptop. To do (no piano needed):
- [x] A **size setting** (Comfortable / Large / Extra large; built 2026-11-26) that scales
      the rows, the lanes, the text and the buttons; remembered.
- [x] **Fit to the keys used** (K): rows only for the range the piece uses, so
      they fill the height.
- [x] **Full screen** (F; hides the side bar), and keyboard zoom (+ and −).
      Pinch zoom on a trackpad (Ctrl + wheel) was already there.
- [x] **Zoom buttons** (2026-11-26): Time (in and out, every lane
      together) and Notes (taller and shorter rows) in the toolbar; each
      lane (loudness, damper, soft) has its own Taller and Shorter buttons
      at its top right, up to 4 times, for fine pedal and loudness work.
- [x] Bigger note handles and lane drag areas; larger fonts in the panel
      (2026-11-27: docs/RECORDING-EDITOR.md, "Easier to grab").
- [ ] Then the owner tries it and says what is still awkward. Asked for
      again 2026-12-12 ("we need to work on the usability of the
      editor"): see "The owner's requests of 2026-12-12" below.

## Idea 4: broad libraries of good content

**The best free sources, best first.** These are personal, non-commercial
licences, and nothing from them goes into the public repository.

| Grade | Source | What | Notes |
|-------|--------|------|-------|
| **Native SE** | [Vienna 4x22 Piano Corpus](https://datasets.mdw.ac.at/datasets/dataset/98ea25fa-2468-43ff-929b-3c926e163583) (mdw, DOI 10.21939/4X22) | 22 pianists × 4 excerpts, recorded 1999 on a **Bösendorfer SE290** | Comes with the SE files themselves (.KB/.LP/.SP): plays as is. CC BY 4.0. Also MIDI made with Bösendorfer's own software |
| SE, as MIDI | [Batik plays Mozart](https://github.com/huispaty/batik_plays_mozart) (ISMIR 2023) | 12 Mozart sonatas complete, about 4 h, Roland Batik, on a Bösendorfer SE290 | Converted from SE at 1.25 ms. The Vienna pairs show how Bösendorfer's software converts, so this can be turned back very closely |
| Performance capture | [MAESTRO v3](https://magenta.tensorflow.org/datasets/maestro) (Google Magenta) | About 200 h of the International Piano-e-Competition, on Yamaha Disklaviers | Velocities and all three pedals. MIDI-only download is about 56 MB. CC BY-NC-SA 4.0. Composer and title metadata included |
| Performance capture | Yamaha's free "Signature MIDI Collection" (e-Competition 2002–2009); [Saarland Music Data](https://resources.mpi-inf.mpg.de/SMD/SMD_MIDI-Audio-Piano-Music.html) | Disklavier performances | Check that the links still work |
| Transcribed from audio | GiantMIDI-Piano (ByteDance), ATEPP | Thousands of pieces transcribed from recordings | Lower accuracy; good for breadth |
| From the score | piano-midi.de, Kunst der Fuge, Mutopia | Typed in from scores | Mechanical; little expression |

**Downloaded (2026-11-26, by the owner's other session, handed over to
this project):** in `C:\Users\todd\sepiano\datasets` on the owner's PC.
That folder is outside the repository, and nothing in it may be
committed. Its `README.md` has the details:
- MAESTRO v3 MIDI: 1,276 performances, with the composer/title/year
  catalogue;
- Vienna 4x22: 113 native SE290 `.KB/.LP/.SP` sets and their MIDI
  versions;
- Batik: 36 movements as MIDI.

Findings there, to verify in the Go code:
- **Bösendorfer's SE→MIDI velocity curve**, fitted from 66 Vienna pairs:
  SE ≈ 524.5·e^(−0.02696·MIDI), within 1.6 SE units over MIDI 15–96;
- its pedals map 0–255 ↔ CC 0–127 linearly;
- converting Vienna's MIDI back with that curve: onsets exact, releases
  95% exact, velocity within 1.4% on average, and 1.9% of the native
  notes missing from the MIDI;
- MAESTRO: 384 or 480 ppq, one tempo each, all three pedals, and two
  files with repeats so fast that releases must be clamped to the next
  strike.

**Batch 2 (downloaded 2026-11-26, same folder; the owner chose all three
the same day; importer built, docs/LIBRARIES.md):**
- **SUPRA**: 456 Welte-Mignon reproducing rolls (Paderewski, Carreño,
  Hofmann, d'Albert, Busoni …), 49 h, CC BY-NC-SA 4.0. Loudness is
  *modelled* from the roll's expression system (about 33–85), both
  pedals are on or off, and the tempo map carries the roll's
  acceleration. Grade "Piano roll (MIDI)"; it will want its own fit.
- **ASAP**: 514 performances not already in MAESTRO, Disklavier-like,
  94 h, with the Disklavier curve.
- **PiJAMA**: 2,777 solo jazz performances *transcribed from audio*, 221
  h, CC BY-NC 3.0, sustain on or off. Grade "Transcribed from audio".
  It is big: about 2,800 pieces.
- On/off pedals (SUPRA, PiJAMA) are slowed for this vintage piano as
  they play (docs/LIBRARIES.md, "Pedals"; the owner, 2026-11-26).
- Held for the owner (terms to accept, or a sign-up): CrestMuse PEDB,
  MAPS. GiantMIDI-Piano needs a browser (Google Drive).

**Batch 3 (downloaded 2026-11-26 by the other session, after the owner
accepted their terms; not imported, the owner's call):**
- **ATEPP** v1.2: 12,011 transcriptions of commercial recordings by 49
  famous pianists (Richter, Ashkenazy, Arrau, Brendel, Horowitz …),
  1,034 h, with continuous sustain and soft pedal. Personal use only.
- **Aria-MIDI** (unique subset): 32,522 transcriptions, about 2,400 h,
  mostly classical. The roughest here: few loudness levels, sustain on or
  off, no titles or performers.
- Together they would be about 44,000 pieces, ten times today's library:
  worth deciding first how big the library and its backups should grow.

To do:
- [x] **Import Vienna 4x22's SE files** (native, so a straight import;
      built 2026-11-26: `sepianod datasets`, docs/LIBRARIES.md).
- [x] **Grade every piece in the app** (built 2026-11-26: Native SE,
      Performance (MIDI), Sequenced (MIDI); a "Sources" filter in the
      Library). Telling SE-converted MIDI and transcriptions apart needs
      the source; to do with the importers. The grade is
      found from the file:
  - timing on a grid means typed in;
  - few distinct loudnesses means typed in;
  - pedal only on or off means typed in or older;
  - the source, where known.

  Then a Library filter: "native SE only", "performances only".
- [x] **A better converter**, one velocity curve per source (built:
      `se.BosendorferCurve`, checked on the Vienna pairs):
  - Bösendorfer's own SE→MIDI curve, fitted from the Vienna pairs and
    turned back, for Batik and similar files;
  - the Disklavier curve, already fitted from Zenph's paired renderings
    (`se.DefaultCurve`), for MAESTRO and the e-Competition;
  - and for every source: continuous sustain-pedal depth (half-pedal),
    the sostenuto and soft pedals, exact timing, re-strikes, and very
    soft notes kept clear of the silent threshold.
- [x] **Bulk import with metadata** (built: MAESTRO from its zip and
      catalogue, Batik, Vienna; each piece records its collection,
      instrument, licence and curve, filterable).
- [x] **Batch 2 importer** (SUPRA, ASAP, PiJAMA; 2026-11-26), with the
      grades "Piano roll (MIDI)" and "Transcribed from audio".
- [x] **Safe pedal speeds** for every piece as it plays (2026-11-26).
- [ ] Listening tests at the piano once regulated: the same piece as
      native SE and as converted MIDI.

## Idea 5: audio (WAV, MP3, a video) to the piano

**It is possible today, with good accuracy for clear solo piano.**
- The leading open tools: [Transkun](https://pypi.org/project/transkun)
  (2024, best published accuracy on MAESTRO v3), and ByteDance's
  [high-resolution transcription](https://arxiv.org/pdf/2010.01815) (2020,
  notes and sustain pedal; pedal onsets about 92% right). GiantMIDI-Piano
  was made this way, from YouTube audio.
- On clean studio recordings they find about 97% of notes. Loudness comes
  out relative, learned from Disklavier data. The pedal is found as on or
  off, not its depth. Old, noisy or reverberant recordings do worse.
- **Resolution:** the tools learn from 7-bit MIDI loudness, so writing SE
  directly gains little true resolution. Going straight to SE does avoid
  one rounding step, and uses this piano's curve.

To do:
- [x] **A PC tool `wav2se`** (done 2026-11-29, docs/AUDIO.md: `sepianod audio`,
      and "Piano - convert a CD" with ripping and MusicBrainz): run Transkun on a recording, convert with the
      Disklavier curve, and upload to the app graded "transcribed". It
      needs Python on the PC. The Pi 4 could do it too, but slowly; fine for
      overnight batches.
- [ ] Later, if wanted: upload audio in the app, and the Pi passes it to
      the PC.
- Rights: use recordings you own or may use. Downloading from YouTube is
  against its terms; the owner decides.

## Idea 6: the piano's architecture and a schematic

The designer has asked for an electrical schematic. The key sensors are
his main concern.

What the firmware already tells us (a block diagram can be drawn now):
- a Z80 CPU board on Multibus, firmware "STAHNKE BOOTSTRAP LOADER V43.47"
  (2009);
- the **sensor scanner** (ports 28H–2FH): key and hammer events, the
  keyboard interlock;
- the **actuator drivers** (ports 30H–34H): 88 keys in groups of 4, five
  registers per group, a 2-bit mode and an 8-bit drive value per key;
- the pedal solenoids and sensors (ports 30H, 31H, 33H/34H);
- an 8254-style timer at 2.048 MHz (38H–3BH) and a second timer (CAH,
  CBH);
- an 8259-style interrupt controller (D8H, D9H);
- two serial channels: the PC link (BAH, BBH) and MIDI (B8H, B9H);
- the 2 KB EEPROM (35H–37H);
- registers not yet identified at 3CH, E0H, F0H.

To do:
- [ ] **System block diagram** from the firmware (above), as a clear page
      to share.
- [ ] **Board photos from the owner:** each board, both sides, straight
      on, in good light, chip markings readable, plus each connector and
      the cables between boards. Name each photo by where the board sits.
- [ ] **Per-board diagrams:** identify the chips from the photos (their
      part numbers), and map connectors to the firmware's ports.
- [ ] **The key-sensor board schematic first:** traced from both sides'
      photos, with a few meter checks by the technician where traces hide.
- [ ] Share with the designer, with the questions under idea 1.

**Started 2026-11-27 (key-sensor rail).** The owner supplied an engineering
brief and board photos. The investigation, its figures and its checklists
are kept outside this repository, in the owner's private
`C:\Users\todd\sepiano\hardware\se-key-sensors\`, because the photos and
correspondence are private. What can be said here:
- the rail is four boards: a "16 Note Key-Detect" (SSB-01-002) at the bass
  end and three "24 Note Key-Detect." (SSB-01-005), Issue 2, linked by
  10-contact connectors and flat cables. The 16-note board carries two
  MAX490 RS-422 transceivers and connects by a 10-way ribbon to a DB-25 on
  the keyframe;
- per key: an Optek OPB606A reflective sensor, a 22 k pull-up, a 74HC132
  Schmitt gate (inputs tied) with a 220 k resistor from its output back to
  its inputs, and a 74HC165 shift-register input; the emitters are fed by
  LM317L current sources; each board has a 78L05 for its logic;
- every chip on the rail is identified and none can store or receive a
  setting; the firmware only reads the scanner. So the key thresholds are set
  by the analog parts, and adjusting resistors is the restoration path;
- next: a power-off continuity session (the 10-wire link, the pull-up
  supply) and the mechanical trip-point baseline, with the owner and Anatoly.

## After the technician (idea 1 continued, and the owner's note on calibration)

- [ ] Back up the table, then **recalibrate** (cal, silent) over the whole
      range.
- [ ] **Repair notes the calibrator cannot do.** The app lists suspect
      keys: today E1 and C#3 sit at 255, the gentlest strike, in the soft
      rows. It proposes values from the neighbours, shows the difference,
      and writes it with a backup and a read-back check. This is
      docs/SETTINGS-EDITOR.md steps 3 and 4, deferred by the owner until
      now.
- [ ] Re-run the Sensor test, and apply the suggested corrections.
- [ ] Formal playback and recording tests.

## Idea 7: play lists you build (asked 2026-11-26)

**What exists:** play lists made from the owner's folders and `.bat`
files (33 on the Pi). The app lists, plays and deletes them, and search
finds them alongside albums ("1 folder or play list"). The service can
already store new ones (`POST /playlists`, `PUT /playlists/{id}`). The
app has no way yet to make one, or to add pieces to one.

To do:
- [x] **New play list** (Library → Play lists): name it. (Built 2026-11-26.)
- [x] **Add to a play list from search:** each search result, and each
      piece's page, gets "Add to play list…", with a menu of the lists and
      "New play list". Several results can be ticked and added at once
      (like Recordings' tick boxes).
- [x] **Edit a play list:** up and down buttons, remove a piece, rename.
      (Dragging to reorder: later, if wanted.)
- [x] **In search, like albums:** play lists you build show in search
      results with "Play all", as the folder ones do now. They are told
      apart from folder lists by a label.
- [x] Play lists keep working when a piece is hidden; the list says so
      ("hidden" beside it).

## Idea 8: backups to the desktop and Google Drive (asked 2026-11-26)

**What exists:** Status → "Back up library" downloads a zip of the
pieces and `settings.json`. It leaves out:
- the play lists;
- voicing and corrections;
- the piano's settings backups (EEPROM);
- the recordings still in staging;
- the installed programs.

**Goal:** everything on the Pi saved to the owner's computer, into a
folder of their choosing. If that folder is inside Google Drive (Google
Drive for desktop keeps a folder such as `G:\My Drive` in step with the
cloud), the backup goes to the cloud too.

To do:
- [x] **"Back up everything"** (built 2026-11-26, docs/BACKUPS.md): one zip with all of it:
  - every piece and its metadata;
  - play lists, settings, voicing, corrections;
  - the EEPROM backups;
  - the installed programs (the owner's own copies; never anywhere
    public);
  - a list of what is inside, with the date.

  The browser asks where to save (set the browser to ask), for example
  the Google Drive folder.
- [x] **Restore from a backup** (built): adds what is missing, never
      changes or removes anything; every file checked first.
- [x] **Automatic backups**: the PC way, set up 2026-11-26 (every 3 days
      at 3 a.m. into `G:\My Drive\Piano backups`, keeping 3, as the owner
      chose). The Pi-to-Drive way stays an option:
  - **From the PC:** a small scheduled task on the Windows PC fetches
    the backup each night into the chosen folder (for example in Google
    Drive). Simple, and nothing to sign in to. It runs only when the PC
    is on.
  - **From the Pi, straight to Google Drive** (with `rclone`, after a
    one-time sign-in): nightly, even when the PC is off. Keeps the last
    few.
- [x] Only what changed (built 2026-11-28, docs/BACKUPS.md): your own
      data whole each time (small), the library only the pieces new or
      changed since the PC's last library file.
- [x] The Status page shows when the last backup was made, and warns if
      it is more than a week old.

## More ideas

- [x] **Back up the library automatically**: done as idea 8 (every 3 days from the PC). The Pi's SD card
      holds the only copies of the recordings made here, and SD cards fail.
- [ ] **A settings backup at the start of each session**, kept for a
      while, so any change in the table is caught early.
- [ ] **A heat watch:** a cheap USB temperature probe near the solenoid
      rail, shown in the app, with a warning.
- [ ] **Practice tools:** record, then compare with the original (already
      possible in the editor with "Show the original"); loop a passage.
- [ ] The iPhone app (later, as planned).

## The owner's requests of 2026-11-26, evening

- [x] **Favorites**: a star on pieces, albums and play lists; "Favorites
      first" (on by default); a Favorites section. Zenph's Steinway files
      start starred (docs/LIBRARIES.md, "Favorites and Best first").
- [x] **Search favors native SE, Steinway above all**: the "Best first"
      order, the default.
- [x] **Editor full screen**: the side bar shrinks to icons in the editor.
      Full screen puts the title beside a one-row toolbar, so the roll
      starts at 48 px instead of 207 on a laptop.
- [x] **Start playback from a point on the bar** (Now Playing): tap or
      drag; the piano takes the player again (a few seconds).
- [x] **Up next**: queue pieces, albums and play lists while one plays.
      Each starts when the one before it ends by itself.
- [x] **The Piano-e-Competition's pianists and winners**: names on all
      1,276 MAESTRO pieces and 465 ASAP pieces; prizes shown, 1st prizes
      starred (docs/LIBRARIES.md, "Who is playing").
- [x] **Holiday collection** (asked through the other session): 141
      pieces, starred, in four starred play lists. Organ rolls held back
      for the owner's decision.

Waiting for the owner's choice (downloaded by the other session, kept in
`C:\Users\todd\sepiano\datasets`, personal use only):
- [x] **The original Piano-e-Competition files** (the owner chose them
      next, 2026-11-26): the 1,279 that MAESTRO lacks, 170 hours, named and
      with prizes (docs/LIBRARIES.md, "The competition's original files").
      Their release speeds and key-position data are set aside.
- [x] **ATEPP** (12,011 transcriptions of 49 famous pianists),
      **Aria-MIDI** (32,522, the roughest) and **GiantMIDI-Piano** (10,855
      from YouTube). Together about 55,000 pieces: decide first how big the
      library and its backups should grow (now 6,916 pieces; a backup of
      about 230 MB). Done 2026-11-29 with the "high quality" ones: 39,816
      pieces (the requests of 2026-11-28).
- [x] **Terry Smythe's reproducing rolls** (imported 2026-11-29: 1,431; the owner chose "Reproducing
      rolls only", 2026-11-28; docs/LIBRARIES.md): Ampico, Duo-Art and
      Welte, 1,439 to import with the 26 very heavy ones (the owner's
      choice), SUPRA's copies kept for the 24 Welte twins. The 88-note
      rolls (4,216, one loudness), organ rolls (226) and A-Rolls (210) are
      left out.
- [x] **The 11 holiday organ rolls**: measured (docs/LIBRARIES.md, "How
      hard a piece works the piano"): 4 light or moderate, 4 heavy, 3 very
      heavy. **The owner decided to leave all 11 out** (2026-11-27).

## The owner's requests of 2026-11-27

- [x] **The piano stopped mid-piece and Up next stalled**: diagnosed and
      fixed. A note too loud for its key stopped Stahnke's player; notes
      are now kept within the piano's table, and Up next goes on after a
      player error (docs/LIBRARIES.md, "Notes too loud for this piano").
- [x] **Advance through Up next**: Next goes to its first item when there
      is no next track; each item has a play button.
- [x] **Play history**: the History button on Now Playing; play again,
      remove one, or clear all.
- [x] **A gentle pedal ending** (2026-11-27): no more hard pedal releases at
      the end of MIDI pieces (docs/LIBRARIES.md, "A gentle ending").
- [x] **History by album or play list**: one row, with + to see the
      tracks, ticked if played.

## The owner's requests of 2026-11-28

- [x] **Import every "high quality" transcription** (done 2026-11-29:
      39,816 pieces, PERiScoPe 26,561, ATEPP 8,545, Aria-MIDI 2,669,
      GiantMIDI 2,041, none failed; the e-Competition rows were all there
      already, as MAESTRO or the originals; their PianoCoRe grades set for
      Best first). First:
  - [x] **The library at that size** (docs/LIBRARY-SCALE.md): one index
        file at start, lists a page at a time, compressed replies. The
        owner approved the design ("Yes, build it").
  - [x] **Backups in two parts**: the owner's data whole, the library
        only what is new (docs/BACKUPS.md). To install on the owner's
        PC (the scheduled task's script).
  - [x] **A loudness map for converted MIDI** (approved: "Yes, approve
        it"; docs/LIBRARIES.md). To hear at the piano.

## The owner's requests of 2026-12-06

The owner listed several and asked to take them one at a time.
- [x] **The history without repeats**: each thing played appears once,
      at its latest play (a piece alone once; an album or play list once,
      its latest play-through, each track once in it). Older repeats are
      taken out when the history is first read.
- [x] **Next and Previous know where a piece came from**: a piece played
      from the History page, the Pieces or Favorites list (as filtered or
      searched) or Recordings carries that list. Now Playing names it
      ("Play history", "Favorites · Piece 2 of 3", a link back), and Next
      and Previous take the piece after or before it there (in the
      history, Previous is the piece played before). Only that piece
      plays; nothing follows it by itself except Up next.
- [ ] **Listen and compare** (next iteration): Zenph's 1955 Goldberg (the
      reference) against the transcription of the CD, recorded at the
      piano with an iPhone, to learn what the converter gets wrong in
      sound (docs/AUDIO.md has the note-level comparison).
- [x] **Finding things in a library of 50,000**: browsing by composer and
      work, works in search, and whole-set recordings found by a piece in
      them (docs/LIBRARIES.md, "Browsing by composer and work"). Installed
      on the Pi 2026-12-06 16:44 (dfc6b30); a fix for the Duo-Art rolls'
      "Nos. 14 eb; 15 Db" titles followed (7ddd8fa, installed 17:00).
- [x] **Where a piece starts inside a whole-set recording**, so "Holds No.
      15" can play from there (align its notes with a recording of the
      piece alone). Built (2026-12-07; `align/`, `api/inside.go`;
      docs/LIBRARIES.md, "Browsing by composer and work"): "Play only
      “Raindrop” · 21:43 to 28:28" under the "Holds …" tag plays just that
      stretch. On 13 MAESTRO sets: 35 of 35 held pieces found, none
      offered that a set does not hold. Installed on the Pi 2026-12-07 13:01.
- [x] Small gaps left from it: Now Playing shows the set's title, not the
      piece's; seeking during such a stretch plays on to the set's end;
      the History page records the whole set. Fixed 2026-12-07: Now
      Playing names the piece, with the recording it is in and its times;
      the bar is the piece's own; a seek stays inside it; the History page
      keeps it as its own row and plays it again as that piece.
- [x] **Search by common names**, with the catalogues cross-referenced
      and each piece's common name shown (docs/LIBRARIES.md, "Finding a
      work by any of its names"). Asking Claude from the app was not
      needed.
- [x] **Best first, quality first**: stars lift a piece only within its
      quality tier; Steinway SE before other SE; prize performances no
      longer starred (docs/LIBRARIES.md, "Favorites and Best first").
- [ ] **Stars for Wayne's native SE files**: which of his series (FP
      recitals, IP historic, JZ jazz, MH and EL) the owner wants starred.
      Begun 2026-12-07 ("Let's star all of the Earl Wild Wayne recordings
      as a start"): the 39 Earl Wild recordings of FP-1001, 1002, 1015 and
      1016 and those four albums are starred. The eight files that are the
      Semiramide Fantasy in parts are not, since the whole is. FP-1016's
      batch file lists no tracks, so it had no album; it is now "Earl Wild
      plays Schumann's Fantasy in C, Op. 17 (FP-1016)", tracks 1 to 3.
      The rest of Wayne's series wait for the owner.
- [x] **The holiday pieces: keywords, not stars** (2026-12-07): "they
      should simply be nick-named with the song name and keywords like
      "holiday" and "christmas" … Once we are out of the holidays, the
      stars will make no sense." Pieces have keywords (search finds them;
      "Also found by" on the page, editable); the 141 holiday pieces get
      "holiday", "Christmas" (and "Nutcracker" or "winter"), and their
      stars and the four play lists' come off (docs/LIBRARIES.md, "The
      holiday collection").
- [ ] **Shaping a converted album**: simple controls, like a photo's
      contrast and exposure: dynamic range (wider or narrower) and overall
      loudness, for a whole album from a CD, YouTube or MIDI. The listening
      comparison will show which controls are worth having. Built
      (2026-12-07; docs/LIBRARIES.md, "Shaping an album"): Contrast 50–200%
      and Loudness ±8 steps on each album of converted pieces, heard within
      seconds while it plays. Installed on the Pi 2026-12-07 13:01; not yet heard.

## The owner's requests of 2026-12-07

- [x] **Audio straight to SE, no MIDI.** The owner: "We absolutely need to
      skip MIDI and go directly to SE … if we have the capability of
      capturing the results earlier in the process and creating SE files
      directly before it's become MIDI, then that is a much superior
      result." Transkun found the times precisely, then MIDI put them on a
      grid; for loudness it weighed every one of 128 levels and MIDI kept
      only the likeliest, which the conversion to the SE scale rounded a
      second time. Take its results before MIDI: exact times, the
      in-between loudness, converted to SE once. No MIDI files kept. Done
      (e83d0fa; docs/AUDIO.md, "Straight to SE, no MIDI"); the converter on
      the PC was updated (the old one kept as
      `sepianod.before-20261207.exe`).
- [x] **Convert Gould's 1955 Goldberg again** that way (the rip on the PC
      is kept, so the CD need not be read again), and measure it against
      Zenph's and the MIDI-path version. Done: the same notes, timing
      within 0.26 ms, finer loudness (177 levels in the Aria, from 57),
      agreement with Zenph's loudness 0.67 → 0.68. On the Pi; the old
      version hidden in an album of its own.
- [x] **Better loudness from audio**: the measure above shows the
      transcriber's loudness estimate, not the rounding, is what differs
      from Zenph's. Studied 2026-12-07 (docs/AUDIO.md, "Better loudness
      from audio: three transcribers"): Transkun, Kong's and Sony's
      transcribers against two answer keys, Zenph's Rachmaninoff CD
      recorded on this piano (exact) and the 1955 Goldberg. Transkun is
      the best (0.95 note by note on the Rachmaninoff); no other and no
      average does better, so the converter stays as it is. Evening out
      loudness was dropped (the owner: the sudden changes can be the
      interpretation; Rachmaninoff's playing jumps 17% note to note).
      The Goldberg's 0.68 is mostly Zenph's reading of the 1955 tape.
- [x] **Listening and audio analysis with iPhone recordings** (the owner,
      2026-12-07: "simply audio analysis"): record the piano playing a
      converted piece and its Zenph original, and compare the sound.
      Prepared 2026-12-08: the starred play list "Listening test: Zenph
      original, then transcription (Rachmaninoff)" (seven pairs, 38 min)
      and the PC tool (docs/AUDIO.md, "Listening tests"). Recorded by the
      owner 2026-12-08 and analysed in the Listen tab and in depth
      (docs/LISTEN.md): four consistent transcription problems, three put
      right at playback 2026-12-09 (docs/AUDIO.md).
- [ ] **Audio analysis in the app** (the owner, 2026-12-08: "critical to
      this project ... seamless, repeatable, and regular"): a Listen tab;
      recordings checked against the file that played, note by note and
      key by key (loudness, strike and release timing, pedals); upload
      first, then a USB measurement microphone on the Pi, a calibration
      test with trends, and audio with SE recordings. Plan in
      docs/LISTEN.md. Step A built 2026-12-08 (upload, the analysis on the
      Pi, the Listen tab); the microphone (B) and the rest to choose.
- [x] Zenph's 2007 Goldberg (official uploads, stereo and binaural): a
      third comparison. Transkun first again (0.866 stereo, 0.849
      binaural; Kong and Sony's 0.78 to 0.83), no average better.
- [x] **Then the other converted CDs** (WTC Book I, Ligeti, Köln, Paris)
      and the YouTube pieces, from their kept recordings. Done
      2026-12-07: 68 tracks transcribed again (82 minutes), then
      `sepianod audio -replace` put them on the piano with the details
      corrected there; the 69 earlier pieces are hidden in "… (old
      conversion, through MIDI)" albums. Every converted album on the
      piano is now straight to SE (100 pieces).
- [ ] **Rework earlier work where it can be improved** (the owner's wish
      to revisit what was done, after this one).
- [x] **Keep the CD rips, as FLAC** (the owner: "Go with FLAC - we can
      always do a disk cleanup later if that becomes an issue"). The rips
      on the PC (4.7 GB as WAV for nine CDs' worth) let a recording be
      transcribed again without its CD. `sepianod audio` keeps each rip as
      FLAC once transcribed, checked to give the very same audio
      (docs/AUDIO.md). A disk clean-up later if space runs short.

## What can be worked on next (2026-12-09)

The owner asked to return to the large plan. Built without the owner,
then tried by them:
- [x] **A calibration test with the iPhone** (docs/LISTEN.md, step C,
      brought forward: the iPhone instead of waiting for the Pi's
      microphone): a test piece the app makes (each key alone at several
      loudnesses, held and let go; pedal lifts), recorded and uploaded
      like the listening test; per key, loudness against velocity, strike
      and release timing, kept as a trend from month to month. Single
      notes, so the room and shared partials cannot blur the key flags
      the way they do in music. Built 2026-12-09 (docs/LISTEN.md, "The
      calibration test, as built"); waits for the owner's first recording.
- [x] **The in-depth checks in the Listen tab**: what was worked out by
      hand on 2026-12-08 (loudness by register, balance within chords,
      the soft pedal's tone, the kinds of missing notes, the sound after
      pedal lifts), reported for every recording; a pair's missing notes
      shown. Built 2026-12-09 (docs/LISTEN.md, "In depth, in the app"),
      with each recording keeping what played when it was made.
- [ ] **Cool-running playback** (idea 2 above): keys let go early under
      a full damper pedal, for less solenoid heat and wear; a switch, off
      until heard.
- [x] **Repeated notes in transcriptions** (researched 2026-12-10;
      docs/AUDIO.md, "Notes the transcribers miss"): mostly a pianissimo
      trill, nearly silent in the recording; detectors from the sound
      alone do not work. Next, if the owner chooses: restoring written
      notes from the score.
- [ ] **Notes from the score**: a public-domain score lined up with the
      transcription; written notes the transcription lacks (trills,
      repeats, soft inner notes) put back at the performer's timing when
      the recording does not contradict them, marked and switchable.
      Started 2026-12-10 (docs/AUDIO.md, "Notes from the score: first
      results"): on ASAP's scores and performances, 80% of the notes put
      back are right and 57 to 71% of the dropped come back; trills and
      repeats wait for MusicXML (ties, trill signs), then a real test.
      MusicXML done the same day ("Notes from the score: the full
      scores"): about three in four right on most music, 66% back. Next:
      each added note confirmed by a second transcriber's weak strikes,
      tested on a real recording with a score (a download to approve).
      First real test the same day ("Notes from the score: the first
      real test"): the Prelude Op. 3 No. 2 and Goldberg Aria to Var. 8
      (Mutopia scores): confirmed by Kong, 12 added, all right, nothing
      added where nothing was missing. Next: more pieces with a
      recording, exact notes and a score, before building it in: the
      Rachmaninoff CD's pieces from IMSLP PDFs, read by Audiveris
      (installed 2026-12-10). Human transcriptions of Jarrett's Paris
      Concert were tried as a second opinion: Kong confirms 3 of their
      139 extra notes, so they will not be used.
- [ ] **Recording age** (the owner, 2026-12-10; docs/AUDIO.md, "Recording
      age and dynamic range"): keep each recording's year, measure its
      dynamic range, and widen the contrast of old recordings. Measured
      first: the 1955 Goldberg tape is not compressed (wider than the
      2007 recording). Calibration needs the original 1920s-40s
      Rachmaninoff or Gershwin recordings beside Zenph's files.
- [ ] **Storage**: the research below, with a recommendation.

Waiting for the owner: a second recording of the listening play list
(the corrections measured; original against original for the
measurement's own spread); the Goldberg listening test; which of Wayne's
series to star; the Pi's measurement microphone (step B); HTTPS for
recording in the app (step E); the technician's work.

## The owner's requests of 2026-12-12 (away from the piano)

Asked from a plane, with the laptop but not the Pi or the piano:
- [x] **The Library less cluttered, the owner's own libraries first**
      ("the swipe to the right that goes on so long has a lot of my
      imported transcriptions hard to reach... too much clutter";
      "Perhaps those selections should be in a pop-up, but at the very
      least ... my SE files, and my CD/YouTube transcriptions ... should
      be prioritized"). Built 2026-12-12 for Pieces and Favorites:
      - the Pi marks each library as the owner's own (`library.Facet.Own`:
        their SE files, recordings made here, their CD and YouTube
        transcriptions);
      - a bar that wraps instead of scrolling sideways: All, My SE files,
        My CDs, YouTube, then "More libraries", a pop-up listing every
        library (theirs, then the imported collections best first), ticked
        to show only those;
      - the order, Best first, Favorites first, the five menus and the
        hidden pieces in a "Sort and filter" pop-up (a round button beside
        the search box), what is on shown under the libraries as buttons
        that take it off;
      - the count, Clear and Select on one line.

      Tried in the practice copy on the laptop (below). Not yet installed
      on the Pi (it is out of reach from the plane).
- [x] **Recordings on the bar, and the owner's own pieces first in
      search** (the owner, the same day: "include 'recordings' on this
      short list"; "the search of all files to be preferential"). The bar
      is All, My SE files, My recordings, My CDs, YouTube, More. In Best
      first, the owner's CD and YouTube transcriptions now come right
      after their SE files (`BandOwnAudio`, within `TierNative`: other
      Steinway renderings, no instrument named, their own SE files for
      other instruments, then their transcriptions, then Vienna's
      Bösendorfer files); before, they came with the 40,000 imported
      transcriptions, after every performance and roll. The whole order
      was set out to the owner, who may adjust it.
- [ ] **The editor's usability** (idea 3's last step: "the owner tries it
      and says what is still awkward"). The owner can look at it away
      from the piano in the practice copy. Done the same day, with the
      owner's go-ahead:
      - [x] it opens on the music: the rows fit the keys that hold 98% of
            the notes when every key used would be cramped (Liebesleid's
            one glissando to C8 had put the music out of sight), and on a
            phone the middle of the music is in view;
      - [x] the panel's help is folded ("How to use the editor"),
            remembered when opened;
      - [x] on a phone the view buttons wait behind "More" (three rows of
            buttons, not six);
      - [x] **notes coloured by loudness** (the owner: "louder notes a
            hotter color, and the softer notes a cooler color"): blue,
            teal, green, amber, orange, red on one scale for every piece;
            notes softer than the piano's calibration covers (velocity
            over 400) violet and outlined, "may not sound"; a key under
            the roll with a switch back to plain. Richer on 2026-12-15 (the
            owner: "only two colors ... we need more color, and more color
            range"): ten hues (deep blue to crimson) with a darker edge on
            each note, spread by default over the piece's own range (its
            velocities at 2% and 98%; the owner's pieces use about half of
            the piano's), or over the piano's (400 to 24), or off; the key
            shows the velocities at its ends.
      - [ ] the owner tries it on real editing and says what else.
- [ ] **Hearing edits away from the piano** (the owner: "a lightweight
      synth that can emulate the sound of the piano ... this would allow
      remote editing away from the piano"; "pretty important"): a piano
      sound in the browser (laptop and iPhone), not on the Pi. Researched
      2026-12-12 (docs/PIANO-SOUND.md): our own small player in the editor
      with VCSL's Steinway B samples (CC0). Downloaded with the owner's OK
      and built (2026-12-15): **"Hear here"** in the editor, the pedals as
      depths. Then calibrated against this piano (the owner: volume and
      pedal corrections must be heard accurately): its loudness per
      velocity, key balance and dampers measured on Zenph's CD of this
      piano; the player now agrees with the CD note by note as closely as
      the CD's second recording does. Waits for the owner's ear, and for
      an install (with the samples) on the Pi.
- **Working away from the piano.** The app runs on the laptop with the
  simulated piano (nothing is heard): the "practice copy",
  `C:\Users\todd\sepiano\simdata` (never in the repository). It holds the
  2,537 pieces of an earlier test copy (the owner's 592 SE files among
  them), samples of every imported collection, all the CD and YouTube
  transcriptions, and the owner's own data from the nightly backup
  (recordings, favorites, play lists, settings). Start it from the
  working copy's `.claude/launch.json` (not committed; "sepiano-travel",
  http://127.0.0.1:8083), or run
  `simdata\sepianod.exe -simulate -demo=false -addr 127.0.0.1:8083 -data simdata\data`.
  Anything built away is installed on the Pi on return, with the owner's
  OK; the Pi cannot be reached from outside the home network.

## Later: storage and working from any computer (the owner, 2026-12-07)

Not for now; on the overall list.
- [ ] **A personal backup place other than Google Drive.** The owner's
      Google Drive belongs to a company Google Workspace account; going
      over its storage triggers a per-user fee that adds up over a year.
      The piano's nightly backups go to `G:\My Drive\Piano backups` today
      (the library in parts of about 400 MB, 1.5 GB at first, then only
      what is new), and the CD rips are not backed up at all. Investigate
      a personal alternative (a personal cloud plan, a NAS or a USB disk,
      a backup service) and move the backups there.
- [ ] **All AI work in one synchronised cloud drive**: projects, data,
      references and files, synchronised like Google Drive, so any
      project can be picked up from any computer; documents stored and
      shared from the same place. Investigate the options (and what this
      repository, the private folders beside it and Claude's own project
      memory would need to move).
