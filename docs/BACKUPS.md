# Backups

Everything the piano service keeps lives on the Pi's memory card. That
includes the only copies of the recordings made on this piano. Memory
cards fail, so keep backups on a computer and, best, in the cloud.

## Two parts (2026-11-28)

The owner asked (2026-11-28) to keep the backup of their own data apart
from the library's content and the code, and to add only what is new to
the content's. With the library growing from 8,316 pieces to about 50,000
(a whole backup of 2 to 3 GB), backups are now in two parts:

| Part | What | How |
|------|------|-----|
| **Your data** | what only this Pi has: the recordings made on the piano and the copies made from any piece (edited, corrected), play lists, favorites, the play history, settings, voicing, corrections, fits and loudness maps, the piano's settings backups (EEPROM), the installed programs | one small `.zip` each time, whole (2.2 MB on 2026-11-28) |
| **The library** | every other piece: its `.kb`, `.lp`, `.sp`, details (`.json`) and original `.mid` | `.zip` files holding only the pieces that are new or changed since the files the PC already has |
| The code | `sepianod` itself | on GitHub (`toddatlas/sepiano`); nothing to back up |

A piece whose details change (a star, a title, hidden) counts as changed:
all its files go again, so every library file holds whole pieces and
restores on its own.

A **full backup** ("everything", one file) still exists, as before.

## What a backup file holds

A `.zip` with a `sepiano/` folder:

| In the backup | What it is |
|---------------|------------|
| `library/` | pieces: `.kb`, `.lp`, `.sp`, details (`.json`), and the original `.mid` of a converted MIDI file. Your data: only the recordings and copies; a library part: only the library's new or changed pieces; a full backup: all |
| `playlists.json`, `favorites.json`, `history.json` | play lists, starred albums and play lists (a starred piece keeps its star in its own `.json`), the play history |
| `settings.json`, `voicing.json`, `corrections.json`, `fits.json`, `loudness.json`, `shapes.json` | preferences, software voicing, recording corrections, fits by collection, loudness maps, albums' contrast and loudness |
| `eeprom/` | the piano's settings backups (its calibration) |
| `programs/` | the installed suite programs: the owner's own copies |
| `staging/` | a recording not yet saved, if any |
| `library-state.txt` | a library part only: what the PC's library files hold once it has this one |
| `manifest.json` | every file with its size and SHA-256 checksum, when the backup was made, and its part (`data`, `library`; none for a full backup) |

Left out: `play/` (joined albums, made again when played), scratch folders
(`work/`), and hidden or temporary files (the library's index, the
checksum cache).

The programs and the recordings are copyrighted, and the content
libraries are for personal use only. A backup is for the owner's own
safekeeping. Never put one anywhere public, the repository included.

## Backing up by hand

