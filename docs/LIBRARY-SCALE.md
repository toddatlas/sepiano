# A library six times bigger (2026-11-28)

The owner chose to import every transcription graded "high quality"
(about 41,500 pieces, 3,556 hours), which takes the library from 8,316
pieces to about 50,000. The owner also said the Pi already feels slow
with today's library, and asked whether the files could be indexed
efficiently. This page is what was measured, and the design proposed.

## What was measured

On the owner's PC, with a copy of the Pi's data from 2026-11-28 16:47
(8,316 pieces, 39,716 files in one folder, 468 MB), and with that copy
repeated six times (49,896 pieces) to see the size to come. Nothing on
the Pi was touched; only its status was read.

| | 8,316 pieces | 49,896 pieces |
|---|--:|--:|
| Start-up: read every piece's details file (`.json`) | 0.5 s | 2.2 s |
| The whole list (`GET /pieces`), as sent | 9.4 MB | 56 MB |
| … compressed (the Pi sends it uncompressed today) | 1.1 MB | about 7 MB |
| Making that list on the Pi's side | 0.05 s | 0.4 s |
| A search ("chopin") | 0.01 s | 0.08 s |
| The browser drawing the Pieces list | 0.26 s, 7,004 rows, 92,000 page elements | (about 42,000 rows, 550,000 elements) |
| The service's memory | 94 MB | |

These are a fast PC's times. The Pi 4 is roughly five to eight times
slower, reads from a memory card, and a phone is slower than a PC at
drawing a page. So, on the Pi and a phone, roughly:
- **start-up** reads one small file per piece: some seconds today, and
  probably 30 to 60 seconds at 50,000 pieces, while the piano's page
  does not answer;
- **every visit to Pieces or Favorites, and every search,** downloads the
  whole library (9.4 MB today, 56 MB to come) and draws every row;
- **opening any piece** downloads the whole library too, to find its
  other renderings and versions. So do Recordings, the Record screen's
  suggestions, Settings and the piece picker in Tools.

The 40 seconds seen earlier before the PC's copy answered was Windows'
virus scanner reading 40,000 files for the first time (a 50,000-piece
copy took 13 minutes the first time, 2.5 s once scanned). The Pi has no
such scanner; its memory card is its slow part.

**The Pi itself** (read with the owner's OK, 2026-11-28, nothing
changed): a Raspberry Pi 4 Model B with 4 GB of memory (3.4 GB free), a
58 GB card with 46 GB free, the data folder 562 MB. After each install
the service had answered within a second (8,314 pieces, the files
already in memory); a cold start after power-on reads them from the card.
So today's slowness is mostly the screens downloading the whole library.

## Built (2026-11-28, approved by the owner: "Yes, build it")

Everything below, as proposed, and measured on the PC with the same
copies:

| | before | now |
|---|--:|--:|
| Start-up, 8,316 pieces | 0.4 s (warm) to 94 s (cold, Windows) | **0.1 s** (index, 1.5 MB) |
| Start-up, 49,896 pieces | 2.5 s (warm) | index 9.3 MB, read in about 0.1 s |
| Pieces screen: sent to the browser | 9.4 MB | **24 KB** (100 rows, compressed) |
| Pieces screen: page elements | 92,000 | 2,700 |
| Pieces screen, first rows shown (PC) | 0.26 s | 0.03 s |
| A page at 49,896 pieces (PC) | 0.4 s and 56 MB | 0.1 s and 17 KB; later pages from a cache |
| Opening a piece | the whole library | that piece and its related ones |

The list is the same: 7,004 performances, as the browser used to work
them out. Tried in the browser: scrolling fetches more rows, search
without accents ("dvorak"), each filter with its counts, the orders,
Favorites (524), Recordings (16), a piece's other renderings and
versions, Settings' instruments.

## The proposal: an index, and pages instead of the whole library

