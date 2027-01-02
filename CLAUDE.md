# sepiano

Open-source replacement for the Windows "SE Program Suite" that drives a
Stahnke SE reproducing piano. The piano is a Steinway with the SE system
(rendering name `Steinway_SED133291`, "New York").

- `README.md` covers status and the tools.
- `docs/SE-FILE-FORMAT.md` and `docs/SE-SERIAL-PROTOCOL.md` are the
  reverse-engineered specifications. Trust them; every claim is backed by the
  decompiled code, the file collection or captures from the real piano.
- `docs/SUITE-PROGRAMS.md` is the suite's other programs, the firmware, and the
  piano's EEPROM table, decoded; `docs/STAHNKE-EDITOR.md` is Stahnke's own
  performance editor, decoded. `docs/SETTINGS-EDITOR.md` is the design
  for editing that table from the app, with the owner's decisions (steps 1
  and 2 are built). `docs/RECORDING-EDITOR.md` is the piano-roll editor for
  recordings, and what the first recording showed.
- `docs/SERVICE-PLAN.md` is the piano service, `sepianod`: a daemon on the
  Raspberry Pi hidden in the piano, with a web UI and later an iPhone app.
  Phase 1 is built and installed on the Pi. **The piano's owner decides what
  to build next and in what order.** Check its "Open decisions" before
  starting large work.
- `api/openapi.yaml` is the service's API contract; keep it in step with
  `api/server.go`.
- `docs/ROADMAP.md` is the next stage (2026-11-26): the owner's six ideas,
  researched, with a suggested order and a to-do list. Tick items off
  there as they are done.
- `docs/AUDIO.md` is the CD and recordings converter (on the PC: rip,
  Transkun, add to the piano).
- `docs/LISTEN.md` is audio analysis in the app (the Listen tab;
  recordings checked against the file that played); step A is built.
- `docs/LIBRARY-SCALE.md` is the library at 50,000 pieces: what was
  measured, the index and the paged lists. `docs/BACKUPS.md` has the two
  backup parts; `docs/LIBRARIES.md` the loudness map for converted MIDI.

## Working with the owner

The piano's owner directs this project and is not a programmer. Explain
in plain words, and say what they should see or hear at the piano.

- **Where the work goes.** Push to the owner's repository,
  `toddatlas/sepiano` (`origin`), on `main`. `brbkr/sepiano` (`upstream`)
  belongs to Jeff Brubaker, who started the project. Pull from it only to
  bring in his changes. brbkr/sepiano#1 offers him the Phase 1 work; it is
  a side channel. Commit as `toddatlas` with
  `121987941+toddatlas@users.noreply.github.com`, so no real email enters
  the public history.
- **Save progress at every step.** The owner asked for this: "Throughout
  the process I need you to be saving your progress". After each tested
  change:
  - commit and push;
  - update this file's status section and the docs in `docs/`.

  The working copy may be in a temporary folder. GitHub and these docs
  are the lasting record.
- **The order of work**, as the owner set it (2026-11-23):
  1. Playback, albums and play lists. Done and confirmed at the piano.
  2. The suite's other programs. Unpacked and decoded. Recording, the
     Key check and Tools are built. One short test recording was made
     (2026-11-23); formal tests at the piano wait until it can make noise.
  3. The piano's own settings. The read-only Piano tab and software
     voicing are built.

     **Deferred by the owner:**
     - writing trims to the piano (`putlut`);
     - setting calibration values by hand (the calibrator sometimes fails
       on a note, and that stops the whole run).

     First the owner wants to learn from recordings which keys record at
     the wrong velocity.
  4. The recording editor (asked for 2026-11-23, while the formal tests
     wait). The piano roll is built (docs/RECORDING-EDITOR.md). The
     detailed work is done on a computer, so every screen also has a
     wide-screen layout. Per-key recording corrections are built too (the
     owner chose them next, 2026-11-23).
  5. Later: an iPhone app.

  Finish and verify one stage before starting the next. Ask before
  starting large work.
- **The piano is a 1909 Steinway D** (a 9-foot concert grand), retrofitted
  with a Stahnke SE system. Its table calls it "Steinway B-SE": that is
  the label of Stahnke's prototype table for Steinways (`putb`), which
  this piano's table started from, not its model (owner, 2026-11-26). A D
  behaves quite differently from a 7-foot B, so:
  - the calibration values are this piano's own;
  - Stahnke's factory "Steinway B" table is only a starting point, never
    a reset;
  - Steinway renderings are still the best match. Prefer them.
- **It is a vintage acoustic piano, not a MIDI instrument.** Never send
  sudden full pedal moves: sources with an on/off sustain pedal are
  smoothed at playback (docs/LIBRARIES.md, "Pedals").

- **At the piano.** Don't play, record or run tools on the real piano
  without asking; the owner tries new features there. Writing the EEPROM
  needs the owner's explicit OK and a verified backup (see Hard rules).

## How it works, in one paragraph

