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
  (`KeepIndex`, sepianod only) saves a new one 5 s after the last change
  (at least every 3 minutes during an import), and renames it into place
  only if the generation has not moved and no Rescan is running. `Close`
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
