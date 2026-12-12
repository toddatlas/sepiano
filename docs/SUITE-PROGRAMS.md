# The SE Program Suite's programs

What each program of *SE Program Suite v0.95* does, how it talks to the
instrument, and what it can change. Found by tracing the Z80 program each
one uploads (`cmd/sesuite`, `z80/`), from the owner's copy of
`se_program_suite_v0.95_setup.exe` (an NSIS 2.25 installer; 7-Zip unpacks
it). Only `play.exe`, `getlut.exe` (one read-only backup) and
`monitor.exe` (dump commands only, through `semon`) have been run on the
piano.

`sesuite FOLDER` prints the survey; `sesuite -dis NAME FOLDER` a listing.
Keep listings, images and the programs out of the repository: they are
Wayne Stahnke's copyrighted work.

## Every program works the same way

- The Windows side is identical in all of them: upload a Z80 program on
  channel 0, then be a console (channel 1) and a file server (channel 2).
  `sehost` already does both for any of them, and `host` implements every
  file request they use (`0B`–`16`, `38`–`3E`).
- **No program touches an I/O port.** There is no `IN` or `OUT` in any
  traced code: the hardware (actuators, sensors, pedals, MIDI, tape, the
  EEPROM) is reached only through the resident firmware.
- **The firmware interface is a jump table.** Each program starts by copying
  a block of the firmware, whose address it reads from `0001H` (the operand
  of the jump at `0000H`), to just past itself, and calls the firmware
  through that copy, as 3-byte entries. The block is 555 bytes (185 entries)
  in most programs and 585 bytes (195 entries) in the performance programs
  (`play`, `playmidi`, `playeseq`, `midiin`, `edit`, `dump`, `load`, `tape`).
  So the "firmware entry points at 2D10H–2EB7H" are `play.exe`'s copy; the
  same entry has a different address in each program. `sesuite` names them
  `FW#n`, the same in every program.

## The programs

Risk: **R** reads only and moves nothing; **M** moves the piano or reads its
sensors but changes nothing stored; **W** writes the instrument's EEPROM
(its lookup table: calibration and settings).

| Program | Banner | Size | What it does | Files | Risk |
|---------|--------|-----:|--------------|-------|------|
| play | PERFORMANCE PLAYER V50.45 | 8115 | Plays `.kb/.lp/.sp`. In use by `sepianod`. **See the version check below.** | reads a performance | M (W) |
| record | PERFORMANCE RECORDER V30.44 | 4314 | Records from the key and pedal sensors | writes a performance (`.kb$`… then commit) | M |
| playmidi | MIDI FILE PLAYER V50.45 | 7988 | Plays a standard MIDI file | reads `name.ext` | M |
| playeseq | PIANOSOFT DISK PLAYER V50.45 | 7503 | Plays Yamaha PianoSoft (E-SEQ) files | reads `name.ext` | M |
| midiin | MIDI INPUT CONTROLLER V50.48 (2007) | 8478 | By its name, plays MIDI arriving at the instrument's MIDI input, live; Down/Up subdue/restore | none | M |
| edit | INTERACTIVE PERFORMANCE EDITOR V50.45 | 27406 | Stahnke's command-line editor: works through a performance about 28 s at a time, plays it (step by step or in real time), edits single events, sostenuto and cue marks, time and pedals. Its LOUDER, SOFTER and LEVEL write the per-key trims. Decoded in docs/STAHNKE-EDITOR.md | reads and writes a performance | **W** (trims) |
| dump | PERFORMANCE DUMPER V50.44 | 3168 | Sends a performance out to a tape recorder | reads a performance | M |
| load | PERFORMANCE LOADER V50.44 | 3503 | Reads a performance from tape into files | writes a performance | M |
| tape | MAGNETIC TAPE RECORD/PLAY V50.45 | 7946 | Records or plays through the tape interface directly | none | M |
| adjust | MANUAL ADJUSTMENT PROCEDURE V50.44 | 1131 | Steps through the notes for a technician (Space start/stop, Esc next note) | none | M |
| anykey | ANY KEY TEST V50.44 | 539 | Key sensor test (by its name; it checks the keyboard connectors) | none | M |
| anyham | ANY HAMMER TEST V50.44 | 542 | Hammer sensor test (by its name) | none | M |
| sustain | SUSTAIN PROGRAM V50.44 | 752 | Raises and lowers the dampers (Space) | none | M |
| getlut | LOOKUP TABLE RETRIEVER V50.44 | 971 | **Copies the whole EEPROM table to a PC file.** The backup tool | writes `name.ext` | **R** |
| monitor | Z80 MONITOR V50.44 | 3901 | A machine-code monitor at A000H (commands below) | none | R / W |
| setup | LOOKUP TABLE SETUP V50.44 | 2374 | Edits six settings in the table (below) | none | W |
| cal | ADAPTIVE CALIBRATOR V50.44 | 2664 | Plays each note, measures it, stores its actuate and release levels | none | W |
| silent | SILENT NOTE CALIBRATOR V50.44 | 1465 | Calibrates each note's "silent actuate" level | none | W |
| putlut | LOOKUP TABLE INSTALLER V50.44 | 1010 | **Writes a whole table from a PC file** (the restore tool) | reads `name.ext` | W |
| put225, put275, put290, putb, putc7 | LOOKUP TABLE INSTALLER V50.44 | 2595 | Each writes a built-in "prototype" table V30.17: Bösendorfer 225SE, 275SE, 290SE, Steinway B-SE, Yamaha C-7SE. **Erases the piano's calibration.** | none | W |