`play.exe` is not really a player. It uploads a Z80 program (Stahnke's) into
the piano's controller, then acts as a terminal (channel 1: text out, keys in)
and a file server (channel 2: the Z80 asks for blocks of `.kb/.lp/.sp`).
`sehost` does the same. It reads that Z80 program from the user's own copy of
`play.exe` (`host.LoadProgram`) and never ships it.

## Layout

| Package | Role |
|---------|------|
| `se/` | `.kb/.lp/.sp` codec (byte-exact on the whole corpus), scrambler, SE ⇄ MIDI |
| `smf/` | minimal MIDI file reader/writer |
| `link/` | frames, CRC, ARQ link, clock-paced pump, simulated cable (`NewPipe`) |
| `host/` | Z80 program extraction, session, console keys, file service |
| `sim/` | simulated instrument: real link protocol, player/recorder behaviour, 800 Hz clock |
| `deck/` | the instrument controller: one goroutine owns the link, keys ⇄ console confirmations |
| `library/` | performance store: files + `.json` metadata, one index file read at start (`index.go`), lists a page at a time (`query.go`), upload/zip/MIDI/export |
| `api/` | REST + SSE (`openapi.yaml`), program installs, touch icon |
| `web/` | the PWA: plain HTML/CSS/JS, no build step, embedded in `sepianod` |
| `z80/` | Z80 decoder and tracer, for studying the suite's programs (and later the firmware) |
| `lut/` | the instrument's EEPROM lookup table: header, settings, sections (`selut` prints and compares) |
| `edit/` | a performance as notes and pedal curves for the piano-roll editor, and back; "play from here" |
| `listen/` | recordings of the piano checked against the file that played: spectrum, lining up, each note, keys, pairs (docs/LISTEN.md) |
| `cmd/` | `sedump`, `se2mid`, `mid2se`, `sehost`, `sesniff`, `sepianod`, `sesuite` (survey of the suite's programs and the firmware), `selut` (lookup tables), `semon` (memory dumps through the monitor) |
| `deploy/` | systemd unit, udev rule, avahi file, `install.sh` (on the Pi), `deploy.sh` (from here) |

## Commands

```bash
go vet ./... && go test ./...      # all tests; link tests take about 25 s, deck about 13 s
gofmt -l .                         # must print nothing
GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/ ./cmd/...   # for the Pi
go run ./cmd/sepianod -simulate -addr 127.0.0.1:8080 -data ./devdata             # service + UI, no piano
deploy/deploy.sh                   # build, copy and install sepianod on the Pi (ssh alias "pi")
```

- On Windows, Git Bash's `ssh` can't use keys held by the Windows ssh-agent.
  Use Windows' OpenSSH: `SSH=/c/Windows/System32/OpenSSH/ssh.exe
  SCP=/c/Windows/System32/OpenSSH/scp.exe deploy/deploy.sh`.
- On the owner's Windows PC, Go is in `C:\Program Files\Go\bin`. A shell
  started before Go was installed may need it added to `PATH`.
- Git for Windows defaults to `core.autocrlf=true`; `.gitattributes` keeps
  checkouts LF so `gofmt -l .` stays clean.

- Corpus tests read the recordings from the parent folder or `$SE_CORPUS`, and
  skip when they aren't there.
- The `play.exe` extraction test needs `SE_SUITE=<folder with play.exe>`.
- `go build` needs `-buildvcs=false` only outside a git checkout.

## The hardware

- **Raspberry Pi 4**, Raspberry Pi OS Bookworm, arm64. Go is **not** installed
  on it: cross-compile, then `scp` the binaries over. By convention:
  - binaries in `~/sepiano-bin/`;
  - `play.exe`, `record.exe` and songs in `~/sepiano-data/`.
- **SSH:** each developer adds their own key and a host alias (e.g. `pi`) in
  `~/.ssh/config`. The home network's DNS can't be changed; use the IP in the
  alias, or mDNS (`<hostname>.local`).
- **Two USB serial adapters** are on the Pi. Check
  `ls -l /dev/serial/by-id/`, because the `ttyUSB` numbers depend on plug-in
  order:
  - **Prolific PL2303 → the piano**, wired directly. It has been `/dev/ttyUSB1`.
  - **Keyspan USA-19HS → the old XP ThinkPad**, through a null-modem adapter,
    used to capture the original `play.exe`. It has been `/dev/ttyUSB0`.
- **The piano talks at 57600 baud.** It is silent until a host sends a
  handshake.

### The service on the Pi

- `sepianod` runs as the `sepiano` user (systemd unit `sepianod`), serves
  `http://raspberrypi.local/` on port 80, and keeps an idle link to the piano
  on `/dev/sepiano-piano` (a udev symlink to the PL2303).
- Data: `/var/lib/sepiano/{library,programs,staging,settings.json}`.
  `play.exe`, `record.exe`, `getlut.exe` and the eight tools (anykey,
  anyham, midiin, sustain, adjust, cal, silent, setup; installed
  2026-11-23) are in `programs/`. All 24 suite
  programs are in `~/sepiano-data/suite/` for `sehost`.
- **It owns the serial port.** Before using `sehost` by hand:
  `sudo systemctl stop sepianod`; afterwards `sudo systemctl start sepianod`.
- Logs: `journalctl -u sepianod -f`. Status: `curl -s localhost/api/v1/status`.
- Add songs: `sepianod import DIR` (uploads to the running service; `-server
  http://raspberrypi.local` from another machine), then `sepianod tag DIR` to
  apply the album `.bat` catalogs (`-n` first for a dry run). Library metadata
  is re-derived from file names and `.kb` headers when `library.metaVersion`
  goes up; fields set by hand or by `tag` are `locked` and kept. Backup of the
  pre-v2 metadata: `/var/lib/sepiano-meta-backup-20261123.tar.gz`.
- Single pieces can also go through the web UI's Upload screen.
- `sepianod tag -write-bats DIR` also checks that every folder has a batch
  file playing all of it, and writes `play_folder.bat` (first line
  `rem … Written by sepianod tag.`) where none does; it never touches other
  files, and rewrites only its own. The suite's album batch files
  (`_FP1002.BAT` …) convert (`kls2bit`, `bit2wav`); they never played.
- Albums and play lists play as one joined performance (`library.Join`, files
  in `/var/lib/sepiano/play/`); renderings are chosen Steinway first
  (`library.Rank`). Play lists live in `/var/lib/sepiano/playlists.json`.

### Working with the piano

1. **Check the link first** with `sehost -probe -port <dev>`. It does a
   handshake only and uploads nothing. If no bytes come back, it's a cabling
   or power problem, not a protocol one: try `sehost -lines`, then check the
   adapter.
2. **Play:** `sehost -exe play.exe -port <dev> -trace -capture runN SONG`, run
   from `~/sepiano-data`. Use tmux or `ssh -t` when someone needs the player's
   keys: Space stop/resume, Enter quit, Esc restart, Up/Down level.
3. **You cannot see or hear the piano.** Ask the person at the piano what
   happened, and say what they should expect before playing.
4. `10Sec-C9-400` is Zenph's near-silent lead-in file. Use a real piece (e.g.
   a Rachmaninoff file) to check that keys move.

## Hard rules

- **Never commit copyrighted material:**
  - Stahnke's programs (`*.exe`, extracted Z80 images);
  - the recordings (`.kb/.lp/.sp`, `.mid`);
  - EEPROM tables (`.lut`, from `getlut`);
  - memory and firmware dumps (`semon`);
  - **full session captures** (`sehost -capture` `.tx` files contain the
    uploaded Z80 program).

  `.gitignore` blocks most of these. The repository is public. `link/testdata/`
  holds only small link-frame captures; check new test data with `strings`
  before adding it.
- Keep `se` byte-exact: `go test ./se` re-encodes every corpus file and must
  stay identical.
- Protocol changes must keep passing the real-capture tests in
  `link/capture_test.go`, which replay real `play.exe` and piano traffic.
- **The piano's EEPROM holds its calibration and settings** (docs/SUITE-PROGRAMS.md).
  Never run a program that writes it (`setup`, `cal`, `silent`, `putlut`,
  `put*`, the monitor's `P`) without the owner's explicit OK and a verified
  `getlut` backup. Never write a table whose first word isn't `3017H`:
  `play.exe` would then overwrite the table's first 256 bytes.

## Facts that are easy to get wrong

- SE velocity is an **inverse** scale: bigger means softer. It's 10 bits.
- `.lp` is the damper ("loud") pedal, sampled every 10 ms. `.sp` is the soft
  pedal, sampled every 20 ms. A `.kb` tick is 1.25 ms.
- **The piano's firmware does not use the PC's handshake logic.** It echoes
  each handshake frame and interleaves IDLE frames. `link` only treats 16
  non-handshake frames in a row as "peer is up" (`quietUp`).
- The piano's frames, idle ones included, carry its 800 Hz playback clock in
  `ts`, which gives a live position.
- The player's level only goes from 0 (as recorded) down. It can't go louder.
- **A note louder than its key can strike stops the player** ("PROGRAM
  ERROR AT ADDRESS BEDA": the firmware's FW#17 refuses a strike level of 0).
  MIDI sources have such notes; every note sent is kept within the table's
  limits (`piano.StrikeLimits`, docs/SUITE-PROGRAMS.md).
- **Never drop the link while the piano is taking a program.** Cut off
  mid-upload, the real piano took no program at all until it was switched
  off and on (2026-11-24; docs/SE-SERIAL-PROTOCOL.md, the last section).
  Let a program start, then end it with its own key (Enter for the player).
- The suite never creates its `HKLM\Software\SE Program Suite` registry key,
  so the original programs rescan the ports every launch.

## Status (end of the first working session)

- Verified on the real piano from the Pi: the handshake, the upload, the file
  service, and a full 3:49 piece. The piano's clock ran at 799.99 of 800
  ticks/s, file replies took ≤ 4 ms, there were no link errors, and the pacing
  sounded right by ear.
- Not yet tried: the player keys over the link, `record.exe`, re-uploading on
  a link that's still up, and piano power cycles. That's Phase 0 in
  `docs/SERVICE-PLAN.md`, which needs someone at the piano.

## Status (end of the second session: the service)

- `sepianod` Phase 1 is built: deck, simulator, library, API, PWA, recording,
  deploy. All of it is tested against `sim/` (`go test ./...`).
- Installed on the Pi. The idle link to the real piano comes up and stays
  clean (no retransmits or NAKs); `play.exe` is installed. The library holds
  the songs from `~/sepiano-data` and the owner's collection from their
  Desktop (uploaded with `sepianod import`).
- **Confirmed on the real piano through the service:** full pieces play from
  the phone UI; Enter → "QUIT PLAYING"; Space → "STOP PLAYING AT TIME=3912"
  (hundredths of a second); Down → "LEVEL=-1" … "LEVEL=-16", and −16 is the
  floor (Down there prints nothing).
- **Not yet checked at the piano:** resume and restart text, recording
  (`record.exe` is not installed; it's in the suite installer on the owner's
  Desktop), piano power cycles.
- Lesson: a serial port opens only once. Close a connection fully before
  opening the next (`deck.release`), and close the port when a link dies.
  `sim.Instrument.Dial` enforces this so tests catch it.

## Status (third session, 2026-11-23)

- Library metadata from `.kb` headers, album `.bat` catalogs, `NAMES.TXT`
  and better Zenph-name parsing; 1,738 pieces from the owner's Desktop
  (`C:\Users\todd\OneDrive\Desktop`, which is in OneDrive).
- Albums, play lists, continuous play of a whole album or play list,
  previous/next, Steinway renderings first. On the Pi: 36 albums, including
  "Bach: The Goldberg Variations (Glenn Gould, 1955)" (32 tracks, all
  `Steinway_SED519960`), and 33 play lists (the owner's `play…bat` files
  and one whole-folder list per folder without an album).
- 56 `play_folder.bat` files written to the Desktop folders; 57 folders now
  play whole from a batch file. Broken references reported, not changed:
  `SE\Hamb\playTatum.bat` (1 missing file), `20200831\playall.bat` (2).
- **Confirmed on the real piano (2026-11-23):** the joined Goldberg album
  played continuously from 17:16:27 to 17:19:16, through the Aria into
  Variations 1 and 2 with no stop or reload; **Next** works on the hardware
  (tap to playing in about 3.5 s: stop, reconnect, upload). The owner
  listened and approved ("Looking good").
- The app shows each piece's file name (search results, tracks, Now
  Playing) so the owner can check what plays; search also lists matching
  albums and folders (play lists), whose pages offer "Play all".
- Next, as the owner asked: unpack the suite's other programs
  (`se_program_suite_v0.95_setup.exe` on the Desktop is an NSIS installer:
  needs 7-Zip or an extractor), then find what can be read from the
  instrument itself (its stored playback settings and calibration tables),
  aiming to edit them.

## Status (fourth part, 2026-11-23: the suite's other programs)

- The suite installer is unpacked (7-Zip). `sesuite` and `z80/` trace each
  program's Z80 code. Findings are in `docs/SUITE-PROGRAMS.md`. In short:
  - every program is the same Windows carrier;
  - all hardware access goes through a firmware jump table, which each
    program copies from the address at `0001H`;
  - calibration and settings live in the piano's EEPROM, read and written
    a byte at a time through `FW#42`/`FW#43`.
- `record.exe` is installed in the service (V30.44); recording is still
  untested at the piano. All 24 programs are on the Pi in
  `~/sepiano-data/suite/`.
- **EEPROM backed up (2026-11-23, with the owner's OK):** `getlut`
  through `sehost`. The service was stopped for a few seconds and nothing
  moved. The 2048-byte image is in `~/sepiano-data/backups/eeprom-20261123.lut`
  on the Pi and in the owner's `Desktop\SE\EEPROM backups\`.
- What it holds:
  - **"Steinway B-SE"**, table V30.17, serial 08. That is the label of
    Stahnke's Steinway prototype table; the piano is a 1909 Steinway D;
  - calibrated throughout, with the calibration range set to E1 only;
  - E1 and C#3 at the maximum (255) in section 2.

  `selut` decodes it; the sections are mapped in `docs/SUITE-PROGRAMS.md`.
- **Firmware read (2026-11-23, with the owner's OK):** `semon` typed only
  `D` and `Q` into the monitor; page zero and A000H–FFFFH were dumped in
  29 s, and the monitor area matched its image exactly. The firmware is
  "STAHNKE BOOTSTRAP LOADER, V43.47" (Multibus, 2009), with its jump table
  at B82AH. Dumps: `~/sepiano-data/firmware/` on the Pi and the owner's
  `Desktop\SE\Firmware dumps\`.
- From the firmware:
  - the EEPROM is behind ports 35H, 36H and 37H;
  - FW#43 skips bytes that are already right;
  - the bytes at offsets 4 and 5 are the key range;
  - FW#71 interpolates sections 1 and 2 between section 0's velocity
    breakpoints (section 1 is the lead time);
  - section 9 holds per-key velocity trims (G3 +7 on this piano).

  `lut.Table.Lookup` and `selut -key` reproduce the lookup.
- Decoded further (same day):
  - the hardware map (sensors, actuators, pedals, timer, two serial
    channels, EEPROM);
  - each key's actuator has a 2-bit mode (strike 01, hold 11) and an
    8-bit value;
  - `play.exe` schedules each note as events from FW#71: section 2 is the
    strike drive;
  - section 11 holds the player's constants (800 = the clock). This
    piano's one change there is word 32, 224 → 160.
- Decoded from `cal`, `silent` and `play.exe` (same day). Every section
  now has a meaning:
  - section 1 is the measured strike-to-sensor time;
  - section 2 is the strike level (smaller is harder);
  - section 4 is the silent-press level;
  - sections 5 and 6 are the release target times and levels;
  - section 7 is the free release time;
  - section 8 (FF) lets a key go;
  - section 10 also holds the calibrator's limits;
  - most of section 11 is decoded; velocity 640 or more is a silent note.

  Worth telling the owner: E1 and C#3 are at the gentlest strike for soft
  notes, and A#0 is a slow-returning key.
- **The Piano tab (read only) is live** (commit b30d8d7): backups through the
  deck (`RunUtility` runs `getlut`; state `maintenance`), stored in
  `/var/lib/sepiano/eeprom/` (the 20:37 backup imported). It shows notes, an
  88-key strip, a key sheet and the player's constants, and compares any two
  backups. `getlut.exe` is installed in the service. A backup takes about
  1.5 s.
- The owner's decisions for the editor are in `docs/SETTINGS-EDITOR.md`:
  software voicing first, per-key loudness, no PIN, calibration overrides
  wanted.
- **Software voicing (step 2) is built:** per-key trims and a whole-piano
  setting, tried by ear. They are applied to each piece as it plays
  (`api/voicing.go`, `piano/voicing.go`), with test notes per key and
  Replay; nothing is written to the piano. Next: step 3, writing trims to
  the piano (the owner deferred it, to learn from recordings first).
- **Recording now follows `record.exe`'s code** (docs/SUITE-PROGRAMS.md,
  "The recorder"). The old parser took "DEPRESS ENTER TO END RECORDING"
  for the start, but the recorder prints all three prompts at arm time;
  "START RECORDING" is the start. Esc discards and re-arms; "ILLEGAL
  RECORDING TYPE OR MODE" (no type or serial in section 12) is shown as
  the reason. The header text is the title and date (`deck.recordingHeader`).
  `sim` records exactly as the real one does. Still untried at the piano.
- **Velocity by key** (`piano.CheckKeys`, `GET /pieces/{id}/keys`, linked
  from the Record and Piece screens) shows keys that record louder or
  softer than their neighbours. The recorder has no per-key correction.
- **Tools** (`api/tools.go`, Piano tab → Tools): anykey, anyham, midiin,
  sustain, adjust, cal, silent and setup run as interactive programs
  (`deck.StartTool`, keys through `POST /tools/key`). Writing tools (cal,
  silent, setup) need a confirmation and back up the EEPROM first. None
  has been run on the real piano.

## Status (fifth part, 2026-11-23: the recording editor)

- The owner made one short test recording. It seemed reliable, but
  releases seemed out of sync. Formal tests wait until the piano can make
  noise. What the Key check found in it:
  - G3 let go 305 and 568 ms before the rest of its chords;
  - two presses have velocity 0 (no hammer reading), which the player
    plays as silent presses (`play.exe` 1044H; corrected 2026-11-24, it
    was first described here as the hardest strike).
- **Key check** (was "Velocity by key"): velocity against the neighbours,
  presses with no hammer reading, and release timing in chords
  (`piano.CheckReleases`).
- **Piano-roll editor** (`edit/`, `api/editor.go`, `web/editor.js`):
  - it edits notes (time, release, key, loudness, add, delete), the
    damper and the soft pedal, with undo;
  - "Play from cursor" plays the edited version without saving;
  - saving makes an edited copy, and an original is never changed.

  The SE format has no release speed; the piano's table sets it.
- **Wide screens**: at 1000 px or more the tab bar becomes a side bar. The
  editor uses the whole width, with its selection panel beside the roll
  from 1280 px. From a laptop: `http://raspberrypi.local/` in a browser.
- Checked in the simulator with the owner's test recording: select, drag,
  release shift by key, pedal drawing, undo and redo, save as copy, play
  from cursor, and phone and laptop layouts. Not yet tried at the piano.
- **Per-key recording corrections** (`piano/corrections.go`,
  `api/corrections.go`, Record → Corrections; docs/RECORDING-EDITOR.md):
  - each key gets a loudness (% hammer speed) and a release (ms) correction;
  - "fill in" gives a velocity-0 press the loudness of the notes around it;
  - they are applied as recordings made here play (alone, in collections,
    and in the editor's preview); the files never change;
  - "Save a corrected copy" and the editor's "Apply corrections" put them
    into a copy marked `corrected`, which is never corrected twice;
  - a recording's Key check suggests them, with checkboxes.

  Checked in the simulator with the test recording: G3 velocity 361 → 234,
  its release 400 ms later, and the two velocity-0 notes → 273. Nothing
  is set on the Pi yet: with an empty list nothing changes.

## Status (overnight build, 2026-11-24: every program usable)

The owner asked for an unattended overnight build: every suite program
usable from the app, then more editing tools.

- **All 24 programs are usable.** The service runs play, record and
  getlut; Piano → Tools runs the other 21, grouped (docs/SUITE-PROGRAMS.md,
  "Run any program from the app"). New:
  - Restore a backup (putlut). It checks the table first, backs up before
    and after, then reads the piano back and compares (`checkRestore`,
    `afterTool`). The Backups screen has a Restore button on each backup.
  - The five factory tables, which need "ERASE" typed.
  - playmidi, with a piece's original MIDI or an upload; playeseq, with an
    uploaded file.
  - Stahnke's editor (edit), on a copy of a piece; a changed result
    becomes an edited copy.
  - dump, load and tape; a tape load joins the library.
  - The monitor.
- Every tool that changes settings now also takes an "after-tool" backup,
  so before and after can be compared.
- `deck.StartTool` returns a channel that reports when the tool ends.
  `sim` imitates the installers and the tape loader.
- **Editing tools** (`web/edittools.js`, commit 6c88a01): time ranges
  (play, select, copy, delete, crop, stretch, pedals over them), insert
  silence, paste (mixed in or into a gap; across pieces), chords started
  and let go together, loudness ramps and evening out, lengths, legato,
  note names.
- **Stahnke's editor decoded** (docs/STAHNKE-EDITOR.md, by a helper; the
  key facts were checked by hand):
  - its LOUDER, SOFTER and LEVEL write the trims, so the tool is now gated
    like setup;
  - **key 0 is the sostenuto pedal** (0x80 down, 0x00 up). Joining, the
    editor, corrections and previews had dropped it; `KB.Playable` keeps
    it. MIDI carries it as CC66;
  - **velocity 0 is a silent press**, not the hardest strike: corrected in
    the docs and the app;
  - header byte 1 is read (a velocity factor).
- **Sensor test** (Record → Sensor test): two guided recordings, each
  opening its Key check. Several recordings can be checked together
  (`/keycheck?pieces=`). The Key check has **press timing** too, and
  corrections a per-key **press** shift.
- Later the same night:
  - **sostenuto lane and cue marks** in the editor. The editor now moves
    every event that is not a note (`others`) with its time edits; before,
    the server put them back at their old times;
  - **"Show the original"** on an edited copy;
  - **select by** keys and velocity;
  - **Versions** on a piece's page (`edited_from`), and the Library's
    "All kinds" filter;
  - the Status page installs any of the 24 programs;
  - silent presses (0, or 640 and more) stay silent in software voicing
    and in corrections, and export to MIDI as velocity 1;
  - the morning report: docs/OVERNIGHT-2026-11-24.md.
- An 18-minute piece (8,298 notes) loads in about 20 ms and draws in
  4–8 ms a frame. Performance numbers from a hidden browser pane are
  throttled to about 1 frame per second; measure the draw itself instead.
- **A code review of the night's work** found ten defects; all are
  fixed, with tests:
  - `api.CheckIdentity` (install and every load) refuses a program in
    the wrong slot. The factory installers are told apart by the model
    name in their image; `TestCheckIdentitySuite` checks all 24 with
    `SE_SUITE`.
  - Restore checks the model against every backup read from the piano
    (`checkModel`), not only the latest.
  - A writing tool needs a whole 2048-byte backup before it starts.
  - Corrections and voicing cap audible notes at 639. A copy of a
    corrected piece stays `corrected`.
  - In the editor:
    - the loudness tools leave silent presses alone;
    - a save in flight keeps later edits unsaved;
    - time edits snap to the pedals' 16-tick grid, so the pedals can't
      drift;
    - previews pair the sostenuto.
- Also: the Restore screen lists what a chosen backup would change from
  the newest backup, and the editor has a gradual tempo change over a
  range (`tempoRamp`: ritardando, accelerando).

## Status (2026-11-24, morning: the piano stuck after quick previews)

- While using the editor, the owner started previews in quick succession.
  One arrived about a second into the previous player's upload, and the
  deck dropped the link mid-upload. After that the piano took no program
  (each load stayed at "loading" with no text) until it was switched off
  and on.
- Fixed in `deck`: the link is never dropped before the program has
  printed (`abortWhenLoaded`), and a player stopped while it loads is quit
  with Enter at "START PLAYING" (`quitOnStart`). `sim.WedgeOnDrop` imitates
  the stuck piano, and `TestNoDropWhileLoading` covers it.
- Not known yet: whether dropping a *running* program (the recorder's
  discard, a tool's stop, the deck's fallback when a stop is not confirmed)
  also leaves the piano stuck. Those still drop the link, but now only
  after the program has started.

## Status (2026-11-24, later: tidying the library, the recording timer)

- The owner asked for a way to clear away test recordings, preferring
  that nothing is ever deleted. Pieces can now be **hidden**:
  - `Piece.Hidden` is set with PATCH, and hidden pieces are left out of
    `GET /pieces` unless `?hidden=only|all`;
  - Library → **Recordings** lists the recordings made here and their
    copies, newest first, with tick boxes to hide or show several;
  - the Library's Pieces list has "Newest first" (`updated_at`, else
    `added_at`) and a "Hidden (N)" filter;
  - a piece's page has Hide / Show it again. Delete for good is still
    there but needs DELETE typed (`confirmDialog`'s `phrase`).
- **Recording timer:** it stopped at 0:03 on the real piano. The app
  moves its clock at most 3 s past the last position, and the deck took
  the position from the piano's clock, which gave nothing usable while
  recording. The deck now times a recording by the Pi's clock from
  "START RECORDING" (`recordingStarted`, `recordingPosition`).

## Status (2026-11-26: planning the next stage)

- The owner set out six ideas (key sensors, volume, a bigger editor,
  content libraries, audio to SE, a schematic for the designer). Fine-
  tuning accuracy waits for a piano technician. Researched and written up
  in `docs/ROADMAP.md`, with a suggested order.
- Found from the firmware: the key sensors' thresholds are set in the
  sensor-scanner hardware. Nothing in software or the EEPROM can change
  them (docs/SUITE-PROGRAMS.md, "The sensor scanner").
- The app's level presses the player's Down/Up keys; the player scales
  each note's velocity by section 11's factors. Moving the volume into the
  app is planned (ROADMAP, idea 2).

## Status (2026-11-26, later: volume on the Pi, a bigger editor, grades)

The owner approved building three roadmap items in one go:
- **Volume on the Pi** (ROADMAP idea 2). The app's level (0 to −16)
  never presses the player's Down/Up keys now. `deck.openPerf` sends the
  `.kb` through `se.KB.Reader`, a lazy encoder (byte-identical to
  `Encode` on all 350 corpus files), which asks `deck.Subdue` for each
  note's velocity as the piano reads it:
  - 6% slower hammers per step;
  - no softer than 400 (this piano's softest calibrated breakpoint)
    unless recorded softer;
  - silent presses untouched.

  A change reaches every note not yet sent: a few seconds, as the player
  reads ahead. `Config.PlayerLevel` keeps the old way;
  `Status.LevelOnPi` tells the app. Not yet heard at the piano.
- **Editor size** (idea 3): Comfortable / Large / Extra large scales the
  canvas, with pointer positions scaled back. The toolbar and panel
  follow by CSS zoom. The lanes keep their on-screen size. Fit keys (K)
  and Full screen (F).
- **Grades** (idea 4): `library.Grade` is native, performance or
  sequenced, found from the data (`grade.go`: notes starting together,
  loudness levels, a grid of gaps, pedal depth). On the owner's 37
  Disklavier MIDI files: 33 performances, 4 "ISI … BMP100" files
  sequenced, which is right. A Library "Sources" filter, and a label on
  converted pieces. `metaVersion` 8: converted MIDI files are titled from
  their names, not "Converted from …".
- Flaky under load: `TestTracksFollowThePosition` and `TestNoisyTransfer`
  fail when every package runs at once alongside the simulator. They
  pass alone.
- **Both volume methods** (the owner wants to compare them before
  dropping the piano's own). Settings.LevelMethod is "pi" (default) or
  "piano". `deck.SetLevelMethod` switches at once when idle, or from the
  next piece (`applyMethod` runs at the start and end of each piece;
  `Status.LevelMethodPending`). The toggle "Volume set by: On the Pi |
  Piano's own" is on the volume card and in Settings.
- **Editor zoom buttons**: Time (in/out) and Notes (taller/shorter rows)
  in the toolbar. Each lane has Taller/Shorter at its top right
  (`laneZoom`, 1 to 4 times).
- Added to the roadmap: play lists you build from search (idea 7), and
  full backups to the desktop or Google Drive (idea 8).

## Status (2026-11-26, later: backups)

- **Backups** (ROADMAP idea 8; docs/BACKUPS.md):
  - `backup.Write` zips the whole data folder with a manifest of
    SHA-256s. It leaves out `play/`, `work/` and temporary files.
  - `GET /api/v1/backup` downloads it; `/backup/status` says when the
    last one was taken and by what (`backup-state.json`).
  - `POST /backup/restore` adds back only what is missing. Pieces go
    through `library.RestorePiece`, keeping their `.json` details, and
    play lists through `MergePlaylists`. Settings backups and programs
    are added only when absent. `settings.json`, `voicing.json` and
    `corrections.json` are restored only if absent.
  - Status → Backups has the buttons and a warning after 7 days.
- `deploy/windows/piano-backup.ps1` (tried against the simulator) and
  `Install-PianoBackupTask.ps1` (a nightly "Piano backup" task).
  Installed on the owner's PC on 2026-11-26: 3 a.m., into
  `G:\My Drive\Piano backups` (Google Drive), and it runs on battery.
  Its script lives in `%USERPROFILE%\sepiano`. Files this app writes
  under AppData land in a packaged-app private copy that Task Scheduler
  cannot see; the first try failed that way.
- The API tests now lay out their folders as sepianod does (one data
  folder), so a backup in a test holds everything.

## Status (2026-11-26, later: play lists you build)

- **Play lists you build** (ROADMAP idea 7):
  - Library → Play lists has "New play list" (`newPlaylist`);
  - Pieces has a **Select** chip, which ticks rows (search results
    included) and shows a bar with "Add to play list…";
  - a piece's page has "Add to play list". `addToPlaylist` opens a chooser
    (`pickDialog`): your lists first, then "New play list…";
  - `POST /playlists/{id}/pieces` (`library.AddToPlaylist`) appends,
    each piece once;
  - a list's page has Rename and Edit order (up, down, remove; saved with
    PUT), and "Your play list" or "Imported from …";
  - search already finds play lists, and now labels yours.
- `confirmDialog` takes `input` (asks for a line of text, resolving to it
  or null).
- The backup button is now "Back up now".

## Status (2026-11-26, later: content libraries)

- The owner's other session downloaded MAESTRO v3, Vienna 4x22 and Batik
  to `C:\Users\todd\sepiano\datasets` (never commit any of it) and handed
  the work here. docs/LIBRARIES.md covers it:
  - `sepianod datasets DOWNLOADS` imports all three: Vienna native,
    Batik with `se.BosendorferCurve` (grade `se-midi`), MAESTRO with the
    Disklavier curve. Each piece records collection, captured_on,
    licence and curve. The Library has an "All collections" filter;
  - `TestBosendorferCurveOnVienna` (`SE_VIENNA`): 99.6% of notes, median
    velocity error 1.2%;
  - per-collection **fits** (`piano.Fit`, `/api/v1/fits`, Piano → Fit by
    collection): loudness % and pedal depth %, applied at playback with
    the corrections (`playFix`, `markFixes`; `Status.Fitted`).
- The owner confirmed (2026-11-26) that the piano is a **1909 Steinway D**.
  "Steinway B-SE" is the prototype table's label.
- **Imported into the Pi (2026-11-26):** all 1,422 pieces (Vienna 110,
  Batik 36, MAESTRO 1,276), none failed, as 27 new albums. The library is
  now 3,170 pieces: 1,858 native, 1,276 performance, 36 se-midi. The data
  folder is 176 MB, up from 29 MB, so nightly backups grow to match.
- Batch 2 (SUPRA rolls, ASAP, PiJAMA) is downloaded and waits for the
  owner's choice (docs/ROADMAP.md, idea 4).

## Status (2026-11-26, later: the 1909 D, safe pedals, backups every 3 days)

- The owner corrected the model: a **1909 Steinway D**. The docs and the
  Tools text now say so; "Steinway B-SE" is the label of Stahnke's
  prototype table (`putb`), which this piano's table started from.
- **Pedal speed limits** (docs/LIBRARIES.md, "Pedals"): the owner asked
  that on/off sustain pedals (MIDI sources) never slam the vintage
  mechanism. `piano.SafePedals` runs on every piece as it plays (in
  `playFix`, so albums and play lists too, and in editor previews): at
  most 60 per sample, 32 for an on/off pedal, centred on the recorded
  moment (`se.Pedal.Limit`). The owner's 350 native files never exceed
  60 and play unchanged. Stahnke's MIDI players (Tools) are not covered;
  their descriptions say so.
- **Backups every 3 days, keeping 3** (the owner's choice): the "Piano
  backup" task was reinstalled that way on the owner's PC.
- The PC backup now downloads to the PC's own temporary folder, then
  moves the file into Google Drive, with Windows PowerShell's slow
  progress display off. The 130 MB backup had taken 11 minutes straight
  into Drive, close to the old 15-minute limit (now an hour; the task's
  limit is 2 hours).

## Status (2026-11-26, later: content libraries, batch 2)

- `sepianod datasets` (`cmd/sepianod/datasets2.go`) imports SUPRA (456
  Welte-Mignon rolls, grade `roll`), ASAP (514 Piano-e-Competition
  performances not in MAESTRO) and PiJAMA (2,777 jazz transcriptions,
  grade `transcribed`), all with the Disklavier curve; docs/LIBRARIES.md
  has the table, albums and quirks. New grades are in `library/grade.go`,
  the app's `GRADES` and `openapi.yaml`.
- Tried in the simulator (6 of each): grades, titles and lengths right
  (the rolls' tempo maps are followed); on/off pedals (PiJAMA's damper,
  both SUPRA pedals) come out at 32 per step, ASAP's at 60.
- Batch 3 (ATEPP, Aria-MIDI, about 44,000 transcriptions) is downloaded
  by the other session and waits for the owner (docs/ROADMAP.md).
- Batch 2 imported into the Pi (2026-11-26): 3,746 pieces added (ASAP
  lists one Beethoven recording twice), none failed. The library is 6,916
  pieces.

## Status (2026-11-26, evening: favorites, seeking, Up next, names)

The owner asked for several improvements at once and said to build what
needs no further decision:
- **Favorites** (`library/favorites.go`, `api/favorites.go`): stars on
  pieces, albums and play lists; "Favorites first" and "Best first"
  (`qualityTier`) in the app; a Favorites section. Zenph's Steinway
  files start starred (`zenphSteinway`, `metaVersion` 10). The owner's
  files came in by upload, which version 9 missed.
- **Seeking** (`api/seek.go`): the Now Playing bar is a slider;
  `startQueue` takes a start point and trims the first piece with
  `edit.Doc.From` (as "Play from cursor"); tracks carry `from_ms`.
- **Up next** (`api/queue.go`): `deck.OnPerformanceEnd` fires only when
  the player reports "END OF PERFORMANCE" and nothing else was chosen;
  the queue lives in memory.
- **Editor**: on a computer the side bar shrinks to icons. Full screen
  (`editor-focus`) puts the title and a one-row toolbar together.
- **Competitors' names and prizes**: `cmd/sepianod/ecomp.go` and
  `-details`; tables in `datasets/downloads/ecomp/`. Applied on the Pi:
  every MAESTRO piece named, 426 awards, 88 1st-prize pieces starred.
- **Holiday collection**: `sepianod holiday`; tried in the simulator
  (141 pieces, 4 play lists; a second run adds nothing).
- Lesson: in perl `s|…|…|` an escaped `\|` in the pattern becomes
  "or". It matched the empty string and wrote text at the top of files
  three times this session. Use the Edit tool for code edits.
- Installed on the Pi (290bbed): 393 pieces starred (305 Zenph Steinway
  files, 88 1st-prize performances). The holiday collection was imported
  (115 new, 26 already there and starred; 4 starred play lists): 7,031
  pieces. A backup is now 251.5 MB and took 47 s into Google Drive.

## Status (2026-11-26, night: the competition's original files)

- The working copy moved to `C:\Users\todd\sepiano\progress\sepiano` (the
  owner's choice). The app's move copied no `.git`, so git was restored
  in place: `git init`, the two remotes, `git reset origin/main`.
- The owner chose the Piano-e-Competition originals next. `sepianod
  datasets -only ecomp` (`cmd/sepianod/ecomporig.go`) imports the 1,279
  MAESTRO lacks: 170 h, named from the competition's pages, 136 with
  prizes, 40 starred. `maestroHas` finds performances MAESTRO holds cut
  or joined differently: 16-note stretches with the same timing within
  15 ms. Tried in the simulator (all convert).
- Imported into the Pi the same night: all 1,279 added, none failed. The
  library is 8,310 pieces (795 hours); 581 starred, 569 with a prize.
  ASAP's names were refreshed with the spelling fixes (`-details`).

## Status (2026-11-26, night: recording details)

- The owner asked for recordings to be catalogued, the pianist defaulting
  to the owner. The Record screen asks title, composer, pianist, album or
  series, notes and a star (docs/RECORDING-EDITOR.md, "Recording
  details"); `api/recording.go` keeps them from arm (and `PUT
  /record/details` while recording) to the save. `SaveRecording` (now the
  deck's `OnRecorded`) adds collection, captured on, this piano's
  instrument and the next album track. The default pianist is the setting
  `recording_performer` (Status → Settings). It lives on the Pi, not in the
  code: the repository is public.
- Tried in the simulator: a take armed with details, its title changed
  while waiting, saved with all of them; the form kept pianist and album.
- Flaky under load too: `link.TestFlowControl` (passed 2 of 3 alone).
- Installed on the Pi (6c25b28); "Pianist for recordings" set there to the
  owner's name. The 10 earlier recordings (test takes, the two sensor-test
  takes and one edited copy) were given the owner as pianist and "Recorded
  on this piano" too.

## Status (2026-11-26, night: how hard a piece works the piano)

- `piano.MeasureWork` (`piano/work.go`): keys held at once (average, peak,
  held together 1 s and 10 s), longest hold, sustained holding, and the
  holding a full pedal makes unnecessary. `WorkLevel` rates it against the
  owner's 350 Zenph files (light, moderate, heavy, very heavy). Shown as
  "Workload" on each piece's page (`GET /pieces/{id}/work`); `sepianod work
  FILES` measures SE or MIDI files outside the library.
- Measured across sources (docs/LIBRARIES.md, "How hard a piece works the
  piano"). Rolls and transcriptions hold about twice as much as the Zenph
  files. Of the 11 holiday organ rolls, 3 are very heavy (O Holy Night, O
  Little Town of Bethlehem, The First Noel).
- The owner decided to leave all 11 holiday organ rolls out (2026-11-27);
  `sepianod holiday` already skips them.

## Status (2026-11-27: the player stopped; Up next stalled; history)

- **The piano stopped mid-piece** with "PROGRAM ERROR AT ADDRESS BEDA". A
  MAESTRO note louder than its key can strike (E1 at velocity 21; E1's
  limit is 25) made FW#71 ask FW#17 for strike level 0, which the firmware
  refuses (docs/SUITE-PROGRAMS.md). About 400 MAESTRO pieces and many other
  MIDI pieces have such notes; the Zenph files never do.
- **Fixed:**
  - `piano.StrikeLimits` (from the newest table backup, with a step of
    margin) is applied to every note in `deck.openPerf`, which now serves
    every piece whatever the volume method;
  - the deck recognises the message (`evProgramError`), shows it, and
    Up next goes on;
  - `sim.Instrument.StrikeLimit` imitates the crash;
  - `TestStrikeLimitsAndProgramError` covers both.
- **Up next:** Next skips to its first item when there is no next track,
  and each item has a play button (`POST /queue/{n}/play`).
- **Play history** (`api/history.go`, `history.json`, in backups): an
  entry each time a piece starts (a seek adds none). The History page
  (button at the top of Now Playing) has play, remove and Clear.
- Tried in the simulator: Next into Up next, an item played now, History
  listing, removing.

## Status (2026-11-27, later: gentle endings; history by album)

- The owner heard the sustain pedal come up hard at the end of a MAESTRO
  piece. Many MIDI recordings drop a pedal in one step as the recording
  stops, or end with a pedal still down, which the piano lets go at once.
  `piano.GentleEnding` (in `SafePedals`) limits the release from just
  before the last note to a full stroke in 1.5 s and never leaves a pedal
  down, making the piece longer as needed (docs/LIBRARIES.md, "A gentle
  ending"). It changes only endings with a jump no foot makes (more than
  60 per sample) or a pedal left down; the Zenph endings stay as made.
  `api.correct` now takes the length from the adjusted piece.
- **History by album:** consecutive plays of one album or play list share
  a group (`historyEntry.Group`, within 3 h); the History page shows one
  row with "N tracks played" and a + that lists every track, ticked if
  played, each with a play-from-here button; `DELETE
  /history/{id}?group=1` removes a group.
- **Editor, easier to grab** (docs/RECORDING-EDITOR.md, "Easier to grab"):
  notes catch the pointer in a band at least 14 px tall (`HIT_ROW`, the
  nearest row wins) and 6 px past their ends; length handles up to 10 px;
  grips drawn on the note under the pointer (`hoverHit`); stalks caught
  within 10 px; taller lanes (88/60/60/24); a wider panel with larger text.
  Tried in the simulator: a 15 px band on 10 px rows, and an end drag.
- Installed on the Pi (667155b), 2026-11-27 12:35.

## Status (2026-11-27, later: the key-sensor rail investigation)

- The owner gave an engineering brief (key-sensor rail: document,
  reconstruct, plan resistor work; no software or hardware changes). The
  work lives **outside this repository** in
  `C:\Users\todd\sepiano\hardware\se-key-sensors\` (private photos and
  correspondence; README there). Summary in docs/ROADMAP.md, idea 6.
- HEIC photos and HEVC video: Windows' decoders refuse desktop programs on the
  owner's PC. FFmpeg 9.1 was installed with the owner's approval (winget
  `Gyan.FFmpeg`); `ffmpeg -i X.HEIC -frames:v 1 -update 1 -q:v 2 X.jpg`.
- Second pass done: every chip on the rail identified (none programmable),
  Wayne's predictions confirmed, the feedback layout seen in the copper. Two
  first-pass readings were corrected (10-contact connectors, not 5; part
  number SSB-, not SSD-).

## Status (2026-11-28: a library six times bigger; backups in two parts; the loudness map)

The owner chose to import every "high quality" transcription (about
41,500 pieces; `C:\Users\todd\sepiano\datasets\import\good_manifest.csv`,
built by the conversions session), said the Pi already felt slow, asked
for the backup of their own data apart from the content (only new files
for the content), and approved a loudness map for converted MIDI.
- **Measured** (docs/LIBRARY-SCALE.md) on a copy of the Pi's data: the
  slowness was the screens downloading the whole library (9.4 MB; 56 MB
  at 50,000 pieces) for every list, search and piece page, and drawing
  every row. The Pi (read with the owner's OK): a 4 GB Pi 4, 46 GB free.
- **Built, approved by the owner** ("Yes, build it"):
  - `library/index.go`: one index file (`library/.index`, gob + gzip)
    read at start: 0.1 s for 8,316 pieces. Removed before any change,
    written again 5 s after (`KeepIndex`, `Close`); used only if it lists
    exactly what the folder holds;
  - `library/query.go`: lists a page at a time
    (`GET /pieces?view=rows|ids`): search without accents, filters with
    counts, one row per performance, the orders; `?related=1` on a piece;
    `/library/values`; albums searched and paged; replies gzipped
    (`api/gzip.go`). The app's Pieces, Favorites, Recordings, piece page,
    Record, Settings and piece picker no longer fetch the whole library;
  - albums are worked out in one pass and cached (it was one pass per
    album).
- **Backups in two parts** (docs/BACKUPS.md): `GET /backup?part=data`
  (the owner's own: recordings and copies, play lists, favorites,
  history, settings, voicing, corrections, fits, loudness, EEPROM
  backups, programs; 2.2 MB) and `POST /backup/library` (only pieces new
  or changed since the PC's `library-state.txt`, in files of about
  400 MB; a checksum cache on the Pi). Full backups still work, and every
  old backup still restores; the app restores several files, newest
  first. `deploy/windows/piano-backup.ps1` does both (tried against the
  copy: data 2.2 MB, library 305 + 48 MB, a second run "nothing new" in
  3 s). **Installed on the owner's PC** (2026-11-28, with the owner's OK):
  the "Piano backup" task runs the new script, same folder, 3 a.m. every
  3 days, keeping 3 (first run 2026-11-29).
- **Loudness map** (docs/LIBRARIES.md, "The loudness map";
  `piano/loudness.go`, `api/loudness.go`): converted collections'
  loudest, top 0.1%, top 1%, median and softest 1% onto the native 24,
  35, 43, 91, 288, on a log scale; measured once per collection on the
  Pi while idle (`loudness.json`); then the fit, the level, the guard (no
  converted note louder than 24) and the strike limits. SUPRA's map
  starts off (by ear). Piano → Fit by collection shows it. Tested with
  the simulator (`sim.Instrument.Played`). Not yet heard at the piano.
- **Installed on the Pi** (2ea15d0, 2026-11-28 21:08, with the owner's OK,
  the piano idle): started in 0.9 s, index 1.5 MB; the nine converted
  collections measured in 5 s, with the figures found on the copy; the
  first page of the list in 0.21 s (23 KB), the next in 0.03 s.
- **The import** (`sepianod manifest`, approved): 39,816 pieces, running
  from the owner's PC since 21:08. The Pi writes each piece safely file
  by file, so about 2 pieces a second: 4 to 5 hours, paused while the
  piano plays. The e-Competition rows are left out (1,279 already there,
  389 MAESTRO's in other cuts).
- **The import slowed to a crawl, twice** (21:13 and 21:31; 15 pieces a
  minute instead of 400). The Pi ran at 280–320% CPU and up to 1.8 GB,
  and the piano link dropped (a piece started at 21:14:58 failed at
  connect, "no response", before any program was sent).
  - First blamed on an app page in the owner's Chrome, loaded before the
    install, that fetched the whole library after every piece added.
    Library events are now bundled during a burst (one at once, one at
    its end, at most every 3 s; `libraryChanged`): installed 36b607e at
    21:28. It helped little.
  - **The real cause was the index writer** (`library/index.go`): after
    three minutes of changes it was due at once, and each attempt,
    spoilt by a change during the write, rescheduled itself at once, so
    it wrote indexes back to back for the whole import. Now it writes
    only after 5 quiet seconds, one write at a time
    (`TestIndexWaitsForQuiet`). Installed 5dd965c at 23:25 with the
    owner's OK; the import resumed (`-from 2800`).
  - **Lessons:** a "retry later" must never be "retry now"; measure the
    service's own CPU before blaming a client; during a bulk change,
    events that make every client refetch must be bundled; pages loaded
    before an install keep the old app until reloaded.
- **The owner's ranking and libraries** (relayed 2026-11-28): library
  buttons with counts, several at once; "Best first" a switch over A–Z or
  Newest, in the owner's tier order; transcriptions by `Piece.Score`
  (`sepianod scores`, after the import). Installed with 36b607e.
- **Terry Smythe's reproducing rolls** (the owner: "Reproducing rolls
  only"): `sepianod rolls`, 1,439 to import after the transcriptions
  (very heavy ones included, SUPRA's copies kept for 24 Welte twins);
  docs/LIBRARIES.md.
- Lesson again: perl `s|…|…|` with `\|` in the pattern wrote text at the
  top of `web/app.js`; caught and undone. Use the Edit tool.

## Status (2026-11-29, overnight: the imports done, the browsing made fast)

The owner asked (2026-11-28, before leaving for the night) to carry on
without stopping: finish the imports, then test the browsing on the Pi
and make it "seamless, fast and useful".
- **Imported, none failed:** the 39,816 transcriptions (01:02), the 1,431
  Smythe reproducing rolls (01:05), and PianoCoRe's grades on 39,818
  transcriptions (`sepianod scores`, 01:25; GiantMIDI's after a name fix).
  The library is 49,551 pieces, 245,890 files, 2.5 GB; 44 GB free. The
  loudness maps of the seven new collections were measured on the Pi
  (docs/LIBRARIES.md). Roll composers put to surnames, four double
  pianist names fixed.
- **Faster lists** (docs/LIBRARY-SCALE.md, "Faster still", "On the Pi"):
  - `better()` no longer parses headers with regular expressions for
    every comparison (keys hold it): albums 10× faster;
  - `listIndex`: the library numbered once per change (A to Z order,
    performances, filter values), so a list is one pass over whole
    numbers: whole-library lists 8× faster;
  - the numbering and albums warmed after changes settle and at start;
    keys prepared on four cores (start 3.7 → 2.4 s); album suggestions
    from the album cache; the Backups card's sizes measured in the
    background; Fit by collection without copying the library; Albums
    and Play lists drawn 150 rows at a time.
  - On the Pi with 49,551 pieces, every browsing request answers in
    0.03–0.15 s, the app's screens in 0.04–0.1 s. Installed f245139
    (10:06, the piano idle).
- **Backups:** the PC's 3 a.m. run did both parts: data 0.5 MB, the
  whole library in five files (1.5 GB, 49,534 pieces, 23 min) into
  Google Drive. From now on only new or changed pieces go.
- The PC slept from about 01:50 to 10:00, which paused this session; the
  Pi and the 3 a.m. backup carried on.
- **Not yet done:** the loudness map heard at the piano with the owner;
  SUPRA's map decided by ear.
- **Idle CPU** (the owner: "Yes, look into it"): with the piano idle the
  service used 30–34% of a core, 21,000 wake-ups a second: the serial
  port read a byte or two at a time (about 5,400 reads a second) and
  written every 2 ms. A real serial port is now read in batches (3 ms)
  and written every 4 ms (`host.SerialGather`, `SerialTick`;
  docs/SE-SERIAL-PROTOCOL.md): 6–7% of a core, 2,000 wake-ups, the link
  clean (no retransmits or NAKs). Installed 062b620 (10:49, with the
  owner's OK, the piano idle). **Confirmed at the piano** (11:49–12:04): the
  owner played seven times, the Arrau Op. 10 Études album (ATEPP, fitted)
  among them; loading to playing about 4 s each time, no retransmits or
  NAKs over 26 MB.

## Status (2026-11-29, afternoon: nothing takes over without asking)

The owner went from a single piece to an album and the album took over at
once, without the "Play now / Play next / Add to Up next" question. They
asked that nothing ever take over without asking, on every play button.
- The cause: a track's own Play button inside an album or play list (and
  the History page's rows) skipped the question; the Up next list's play
  buttons, the editor's previews and the Voicing screen's test notes
  never asked at all; and the service took any request.
- **Now** (`api/interrupt.go`, `mayStart`): while the piano plays, is
  paused, or is loading or stopping a piece, the service refuses a play
  request (409, `playing: true`) unless it says `interrupt` (the person
  chose "Play now"). The app asks first on every play button
  (`startPlay`, `interruptible`), and asks if the service refuses (a page
  that had not heard the piano start). Previews replace previews, and test
  notes test notes, without asking. Next, Previous, Replay and seeking
  move within what plays, and Up next follows on by itself.
- Up next keeps a track's place: "Play next" on an album's third track
  queues the album from there (`upNextItem.Start`, "From track 3, …").
- Tested: `TestNoTakeoverWithoutAsking`, and in the simulator every
  button (piece, album, album track, other rendering, History rows, Up
  next item, editor preview, test notes), each asking while something
  played.
- The owner's question about indexing as the library grows is answered
  in docs/LIBRARY-SCALE.md, "Adding pieces and recordings later": it
  keeps itself up to date; only `.json` files edited by hand need Rescan.

## Status (2026-11-29, afternoon: pedal depth, the pedal map)

The owner found Arrau's Chopin (ATEPP) "way too shallow" on the damper:
at 100% it half-pedalled and cut notes short (110% helped). They asked
for the Zenph files as the reference, every collection's pedals
compared, piece by piece, Arrau first (docs/LIBRARIES.md, "Pedal
depth").
- **The tool:** `sepianod pedals` (`piano.MeasurePedal`): a library by
  collection, an import manifest by source, or files; `-csv` per piece,
  `-mapped` as played.
- **Found:** the Zenph damper rests lightly (16–95) or well down (160+,
  mostly 240–255), almost never between (3%), where the dampers part
  lift. ATEPP's damper is flat steps at made-up depths, Arrau's Chopin
  118–186, 61% of the time in that band, and every pedal change is a
  10 ms drop that the speed limit turns into a dip the dampers never
  feel (a third of the presses are one change split in two). 8,535 of
  ATEPP's 8,545 pieces are drawn so, no other collection's.
- **The pedal map** (`piano.MapPedals`, in `fitLoudness`, before the
  fit): for converted pieces whose pedal is drawn in steps, each change
  becomes a real lift (80 ms, split ones joined), the soft pedal's brief
  gaps are filled, and both are deepened to rest at the Zenph files'
  248. Arrau's Chopin then rests at 250, 1% part lifted, 94 presses a
  minute (from 122), soft 3 a minute (from 44). Recorded pedals and
  native files play as recorded. A switch for all and per collection
  (in `loudness.json`); pedals measured with the loudness on the Pi and
  shown on Fit by collection beside Zenph's.
- Tested: `piano/pedalmap_test.go`, `TestPedalMapAtPlayback` (the
  simulator now reports the pedals it reads, `sim.Instrument.PlayedPedals`).
- **Not yet heard at the piano.** ATEPP's damper fit of 110% can go back
  to 100% (it now only takes 250 to 255); left for the owner.
- **Installed on the Pi** (b28724e, 13:13, the piano idle), with the
  no-takeover fix. Measured there on all 8,545 ATEPP pieces: held at 144,
  66% part lifted, 98% of the changes 10 ms drops → mapped 245, 3%, none;
  each piece's depth 112–154 → 220–248; soft pedal 40 → 2.9 presses a
  minute. The other collections measure the same mapped as recorded.
  (Ampico rolls press their soft pedal some 11 times a minute, on/off,
  as the rolls punch it; left as recorded.)

## Status (2026-11-29, later: gentle stops, skipping, keeping your place)

The owner confirmed the pedal map ("dramatically improved … realistic,
authentic"; ATEPP's damper fit back to 100%) and asked for four things:
- **The "Play next" question out of sight.** On their device the dialog
  opened at the top of the page while they were scrolled down. Dialogs
  are now fixed to the screen in every browser (`dialog.confirm[open]`),
  with a backdrop of their own where the browser has no modal dialogs.
- **Pedals dropped on Stop and Next.** The player holds 8 s of pedal
  data, so a release cannot be slipped in; instead a stop waits for the
  piece's next pedal lift (both pedals ≤ 64 for 50 ms, within 4 s; with
  the soft pedal held through, the damper's own lift) and
  quits the player there (`deck/gentle.go`; docs/LIBRARIES.md, "A gentle
  stop"). Up next never follows a stop asked for (`session.stopAsked`).
- **Skipping several tracks** without the piano loading each one:
  Next and Previous move a choice (`api/skip.go`, event `skip`); the
  piece plays on, and 1.5 s after the last press the piano takes the
  chosen track, one gentle stop and one load. The buttons stay live
  through loading and stopping. `TestSkipSettles`.
- **Keeping your place.** Every screen reopens where it was left
  (`scrollMemory`, `restoreScrollTo`; the Pieces, Favorites, Albums and
  Play lists lists load their rows first, `keepsScroll`), from tab to tab;
  a back-to-top button shows once a page is scrolled a screen and a half
  (`watchToTop`, at the left so it covers no play button).
- Tested in the simulator: the dialog centred at 4,800 px down; the
  Pieces list 86,000 px down kept across Now Playing and Albums; an album
  page kept across a piece; three Nexts and a Previous gave one load of
  the right track; Stop showed "Stopping as the pedals come up". Not yet
  tried at the piano.
- **At the piano (14:2x–14:36):** stops in Arrau's études let the pedals
  go at once: the soft pedal is held for many seconds there, so no moment
  had both pedals up and the fallback took the first moment. Now it
  waits for the damper's own lift (`QuietPoint`: Quiet, DamperQuiet,
  Lowest). Installed 19650d0 (14:39).
- **An open page kept the old app** across installs (the "Play next"
  question at the top of the page again, on the History page). Every
  reply now carries `X-Sepiano-Version`; a page that sees it change
  reloads itself at once or at the next change of screen (never in the
  editor or with a question open; otherwise a "Reload" bar), keeping
  every list's place (`savePlaces`, also on any reload). The History
  page holds the row in view when a new entry arrives (`keepInView`;
  Safari does not do it itself). Tried in the simulator: a version swap
  reloaded the Albums page at the same row, 7,000 px down.

## Status (2026-11-29, evening: CDs and recordings to the piano)

The owner approved the downloads and asked for the converter from CD
recordings to the piano, built beside the app, audio kept on the PC, while
they fetch a USB CD drive (docs/AUDIO.md; ROADMAP idea 5).
- **Installed on the owner's PC:** Python 3.12 (WinGet, user), fre:ac
  1.1.7 (CD ripping), Transkun 2.0.1 with PyTorch for the processor in
  `%USERPROFILE%\sepiano\tools\wav2se\venv` (without `ncls`, which has no
  Windows build and serves only training: a stand-in), the scripts and
  `sepianod.exe` in `%USERPROFILE%\sepiano`, and two Desktop shortcuts.
  `deploy/windows/Install-AudioTools.ps1` does it all again.
- **`sepianod audio`** (`cmd/sepianod/audio.go`): recordings → Transkun →
  `.mid` beside each (kept, never redone) → the usual import (Disklavier
  curve, grade transcribed, album and tracks, collection "My CDs
  (transcribed)"). **`Convert-CD.ps1`**: the CD's table of contents
  (FFmpeg), MusicBrainz for its titles, rip (fre:ac, else FFmpeg),
  `album.json`, then `sepianod audio`. **`Convert-Audio.ps1`**: a folder.
- **Tried:** a public-domain Chopin Nocturne (Op. 55 No. 1, Musopen, CC0)
  transcribed in 1:30 for 5:17 of music (1,380 notes, pedals pressed and
  lifted like a foot's); played in the simulator; on the Pi as
  "Converter test: Chopin Nocturne (Musopen)" (collection "Audio
  transcriptions (tests)"), its loudness measured there.
- **A real CD, compared with Zenph** (21:42–22:00): the owner's Gould 1955
  Goldberg CD ripped (all 32 tracks, MusicBrainz names), transcribed in
  18 minutes, and measured against Zenph's re-performance of the same
  recording with the new `sepianod compare`: 99.7% of the notes found,
  0.6% invented, onsets within 4 ms (median), loudness correlation 0.67,
  more pedal than Gould used in some variations (docs/AUDIO.md).
- **Heard at the piano** (Variation 30, both albums): "impressive … very
  usable and very useful"; more dynamic and a little erratic, the pedal
  not a problem; no change wanted (docs/AUDIO.md).
- fre:ac reads the CDs (`-cd N -t …` works with the owner's Dell drive;
  its WAV files hold only `fmt` and `data`, FFmpeg's a `LIST` too).

## Status (2026-11-29, night: sets of CDs, names checked before ripping)

- **Sets of several CDs** become one album: the disc in the drive is found
  among MusicBrainz's discs by its track lengths, and its tracks carry on
  the set's numbering. Gould's Well-Tempered Clavier Book I (two discs) is
  on the Pi as one album; the library has no polished version of that
  recording to compare with (docs/AUDIO.md).
- **A box to check the details before ripping** (`Confirm-Details`): album,
  pianist, composer and titles, all changeable, with **Find** (a
  MusicBrainz search by name for a release holding a run of tracks with
  these lengths). Composer and pianist split from "composer; pianist"
  credits with the library's own composers. Scripts stay plain ASCII
  (Windows PowerShell 5.1 reads them in the old code page).
- Converted so far: Goldberg (1955), WTC Book I, Ligeti's Musica
  ricercata (Aimard), Jarrett's Köln and Paris concerts.

## Status (2026-11-30: a damaged CD; checks before the piano plays a rip)

- The Paris Concert's track 1 came out silent from 5:19 to 5:49: sectors
  the drive could not read, zero-filled by the ripper (exact zeros ending
  on sector boundaries, then a stuck value). FFmpeg's cdparanoia "full"
  could not get past 5:18 either. Tracks 2 and 3 are clean.
- **`sepianod audio` now checks** (docs/AUDIO.md, "A damaged CD"): a ripped
  track with a second or more of exact zeros inside the music, or a sound
  stuck 20 ms or more, is set aside (`.unreadable.wav`) and not
  transcribed; a transcription with more than 30 notes starting within
  0.1 s (`noteBurst`; the owner's CDs peak at 11) is not added unless
  `-force`; `-check` reviews without changing anything. Convert-CD rips
  only the missing tracks, so a set-aside track alone is read again.
- The first Paris track 1 piece (`ynvmkh7c`) is hidden on the Pi; its
  files are kept as `… .unreadable.wav` and `… .with-gap.mid`. A second
  fre:ac read (only that track) was worse: more silence and a 6.56 s slip
  past the damage; kept as `… .read2.unreadable.wav` (`setAside` never
  overwrites an earlier read). The drive cannot read 5:05–5:50 of the
  disc; the owner's options are in docs/AUDIO.md.
- After the owner cleaned it (afternoon): the hole gave sound, but every
  read since has a new once-per-turn error out to minute 16 (likely a
  cleaning streak), and in the hole the drive lands whole turns early or
  late. Eight reads, a sector vote and cdparanoia-style stitching could
  not verify the half minute; the third rip is set aside. Reads and
  scripts: the album folder's `_reads of 4-50 to 6-15 (2026-11-30)`.
  The owner then washed the disc: the old hole read right. Checked
  against the official YouTube upload of the same master (5:00–6:10 only;
  correlation per 50 ms), the track is now the first rip with
  5:18.70–5:52.60 from the washed rip (50 ms from the third); YouTube also
  showed the first rip wrong at 5:49.4–5:52.5. No YouTube sound in it
  (docs/AUDIO.md).
- **From YouTube** (the owner's request, to be used sparingly; YouTube's
  terms do not allow downloading): `deploy/windows/Convert-YouTube.ps1`,
  Desktop "Piano - convert from YouTube": a link (video or playlist), the
  details box, yt-dlp to WAV in `audio\YouTube\`, then `sepianod audio
  -gaps=false` into "From YouTube (transcribed)", the link in each piece's
  notes (`album.json` `source`/`sources`/`note`). yt-dlp installed with
  WinGet. Recording in real time was considered and not done (same
  standing with YouTube, worse sound).
- **One row per converted track:** pieces took their performance key from
  the file name, so "02 - Track 2" of the Ligeti CD and of WTC disc 1 were
  one row (two renderings) in the Pieces list; albums were right.
  `library.Patch` now takes `perf_key` (locked); `sepianod audio` sets
  "audio|pianist|album|track" and corrects older pieces when a folder is
  run again. **Installed on the Pi** (b18b430, 12:29, with the owner's OK,
  the piano idle); the converter run over the finished CD folders (93
  tracks, none failed): Goldberg 32, WTC Book I 48, Ligeti 11, Paris 3,
  each its own row, none folded.

## Status (2026-12-06: the history without repeats; Next and Previous from a list)

The owner asked for the play history without repeats, and for Next and
Previous to work from the History page ("it needs to have some idea where
it's playing from"). Their other requests of the day wait in
docs/ROADMAP.md, to be taken one at a time.
- **The history keeps each thing once** (`latestOnly`, `api/history.go`):
  a piece played alone once, an album or play list once (its latest
  play-through, each track once in it), at its latest play. Older files
  are cleaned when first read.
- **A play context** (`playRequest.Context`, `contextFor`): a piece played
  from the History page (`history`: each piece once, oldest first) or from
  a list in the app (`list`: Pieces or Favorites as filtered, Recordings;
  the rows loaded, in order) plays alone, with a `deck.Collection` marked
  `OneByOne`. Next and Previous (`api/skip.go`, unchanged) then move
  through it a piece at a time, and nothing follows by itself; Up next
  ignores contexts. Now Playing shows "Play history" or "Favorites ·
  Piece 2 of 3", with a link back, and no whole-list bar.
- Tested: `TestHistoryLatestOnly`, `TestPlayFromContext`,
  `TestContextNoAutoAdvance`; in the simulator with ten real pieces:
  Previous from the History page, Next in the Pieces list, Favorites.
- **Installed on the Pi** (e891999, 2026-12-06 10:24, with the owner's OK,
  the piano idle; started in 2.6 s, 49,656 pieces). The history went from
  94 entries to 58, no piece twice; the file before is
  `~/sepiano-data/backups/history-before-20261206.json` on the Pi. Not
  yet tried at the piano.

## Status (2026-12-06, later: quality first; finding a work by its names)

- **Best first, quality first.** The owner: Best first "was simply not
  placing the Steinway Zenph files at the tops of the lists". Favorites
  first put every starred piece first, and 135 competition 1st prizes had
  been starred by the importers (Claude's choice on 2026-11-26, not the
  owner's). Now a star lifts a piece only within its tier; other native
  SE goes Steinway, then no instrument named (Wayne's catalogue), then
  Bösendorfer. The importers star no prizes, and the 135 stars were taken
  off on the Pi with the owner's OK (list in
  `~/sepiano-data/backups/prize-stars-removed-20261206.tsv`). Stars should
  be the Zenph Steinway files and the Wayne files the owner chooses; the
  holiday pieces stay starred for now.
- **Works** (`library/catalogue.go`, `library/works.go`,
  `library/works.txt`; docs/LIBRARIES.md, "Finding a work by any of its
  names"): catalogue numbers read from every title, cross-referenced by
  the library's own titles and a table of famous works; search finds
  nicknames ("moonlight sonata", "raindrop prelude") and numbers ("op 27
  no 2", "K331", "sonata no 14"); lists and the piece page show the
  common name (`Row.work`, `GET /pieces/{id}` `work`). On the Pi's titles
  (a dump; never committed) 41,220 of 45,986 pieces with a composer find
  their work.
- Tested: `TestCatRefs`, `TestWorksLearn`, Best first with favorites in
  `TestQuery` and `TestBestFirstTiersAndLibraries`; in the simulator with
  2,500 real pieces.
- **Installed on the Pi** (81b2f3e, 2026-12-06 11:23, with the owner's OK,
  the piano idle): started in 3.6 s; searches answer in 0.02–0.08 s.

## Status (2026-12-06, later: browsing by composer and work)

The owner asked for this next while away for an hour ("continue with the
next efforts"), and added that whole-set recordings ("24 Preludes, Op. 28")
should be found by a piece in them, highlighted.
- Library → **Composers**, a composer's page (works by kind), a work's page
  (every performance best first, sets it belongs to), works listed in
  search, and "Holds …" on whole-set recordings found by a piece
  (`Row.inside`; docs/LIBRARIES.md, "Browsing by composer and work").
  `GET /composers`, `GET /works`, `GET /works/{id}`; `/pieces` takes
  `work`, `composer_key`, `nowork`.
- Fixed with it: a set's titles no longer give the set a nickname that is
  one of its pieces' ("24 Preludes, Op. 28" «Raindrop»).
- Tested: `TestWorksInLibrary`; in the simulator with 2,500 real pieces, on
  a computer and a phone layout.
- **Installed on the Pi** (dfc6b30, 2026-12-06 16:44, with the owner's OK,
  the piano idle): started in 3.6 s; 850 composers (Beethoven 11,020
  pieces, Chopin 8,115); every browsing request in 0.002–0.09 s. The
  Raindrop page lists 126 pieces, 6 of them whole-set recordings marked
  "Holds".
- Seen there and fixed after: the Duo-Art rolls' titles give each number
  with its key ("Nos. 14 eb; 15 Db "Raindrop""), and only the first number
  was read, so Busoni's roll holding the Raindrop was missed, while "Nos. l
  C; 2 a" (unreadable) counted as the whole set. `holdsOf` now reads them
  all (and "Nos. 1, 2, 3, and 4"); a set's recording whose own title
  answers a search is marked with the piece that answers it. Installed
  7ddd8fa (17:00, with the owner's OK, the piano idle): Busoni's roll now
  holds the Raindrop, and the "Nos. l C; 2 a" roll is off its page.

## Status (2026-12-07: audio straight to SE)

The owner: "We absolutely need to skip MIDI and go directly to SE"; then
the Goldberg again, and the other list items in parallel.
- **Straight to SE** (e83d0fa; docs/AUDIO.md, "Straight to SE, no MIDI"):
  `sepianod audio` runs `cmd/sepianod/transkun_notes.py` (embedded) with
  Transkun's Python (`-python`, default its venv's `python.exe`): notes
  as Transkun finds them, loudness its weighted estimate ("mse") with
  fractions, kept as `NAME.notes.json` beside the recording; `se.FromFound`
  rounds each time and loudness once, to the SE scales. No MIDI written.
  The PC's `%USERPROFILE%\sepiano\sepianod.exe` was rebuilt (the old one
  kept as `sepianod.before-20261207.exe`).
- **Gould 1955 again**: the same notes, timing within 0.26 ms, 177 loudness
  levels in the Aria (57 before), loudness agreement with Zenph 0.67 →
  0.68: the transcriber's estimate, not the rounding, is what differs. On
  the Pi as "Johann Sebastian Bach: Goldberg Variationen"; the old 32
  pieces moved to "… (old conversion, through MIDI)" and hidden.
- **Albums leave hidden pieces out** (`albumIndex`), so a hidden older
  conversion never plays in its album. Not installed on the Pi yet.
- **Shaping an album** (built by a helper, merged 1846c34; docs/LIBRARIES.md,
  "Shaping an album"): on an album of converted pieces, Contrast (50–200%,
  around the album's middle on the loudness map's log scale) and Loudness
  (±8 steps of 6%): `piano/shape.go` (`v' = m·(v/m)^(c/100)/1.06^L`, then
  no softer than 400, the guard at 24, audible stays audible),
  `deck/shape.go` (each note as it is sent, so a change is heard within
  seconds), `api/shape.go` (`/albums/{name}/shape`, `/shapes`;
  `shapes.json`, in the data backups). Native SE files are never shaped.
  Tested with the simulator; not installed on the Pi, not yet heard.
- **Where a held piece starts in a set's recording** (built by a helper,
  merged 18ce8af): `align/` aligns the best recording of the piece alone
  with the set (a quick pass for likely places, then chords around each;
  confidence = share of notes found in both, nothing offered under 0.6;
  start and end moved to the silences between pieces). `library/inside.go`
  picks references; `GET /pieces/{id}/inside[/{work}]` (cached in memory);
  `/deck/play` and `/queue` take `from_ms`/`to_ms` with a piece
  (`startQueueRange`, `edit.Doc.Until`). The app: "Play only “Raindrop” ·
  21:43 to 28:28" under the "Holds …" tag, and the set's page lists what
  it holds. `align/maestro_test.go` (`MAESTRO_ZIP`): 35 of 35 held pieces
  found on 13 sets, 0 of 32 not held offered, 2–12 ms an alignment on the
  PC. Tried in the simulator; not installed on the Pi.
- **Every converted recording is now straight to SE on the Pi**: WTC I,
  Ligeti, Paris, Köln and two YouTube pieces transcribed again (68
  tracks, 82 minutes) and put on with `sepianod audio -replace` (the new
  piece takes the earlier one's details as corrected on the Pi; the
  earlier one moves to "ALBUM (old conversion, through MIDI)", hidden).
  100 new pieces shown, 101 earlier ones hidden. The Musopen test piece
  has no audio left and stays as it was.
- **The rips are kept as FLAC** (the owner's choice): `sepianod audio`
  compresses each transcribed WAV and removes it once both decode to the
  same samples (`keepAsFLAC`); Convert-CD and Convert-YouTube count FLAC
  as ripped. 4.7 GB of WAV became 1.7 GB. The PC's converter and scripts
  were updated (12:58). Lesson: in a shell loop fed by `find`, FFmpeg
  reads the list as keyboard commands; give it `-nostdin`.
- Storage to-dos (ROADMAP, "Later: storage and working from any
  computer"): the owner's Google Drive is a company account, so a
  personal backup place is needed; and one synchronised cloud drive for
  all AI work.
- **Installed on the Pi** (acea0c8, 2026-12-07 13:01, with the owner's OK,
  the piano idle): hidden pieces out of albums (the seven "(old
  conversion…)" albums left the Albums list), album shaping, and "Play
  only" a held piece. Started in 3.6 s. On the Pi's Raindrop page, 5 of
  6 set recordings found the Raindrop (0.87–0.94 confidence), each first
  time in 19–84 ms. The sixth, a 2-minute MAESTRO excerpt, cannot hold
  the 5-minute piece but was answered "no recording of the piece alone";
  it now says "could not find it" (`findInside` counts every reference),
  installed 13:24 (f983247): the excerpt now says not found. Not yet
  tried at the piano.
- **Holiday pieces: keywords, not stars** (the owner: stars "make no
  sense" out of season; find them by song name and "holiday",
  "christmas"). `Piece.Keywords` (search text; "Also found by" on the
  page; Edit details) installed 14e7ae6 (13:38, with the owner's OK, the
  piano idle). The 141 holiday pieces got "holiday", "Christmas" (and
  "Nutcracker" 25, "winter" 14); their stars and the four holiday play
  lists' came off, recorded in
  `~/sepiano-data/backups/holiday-stars-removed-20261207.tsv` on the Pi.
  "holiday" now finds all 141 (139 rows: two pairs are one performance),
  from 115; "christmas" all 141 too. `sepianod holiday` sets the keywords
  and stars nothing.
- **Earl Wild starred** (the owner: "Let's star all of the Earl Wild Wayne
  recordings as a start"), through the API on the Pi:
  - the 39 recordings and the albums FP-1001, 1002, 1015 and 1016;
  - not the eight part files of the Semiramide Fantasy (FAN1OF4…,
    FANTASY1…), which is starred whole;
  - FP-1016's `.bat` has no track list, so `tag` made no album. It was set
    by hand: "Earl Wild plays Schumann's Fantasy in C, Op. 17 (FP-1016)".
    All 33 of Wayne's catalogue numbers are now albums.

  Record of the change: `~/sepiano-data/backups/earl-wild-stars-20261207.tsv`
  on the Pi. Wayne's other series wait for the owner.
- **"Play only" a held piece, finished** (the three gaps left; ROADMAP): a
  stretch played is a `deck.Part` on its track (title, from, to), from
  `/deck/play`'s `title` with `from_ms`/`to_ms`, kept through Up next
  (`part_title`) and seeks. `startQueueRange` takes the part:
  - Now Playing shows the part's name, "In “set” · 21:43 to 28:28", and a
    bar over the part alone (`trackSpan` `base`);
  - a seek stays inside the part and stops at its end;
  - the history records it as its own entry (`historyEntry.Part`,
    `what()`), which plays the part again.

  Tested: `TestPlayPart`; in the simulator with Helene Tysman's Op. 28
  (MAESTRO): Now Playing, a seek to the middle (25:05, ending at 28:28),
  the History row, Up next. **Installed on the Pi** (28e049c, 2026-12-07
  17:18, with the owner's OK, the piano idle): started in 3.7 s, link
  online. Not yet tried at the piano.
- **Pedals: safe ramps for MIDI, native SE untouched** (the owner: ramps
  that "land at the correct moment", "not binary in all circumstances",
  and "we don't want to manipulate Wayne's files"; docs/LIBRARIES.md,
  "Pedal speed"):
  - native SE files (Wayne's, Zenph's, Vienna, recordings made here) now
    play with no pedal change at all (`api.safePedals` gates
    `piano.SafePedals` on `piano.Converted`); before, the limit of 60 a
    sample changed some 300 of Wayne's files;
  - the limit for converted pedals is Wayne's own speed, 115 a sample
    (99.99% of his moves; Zenph's fastest is 60); a binary pedal, or any
    faster jump, ramps at 32 a sample (80 ms a full stroke), centred so
    the dampers lift and land at the recorded moment; a pedal the pedal
    map redrew keeps 60 (`MappedPedalStep`, its lifts need it);
  - every converted piece starts its pedals from rest (`GentleStart`), and
    any piece played from a point does (that start is the app's). The
    files said "pressed in one 10 ms step" there, but the player itself
    eases the pedals in at every start (read 2026-12-08), so the piano
    never did it;
  - `sepianod compare`'s jitter, `sepianod pedals -mapped -check`: all
    41,484 transcriptions, 10,690 other converted files (ASAP,
    e-Competition, rolls) and MAESTRO's 1,276 within the limits as they
    play; all 1,938 SE
    files on the Desktop too (`SE_CORPUS`).
  **Installed on the Pi** (7c29cdd, 2026-12-07 20:16, with the owner's OK,
  the piano idle). **The player's own pedal handling, read from its code**
  (2026-12-08, docs/SUITE-PROGRAMS.md, "The player's pedals"): it eases
  both pedals to rest (FW#29, 2 units/ms, about 0.13 s a full stroke) on
  Space, Esc, Enter and the end, eases them back on resume, ramps them in
  at the start of each piece (0.64 s), sends each sample as it is during
  play (halved into two steps), and starts the damper 22 ticks and the
  soft pedal 120 ticks early (section 11 words 2 and 4). Only a program
  error (BEDA) drops them at once. Tools' MIDI players send pedals as the
  file has them.
- **Better loudness from audio, studied** (docs/AUDIO.md, "Better loudness
  from audio: three transcribers"): Transkun, Kong's (ByteDance) and
  Sony's hFT-Transformer, installed apart in
  `%USERPROFILE%\sepiano\tools\amt-compare`; against Zenph's
  Rachmaninoff CD recorded on this piano (the owner's CD, ripped with
  Convert-CD `-RipOnly`; answer key the owner's 13 `SED133291` files) and
  the 1955 Goldberg. Transkun best (0.946; Kong 0.918, hFT 0.886; no
  average better): the converter stays. Evening out loudness dropped (the
  owner). Study files in `%USERPROFILE%\sepiano\audio\_study`; nothing
  added to the piano. The damper's timing too: on the Rachmaninoff,
  Transkun's pedal agrees 94% of the time, invents 3% of its changes,
  releases about 30 ms late (`sepianod compare` reports it).
- **Listening tests prepared** (2026-12-08; docs/AUDIO.md, "Listening
  tests"): the album "Listening test: Rachmaninoff Plays Rachmaninoff
  (transcribed from Zenph's CD)" added to the Pi (collection "Listening
  tests", 13 pieces, with the owner's OK; nothing replaced), to play
  against the album "Rachmaninoff" (Zenph's `SED133291` originals) and
  record with an iPhone. `listen_compare.py` (deploy/windows/study/; on
  the PC in `%USERPROFILE%\sepiano\tools\amt-compare\scripts`) compares
  two recordings; baseline from the CD's two recordings of one
  performance: loudness curves 0.914, notes 0.979. The PC is kept awake
  for long background runs with the app's keep-awake (it slept 01:00 to
  08:00 on 2026-12-08 and paused the runs).
- **The Listen tab, step A** (docs/LISTEN.md, "Step A, as built"; the
  owner: "Yes, build step A"): recordings uploaded in the app
  (`POST /listen`, multipart), kept in `listen/` (audio out of backups),
  analysed on the Pi while idle (`api/listen.go`, package `listen`: FFmpeg
  decodes, Go analyses): lined up piece by piece, each note heard or not,
  its level, strike and release, the damper's landings, key by key against
  the neighbours, pairs of the same performance found and compared;
  `web/listen.js` (Listen tab: add, result, compare);
  `sepianod listen-check` on the PC. The listening play list was created
  on the Pi and starred (pl12c7d02d0f4c). Tried in the simulator with the
  CD's recordings of this piano (and on a phone layout). **Installed on
  the Pi** (69c3cb1, 2026-12-08 15:15, with the owner's OK, the piano
  idle): a test upload of the CD's Liebesleid (46 MB in 5 s) was analysed
  in 3.2 s (88% heard, loudness 0.76), then deleted.
- **The first listening test** (2026-12-08; docs/LISTEN.md, "The first
  listening test"): the owner recorded the listening play list on the
  iPhone (39 min) and uploaded it in the Listen tab. All 14 tracks and 7
  pairs found. The transcriptions sound as loud as Zenph's originals
  (−0.5 to 0.0 dB, the same range), heard alike 0.87–0.93 note by note.
  The one shortfall: the Étude-tableau Op. 33 No. 2, 17% of its (soft)
  notes missing, as the CD study had found. Key flags from one recording
  are not trusted yet; a second recording from the same place is next.
- **In depth** (same day; docs/LISTEN.md "In depth", docs/AUDIO.md):
  four consistent transcription problems: Transkun's soft pedal invented
  (35–72% of the time where Zenph's files have almost none, and heard:
  duller, a little softer; every audio conversion has it); fast repeated
  notes merged (all three transcribers); the treble struck 13–37% harder
  (heard +0.3 to +1.5 dB; in both CD studies); the damper held longer and
  always full. Timing, chords, balance within chords and overall loudness
  are as the originals. The iPhone reads contrast about 15–20% small.
  Scripts: `deploy/windows/study/listen-depth/`.


## Status (2026-12-09: transcription corrections; the iPhone layout; albums best first)

- **Corrections for the owner's transcriptions** (the owner: "Yes, all
  three"; docs/AUDIO.md, "What the piano's own recording showed";
  `piano/transkun.go`, `Piece.FromTranskun`): Transkun's soft pedal let
  up, the treble softened to Zenph's balance (×1.094 from C♯5, rising
  from C6, at most ×1.39), the damper's lifts 40 ms earlier and presses
  10 ms later (best agreement with Zenph's damper on 58 pieces). Each has
  a switch on Piano → Fit by collection. `TestFixTranscription`,
  `TestTranskunFixAtPlayback`.
- **The owner could not find the Rachmaninoff album**: it was there (13
  tracks, nothing hidden), but Albums listed starred albums, then A to Z,
  among 4,109; the starred listening-test album came first. Albums now
  have **Best first** (`Album.Rank`, the rank most of its pieces have):
  this piano's own Zenph albums on top, a star lifting an album within
  its rank, as in Pieces. A stray "undefined" under the Albums chips is
  gone.
- **The iPhone layout** (the owner: "jammed (overlapping characters)"):
  the tab bar was laid out for five tabs, so Listen pushed Status onto a
  second row; all six now share one line (on the narrowest phones it
  slides, the sixth half showing). The Library's six sections ran their
  names together; on a phone they are two rows of three. Chips' words are
  centred. Checked in the simulator at 390 and 320 px and on a computer.
- **The name or logo at the top** (the owner asked for the Steinway
  logo): Status → Settings → "Name at the top" (`header_name`) and
  "Choose a logo…" (`PUT /settings/logo`, kept on the Pi as
  `header-logo`, in the data backups; an uploaded SVG runs no script). A
  maker's logo is never put in this public repository.
- **Installed on the Pi** (9ddfe22, 2026-12-09 20:45, with the owner's OK,
  the piano idle; the settings kept). The name at the top set to
  "Steinway & Sons". Albums answer in 2.6 s (4,109); Zenph's
  "Rachmaninoff" is second (rank 0, with Oscar Peterson's), the starred
  listening-test album 3,071st. The corrections cover 114 pieces. Seen
  there: Gould's 1955 Goldberg ranked among Wayne's albums (102), because
  its Bösendorfer copies were counted; an album is now ranked by the
  renderings it plays (100: Steinway renderings first). Installed dc5bd1c
  (20:48, with the owner's OK, the piano idle): Oscar Peterson and
  Rachmaninoff (this piano's own), then the Gould Goldberg, then Wayne's.
- **Jabby notes in Jarrett's Over the Rainbow** (the owner, same evening):
  the "From YouTube (transcribed)" loudness map (four quiet pieces) pushed
  the middle from 168 to 91 and the accents to 24, the piano's loudest.
  Transkun's loudness already matches Zenph's note for note (the
  Rachmaninoff CD), so the owner's transcriptions now take
  `piano.TranskunVelocity` instead of their collection's map (a fourth
  switch, "Loudness as recorded"): 23 fortissimo notes become 1
  (docs/AUDIO.md). Installed 36db958 (21:13, with the owner's OK, the
  piano idle); 114 pieces covered.
- **The calibration test** (the owner chose it next; docs/LISTEN.md, "The
  calibration test, as built"): `listen.CalibrationTest` (every key alone
  at five loudnesses, held and let go; chords let go by the damper's lift
  in five registers; 6 min 19 s; within the strike limits), Listen →
  Calibration test (play it, record with the iPhone, add it), and
  `listen.Calibrate` key by key (loudness against the neighbours at each
  loudness, response, strike, release; flags uneven, strike, release,
  silent; a suggested voicing trim), by register, the dampers, and what
  changed since the last test. Analysis results are version 2 (each
  damper lift kept), so older recordings are analysed again once.
  Tested with synthetic recordings and in the simulator.
- **Everything transcribed, from now on too** (the owner: "we've fixed
  everything prospectively"): the corrections are made as pieces play, on
  the Pi, for every piece `sepianod audio` makes (old and new: the grade's
  reason says "(Transkun)", `TestConverterMarksTranskun`); Transkun itself
  is unchanged. The first new one, Jeremy Denk's Brahms Op. 119 No. 1 from
  YouTube (2026-12-09), plays its middle at 161 (the old map: 92) with no
  fortissimo note (the old map: 10), its soft pedal (41%) let up. The
  converter's reason no longer speaks of the loudness map; the PC's
  `sepianod.exe` rebuilt (21:30; the old one kept as
  `sepianod.before-20261209.exe`).
- **The pianist's name from YouTube** (the owner: names typed in the box
  seemed lost): the boxes keep every field (`Test-ConvertBoxes.ps1`, run
  unseen); the Brahms's pianist field had been left at the channel's name.
  Convert-YouTube now reads "X performs/plays Composer 'Piece'" titles and
  marks a channel-name pianist in yellow (docs/AUDIO.md); installed on the
  PC. A first run of that test showed its box on the owner's screen with
  an error (the owner pressed Continue); the test's box is now invisible
  and closes itself.
- **Installed on the Pi** (f7d493c, 2026-12-09 21:32, the owner's OK "when
  it's free", after two idle minutes): the calibration test and the
  converter's new reason. The grade's reason on the converter's 216 pieces
  on the Pi (115 shown, the rest older hidden conversions) brought up to
  date the same night, the piano idle; the corrections still cover all
  115.

## Status (2026-12-10: the in-depth checks in the Listen tab)

- The owner: "what's next on the development plan? Please proceed." Next
  on docs/ROADMAP.md was the in-depth checks (docs/LISTEN.md, "In depth,
  in the app"): `listen/depth.go` gives every pair its notes missing (and
  how many are quick repeats), timing, loudness by register (heard and
  asked), balance within chords, tone (`noteTone`, each note's upper
  partials against the lower) with the soft pedal's effect, and the sound
  over time and after pedal lifts; the Listen result's pairs open to them,
  with "Across the N pairs" on top. On the owner's 8 December recording
  it finds what the hand analysis found.
- **What played is kept with each recording** (`listen/ID/played.*`, at
  its first analysis): re-analysing the 8 December recording had checked
  it against today's corrected transcriptions. Recordings added before
  the corrections (`transkunFixesSince`) are worked out as they played
  then. Results are version 3 (everything analysed once more).
- **Installed on the Pi** (6f92353, 2026-12-09 23:37, with the owner's
  OK, the piano idle). Seen there: the 8 December recording still held
  its first result (version 1). The version was written but never
  checked, so nothing was analysed again (the earlier "analysed again
  once" was not true). Now `listen.Store.Requeue` queues, at start, every
  recording analysed by an older version (`Recording.Stale`, the version
  kept in `recording.json`) and any left analysing; `TestRequeue`.
  Installed 36069c9 (23:40, the same OK, the piano idle): the 8 December
  recording analysed again in 43 s, as it played then (hammer speed +7 to
  +37% by register, the soft pedal down 45 to 73% in five pieces), its
  `played.*` kept.
- **Repeated notes, researched** (the owner, same night; docs/AUDIO.md,
  "Notes the transcribers miss: repeats and trills"): every transcriber
  finds about half the notes struck within 0.1 s of the same key's last;
  most of these are a pianissimo trill (the Étude-tableau's 448 missed),
  nearly silent in the recording (0.6 dB at the key). Two detectors from
  the sound were scored against Zenph's files and failed (1% and 14%
  right). The score is the way (the owner's idea); planned, not built:
  `deploy/windows/study/repeats/`.
- **Notes from the score, started** (the owner: "Yes, start it";
  docs/AUDIO.md, "Notes from the score: first results"): Transkun's
  misses as a model (from the Rachmaninoff CD) applied to 120 of ASAP's
  performances and put back from ASAP's scores: dynamic time warping lines
  the score up (97.5% of written notes found in the playing); with ties
  and grace notes skipped, 80% of the notes put back are right, 57 to 71%
  of the dropped come back, 9 ms from where they were played. Trills and
  fast repeats need MusicXML next; a real test needs a score for a CD
  piece with Zenph's notes. Scripts: `deploy/windows/study/score/`.
- **Notes from the score, MusicXML** (the owner: "Yes, continue";
  docs/AUDIO.md, "Notes from the score: the full scores"):
  `xmlscore.py` reads ties, grace notes, ornaments and repeats. On 160
  performances, 49% of added notes right overall, 71 to 76% without
  Islamey; 66% of the dropped back. Written trills played out: 19%. The
  score alone stops about three in four; the next step confirms each note
  with a second transcriber's weak strikes, on a real recording with a
  score (needs a download the owner approves).
- **Recording age** (the owner's idea, same day; docs/AUDIO.md, "Recording
  age and dynamic range"): on the 1955 Goldberg tape against Zenph's 2007
  re-performance, Transkun hears no compression (spread 2.47 against
  2.21). Planned, not built: a recorded year in the details boxes, each
  recording's range measured, contrast set for old recordings, calibrated
  with the original 1920s-40s Rachmaninoff or Gershwin recordings.
- **Notes from the score, first real test** (the owner: "Real score
  test", the download approved: ten Mutopia score files, 52 KB, in
  `datasets\downloads\mutopia`; docs/AUDIO.md, "the first real test"):
  the Prelude Op. 3 No. 2 (Rachmaninoff CD, exact answer key) and the
  Goldberg's Aria to Variation 8 (1955 CD). A written note is put back
  only where Kong's transcriber hears a strike begin (stronger under a
  played octave), placed at that strike: 12 added, all right (a quarter
  of the Prelude's misses); none added in the Goldberg, where nothing
  was missing. The owner's bar: only what improves every piece and harms
  none; more test pieces needed before building it in. The owner also
  suggested Jarrett's Köln and Paris transcriptions: both concerts and
  Schott's edition are under copyright; nothing downloaded.
- **Jarrett's Paris Concert, human transcriptions** (the owner: "worth a
  comparison"; downloads approved: two fan PDFs from KeithJarrett.org in
  `datasets\downloads\jarrett`, and Audiveris 5.11 unpacked, not
  installed, in `%USERPROFILE%\sepiano\tools\audiveris\app`; docs/AUDIO.md,
  "Jarrett's Paris Concert"): Audiveris reads the PDFs well; the
  transcribers wrote 139 notes Transkun lacks, Kong hears 3. They differ
  from the recording more than Transkun does. Next: the Rachmaninoff
  CD's pieces from IMSLP PDFs, read by Audiveris, against the exact
  answer key.

## Status (2026-12-10, afternoon: part of a YouTube video)

- **Only part of a video** (the owner: start and end times, "default to
  all, but allow me to change them"; docs/AUDIO.md, "Only part of a
  video"): Convert-YouTube's details box has "Part: from ... to ...",
  filled with the whole video; `-Start`/`-End` on the command line. The
  whole audio goes to a temporary folder and is cut on the PC to the
  stretch (`Cut-Audio`, 20 ms fades); the link in the piece's notes says
  which part and opens the video there, and other parts of one video are
  other tracks. `Test-ConvertBoxes.ps1`: 37 checks pass, nothing
  downloaded. Installed on the PC (the old script kept as
  `Convert-YouTube.before-20261210.ps1`). Not yet tried on a real video.
- The score research went on in its own session (Rachmaninoff CD scores
  from IMSLP, read by Audiveris, tested against the exact answer key).
- **Sokolov's Brahms Op. 117 No. 2 against its score** (the owner:
  "butchered ... fix the wrong notes, and add the missing notes";
  docs/AUDIO.md, the section of that name): tuning (15-45 cents sharp)
  and loudness ruled out; Transkun's pitches right (Kong sides with them
  38 of 39 times against the score reading); 37 written notes Kong hears
  put back, 10 stray or invented taken out; 106 soft inner notes neither
  transcriber hears are the real gap. IMSLP downloads now need a person
  (a CAPTCHA): the owner downloads scores in their browser. The corrected
  copy replaced the first on the piano (`8x6dnyy5`; the first, `yq7vdmbm`,
  hidden in "... (before the score correction)"). A second copy with 47
  of the 106 inner notes from the score (screened for misread accidentals
  and missed ties) was heard at the piano and is **worse** (the owner:
  "the inside chords are not right, made up notes are present"); hidden
  (`cru9x48j`). Lesson: never add notes on a score's word alone; only
  notes the recording confirms, and only after the exact test. The
  corrected copy itself (38 Kong-confirmed notes in, 10 out; `8x6dnyy5`,
  in the album) was then played at the owner's request and judged
  **"Better than original"**: it stays.
- **Notes cut off at a pedal change** (the owner, on the Sokolov copy;
  docs/AUDIO.md, the section of that name): 16 of 1,222 notes damped
  while the recording sounds on (9 not caught under the pedal, 4 by the
  Pi's shorter damper press, 3 Transkun's early end; none added ones).
  Holding every such note into the pedal would be wrong 87% of the time
  (Zenph's key releases on the Rachmaninoff CD). Tested against Zenph's
  keys and damper (the owner: "Yes, build and test it"): holding only
  notes Kong hears still sounding trades one cut-off for one blur; a
  gentler early lift does nothing. Not built; the Pi's damper shift is
  the best balance found (2.0% cut off, 11.5% ringing on too long).
- **Kong's damper pedal against Transkun's** (the owner: "Yes, test it";
  docs/AUDIO.md, the section of that name; `deploy/windows/study/pedal/`):
  scored against Zenph's exact damper on the Rachmaninoff CD and Zenph's
  2007 Goldberg (stereo and binaural). Kong hears more of the pianist's
  lifts but invents more; pressed 40 ms earlier it is the best pedal
  found (Rachmaninoff mean error 96 to 72 ms, cut-offs the same), about
  even on the Goldberg, and a little worse on 11 of 77 recordings. Not
  built (fails the owner's bar). Pressing Transkun's pedal earlier trades
  cut-offs for ringing: a trade, not a fix.
- **The owner's rule for transcription changes** (2026-12-10): "we
  shouldn't do that if it's not improving a known problem in all
  instances ... I am looking for a consistent path". A change must fix a
  known problem, be measured against an exact answer key (Zenph's files)
  on several different pieces, and make none worse. Never offer to try at
  the piano something that failed that test, or a trade between two
  faults.

## Status (2026-12-11: the piano stuck quiet after switching the volume method)

- The owner: the volume stayed low after turning it down, even at "as
  recorded", recordings included; "a problem switching between the pi and
  the piano". The Pi's settings were all neutral (level 0, no voicing,
  corrections, shaping or fits) and the evening's two recordings were
  recorded at normal strength (median velocity 162, as before).
- **Cause** (docs/SUITE-PROGRAMS.md, "The player's level"): the player
  keeps its own level in the controller's memory (EE80H) and only its
  Down and Up keys change it, so it carries from piece to piece. With
  "Piano's own" (on at 20:03, a level change waiting 3.2 s for the
  player), the deck pressed Down; back on "On the Pi" (from 20:58), the
  deck ignored the player's level, which stayed down under everything.
- **Fixed** (`deck.ownLevel`, `restoreOwn`): with the level on the Pi, a
  player reporting its own level below 0 is brought back to 0 with Up,
  with a notice in the app. `TestPiLevelRestoresThePlayers` (simulator
  with `KeepLevel`) failed before the fix and passes after.
- **Installed on the Pi** (115f766, 2026-12-11 23:16, with the owner's
  OK, the piano idle): started in 3.8 s, link online, level 0 on the Pi.
  Not yet seen at the piano: the first piece played should show "The
  piano's own volume was turned down (−N)", confirming the diagnosis.

## Status (2026-12-12: away from the piano; the Library decluttered)

- The owner is travelling with the laptop; the Pi cannot be reached.
  **The practice copy**: the app with the simulated piano on the laptop,
  `C:\Users\todd\sepiano\simdata` (outside the repository; launch config
  "sepiano-travel", port 8083), filled from an earlier test copy, samples
  of each collection, the owner's CD and YouTube transcriptions and the
  nightly data backup (docs/ROADMAP.md, "The owner's requests of
  2026-12-12").
- **The Library, decluttered** (the owner: the sideways row of libraries
  "goes on so long", "too much clutter"; their SE files and CD and YouTube
  transcriptions first): `library.Facet.Own` marks the owner's own
  libraries; Pieces and Favorites show them on a wrapping bar with "More
  libraries" (a pop-up of every library), and "Sort and filter" (a
  pop-up: order, Best first, Favorites first, the five menus, hidden)
  beside the search box, with what is on shown as removable buttons
  (`sheetDialog`, `renderLibraries`, `renderTools`). `TestOwnLibraries`.
  Tried in the practice copy at phone and laptop sizes. **Not installed
  on the Pi.**
- **Later the same day** (the owner's go-ahead):
  - **My recordings on the bar** (All, My SE files, My recordings, My
    CDs, YouTube, More: two lines on a phone);
  - **the owner's transcriptions first in search**: in Best first their
    CD and YouTube transcriptions come right after their SE files
    (`library.BandOwnOther`, `BandOwnAudio`, `BandOtherInstrument` within
    `TierNative`), not with the imported transcriptions at the bottom;
    `TestOwnTranscriptionsFirst`. The whole order was set out to the
    owner, who may adjust it;
  - **the editor**: opens on the music (`fitRows`: the keys holding 98%
    of the notes when all would be cramped; the middle in view on a
    phone), help folded, a phone's view buttons behind More, and **notes
    coloured by loudness** (`heatColor`: blue soft to red loud; violet and
    outlined over velocity 400, softer than the calibration covers, "may
    not sound"), with a key and a switch under the roll.

  Tried in the practice copy, laptop and phone. **Not installed on the
  Pi.**
- **A piano sound in the browser** (the owner: hearing edits away from
  the piano is "pretty important"; docs/PIANO-SOUND.md): our own small
  Web Audio player (`web/pianosound.js`; no MIDI; the pedals as
  continuous depths) with VCSL's Steinway B samples (CC0), downloaded with
  the owner's OK into the practice copy's data folder (`sounds/`, never in
  the repository, left out of backups) and served by `api/sounds.go`.
  The editor has **"Hear here"** beside "Play on piano".
- **Calibrated against this piano** (the owner, 2026-12-15: volume and
  pedal corrections are what they will do in the editor, so the sound
  must be accurate; docs/PIANO-SOUND.md): Zenph's Rachmaninoff CD,
  recorded on this piano, against Zenph's SE files, and the player's own
  silent rendering (`render()`) through the same analysis (`sepianod
  listen-check`; `deploy/windows/study/synth/`). This piano: 28.4 dB per
  tenfold velocity (about 35 dB from 400 to 24). The player now: 28.8 dB,
  note by note 0.82 against the CD (the CD's own second recording: 0.75),
  registers within about 1.3 dB, notes falling 12 dB 224 ms after key-up
  (CD 231), loudness over time while music sounds 0.93–0.97 (second
  recording 0.91–0.97). The first version had squeezed the range to 26 dB;
  a lesson: never trade the measured dynamics for audibility. Rendering
  a stretch at a time (`OfflineAudioContext.suspend`) keeps a whole piece
  to 10–25 s; all at once, finished notes kept the audio thread busy and
  a piece took minutes. Not yet heard by the owner.
- **Installed on the Pi** (6239c5e, 2026-12-15 15:03, with the owner's
  OK; the piano was switched off, so nothing could play): everything of
  12 to 15 December (the decluttered Library, the owner's pieces first in
  search, the editor's fixes and loudness colours, "Hear here"
  calibrated). Started in 3.7 s, 49,786 pieces. The samples copied from
  the practice copy into `/var/lib/sepiano/sounds/steinway-b/` (225
  files, 34 MB, owned by `sepiano`); `/api/v1/sounds` lists them. The
  Pi marks the owner's libraries (their SE files 1,739, recordings 25, My
  CDs 98, YouTube 11, Listening tests 13, one test transcription); a
  search for "chopin ballade" lists their SE files, then their YouTube
  Ballade, before Vienna and the imported ones. The volume fix's notice
  ("The piano's own volume was turned down") is still to be seen: the
  piano has been off since 12 December.
- **Richer loudness colours** (the owner, after using it: "only two
  colors ... we need more color, and more color range"): their pieces use
  about half of the piano's range (velocity 2% to 98%: about 275 to 45),
  so six hues over the piano's whole range left most notes green and
  amber. Now ten hues (`HEAT`, deep blue to crimson, all dark enough for
  the light roll) with a darker edge per note, spread by default over the
  piece's own range (`pieceRange`, fixed while editing so colours do not
  shift), or the piano's (400 to 24), or off; the key under the roll shows
  the two velocities. Violet "may not sound" is unchanged. **Installed on
  the Pi** (2ee56ba, 2026-12-15 15:22, with the owner's OK; the piano
  switched off): started in 3.7 s, the samples still served.
- **Versions and Replace** (the owner: saving an edit should ask whether
  to "replace" the piece in its play lists, keeping the older version, so
  the editor manages versions and you can go back; docs/RECORDING-EDITOR.md,
  "Versions and replacing"). Every save is a new version
  (`library.SaveVersion`, never written over); "Save and use it in this
  piece's place" moves the album place, star, play lists and Up next to it
  (`Replace`); a piece's page lists its versions with **Use this version**
  (`UseVersion`); lists leave replaced versions out ("Show older
  versions"). Found on the way and fixed with it: editing a CD or YouTube
  transcription dropped its playback corrections (the editor showed the
  stored notes; a copy played them as drawn). The editor now opens a piece
  as the piano plays it (`loadAsPlayed`), and a saved version (`as_drawn`)
  plays exactly that. Copies saved before keep playing as they did.
  Tested (library, service, practice copy). **Installed on the Pi**
  (6957566, 2026-12-15 21:39, with the owner's OK; the piano switched
  off): started in 3.8 s, 49,786 pieces, the samples still served. The
  earlier edited test recording ("Test piano (edited)") lists as version 2
  of "Test piano", both in use; nothing replaced yet. Not yet used at the
  piano.
- **The "prepared piano" Ständchen** (the owner, same evening: an edited
  copy of Buniatishvili's Ständchen, YouTube, sounded "prepared, with
  extraneous and goofy sounds" in Hear here). Two faults:
  - the copy (saved that afternoon with the old editor) played
    uncorrected: `FromTranskun` left out edited copies (Transkun's soft
    pedal down 93% of the time), and the copy had no collection, so it
    took the no-collection loudness map, measured from one unrelated
    piece (median velocity 380 instead of 212). Old copies now take their
    original's collection as the library opens (`fillOldCopies`) and the
    Transkun corrections (only `as_drawn` versions skip them). It now
    plays like its original, with the owner's pedal change kept;
  - Hear here played the dampers' sound at full level for every note.
    It now plays at the note's level: within 6 dB of the notes 12% of
    the time before. Checked against the CD (docs/PIANO-SOUND.md, the
    last section): the same or a little closer on every measure but the
    fall after key-up, where one soft note of 18 measures slower.

  Docs: docs/RECORDING-EDITOR.md, "Copies saved before versions". Tested
  in the practice copy with the Pi's two pieces and loudness maps.
  **Installed on the Pi** (6f9ef5b, 2026-12-15 23:12, with the owner's
  OK; the piano switched off): started in 3.8 s. The Ständchen copy
  (`ph5trjfc`) took "From YouTube (transcribed)" and opens as its
  original plays (all 1,984 notes the same, soft pedal lifted, median
  velocity 212). Not yet heard by the owner.
- Measuring sound without hearing it: in the page, replace
  `window.AudioContext` with a subclass whose `destination` is a gain
  feeding the real one and a ScriptProcessor that records RMS and peak per
  window; drive the player with a test performance (single notes at set
  velocities, pedal spans) and compare.
- The Browser pane's screenshots come out doubled while the pane is
  hidden; phone-size screenshots were taken through a hidden Edge instead
  (DevTools protocol, a scratch script).
- Lesson: `sepianod audio` transcribes any track without a `.notes.json`.
  Filling the practice copy from the Rachmaninoff CD's folder started
  Transkun on 26 tracks; it was stopped after four, and the four new
  files were moved out of the folder. Check with `-n` first.

## Status (2026-12-18: Use this version for a separate copy)

- The owner saw the Ständchen twice (original `mekqv2xq` and the copy
  `ph5trjfc` saved before versions) and asked to use the edit. Use this
  version did nothing for it: `UseVersion` followed `replaced_by` from the
  chosen version, which a separate copy never has, and the app showed the
  button only on replaced versions. Now it takes the place of the version
  holding the piece's place (`inPlace`: the original's `replaced_by`
  chain to its end); the versions list has `in_place`; the page says "in
  use", "a separate copy" or "not in use"; a copy's "… (edited)" title
  becomes the piece's own in its place. `TestUseSeparateCopy`; tried in
  the simulator (docs/RECORDING-EDITOR.md, "Use this version for a
  separate copy"). **Installed on the Pi** (ab581eb, 2026-12-18 09:20,
  the piano idle since Dec 16; the owner asked to use the edit). The
  Ständchen copy then took the album track under the piece's own title;
  the original is version 1, not in use; one row in the list.

## Status (2026-12-19: the Köln Concert played at −5)

- The owner: the Köln Concert transcription is accurate and enjoyable but
  too loud; at the player's −5 it is "a lot better tonally"; make that its
  default. Measured as played (SE velocity; smaller is louder): Köln
  loudest 30, top 1% 40, top 10% 47, median 68, the loudest of the
  albums compared (Paris Concert median 82; Zenph's Rachmaninoff on this
  piano 120, Peterson 88; the transcription of Zenph's Rachmaninoff CD
  117, matching Zenph). At −5: median 91, top 1% 54, in the range of
  Zenph's recordings for this piano; 0.2% of its notes reach the 400
  floor. Transkun takes loudness from the recording's sound, so a hotter
  master transcribes louder; with no answer key for Köln, no general
  change. **Set** with the album's shaping (`PUT /albums/The Köln
  Concert/shape` loudness −5, contrast 100%): at 100% contrast it is the
  same as volume −5 note for note (`Shape.Velocity` = `deck.Subdue`, the
  same floor). The player's level stays at "As recorded".

## Status (2026-12-23: every converted album checked for loudness)

- The owner: keep Köln at −5 for the album (it holds for a track alone
  too), set the Paris Concert the same way (−4 if not quite as loud), and
  check every album against a benchmark when it is converted. **Paris set
  to −4**: it measures 2.9 against a limit of 2.8.
- **The loudness check** (docs/LIBRARIES.md, "The loudness check"):
  `piano/benchmark.go`, `api/benchmark.go` (`GET`/`POST
  /albums/{name}/loudness`), called by `sepianod audio` after adding
  tracks; too loud albums get their shaping's loudness, never one the
  owner has set or reset (`Shape.Auto`, `Shapes.AsIs`). Shown under Shape
  the sound. It only ever turns down.
- Correction to the 2026-12-19 note: at −5 Köln's loudest 1% (54) are
  softer than Zenph's Peterson's (38) and Rachmaninoff's (51), not between
  them; its middle note (91) is.
- **Not yet installed on the Pi** (it runs ab581eb): this PC slept in the
  middle of two copies (Modern Standby, seconds after waking), then the
  owner was at the piano. The PC's converter has it; until the Pi does, it
  prints "loudness … not checked". Lesson: `deploy.sh`'s errors were lost
  in a `grep`; a stalled `scp` here means the PC slept.
- **The Ständchen "gone from the library"**: it was not. `ph5trjfc` (the
  owner's edit) was listed and in use throughout; not reproduced. On Dec 20
  the original `mekqv2xq` was played whole, from an old History entry, so
  without the edited pedals (they differ in the first 3.7 s). Now starred,
  composer "Franz Liszt" (was "F. Liszt - Schubert").
- **Hammer readings lost in the top** (two recordings, 2026-12-23): from
  G#5 up 93 of 212 presses came without a hammer reading (5 of 683 in every
  earlier recording); below, 1.7% as before. A#5 31 of 31, G#5 27/54, C#6
  10/17, F#6 7/13, A5 5/14; B5, C6, D#6 and F6 fine. Hardware: the hammer
  velocity sensors (AnyHam in Tools tests them), not the link or the Pi.
  Such presses play silently; "fill in" (Corrections) gives them the
  loudness of the notes around them.
  The second recording (`vu3yxks6`) has a repaired copy (`b8bsxmxp`, the
  owner asked): its 92 lost readings from G#5 up given the median of the
  notes in the same hand within 1 s, one step louder (on 390 top notes of
  known loudness every simple estimate misses by about 3 steps and leans a
  step soft). Its 26 silent presses lower down, the usual 1.5% where the
  sensors work, were left. "Fill in" for all recordings stays off.

## Status (2026-12-26: the loudness check on the piano)

- **Installed on the Pi** (7588de7 at 12:01, then the rule below), with
  the owner's OK, the piano idle. Every CD and YouTube album checked (19):
  Köln (−5) and Paris (−4) are by hand and stay. One was over:
  Horowitz's *Stars and Stripes* (YouTube, added 12-23), 5.9.
- **A single loud piece keeps most of its loudness:** it was set to −6,
  the middle of Zenph's recordings, though the owner had played it without
  touching the volume. Under 40 minutes of music, too loud now means down
  to Zenph's loud end only (3.2; `benchLimits.to`): −3 for it.
- **The top hammer readings are back** after the owner switched the
  piano's own system off and on (2026-12-23, late): three recordings made
  since read every press from G#5 up (94 of 94; A#5 28 of 28, G#5 25 of
  25), against 93 of 212 lost just before. So it was the sensor
  electronics' state, not a broken sensor: if hammer readings go missing
  key by key again, power-cycle the piano first. The bad recording
  (`vu3yxks6`) is hidden; the owner had deleted its repaired copy.

## Status (2026-12-30: the Paris Concert at −6)

- The owner asked whether Paris had been turned down like Köln ("heavy
  volume that seemed a bit excessive"). It had: −4 since 2026-12-23. The
  log of their 2026-12-27 evening play shows 7 volume presses 3.5 min into
  "October 17, 1988" and 7 more as "The Wind" began, the level now back at
  0: most likely down, then up again (the log does not give the direction).
- **Paris set to −6** (`PUT /albums/Paris Concert/shape`, contrast 100%),
  the owner's choice. The heavy part is "October 17, 1988" at 10–15 and
  23–28 min: at −4 still 3.0 and 2.0 steps over Zenph's middle, about as
  Köln's loudest stretch at −5 (2.7); at −6, 0.8 and 0.0. The whole album
  goes from −1.1 to −3.1, 0.6% of its notes at the 400 floor. "The Wind"
  was already quiet (−8.1 at −4) and drops too; if it is now too faint, a
  lower contrast (loud passages down, quiet ones kept) is the thing to
  try. Köln stays at −5. Not yet heard by the owner.

## Status (2027-01-01: hammer readings lost again, D5, E5 and D6)

- The owner: soft "ghost notes" in their latest recording (`pvnzcnk5`,
  2026-12-31 23:06) did not sound when played back; "the keys move, just
  not all the way to the bottom". That is a silent press: 9 of its 103
  presses are stored so.
- **8 have no hammer reading (velocity 0), on three keys only:** D5 5 of 5,
  E5 2 of 2, D6 1 of 1. C5 read 6 of 6 and C#5 1 of 1; below C5, none of
  88 was lost. Not soft playing as such: in all earlier recordings D5 read
  190 of 190 (softest 484) and E5 250 of 253 (softest 556), and the share
  lost there is about 1% whatever the loudness of the notes around. The
  same fault as 2026-12-23 (other keys then: A#5, G#5, C#6, F#6, A5), so
  the sensor electronics again, not the calibration (the recorder does not
  use it). Dec 24 to 27 read well. The piano's link dropped on Dec 30
  18:37:08 and was back in 7 s (a quick switch off and on, or a glitch).
- The ninth, E3 at 16.97 s, was read: 678, past the 640 limit, so really
  played too softly to sound.
- **Repaired version** `p7xcn9fi` (version 2, a separate copy; the original
  untouched): the eight given the median of the notes
  struck within 250 ms (203 to 284), E3 380, and four at 403 to 435 set to
  390, inside the calibrated range.
- **The readings are back after a switch off and on** (2027-01-01 21:28, 7 s
  off). The owner's test, "Todd test d/e" (`qkyar5kg`, 21:30), D and E in
  six octaves from soft to loud: 42 of 42 presses read, D5 4 of 4, E5 3 of
  3, D6 4 of 4. So the electronics' state again, as on 12-23; no broken
  sensor. Keys other than D and E were not tested.
- How long the piano had been on (the Pi's log): the two spoilt takes came
  after 6 days 23 h and 1 day 4 h; the five takes within 10 minutes of a
  switch-on were all clean, and so were two after 1 day 14 h and 1 day 23 h.
  So it can happen after a day on, not always. **Before recording, if the
  piano has been on for a day or more, switch it off and on.**
- The owner put the repaired version (`p7xcn9fi`) in use at 21:27.
- **The app now warns when a recording loses readings** (the owner: "Yes,
  build it"; docs/RECORDING-EDITOR.md, "Hammer readings lost"):
  `piano.LostReadings`, a second notice as the take is saved
  (`deck.Config.OnRecorded` returns a warning), at the top of the Record
  screen until the next take, and on the piece's page and Key check
  (`lost_readings`). Of 33 takes it flags only the faulty one. Tried in the
  simulator, phone and laptop. **Not installed on the Pi.**