1. **One index file at start-up.** The service keeps every piece's
   details in one compact file (`library/.index`, compressed), and reads
   that instead of one file per piece: about 0.1 s for 50,000 pieces on
   the PC, about a second on the Pi. The per-piece files stay exactly as
   they are and remain the record; the index is only a fast copy:
   - it is thrown away the moment anything changes, and written again a
     few seconds later, so a power cut can never leave it wrong. With
     no index (or a damaged one) the service reads the per-piece files
     as today, then writes a new index;
   - pieces whose files appear or vanish while the service was off are
     still found (a quick look at the folder's file names);
   - plain Go, no new libraries, nothing extra to install on the Pi.
2. **Lists come a page at a time.** Pieces and Favorites show the first
   100 rows at once and fetch more as you scroll. Searching, the filters,
   the orders (Best first, Favorites first, Newest first, A–Z) and "one
   row per performance, the best rendering shown" are done on the Pi.
   Each row carries only what the row shows (about a quarter of today's
   size). The filter menus come from the Pi with their counts.
3. **Details on demand.** A piece's page asks for that piece, its other
   renderings and its versions, not the whole library. Recordings, the
   Record screen's suggestions, Settings and the piece picker ask for
   just what they show.
4. **Albums and play lists** are searched and paged on the Pi too: the
   import will bring thousands of albums.
5. **Replies are compressed**, about eight times smaller.
6. `api/openapi.yaml` keeps in step. Old requests keep working (the
   `sepianod import` and `tag` commands, an older app page still open on
   a phone).

What the owner should notice: the piano's page answers within a few
seconds of the Pi starting, the Pieces list shows its first rows at once
however big the library grows, searches answer as you type, and a
piece's page opens at once.

## Technical notes

- Index file: gob, gzip (fast). 8,316 pieces: 1.5 MB; 49,896 pieces:
  9.3 MB, written in about 0.2 s and read in about 0.1 s on the PC. The
  per-piece files: 2.2 s once in memory, minutes from a cold disk.
- Invalidation (`library/index.go`): every metadata write removes the
  index first (`unindex`, inside the library lock writers hold for their
  whole change, with a generation counter); a background writer
  (`KeepIndex`, sepianod only) saves a new one once there have been 5 s
  without a change, one write at a time (during an import, after it; a
  "retry later" that became "retry now" kept it writing back to back,
  2026-11-28), and renames it into place only if the generation has not
  moved and no Rescan is running. `Close`
  saves at shutdown. At start-up: the index if its format and
  `metaVersion` match and it lists exactly the pieces Rescan would find
  from the folder's names (`ReadDir`, 0.05 s for 100,000 names);
  otherwise the per-piece files, as before. The command-line tools (and
  the tests) read a valid index and remove it on any change, but never
  write one. A `.json` edited by hand while the service is stopped is
  not noticed until **Rescan** (Status). Tests: `library/index_test.go`
  (a change removes the index at once; files added or removed by hand;
  damaged, short or old index; changes made while it is written).
- Search: each piece keeps its search text folded once (lower case,
  accents removed, as the app's `fold`) and its sort keys (composer,
  title, performer folded; numbers compared by value, as the app's
  collator), not rebuilt for every search (`library/query.go`).
- Lists: one pass over the pieces filters, counts the filter menus'
  values (each among the pieces the other filters leave), groups the
  renderings of a performance (the instrument filtered for, else the
  best for this piano, `better`), and sorts; the last four lists made are
  kept until the library changes, so further pages are a copy.
- Replies are gzip-compressed (`api/gzip.go`) when the browser accepts
  it; the event stream, downloads and partial replies are not.
- `GET /pieces?view=rows&limit=&offset=&q=&composer=&performer=&instrument=&origin=&grade=&collection=&favorite=&recorded=&hidden=&sort=best|az|new&favfirst=&facets=1`
  returns `{rows, total, offset, facets, hidden}`; without `view` it
  answers as today.
- `GET /pieces/{id}?related=1` adds `renderings`, `copies` and
  `made_from`. `GET /library/values?field=composer|album|instrument`
  gives the distinct values for suggestions.
- Albums are cached between library changes.

## Choosing libraries, the best on top (2026-11-28)

The owner's requirement: "We need to be able to easily sort and select
the libraries while continuing to anchor the best stuff at the very top.
The index needs to accommodate this need, and stay fast." Built as the
owner chose:

- **Library buttons.** Pieces and Favorites have a row of buttons, one
  per library (collection) with its count, the best libraries first (by
  the best tier among their pieces, then size). Tap one or several to
  show only those; "All libraries" clears. "Your own SE files" are the
  pieces in no collection (the Zenph renderings and uploads). On a phone
  the row scrolls sideways; on a computer it wraps. The counts follow the
  other filters and the search. `GET /pieces?view=rows&collection=A&collection=B`;
  `(none)` for no collection; `facets.collection[].rank`.
- **Best first** is a switch (on by default, remembered on each device),
  beside "Favorites first", and the order menu is A to Z or Newest
  first: the best stay on top of either, within any choice of libraries
  or search. Favorites come above even those. `best=1`.
- **The tiers, best first** (the owner's order): native SE for this piano
  (its own rendering, `Steinway_SED133291` and its variants, and the
  recordings made on it); other native SE (other Steinway renderings,
  Vienna's Bösendorfer); prize-winning competition performances; SE via
  MIDI (Batik); rolls; other performances (MAESTRO, ASAP, e-Competition);
  transcriptions, better-graded first; sequenced. Each piece's tier is
  worked out once, with its search keys, when the library opens or the
  piece changes (`qualityTier`, `scoreBand`, `rank` in
  `library/query.go`), never per request.
- **Transcriptions by grading.** `Piece.Score` holds the source's own
  grading (PianoCoRe's probability that a transcription is of high
  quality). Best first orders transcriptions in bands of it (0.98 and up,
  0.95, 0.9, 0.8, below; none counts as 0.9), A to Z or newest within
  each. Of the 41,929 graded "high quality", 22,719 are 0.98 or more.
  `sepianod scores` sets it on the imported pieces.

## Faster still at 50,000 pieces (2026-11-28, night)

The owner asked for the browsing to be tested on the Pi once the imports
are in, and made "seamless, fast and useful" if it is not. First, on the
PC with the 50,000-piece copy (`bench.sh`-style timings of every request
the app makes, each twice: making the list, then from the cache):

| | before | after |
|---|--:|--:|
| Pieces, first page, whole library | 0.27 s | 0.03 s |
| a search | 0.04–0.06 s | 0.02–0.04 s |
| one or two libraries, a filter | 0.03–0.08 s | 0.01–0.02 s |
| Albums (rebuilt after a change) | 0.29 s | 0.002 s (warmed) |
| further pages, cached lists | 0.002 s | 0.002 s |

The Pi is about six to eight times slower than this PC.

What changed (`library/query.go`, `library/collections.go`):
- **The best rendering** of a performance was chosen with `better()`,
  which read every piece's `.kb` header text with regular expressions at
  every comparison: half the time of a list, and nine tenths of the
  albums'. The piece's keys now hold what it needs (whether the header
  names it, a marked copy, the instrument in lower case).
- **`listIndex`**: once per change, every piece in A to Z order (sorting
  50,000 titles by their folded, number-aware keys is the slow part), the
  performance each renders, and its value for each filter menu, all
  numbered, the values in order. A list is then one pass over whole
  numbers and a sort of whole numbers; the filter menus' counts are
  arrays; the values come out already in order.
- **Warmed**: the numbering and the albums are worked out again a few
  seconds after the library settles (with the index) and at start, so the
  app's next visit does not wait for them.
- Fit by collection reads the library in one pass without copying it;
  the Backups card's sizes come from one walk of the data folder, kept
  ten minutes (it walked some 250,000 files twice on every visit); the
  suggestion lists (composers, instruments …) come from the numbering.
- Albums and Play lists draw 150 rows at a time as they are scrolled
  (about 4,100 albums after the import), the search still over all.

## On the Pi, with the whole library (2026-11-29)

After the import: 49,551 pieces (48,239 performances), 245,890 files,
2.5 GB; 44 GB still free. Installed f245139. Every request the app makes,
timed from the PC over Wi-Fi (a plain status request takes 0.05 s of
that), first time / again:

| | first | again |
|---|--:|--:|
| Start-up (index 9.1 MB, keys on four cores) | 2.4 s | |
| Pieces, first page (100 rows, filter menus) | 0.07 s (warmed at start) | 0.04 s |
| further pages | 0.03–0.06 s | |
| a search | 0.08–0.10 s | 0.03 s |
| one library, two libraries, a filter | 0.05–0.15 s | 0.04–0.06 s |
| Favorites, Recordings | 0.04–0.06 s | |
| Albums, all 4,099 | 0.09 s | 0.09 s |
| a piece's page, its workload, an album | 0.03–0.06 s | |
| suggestions, Fit by collection, loudness | 0.04–0.09 s | |
| Backups card | 0.03 s (measured at start) | |

In the app itself (a browser on the PC against the Pi): Pieces shows its
first rows in 0.06 s, a search answers 0.1 s after typing stops, a
library button 0.09 s, each further page of 100 under 0.3 s while
scrolling; Albums opens in 0.08 s (150 of 4,099 drawn, the rest as it
scrolls) and searches in 0.06 s; Favorites 0.04 s; a piece's page 0.05 s.
The pages hold some 5,000 elements, not 550,000. Seamless.

Still slow, and kept only for old app pages and `sepianod tag`: the whole
list in one reply (`GET /pieces` without `view`), 3.3 s and 6.5 MB.

The service idled at about a third of one core: the serial port read a
byte or two at a time. Fixed 2026-11-29 (docs/SE-SERIAL-PROTOCOL.md):
6–7% of a core with the piano idle.

## Adding pieces and recordings later (the owner asked, 2026-11-29)

Nothing needs doing by hand, and no new feature is needed: the index
keeps itself up to date.

- **A recording made at the piano, an upload, an import, an edited copy,
  a change of title or star, hiding a piece:** each goes through the
  library, which drops the index file at once and counts a new
  generation. Every list is worked out from the pieces in memory, so a
  new recording shows in Recordings, search and its album straight
  away. The library's numbering (A to Z order, performances, filter
  values) and the albums are made again by the service itself once
  changes stop for a moment (a list asked for before that waits for it,
  a little longer than usual), and the index file is written again 5
  seconds after the last change.
- **A big import** (thousands of pieces): the same, in bursts. The apps
  are told about changes at most every 3 seconds, and the index is
  written once the import ends. Browsing stays usable during it; the
  piano link is never starved (the import pauses while the piano plays).
- **The only case that needs a button:** a piece's `.json` edited by
  hand on the Pi while the service is stopped. Status → **Rescan** reads
  every file again and makes a new index. Nothing in the app does that.
- **If the index file is damaged or missing** (a power cut while it was
  written), the service reads the pieces' own files at start (about 2 s
  on the Pi from a warm disk, a minute or two from cold) and writes a new
  index. Nothing is lost: each piece's `.json` is the record; the index
  is only a fast copy.
- **How big can it get?** At 50,000 pieces every request takes
  0.03–0.15 s. The work grows with the number of pieces, in whole-number
  passes; twice the library would be about twice those times, still well
  under half a second.