Status → **Backups**:
- **Back up your data**: the small file. The browser saves it. To choose
  where it goes, set the browser to ask where to save downloads (Chrome
  and Edge: Settings → Downloads → "Ask where to save each file"). Pick a
  folder inside **Google Drive** (on the owner's PC, `G:\My Drive\Piano
  backups`). Google Drive then copies it to the cloud.
- **Everything, library too**: one file with all of it. With a big
  library it is gigabytes and takes a while.

The card shows when your data was last backed up and how, and warns when
it has not been, or when the last time is a week ago or more. It also
says when the library was last backed up.

## Automatic backups from the PC, every 3 days

**Set up on the owner's PC on 2026-11-26:** every 3 days at 3 a.m., into
`G:\My Drive\Piano backups` (Google Drive), keeping the newest 3. The
owner chose this (2026-11-26): the library changes slowly, so a backup
every 3 days and three copies are enough.

`deploy/windows/piano-backup.ps1` (since 2026-11-28) does both parts:
1. **Your data:** `sepiano-data-YYYYMMDD-HHMM.zip` into the folder; the
   newest 3 (`-Keep`) are kept.
2. **The library:** into the `Library` folder beside them,
   `sepiano-library-YYYYMMDD-HHMMSS.zip` files with the pieces that are
   new or changed, about 400 MB each at most (`-MaxMB`), until nothing
   is new. **None is ever removed: every one is needed** to restore the
   whole library. `Library\library-state.txt` lists what they hold; the
   PC sends it to the Pi, which answers with only what is missing. If it
   is lost, the next run starts the library again from the beginning
   (the files already there stay good).

`-Full` also saves everything in one file, as before
(`sepiano-backup-*.zip`, the newest 3 kept).

Each step checks its download is complete (it has its manifest),
downloads to the PC's own temporary folder first and then moves the file
into Google Drive, and notes the run in `backup-log.txt` in the folder.

Tried against a copy of the Pi's data (8,316 pieces, 2026-11-28): your
data 2.2 MB in 1 s; the library in two files, 305 MB and 48 MB (7,165 and
1,135 pieces); the next run "library: nothing new" in 3 s. The first
library run reads every file once to work out its checksum (15 minutes
on the PC, with Windows' virus scanner; a few minutes expected on the
Pi); the Pi keeps those in `.backup-sums`, so later runs read only new
files.

`deploy/windows/Install-PianoBackupTask.ps1` makes Windows run it every
3 days. In PowerShell, from the repository's `deploy\windows` folder:

```powershell
.\Install-PianoBackupTask.ps1 -Folder "G:\My Drive\Piano backups" -At 3am
```

`-EveryDays` (3) and `-Keep` (3) change the interval and how many data
backups are kept. It copies `piano-backup.ps1` to `%USERPROFILE%\sepiano`
each time: run it again after the script changes.

- The task is called **"Piano backup"**, and it runs as the signed-in
  user.
- Its script is kept in `%USERPROFILE%\sepiano` (for example
  `C:\Users\todd\sepiano`), not under AppData. A packaged app such as the
  Claude desktop app writes AppData into a private copy that Task
  Scheduler cannot see, and that stopped the first try (2026-11-26).
- It runs on battery too: Windows would otherwise hold it until a laptop
  is plugged in.
- If the PC is off or asleep at 3 a.m., it runs as soon as it can.
- To try it now: `Start-ScheduledTask -TaskName "Piano backup"`, then
  look in the folder and its `backup-log.txt`.
- To stop the automatic backup: `Unregister-ScheduledTask -TaskName "Piano
  backup"`.
- The Pi records each backup the PC takes, so Status → Backups shows "by
  the PC's automatic backup".

The script uses `http://raspberrypi.local`. If the PC cannot find the Pi
by that name, add `-Pi http://192.168.6.164` (the Pi's address on the home
network today; it can change).

History: until 2026-11-28 the script saved one full backup each time:
24.6 MB on 2026-11-26, 251.5 MB with the content libraries (7,031 pieces,
47 s). The first 130 MB backup took 11 minutes written straight into
Google Drive with Windows PowerShell's slow progress display on, hence
the temporary folder.

## Restoring

Status → Backups → **Restore from backups…**, then choose one or more
`.zip` files: your data and all the library files, from the `Library`
folder too. They are restored **newest first** (by the date in their
names), so a piece's newest details are the ones put back. Any older
full backup restores the same way.

Restoring **adds** what the backups have and this Pi lacks. **Nothing on
the Pi is changed or removed:**
- pieces: those not here are put back with their details. A piece already
  here (the same performance) is left as it is. If another piece has
  taken a restored piece's id, it gets a new one;
- play lists not here are added, and starred albums and play lists are
  starred here too (nothing is un-starred);
- the piano's settings backups not here are added. Restoring one *to the
  piano* is a separate step (Piano → Tools → Restore a backup);
- programs not installed are installed, after the usual identity check;
- `settings.json`, `voicing.json`, `corrections.json`, `fits.json` and
  `shapes.json` (the albums' contrast and loudness) are put back only if
  this Pi has none (a fresh Pi). `loudness.json` is not restored: the Pi
  measures its collections again;
- a recording in `staging/` is not restored.

A piece deleted from the Pi after a library file was made comes back if
that file is restored: deleting is rare (the owner prefers hiding).

Every file is checked against the manifest before it is used. A report
says what was added, what was already there, and any problem. A restore
takes files up to 8 GB.

**Rebuilding the Pi from nothing:**
1. Install a fresh system and `sepianod` (`deploy/deploy.sh`).
2. Open the app.
3. Restore your newest data backup and every file in `Library`.

The library, play lists, settings, voicing, corrections, the piano's
settings backups and the programs all come back.

## For later

- From the Pi straight to Google Drive (`rclone`, after a one-time
  sign-in), so backups happen even when the PC is off.

## API

- `GET /api/v1/backup?part=data`: your data. Without `part` (or
  `part=all`): everything. `&by=pc` marks it as taken by the PC script.
- `POST /api/v1/backup/library`: the body is the last
  `library-state.txt` (empty the first time); the reply is the next
  library part, or 204 when nothing is new. `max_mb` sets its size;
  `X-Sepiano-Remaining` says how many pieces wait for another.
- `GET /api/v1/backup/status`: when your data and the library were last
  backed up, by what, and the size of a data and a full backup now.
- `POST /api/v1/backup/restore`: a zip of any part, as the body or a
  multipart `file`. Returns the report.

Code: `backup/` (writing and checking the zip; `library.go` the library
parts and checksum cache), `api/backup.go` (download, library parts,
status, restore), `library/restore.go` (pieces and play lists),
`deploy/windows/piano-backup.ps1`.