`uninstall.exe` is the installer's own; it holds no Z80 program. Version
"V50.44" is the programs' release; "V30.17" is the table format.

`dump`, `load` and `tape` need a cassette recorder on the instrument's tape
interface; they are of historical interest only.

## The recorder (`record.exe`), as its code reads

How `record.exe` V30.44 behaves, traced from its Z80 code. `sim` imitates
exactly this, and the deck follows it.

1. It prints its banner and checks the keyboard interlock (FW#3). If the
   interlock isn't ready, it prints "KEYBOARD INTERLOCK FAILURE / VERIFY
   THAT KEYBOARD CONNECTORS ARE PROPERLY MATED" and quits, before arming.
2. It copies section 12 of the table (FW#80). Byte 1 is the **recording
   type** (7 on this piano) and byte 2 the **piano's serial number** (08).
   If either is 0 it prints "ILLEGAL RECORDING TYPE OR MODE" and quits.
   The prototype tables have serial 00, so a fresh table won't record
   until `setup` sets a serial number.
3. It creates `name.kb$`, `.lp$` and `.sp$` (request 12H), and writes the
   `.kb` header:
   - the recording type and the serial number in place of Zenph's `0F 11`;
   - then `00 00`;
   - then the **command-line argument** (request 0FH) as the header text,
     which the player prints when a piece starts. The original host
     passes its second argument, with `\` for a new line. `sepianod` passes
     the recording's title and the date.
4. It prints all three prompts together: "DEPRESS SPACE BAR TO START
   RECORDING", "DEPRESS ENTER TO END RECORDING", "DEPRESS ESCAPE TO
   RESTART". So the second prompt does **not** mean recording has begun.
5. Then, by key:

| State | Key | It prints | Then |
|-------|-----|-----------|------|
| armed | Space | "START RECORDING" | records |
| armed | Enter | "QUIT RECORDING" | closes and deletes the files (14H, 16H), quits |
| armed or recording | Esc | "DISCARD RECORDING" | closes and deletes the files, then starts again from step 2 |
| recording | Enter | "END OF RECORDING" | flushes, closes and commits the files (14H, 15H), quits |

While recording, it reads the key and hammer sensors (FW#9 to FW#15) and the
pedals. It writes key events as their **measured** velocities. Section 12's
word at data offset 4 scales them (256/256 on this piano). **There is no
per-key correction**, so a key whose sensor reads high or low records too
loud or too soft. The app's Key check (`GET /pieces/{id}/keys`) finds such
keys in a recording: record each key a few times at the same loudness. Each
key is compared, in hammer speed, with the median of up to four played keys
on each side; keys 12% or more apart are listed. It also compares each
key's releases with the rest of its chords (docs/RECORDING-EDITOR.md).

**Velocity 0.** At 0405H–0421H the recorder writes a press with velocity 0
(FW#12, then FW#13 carries; `B=FF, HL=0` to the event writer at 05FAH). No
hammer timing is used on that path. The first recording on this piano
(2026-11-23) has two such presses.

**The player treats velocity 0 as a silent press.** At 1044H `play.exe`
jumps from velocity 0 to the same silent-press path as a velocity of 640 or
more (corrected 2026-11-24: an earlier note here said it played at the
hardest strike, from the FW#71 lookup, which the player never reaches for
0). `edit.exe` does the same (5CC2H). So a velocity-0 press is played as a
key moved down without sounding. If the key really sounded when it was
recorded, its hammer sensor missed it, and the note is lost on playback.
What FW#12 and FW#13 read exactly is not traced yet.

## The instrument's EEPROM ("lookup table")

The piano keeps its calibration and settings in a 2048-byte EEPROM. The
firmware reaches it through I/O ports (see "The firmware" below), and every
program goes through these firmware entries. They are confirmed in the
firmware itself:

| Entry | Does |
|-------|------|
| FW#42 | A ← EEPROM[HL]; an address of 0800H or more is a fatal error |
| FW#43 | EEPROM[HL] ← A; carry set when it worked. **It writes nothing when the byte already holds A**; otherwise it writes, then polls until the chip reads back A or a timer runs out |
| FW#44 | HL ← 0800H, the EEPROM's size |
| FW#47, #48, #49, #50 | HL ← 0, 2, 4, 5: where the version, the length, the bottom note and the top note are |
| FW#51 … FW#64 | HL ← the offset of section 0 … 13, read from the directory (FW#51 + n gives section n) |
| FW#65 | HL ← 22H, where the model name is |
| FW#66 | loads and checks the table: notes, key count and section offsets into RAM (D503H–D522H); a bad key range is fatal |
| FW#67, #68, #69 | A ← the bottom note, the top note, the number of keys |
| FW#70 | A ← the key index of note A (fatal outside the keyboard) |
| FW#71 | the velocity lookup: note A, SE velocity HL → L from section 1, A from section 2 (below) |
| FW#72, #73 | section 7's value for a key, and section 8's byte |
| FW#74, #75 | section 6's first or second row for a key, with section 5's first or second word |
| FW#76 | section 9's first byte |
| FW#77 | section 4's value for a key, with section 3's word |
| FW#78 … FW#81 | copy section 10, 11, 12 or 13 (each starts with its own length) into RAM |

The layout (little-endian words), the same in the prototype tables of
`put*.exe` and in the piano:

| Offset | Holds |
|--------|-------|
| 0 | table version, `3017H` (V30.17) |
| 2 | the table's length in bytes: 1873 for the Steinway B-SE, 2048 for the 290SE |
| 4, 5 | the bottom and top note (MIDI numbers): 21 and 108 (A0–C8, 88 keys) on the Steinway B and Yamaha C-7, 12–108 (97 keys) on the Bösendorfer 290, 17–108 (92) on the 225 and 275 |
| 6 | 14 offsets of the table's sections, increasing |
| 22H | the model's name, then CR LF 7FH (`Steinway B-SE`) |
| after the name | a word: where section 9's velocity trims start (`067EH`) |
| sections | below |

The installers fill the rest of the EEPROM with `FF`.

The Steinway B-SE's sections. "Per key" means one value per key, bottom
note first; a grid of n × 88 is stored row by row. "Ticks" are the
calibrator's and player's timer ticks. **Wherever the calibrators tune an
actuator value (the strike, the release, the silent press), a bigger value
means less force; FF means none.**

| # | Offset | Size | Shape | Read by | What it is | Written by |
|--:|-------:|-----:|-------|---------|------------|------------|
| 0 | 34H | 16 | 8 words | FW#71 | **Breakpoints**: the SE velocities the calibration targets, ending in 0. 25 40 64 100 160 256 400 in the prototype, 30 40 64 … in the piano | — |
| 1 | 44H | 616 | 7 × 88 | FW#71 | **Lead time** per key at each breakpoint: the ticks from the strike command to the hammer reaching the sensor, as measured. Prototype rows 28 36 48 64 80 108 136 | `cal`, "ACTUATE LEVEL" |
| 2 | 2ACH | 616 | 7 × 88 | FW#71 | **Strike level** per key at each breakpoint: the value that makes the hammer arrive at the breakpoint's velocity, within 2% (smaller = harder). Prototype rows 18 30 48 68 100 128 160 | `cal`, "ACTUATE LEVEL" |
| 3 | 514H | 2 | word | FW#77 | 288: the silent press's target time | — |
| 4 | 516H | 88 | per key | FW#77 | **Silent level**: the mode-00 value that presses the key down without sounding, in 192–384 ticks. 29 in the prototype, 28–29 in the piano | `silent` |
| 5 | 56EH | 6 | words | FW#74, #75 | The two **release target times**, 60 and 120 ticks (then 0) | — |
| 6 | 574H | 176 | 2 × 88 | FW#74, #75 | **Release levels**: the mode-00 value that lets the key back up in 60 (row 0) or 120 (row 1) ticks, within 25%. Prototype rows 46 and 38 | `cal`, "RELEASE LEVEL" |
| 7 | 624H | 88 | per key | FW#73 | **Free release time**: the ticks a key takes to come back up when let go (value FF), as measured. Prototype 44 | `cal`, "UNCONTROLLED RELEASE" |
| 8 | 67CH | 1 | | FW#73 | FF: the value for letting a key go | — |
| 9 | 67DH | 90 | | FW#76, FW#71 | A byte (100: **the hold level**, used once the hammer has struck); then the trims' on/off flag; then **a signed velocity trim per key**, which FW#71 applies before the lookup when the flag isn't 0 | — |
| 10 | 6D7H | 9 | length + 8 | FW#78; setup | +1 first and +2 last adjustment/calibration note, +3 the calibrator's tries per value (24), +4 first calibration, +5 and +7 the silent press window (192 and 384 ticks, words) | `setup`, `cal` (+4) |
| 11 | 6E0H | 91 | length + 90 | FW#79 | **The player's constants** (below) | — |
| 12 | 73BH | 13 | length + 12 | FW#80; setup | +2 piano serial number | `setup` |
| 13 | 748H | 9 | length + 8 | FW#81; setup | +1 discard silent notes, +2 German note names | `setup` |

**How a note's loudness becomes an actuation (FW#71).** Given a key and an
SE velocity (bigger is softer), the firmware:
1. Applies the key's trim from section 9, if trims are on.
2. Finds the two breakpoints around the velocity (past either end, it
   extends the first or last interval).
3. Reads the key's values at those two breakpoints from section 1, and
   interpolates linearly. It rounds to the nearest whole number. If the
   next row is lower, it treats the interval as flat. The result is clamped
   to 0–255, and an interpolation step over 255 is a fatal error.
4. Does the same with section 2.

`play.exe`, `midiin` and `cal` call it. `lut.Table.Lookup` does steps 2–4
the same way.

**How the player drives a key.** Each key's actuator has two parts:
- a 2-bit **mode**: 01 (strike), 11 (hold), 10, or 00 (gentle force: release
  or silent press);
- an 8-bit **value**, written through ports 33H (register address) and 34H
  (data). In the strike and in mode 00 a bigger value is less force (that is
  how the calibrators tune them); FF is none.

FW#17, #19, #20 and #21 set a key's mode to 01, 11, 10 and 00 with a
value; #19 and #20 act only on a key that is already active. `play.exe`
keeps a time-ordered list of events (type 1, 2, 4 or 8 becomes mode 01,
11, 10 or 00) and runs them from its timer interrupt. For each note at
strike time T it:
1. Prepares the velocity:
   - it scales it by a factor for the subdue level (section 11);
   - it can replace it with a uniform value or add an offset to it.
2. Takes a velocity of 640 or more (section 11's word 28) as a **silent
   note**. Unless "discard silent notes" is on, it is played as a silent
   press:
   - mode 00 with the key's section 4 level;
   - started about twice section 3's 288 ticks before T, kept within
     section 10's 192–384.
3. Otherwise calls FW#71, which returns the lead time (section 1) and the
   strike level (section 2), and schedules:

| When | Event | Value |
|------|-------|-------|
| T − lead − 30 ticks (64 for some keys; longer for very loud notes) | mode 00 | FF (section 8): let the key go, in case it is down |
| T − lead | **strike**: mode 01 | the strike level (section 2) |
| T − lead × 16/256 | a check event | |
| T + lead × 32/256, when section 11 allows it | **hold**: mode 11 | the hold level (section 9's first byte, 100) |

When a key's sensor reports during the strike, the player switches that key
to mode 11, with the strike level as its value. For a soft note (velocity
over 128) it first scales that value by section 11's word 32 / 256.

**Releasing a note.** Before the release, the key spends 8 ticks in mode 10
(section 11's word 34). Then `play.exe` lets it up in one of three ways, by
a measure of the note's timing:
- free, with FF, taking the key's section 7 time;
- the 60-tick release (section 6, row 0);
- the 120-tick release (section 6, row 1).

The measure is computed through FW#190, a table-based function, and
section 11's word 36, then compared with words 38 and 40. The player starts
the release that much early, so the key is up at the recorded time.

The ticks are the 800 Hz performance clock (section 11's word 0). The
player runs its timer at 6,400 Hz (FW#32 divides a 2.048 MHz clock).

**How the calibrators fill the table.** `cal` works through the keys of the
calibration range (section 10) in three phases. Each test press is a
strike, a hold once the sensor fires, 8 ticks in mode 10, then a release:
1. **"UNCONTROLLED RELEASE":** a press at velocity 80, then a free release
   (FF). It times the key's return and stores it in section 7.
2. **"RELEASE LEVEL":** for each of section 5's times (60, then 120 ticks),
   it releases with a trial level and times the return. It nudges the level
   by one (up if too slow) until the time is within 25%, at most 24 tries
   (section 10). The result goes to section 6.
3. **"ACTUATE LEVEL":** for each breakpoint (from the first, or from the
   second after the first calibration), it strikes with a trial level and
   reads the hammer's velocity from the sensor. It moves the level by one
   until the velocity is within 2% of the breakpoint; too soft means a
   smaller level, never below 8. Section 2 gets the level, and section 1
   the ticks from strike to sensor.
4. Then it marks the first calibration as done (section 10 + 4).

`silent` raises or lowers each key's mode-00 level until the key goes down
within section 10's 192–384 ticks, and stores it in section 4.

Section 11, as `play.exe` reads it (its data, after the length byte;
little-endian words):

| Offset | Steinway B-SE | Used for |
|-------:|--------------:|----------|
| 0 | 800 | the performance clock, ticks per second |
| 2 | 22 | the damper pedal's lead: its commands go this many ticks early (27.5 ms) |
| 4 | 120 | the soft pedal's lead: 120 ticks (150 ms) early |
| 6 | 80 | the uniform velocity, when that option is on |
| 8 | 16 | the velocity offset, when that option is on |
| 10 | 208 | scales the velocity of a quick re-strike |
| 12 | 16 | when the check event comes: lead × n/256 before the strike |
| 14 | 176 | re-strikes sooner than this many ticks are handled apart |
| 16 | 256 | a velocity limit for re-strikes |
| 18, 20 | 30, 64 | ticks between letting the key go and the strike (64 for keys marked 2) |
| 22 | 32 | when the hold starts: lead × n/256 after the strike (0 = no hold) |
| 24 | 38 | below this velocity (very loud), the let-go time grows (× 38 / velocity) |
| 26 | 32 | a re-strike timing limit |
| 28 | 640 | **silent-note threshold**: this velocity or more (softer) is a silent press |
| 30 | 128 | above this velocity (softer), the value after the sensor is scaled… |
| 32 | 224 (**160 in this piano**) | …by n/256 |
| 34 | 8 | ticks in mode 10 before a release (also in `cal` and `silent`) |
| 36 | 512 | scales the release measure |
| 38, 40 | 2400, 4800 | the release measure's limits: free release, 60-tick, 120-tick |
| 58–65 | bytes 40 11 10 07 05 02 01 00 | level thresholds |
| 66–73 | bytes, all 0 here | a pedal offset for each threshold, chosen by the `.kb` header's byte 1 and added to every pedal value (0: pedals as recorded) |
| 74–89 | 240 256 256 256 256 256 288 480 | the velocity factor (/256) for each threshold |

Words 2 and 4 are read by `play` only (they were first noted here as
unread; corrected 2026-12-08): the damper and soft pedal timelines start
at minus those ticks (play.exe 06F2 and 07FC, FW#126 negates), so each
pedal is told ahead of time, for the mechanism to get there.

### The player's pedals (read 2026-12-08)

Read from `play.exe`'s Z80 program and the firmware dump (by a helper,
checked by hand at the addresses given); nothing was run at the piano.

- **During play: no speed limit.** Two tasks read the pedal files: the
  damper's (06F2–0781) and the soft pedal's (07FC–088E). For each sample
  they queue its value, and halfway to the next sample the rounded average
  of the two (every 4 ticks, 5 ms, for the damper; 8 ticks for the soft
  pedal), so a jump between samples arrives as two half-jumps; a value is
  queued only when it changes. The 800 Hz timer interrupt sends each due
  value straight to FW#24 or #26. Queues: 200 damper events, 100 soft; the
  "8 s ahead" is the file buffers (800 bytes of `.lp`, 400 of `.sp`).
- **A ramp at the start of each piece** (0782 for the damper, 088F for
  the soft pedal): the ramp level starts at 0; while the file's value is
  above it, the ramp is sent instead and rises 2 per event (a full damper
  stroke in about 0.64 s, the soft pedal's in 1.28 s); the first time the
  file is at or below it, it switches off for the rest of the piece. Reset
  at the start and after Esc, not on resume. A piece starting with its
  pedals up has none.
- **Space (stop), 066F:** interrupts off; FW#22 (keys let go gently);
  the pedals' positions saved (FW#27, #28 → 2416H, 2417H); **FW#29 eases
  both to rest**, 2 units a millisecond (a full stroke in about 0.13 s);
  then FW#16 (everything off) and FW#24, #26 with 0; "STOP PLAYING AT
  TIME=". The clock and the queues stay frozen while stopped.
- **Space again (resume), 06CA:** "RESUME PLAYING"; **FW#30 eases both
  pedals back to the saved positions**, then interrupts on and the next
  queued values play.
- **Esc (restart, 0447), Enter (quit, 0476) and END OF PERFORMANCE
  (0419)**: FW#22, **FW#29 (ease to rest)**, FW#16, FW#34, FW#6. The end
  comes once every queue is empty.
- **One sudden drop: a program error.** The firmware's PROGRAM ERROR
  routine (FW#2, BB09) calls FW#16 (all actuators off at once) with no
  FW#29 first, so "PROGRAM ERROR AT ADDRESS BEDA" drops a held pedal in
  one step. Not traced: what happens if the link drops mid-piece (the
  pedals probably stay until the next program's FW#16, at once).
- `playmidi` has the same stop, resume and quit code; `midiin` eases to
  rest (FW#29) when it quits. `sustain` moves the dampers 1 unit a
  millisecond.

So the piano's own player never lets a pedal drop in one step on stop,
restart, quit or the end, and eases the pedals in at the start of a piece;
during play it sends the file's values as they are, halved into two steps.
That is why the app slows converted MIDI pedals itself
(docs/LIBRARIES.md, "Pedals") and leaves native SE files as recorded.

`setup` edits these six settings, each one byte:

| Setting | Where | Prototype |
|---------|-------|-----------|
| piano serial number (shown as two hex digits) | section 12 + 2 | 00 |
| discard silent notes (true = FFH) | section 13 + 1 | true |
| display German note names (true = FFH) | section 13 + 2 | false |
| first adjustment/calibration note (MIDI number) | section 10 + 1 | 21 (A0) |
| last adjustment/calibration note | section 10 + 2 | 108 (C8) |
| first calibration (0 = true, 1 = false) | section 10 + 4 | true |

`selut TABLE [OTHER]` prints a table key by key and lists every difference
from another table. `selut -key E1 TABLE` shows what FW#71 gives one key
across velocities.

### This piano's table (backed up 2026-11-23)

Retrieved with `getlut` through `sehost`. It took a few seconds, nothing
moved, and the service went back online. The 2048-byte image is on the Pi
in `~/sepiano-data/backups/eeprom-20261123.lut` and in the owner's
`Desktop\SE\EEPROM backups\` (SHA-256 `e40de190…c53ce303b`). It is not in
the repository.

- **"Steinway B-SE", table V30.17**, 1873 bytes: the `putb` prototype's
  layout, the label of Stahnke's Steinway prototype table. **The piano is in
  fact a 1909 Steinway D** (a 9-foot concert grand; the owner, 2026-11-26):
  the table started from the B prototype and was then calibrated on this
  piano, key by key.
- Settings:
  - serial number **08**;
  - discard silent notes **false** (the prototype says true), so notes
    softer than velocity 640 are played as silent key presses;
  - German names false;
  - calibration range **E1 to E1**: running `cal` or `silent` now would
    recalibrate E1 alone;
  - first calibration **false** (it has been calibrated).
- 1,537 of the 2,048 bytes differ from the prototype. Nearly all are the
  per-key values of sections 1, 2, 4, 6 and 7: the piano's calibration.
  The others:
  - the settings;
  - the first breakpoint (25 → 30);
  - section 11's word 32, 224 → 160: once the sensor sees the hammer, soft
    notes switch to a smaller hold value, probably a firmer hold;
  - **a velocity trim of +7 on G3** in section 9. Trims are switched on;
    it is the only one.
- Keys that stand out, read with the sections' meanings:
  - **E1** and **C#3** reach 255 in the soft rows of section 2: the gentlest
    strike the table can hold. For E1 that is from velocity 400 on, so its
    softest notes may come out a little louder than recorded.
  - **A#0** takes 80 ticks to come back up when let go (section 7), against
    about 33 for a typical key, and its release levels (section 6) are
    correspondingly gentle. It is a slow key, perhaps worth a technician's
    look.

  E1 is also the only key in the calibration range, so the last
  calibration or adjustment was probably of that key alone.

### The player's level (read 2026-12-11)

Read from `play.exe`'s Z80 program and the firmware dump, after the owner
found the piano stuck quiet (2026-12-11; nothing was run at the piano):
- **EE80H holds the level** as a count from 0 to 16. Down adds 1, never
  past 16 (0635–064C); Up takes 1 off, never below 0 (064F–066E). Each
  calls 0993, which prints "LEVEL=0 (NORMAL)" or "LEVEL=-n" from EE80H.
  The player also calls 0993 as it starts (02C5), before "START PLAYING".
- **Nothing else writes it.** The player never sets it at its start or
  its end, and the firmware has no reference to EE80H. So a level set in
  one piece stays in the controller's memory for every later program,
  probably until the piano is switched off. The early note "each upload
  starts at 0" (docs/SERVICE-PLAN.md) is not what the code shows: those
  starts must have followed a level already back at 0. The first piece
  played after the fix will show it (the deck's notice, below).
- **What went wrong:** with the volume set by "Piano's own", the deck
  presses Down on the player. Switched back to "On the Pi", it ignored the
  player's level, so the player stayed turned down under whatever the Pi
  applied, and "as recorded" in the app could not reach it. Now
  (`deck.ownLevel`), with the level on the Pi, a player that reports its
  own level below 0 is brought back to 0 with Up, and the app says so.
  `TestPiLevelRestoresThePlayers` (the simulator's `KeepLevel`).

### Warning: `play.exe` checks the table version

At start-up `play.exe` (V50.45) reads the word at FW#47. **If it is not
`3017H`, it overwrites EEPROM bytes 0–255 with 0, 1, 2, … 255 and quits.**
Since the piano plays, its table is V30.17. Never install a table with
another version, and never write the first two bytes, or the next play
will damage the table. No other program has this check.

## The monitor

`monitor.exe` loads at A000H, prints `/` as its prompt and takes one-letter
commands. The hex arguments follow the letter **with no space**, separated
from each other by a space or a comma (`D0000 00FF`). `D` prints lines of
`AAAA=XX XX … ` and then the same bytes as text.

| Command | Does | Safe? |
|---------|------|-------|
| `Dstart [end]` | dump memory, hex and text (128 bytes without an end) | yes: reads only |
| `H a b` | print a+b and a−b | yes |
| `T addr` | copy the whole EEPROM table into RAM at addr | yes for the EEPROM (writes RAM) |
| `V start end dest` | compare two memory blocks | yes |
| `S addr` | show and change memory, byte by byte | changes RAM |
| `F start end byte` | fill memory | changes RAM |
| `M start end dest` | move memory | changes RAM |
| `X [reg]` | show or change the registers | — |
| `I port` | read an I/O port | can have side effects |
| `O port byte` | write an I/O port | **no** |
| `G [addr] [break]` | run code | **no** |
| `P addr` | **write the whole EEPROM from RAM at addr**, then verify | **no** |
| `R`, `W start end [entry]` | read and write memory as a recording ("BEGIN READING", "BEGIN WRITING"), probably through the tape interface: they share firmware entries with `load` | needs a tape deck |
| `Q` | quit | |

The monitor is the way to read the firmware itself: `D` over the console
gives about 850 bytes of memory a second. Nothing in it reads or writes PC
files. `semon` drives it and types nothing but `D` and `Q`.

## The firmware (read 2026-11-23)

Read with `semon`, with the owner's OK, through the monitor's `D`: page
zero and A000H–FFFFH. It took 29 seconds for 24 KB, and nothing moved.
The dump's first 3,901 bytes are the monitor itself and match the uploaded
image byte for byte, so the read path is exact. The images are on the Pi in
`~/sepiano-data/firmware/` and in the owner's `Desktop\SE\Firmware dumps\`,
not in the repository (they are Stahnke's code).

- It is the **"STAHNKE BOOTSTRAP LOADER, V43.47"**, "(FOR USE WITH
  BOSENDORFER SE/PC AND MULTIBUS PROCESSOR)", © 2009.
- `0000H` holds `JP B82AH`, and **B82AH** is the jump table: 195 entries,
  all `JP`. Its text and code follow at BA73H, up to about E172H. Its
  variables are around D4C3H–D540H, E273H–E672H and EE80H (the player's
  level). Apart from the jump, page zero holds leftover bytes: it is RAM.
- **The EEPROM sits behind I/O ports:** the address goes to ports 35H (low
  byte) and 36H (high byte), and the data byte is read or written at 37H.
  A write is checked against a timer (ports 39H and 3BH, an 8254-style
  counter).
- The rest of the hardware, by the entries that use it. "Probably" marks
  inferences from which programs call what:

| Ports | Entries | What |
|-------|---------|------|
| 28H–2FH (in) | FW#3–#15 | key and hammer sensors: `record`, `cal`, `anykey`, `anyham`, and the player's sensor loop (FW#9–#11) |
| 30H–34H | FW#16–#22 | the actuators. FW#16 sets them up for the key count, 4 keys per group and 5 registers per group, all off. 33H is the register address and 34H the data. Per key: a 2-bit mode and an 8-bit value |
| 30H, 31H, 33H/34H | FW#23–#30 | the pedals (read 2026-12-08; "The player's pedals" below): FW#23 and #25 read the damper and soft pedal sensors (30H, 31H; `record` reads them every 8 and 16 ticks); FW#24 and #26 set the damper and soft pedal at once (the value to register D4FC+1 or +3, then 1 to +2 or +4), keeping the value commanded in D4FDH and D4FEH; FW#27 and #28 return those; FW#30 moves both toward L (damper) and H (soft) 2 units at a time with a 1 ms wait (FW#130) after each step, both together, and FW#29 is FW#30 to 0, 0. FW#30 is the firmware's only pedal speed limit |
| 38H–3BH | FW#31, #32, #34, #43 | an 8254-style timer on a 2.048 MHz clock (FW#32 takes a rate in Hz); also the EEPROM write timeout |
| 3DH | FW#35–#39, #45, #46 | an interrupt-enable register: FW#37 and #38 switch the player's timer interrupt off and on (with FW#143 and #144), FW#35 and #36 another source; FW#39 reads a status bit |
| 3CH | FW#40, #41 | a raw register, read and written; not identified |
| 35H–37H | FW#42, #43 | the EEPROM |
| BAH, BBH | FW#107–#113, #147–#156, #193 | a serial channel: the PC link (the exit and error paths use it) |
| B8H, B9H | FW#114–#120, #157–#167, #194 | a second serial channel, probably MIDI (`midiin` uses it) |
| D8H, D9H | FW#141–#145 | the interrupt controller, 8259-style: FW#141 sets it up, #143 masks and #144 unmasks a source, #145 ends an interrupt |
| CAH, CBH | FW#129–#132 | a second timer, for delays: FW#130 waits 1 ms, FW#129 waits HL ms (the pedals and `sustain` use them); FW#131 and #132 give clock rates |
| E0H, F0H | FW#133, #134 | not identified |

  **The sensor scanner (traced 2026-11-26).** FW#3–#15 are short: each
  only reads ports 28H–2FH. A separate scanning circuit presents finished
  events: a key number in port 2BH bits 0–6, added to the lowest key
  (D4D3H, set by FW#6 from the table's key range); the kind of event in
  port 2AH bits 4–7 (FW#15, #12, #11, #14); for a bit-7 event, a 10-bit
  timing count in port 29H plus port 2AH bits 0–1, very likely the hammer
  time that becomes the SE velocity. Port 28H bit 3 is the keyboard
  interlock (FW#3), bit 0 says an event is waiting and bit 2 is an error
  (FW#10). Reads of 2CH, 2DH, 2EH and 2FH (FW#6–#9) carry no data:
  probably acknowledge or reset strobes. **No firmware routine writes to
  ports 28H–2FH, and no suite program reaches the hardware except through
  the firmware**, so the sensors' thresholds (where a key counts as up or
  down) are set in the scanner hardware, not in software or the EEPROM.

  Other entries without ports:
  - FW#87–#106 are the link's buffers. FW#97 tests for a key, FW#99 reads
    one and FW#101 prints a character on the console; FW#104 and FW#106
    receive and send on the file channel.
  - FW#121–#128 are arithmetic.
  - FW#137 and FW#138 set and read one of 8 interrupt vectors; FW#139 and
    FW#140 set and read the NMI handler.

`sesuite -fw IMAGE -org A000 -table B82A` reports, entry by entry, the
ports and fixed memory each one reaches; `-list` prints the listing.

### "PROGRAM ERROR AT ADDRESS BEDA" (seen 2026-11-27)

On 2026-11-27 the player stopped four minutes into a MAESTRO piece and
printed this. Up next then did not start.

- **The error routine.** BB09 is the firmware's error routine:
  1. it disables interrupts and takes its caller's return address;
  2. it resets the stack;
  3. it prints "PROGRAM ERROR AT ADDRESS" and that address (the text at
     BB21);
  4. the program then ends.
- **Where it was called.** BEDA is the return address of a `CALL Z,BB09H`
  at BED7, inside **FW#17** (BE91). FW#17 puts a key into the strike
  (mode 01) with a value: H is the key, L the strike level. FW#17 calls
  the error routine when L is 0, the hardest strike, which it refuses.
  (It also calls it when status port 28H bit 3 is not set: FW#3, at BD51.)
- **Why L was 0.** The strike level comes from FW#71 (section 2 of the
  table). Below the table's loudest breakpoint (SE velocity 30), FW#71
  extends the line and floors it at 0. A note loud enough asks for level 0.
  - The piece had one: a low E1 at velocity 21 at 239.8 s, where E1's limit
    is 25. That is 4:00 into the piece, the minute it stopped.
  - With this piano's table (2026-11-23), the loudest safe velocity is
    10–26 depending on the key.
  - The owner's 350 Zenph files never ask for it (their loudest note is
    24).
  - About 400 of MAESTRO's 1,276 pieces do, and about 40% of ASAP's extra
    pieces, half of the competition originals and 10% of the Ampico
    rolls. PiJAMA and SUPRA never do.
- **What sepianod does about it.** Every note the player is sent is kept
  within its key's limit (`piano.StrikeLimits`, worked out from the
  newest table backup with one level of margin, and applied in
  `deck.openPerf`). The deck also recognises the message, shows it, and
  lets Up next go on (`evProgramError`). The simulator imitates it
  (`sim.Instrument.StrikeLimit`).

## What this means for sepiano

1. **Back up first** (done 2026-11-23). `getlut` copies the EEPROM to a
   file without writing anything to the piano and without moving it (it only
   reads the EEPROM and sends bytes). Stop a paused or playing piece first
   (`POST /api/v1/deck/stop`) so the player quits cleanly. Then, on the Pi:

   ```bash
   sudo systemctl stop sepianod
   cd ~/sepiano-data/backups && ~/sepiano-bin/sehost -exe ../suite/getlut.exe -port /dev/sepiano-piano eeprom-YYYYMMDD.lut
   sudo systemctl start sepianod
   ```

   The file comes back as `name.$$$` and is renamed when complete; a file
   of the same name is replaced, so use a new name. Keep a copy off the Pi
   too. `putlut` can write it back.
2. **Read the table** (done: `selut`, and the section map above, from the
   firmware). Still open: sections 2, 4, 6, 7 and 11 in physical terms, and
   how the actuation event uses section 2's value.
3. **Run any program from the app** (built 2026-11-23 and 24; none run at
   the piano yet). The service runs play, record and getlut itself. The
   Piano tab's Tools (`api/tools.go`) run every other program as a console,
   showing its text and offering its keys:

   | Group | Programs | Given at start | Afterwards |
   |-------|----------|----------------|------------|
   | Tests | anykey, anyham | | |
   | Keys and pedals | sustain, adjust | | |
   | Players | midiin; playmidi (a piece's original MIDI, or an upload); playeseq (an uploaded PianoSoft file) | the file, as `name.ext` | |
   | Calibration and settings | cal, silent, setup; putlut ("Restore a backup") | putlut: the backup, as `restore.lut` | backed up again; a restore is read back and compared |
   | Stahnke's editor | edit | a copy of a piece | a changed performance joins the library as an edited copy |
   | Tape | dump (a piece), load, tape | dump: a copy of the piece | load: the performance joins the library |
   | Factory tables | put225, put275, put290, putb, putc7 | | backed up again |
   | Expert | monitor | | backed up again |

   The safeguards:
   - **Each program must be the one named** (`api.CheckIdentity`, at
     install and at every load). The banners tell the programs apart. The
     six installers share a banner: each factory one carries its model's
     name in its image ("Steinway B-SE", "Bosendorfer 225SE" …), and putlut
     carries none (its image is 1026 bytes, theirs 2611). All 24 programs
     pass under their own name and fail under every other
     (`TestCheckIdentitySuite`, with `SE_SUITE`).
   - **Changing settings** (cal, silent, setup, putlut, edit, monitor) needs a
     confirmation, and an EEPROM backup is taken before and after. The
     tool starts only if the backup before is a whole 2048-byte table.
   - **Factory tables** also need "ERASE" typed: they replace the whole
     calibration.
   - **putlut writes only a valid table.** The table must be whole
     (2048 bytes) and start with 3017H (`checkRestore`). Its model must be
     one that a backup read from this piano shows, imported ones aside
     (`checkModel`). Comparing with the latest backup only would refuse
     the piano's own backup after a factory table for another model. The
     piano is then read back, and a notice says whether it matches.

   The simulator imitates the installers and the tape loader, so these
   paths are tested (`TestToolTables`, `TestToolFiles`). Recording follows
   the recorder's code above, and the Key check reads a recording's
   sensors.
4. **Edit the settings.** The first editor is `setup`'s six fields: a few
   bytes at known places, written through `setup.exe` or `putlut`.
   Calibration (`cal`, `silent`) rewrites many values. Run it only when the
   owner wants a recalibration, and with a backup to return to.
5. **Read the firmware** (done 2026-11-23, `semon`; decoded: the hardware
   map, the actuator modes, how `play.exe` schedules a note, section 11).
   Still open:
   - what modes 10 and 00 do physically;
   - sections 4, 6 and 7 in physical terms;
   - the untraced words of section 11;
   - the ports marked "not identified".
