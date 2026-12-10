// The Listen tab (docs/LISTEN.md): recordings of the piano, checked against
// the file it played. Each note: heard or not, when it struck, how loud,
// when it stopped; then key by key, piece by piece, and pairs of pieces
// (a Zenph original and its transcription) compared note by note.

let U = null; // what app.js lends: h, api, icon, …

const STATUS_WORDS = {
  queued: 'Waiting to be analysed (while the piano is idle)…',
  analysing: 'Analysing…',
  failed: 'Could not be analysed',
};

function pct(x) { return `${Math.round((x || 0) * 100)}%`; }
function num(x, d = 2) { return Number.isFinite(x) ? x.toFixed(d) : '—'; }
function signed(x, d = 0, unit = '') {
  if (!Number.isFinite(x)) return '—';
  const r = Number(x.toFixed(d)); // the sign of what is shown: no "−0.0"
  return `${r > 0 ? '+' : r < 0 ? '−' : '±'}${Math.abs(r).toFixed(d)}${unit}`;
}
function whatHref(w) {
  if (!w) return null;
  if (w.kind === 'piece') return U.pieceHref(w.id);
  if (w.kind === 'album') return U.albumHref(w.id);
  if (w.kind === 'playlist') return U.playlistHref(w.id);
  return null;
}
function whatWord(w) { return w && w.kind === 'album' ? 'Album' : w && w.kind === 'playlist' ? 'Play list' : 'Piece'; }
function recName(r) { return r.label || r.file; }

function summaryText(r) {
  if (r.status !== 'done') return STATUS_WORDS[r.status] || r.status;
  if (r.calibration) return `Calibration test · ${r.flagged ? `${r.flagged} key${r.flagged === 1 ? '' : 's'} out of line` : 'no key out of line'} · ${pct(r.heard)} of the notes heard`;
  const parts = [`${pct(r.heard)} of the notes heard`, `loudness ${num(r.loudness)}`];
  if (r.tracks > 1) parts.push(`${r.found} of ${r.tracks} pieces found`);
  if (r.pairs) parts.push(`${r.pairs} pair${r.pairs === 1 ? '' : 's'}`);
  return parts.join(' · ');
}

// ===================================================================== Listen

export function listenScreen(root, params, ui) {
  U = ui;
  const { h, fill, api, toast, icon } = U;
  let alive = true;
  let timer = 0;
  const list = h('div', null, h('p', { class: 'muted center' }, 'Loading…'));
  let cal = null; // GET /listen/calibration
  const calBox = h('div');
  const add = addCard();
  root.append(
    h('h1', { class: 'screen-title' }, 'Listen'),
    h('p', { class: 'muted small' }, 'Recordings of the piano, checked against the file it played: each note heard or not, when it struck, how loud, when it stopped; then key by key. Record on an iPhone (Voice Memos, Audio Quality: Lossless) from a fixed place, with the level “As recorded”; then add the recording here.'),
    calBox,
    add.el,
    h('h2', { class: 'list-head' }, 'Recordings'),
    list);
  load();
  loadCal();

  async function loadCal() {
    try {
      cal = await api('GET', '/listen/calibration');
      if (!alive) return;
      U.fill(calBox, calCard());
      add.offerTest(cal && cal.piece);
    } catch (err) {
      if (alive) U.fill(calBox, null);
    }
  }

  // The calibration test: what it is, how to record it, the tests so far.
  function calCard() {
    const mins = cal && cal.seconds ? Math.round(cal.seconds / 60 * 2) / 2 : 6.5;
    const st = U.app.status;
    const level = st && Number.isInteger(st.target_level) ? st.target_level : 0;
    const play = h('button', { class: 'btn btn-primary', type: 'button' }, icon('play'), 'Play the test');
    play.addEventListener('click', async () => {
      play.disabled = true;
      try {
        const r = await api('POST', '/listen/calibration');
        cal = { ...(cal || {}), piece: r.piece, seconds: r.seconds };
        add.offerTest(r.piece);
        await U.playPiece(r.piece.id, play);
      } catch (err) {
        toast(err.message, 'error');
      } finally {
        play.disabled = false;
      }
    });
    const addIt = h('button', { class: 'btn', type: 'button', onclick: () => add.chooseTest() }, icon('upload'), 'Add its recording');
    const tests = (cal && cal.tests) || [];
    return h('section', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { class: 'card-title' }, 'Calibration test')),
      h('p', { class: 'muted small' }, `Every key alone at five loudnesses, from fortissimo to pianissimo, each held and let go; then chords held by the damper pedal and let go by its lift. About ${mins} minutes. Key by key it shows how loud each key sounds, when its hammer is heard and when its damper stops it; recorded the same way every month or so, what changed since the last time.`),
      h('ol', { class: 'cal-steps small' },
        h('li', null, 'The level at “As recorded”', level !== 0 ? h('strong', { class: 'warn-text' }, ` (it is now ${level}: set it on Now Playing first)`) : ' (it is).'),
        h('li', null, 'The iPhone in the same place as every test (Voice Memos, Lossless); a quiet room. Start recording.'),
        h('li', null, 'Play the test, and let it finish.'),
        h('li', null, 'Stop recording a few seconds after the end, then add the recording here.')),
      h('div', { class: 'btn-row' }, play, addIt),
      tests.length > 0 && h('div', null,
        h('h3', { class: 'small' }, 'Tests so far'),
        h('ul', { class: 'flag-list small' }, tests.map((t) => h('li', null,
          h('a', { href: '#/listen/' + encodeURIComponent(t.id) }, U.fmtDateTime(t.added)), ' · ',
          t.status === 'done' ? (t.flagged ? `${t.flagged} key${t.flagged === 1 ? '' : 's'} out of line` : 'no key out of line') : (STATUS_WORDS[t.status] || t.status))))));
  }

  async function load() {
    clearTimeout(timer);
    try {
      const r = await api('GET', '/listen');
      if (!alive) return;
      const recs = (r && r.recordings) || [];
      fill(list, recs.length
        ? h('ul', { class: 'list', role: 'list' }, recs.map((x) => h('li', { class: 'row' },
          h('a', { class: 'row-main', href: '#/listen/' + encodeURIComponent(x.id) },
            h('span', { class: 'row-title' }, recName(x)),
            h('span', { class: 'row-sub' }, `${whatWord(x.what)}: ${x.what.title}${x.what.start ? `, from track ${x.what.start + 1}` : ''} · ${U.fmtDateTime(x.added)}`),
            h('span', { class: 'row-file' + (x.status === 'failed' ? ' warn-text' : '') }, summaryText(x) + (x.error ? `: ${x.error}` : ''))))))
        : h('div', { class: 'empty small' }, h('p', { class: 'empty-text' }, 'No recordings yet.')));
      if (recs.some((x) => x.status === 'queued' || x.status === 'analysing')) timer = setTimeout(load, 5000);
    } catch (err) {
      if (alive) fill(list, U.loadFailed('the recordings', err, load));
    }
  }

  function addCard() {
    const what = h('select', { class: 'input', 'aria-label': 'What was playing' }, h('option', { value: '' }, 'Loading…'));
    const startRow = h('div', { class: 'field', hidden: true }, h('label', null, 'Starting from track'),
      h('input', { class: 'input', type: 'number', min: '1', value: '1', inputmode: 'numeric' }));
    const start = startRow.querySelector('input');
    const file = h('input', { class: 'input', type: 'file', accept: 'audio/*,video/*,.m4a,.wav,.flac,.mp3,.mov,.mp4,.caf,.aiff' });
    const label = h('input', { class: 'input', type: 'text', maxlength: '200', placeholder: 'Where and how: “iPhone on the stand, 2 m, lid open”' });
    const bar = h('div', { class: 'progress', hidden: true }, h('div', { class: 'progress-fill' }));
    const go = h('button', { class: 'btn btn-primary', type: 'button' }, icon('upload'), 'Add the recording');
    what.addEventListener('change', () => {
      const w = what.value ? JSON.parse(what.value) : null;
      startRow.hidden = !w || w.kind === 'piece';
    });
    go.addEventListener('click', async () => {
      const w = what.value ? JSON.parse(what.value) : null;
      if (!w) { toast('Choose what was playing.', 'warn'); return; }
      const f = file.files && file.files[0];
      if (!f) { toast('Choose the recording’s file.', 'warn'); return; }
      go.disabled = true;
      bar.hidden = false;
      try {
        const st = w.kind === 'piece' ? 0 : Math.max(0, (parseInt(start.value, 10) || 1) - 1);
        const r = await upload(w, st, label.value.trim(), f, (x) => { bar.firstChild.style.transform = `scaleX(${x})`; });
        toast('Added: it is analysed once the piano is idle, in a minute or two.');
        file.value = '';
        label.value = '';
        if (r && r.recording) location.hash = '#/listen/' + encodeURIComponent(r.recording.id);
        else load();
      } catch (err) {
        toast(err.message, 'error');
      } finally {
        go.disabled = false;
        bar.hidden = true;
      }
    });
    fillWhat(what);
    const el = h('section', { class: 'card', id: 'listen-add' },
      h('div', { class: 'card-head' }, h('h2', { class: 'card-title' }, 'Add a recording')),
      h('div', { class: 'field' }, h('label', null, 'What was playing'), what),
      startRow,
      h('div', { class: 'field' }, h('label', null, 'The recording'), file),
      h('div', { class: 'field' }, h('label', null, 'Note (optional)'), label),
      bar,
      h('div', { class: 'btn-row' }, go));
    let test = null; // the calibration test's option
    return {
      el,
      // offerTest puts the calibration test first among what was playing.
      offerTest(piece) {
        if (!piece) return;
        const value = JSON.stringify({ kind: 'piece', id: piece.id });
        if (test && test.value === value) return;
        if (test) test.parentNode.remove();
        test = h('option', { value }, 'Calibration test');
        const first = what.querySelector('option');
        what.insertBefore(h('optgroup', { label: 'Calibration' }, test), first ? first.nextSibling : null);
      },
      // chooseTest chooses it and goes to the file.
      chooseTest() {
        if (!test) { toast('Play the test first.', 'warn'); return; }
        what.value = test.value;
        what.dispatchEvent(new Event('change'));
        el.scrollIntoView({ behavior: 'smooth', block: 'start' });
        file.focus();
      },
    };
  }

  // What was playing: starred play lists first, then what played lately.
  async function fillWhat(sel) {
    const opts = [];
    const seen = new Set();
    const add = (group, kind, id, title, sub) => {
      const key = kind + ':' + id;
      if (seen.has(key)) return;
      seen.add(key);
      opts.push({ group, value: JSON.stringify({ kind, id }), text: title + (sub ? ` · ${sub}` : '') });
    };
    try {
      const [fav, pls, hist] = await Promise.all([api('GET', '/favorites'), api('GET', '/playlists').catch(() => null), api('GET', '/history').catch(() => null)]);
      const names = new Map((((pls && (pls.playlists || pls)) || [])).map((p) => [p.id, p.name]));
      for (const id of (fav && fav.playlists) || []) add('Starred play lists', 'playlist', id, names.get(id) || id);
      for (const en of (hist && hist.entries) || []) {
        const when = new Date(en.at).toLocaleString(undefined, { weekday: 'short', hour: 'numeric', minute: '2-digit' });
        if (en.from_kind === 'album') add('Played lately', 'album', en.from_id, `Album: ${en.from_title || en.from_id}`, when);
        else if (en.from_kind === 'playlist') add('Played lately', 'playlist', en.from_id, `Play list: ${en.from_title || en.from_id}`, when);
        else add('Played lately', 'piece', en.piece, en.title || en.piece, when);
        if (opts.length > 60) break;
      }
      for (const name of (fav && fav.albums) || []) add('Starred albums', 'album', name, name);
    } catch (err) {
      toast(err.message, 'error');
    }
    if (!alive) return;
    const groups = new Map();
    for (const o of opts) {
      if (!groups.has(o.group)) groups.set(o.group, []);
      groups.get(o.group).push(o);
    }
    const keep = sel.querySelector('optgroup[label="Calibration"]');
    U.fill(sel, h('option', { value: '' }, opts.length ? 'Choose…' : 'Nothing played yet'), keep,
      [...groups].map(([g, os]) => h('optgroup', { label: g }, os.map((o) => h('option', { value: o.value }, o.text)))));
  }

  return { unmount() { alive = false; clearTimeout(timer); }, onListen() { load(); loadCal(); } };
}

// The upload, with progress; the fields go before the file.
function upload(w, start, label, file, onProgress) {
  return new Promise((resolve, reject) => {
    const form = new FormData();
    form.append('label', label);
    form.append('kind', w.kind);
    form.append('id', w.id);
    form.append('start', String(start));
    form.append('file', file, file.name);
    const xhr = new XMLHttpRequest();
    xhr.open('POST', U.API + '/listen');
    xhr.setRequestHeader('Accept', 'application/json');
    xhr.upload.onprogress = (e) => { if (e.lengthComputable && e.total) onProgress(e.loaded / e.total); };
    xhr.onload = () => {
      let data = null;
      try { data = JSON.parse(xhr.responseText); } catch { /* not JSON */ }
      if (xhr.status >= 200 && xhr.status < 300) resolve(data || {});
      else reject(new Error((data && data.error) || `Upload failed (${xhr.status}).`));
    };
    xhr.onerror = () => reject(new Error('Cannot reach the piano service.'));
    xhr.send(form);
  });
}

// ============================================================= A recording

const METRICS = [
  ['level', 'Loudness', (k) => (k.heard >= 8 ? k.level_off : null), 6, (v) => signed(v, 1, ' dB'), 'Each key’s notes against its neighbours’, at the loudness asked for: red sounds louder, blue softer.'],
  ['strike', 'Strike', (k) => (k.heard >= 8 ? k.strike_off : null), 30, (v) => signed(v, 0, ' ms'), 'When the hammer was heard, against the neighbours: red later, blue earlier.'],
  ['release', 'Release', (k) => (k.releases >= 3 ? k.release_off : null), 80, (v) => signed(v, 0, ' ms'), 'From the file’s release to the sound stopping, against the neighbours: red later. Only notes let go with the pedal up, on keys with dampers.'],
  ['heard', 'Heard', (k) => (k.notes ? k.heard / k.notes - 1 : null), 0.5, (v) => pct(v + 1), 'The share of each key’s notes heard: blue fewer. In dense, pedalled music a soft note adds little sound, so a key matters only against its neighbours.'],
];

export function listenResultScreen(root, params, ui) {
  U = ui;
  const { h, fill, api, toast, icon } = U;
  const id = decodeURIComponent(params[0]);
  let alive = true;
  let timer = 0;
  let metric = 'level';
  let data = null;
  const body = h('div', null, h('p', { class: 'muted center' }, 'Loading…'));
  root.append(body);
  load();

  async function load() {
    clearTimeout(timer);
    try {
      data = await api('GET', '/listen/' + encodeURIComponent(id));
      if (!alive) return;
      render();
      const st = data.recording.status;
      if (st === 'queued' || st === 'analysing') timer = setTimeout(load, 4000);
    } catch (err) {
      if (alive) fill(body, U.loadFailed('the recording', err, load));
    }
  }

  function render() {
    const rec = data.recording;
    const res = data.result;
    document.title = `${recName(rec)} · Piano`;
    const href = whatHref(rec.what);
    const head = [
      h('h1', { class: 'screen-title' }, recName(rec)),
      h('p', { class: 'muted small' }, `${whatWord(rec.what)}: `, href ? h('a', { href }, rec.what.title) : rec.what.title,
        rec.what.start ? `, from track ${rec.what.start + 1}` : '', ` · ${rec.file} · added ${U.fmtDateTime(rec.added)}`),
      h('audio', { class: 'listen-audio', controls: true, preload: 'none', src: U.API + '/listen/' + encodeURIComponent(rec.id) + '/audio' }),
    ];
    const actions = h('div', { class: 'btn-row' },
      h('button', { class: 'btn btn-small', type: 'button', onclick: reanalyse }, icon('refresh'), 'Analyse again'),
      h('button', { class: 'btn btn-small', type: 'button', onclick: remove }, icon('trash'), 'Delete'));
    if (rec.status !== 'done' || !res) {
      fill(body, head, h('p', { class: 'message' + (rec.status === 'failed' ? ' message-error' : '') },
        (STATUS_WORDS[rec.status] || rec.status) + (rec.error ? `: ${rec.error}` : '')), actions);
      return;
    }
    const found = res.tracks.filter((t) => t.found).length;
    fill(body, head,
      res.calibration ? calibrationCard(res.calibration) : null,
      h('section', { class: 'card' },
        h('div', { class: 'card-head' }, h('h2', { class: 'card-title' }, 'In short')),
        h('p', null, `${pct(res.heard)} of the ${res.notes.length.toLocaleString()} notes heard. Loudness follows the file${res.tracks.length > 1 ? 's' : ''} at ${num(res.loudness)} (1 is perfect, note by note within each key)${res.tracks.length > 1 ? `; ${found} of ${res.tracks.length} pieces found` : ''}.`),
        res.tracks.some((t) => !t.found) && h('p', { class: 'small warn-text' }, 'Not found in the recording: ' + res.tracks.map((t, i) => (t.found ? null : `${i + 1}. ${t.title}`)).filter(Boolean).join('; ') + '. Is it the right recording, from its start?')),
      res.pairs && res.pairs.length ? pairsCard(rec, res) : null,
      tracksCard(rec, res),
      keysCard(res),
      chartCard(res),
      actions);
  }

  function pairsCard(rec, res) {
    return h('section', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { class: 'card-title' }, 'Pairs: the same piece twice')),
      h('p', { class: 'muted small' }, 'Tracks found to be the same performance (a Zenph original and its transcription), compared note by note as heard: how alike their loudness sounded (1 is the same), the level between them, each one’s range from its softest to its loudest notes. Open a pair for the rest: notes missing, timing, loudness by register, chords, tone, the sound over time.'),
      acrossPairs(res),
      h('ul', { class: 'list', role: 'list' }, res.pairs.map((p) => {
        const c = p.compare;
        const missing = p.depth ? p.depth.missing : c.notes_a - c.matched;
        return h('li', { class: 'row pair-row' },
          h('details', { class: 'pair-details' },
            h('summary', null,
              h('span', { class: 'row-title' }, `${p.a + 1}. ${res.tracks[p.a].title}  ↔  ${p.b + 1}. ${res.tracks[p.b].title}`),
              h('span', { class: 'row-sub' }, `heard alike ${num(c.level)} · level ${signed(c.level_diff_db, 1, ' dB')} · range ${num(c.range_a_db, 1)} / ${num(c.range_b_db, 1)} dB · ${c.matched.toLocaleString()} of ${c.notes_a.toLocaleString()} notes matched${missing ? ` (${pct(missing / Math.max(1, c.notes_a))} missing)` : ''}`)),
            p.depth ? depthList(p.depth, c) : h('p', { class: 'muted small' }, 'Analyse again for the rest.'),
            h('a', { class: 'small', href: compareHref(rec.id, p.a, rec.id, p.b) }, 'Key by key between them')));
      })));
  }

  // acrossPairs: the pairs' figures together (medians), in a few lines.
  function acrossPairs(res) {
    const ds = res.pairs.map((p) => p.depth).filter(Boolean);
    if (ds.length < 2) return null;
    const med = (xs) => { const v = xs.filter(Number.isFinite).sort((a, b) => a - b); return v.length ? v[Math.floor(v.length / 2)] : NaN; };
    const missing = ds.reduce((a, d) => a + d.missing, 0);
    const reps = ds.reduce((a, d) => a + d.missing * d.missing_repeats, 0);
    const notes = res.pairs.reduce((a, p) => a + p.compare.notes_a, 0);
    const reg = (name) => med(ds.map((d) => { const r = (d.registers || []).find((x) => x.name === name); return r ? r.level_db : NaN; }));
    const lines = [
      `Notes: ${missing.toLocaleString()} of the originals’ ${notes.toLocaleString()} missing (${pct(missing / Math.max(1, notes))})${missing ? `, ${pct(reps / missing)} of them a key struck again within 0.2 s` : ''}.`,
      `Loudness by register, the transcriptions against the originals: ${['Below C4', 'C4 to B4', 'C5 to B5', 'C6 up'].map((n) => `${n} ${signed(reg(n), 1, ' dB')}`).join(' · ')}.`,
      `Tone: ${signed(med(ds.map((d) => d.tone_db)), 1, ' dB')} (more is brighter)${ds.some((d) => d.tone_soft_n) ? `; under the transcriptions’ soft pedal ${signed(med(ds.filter((d) => d.tone_soft_n).map((d) => d.tone_soft_db)), 1, ' dB')}` : ''}.`,
      `The sound over time alike ${num(med(ds.map((d) => d.sound)))}; onsets within ${Math.round(med(ds.map((d) => d.onset_ms)))} ms for half the notes.`,
    ];
    return h('div', { class: 'across-pairs small' }, h('strong', null, `Across the ${ds.length} pairs`), h('ul', null, lines.map((l) => h('li', null, l))));
  }

  function tracksCard(rec, res) {
    const rows = res.tracks.map((t, i) => {
      const other = h('select', { class: 'input input-small', 'aria-label': `Compare ${t.title} with` },
        h('option', { value: '' }, 'Compare with…'),
        res.tracks.map((u, j) => (j === i ? null : h('option', { value: String(j) }, `${j + 1}. ${u.title}`))));
      other.addEventListener('change', () => { if (other.value !== '') location.hash = compareHref(rec.id, i, rec.id, +other.value); });
      return h('tr', null,
        h('td', null, `${i + 1}`),
        h('td', null, h('a', { href: U.pieceHref(t.piece_id) }, t.title || 'Untitled'),
          h('div', { class: 'muted small' }, t.found ? `at ${U.fmtTime(t.audio_start_s * 1000)} in the recording` : 'not found')),
        h('td', { class: 'num' }, t.found ? pct(t.heard / Math.max(1, t.notes)) : '—'),
        h('td', { class: 'num' }, t.found ? num(t.loudness) : '—'),
        h('td', { class: 'num' }, t.found ? signed(t.strike_ms, 0, ' ms') : '—'),
        h('td', { class: 'num' }, t.releases ? `${Math.round(t.release_ms)} ms (${t.releases})` : '—'),
        h('td', { class: 'num' }, t.landings ? `${Math.round(t.landing_ms)} ms (${t.landings})` : '—'),
        h('td', null, res.tracks.length > 1 && t.found ? other : null));
    });
    return h('section', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { class: 'card-title' }, res.tracks.length > 1 ? 'Piece by piece' : 'The piece')),
      h('div', { class: 'table-wrap' }, h('table', { class: 'listen-table' },
        h('thead', null, h('tr', null, ['#', 'Piece', 'Heard', 'Loudness', 'Strike', 'Release', 'Pedal lands', ''].map((x) => h('th', null, x)))),
        h('tbody', null, rows))),
      h('p', { class: 'muted small' }, 'Loudness: how the notes’ levels follow the loudness the file asks for (within each key). Strike: the median against the whole recording’s. Release: from the file’s release to the sound dropping 12 dB (notes let go with the pedal up). Pedal lands: from the damper pedal’s lift in the file to the ringing dropping 10 dB.'));
  }

  function keysCard(res) {
    const strip = h('div', { class: 'keystrip-wrap' });
    const legend = h('p', { class: 'muted small' });
    const flagged = h('div');
    const tabs = h('div', { class: 'segmented listen-metrics', role: 'group', 'aria-label': 'What the keys show' }, METRICS.map(([m, label]) => {
      const b = h('button', { type: 'button', 'aria-pressed': String(m === metric) }, label);
      b.addEventListener('click', () => { metric = m; render(); });
      return b;
    }));
    const [, , get, scale, fmt, words] = METRICS.find((x) => x[0] === metric);
    U.fill(strip, keyStrip(res.keys.map((k) => ({ key: k.key, v: get(k), title: `${U.noteName(k.key)}: ${keyWords(k)}`, flag: (k.flags || []).length > 0 })), scale, fmt));
    U.setText(legend, words);
    const bad = res.keys.filter((k) => (k.flags || []).length);
    U.fill(flagged, bad.length
      ? h('ul', { class: 'flag-list small' }, bad.map((k) => h('li', null, h('strong', null, U.noteName(k.key)), ': ', flagWords(k))))
      : h('p', { class: 'muted small' }, 'No key stands out from its neighbours.'));
    return h('section', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { class: 'card-title' }, 'Key by key')),
      tabs, strip, legend,
      h('h3', { class: 'small' }, 'Keys out of line with their neighbours'), flagged);
  }

  // A calibration test's figures (listen/calibration.go).
  function calibrationCard(c) {
    const strip = h('div', { class: 'keystrip-wrap' });
    const legend = h('p', { class: 'muted small' });
    const changes = new Map((c.changes || []).map((x) => [x.key, x]));
    const metrics = [
      ['even', 'Loudness', (k) => (k.heard.some(Boolean) ? k.even_db : null), 6, (v) => signed(v, 1, ' dB'), 'Each key against its neighbours (four either side), at all five loudnesses: red sounds louder, blue softer.'],
      ['strike', 'Strike', (k) => (k.strike_ms > -999 ? k.strike_off : null), 30, (v) => signed(v, 0, ' ms'), 'When the hammer is heard, against the neighbours: red later, blue earlier.'],
      ['release', 'Release', (k) => (k.release_ms > -999 ? k.release_off : null), 80, (v) => signed(v, 0, ' ms'), 'From the key’s release to its sound 12 dB down, against the neighbours: red later. Keys with dampers only (below F6).'],
      ['since', 'Since last', (k) => (c.previous ? (changes.has(k.key) ? changes.get(k.key).even_db : 0) : null), 4, (v) => signed(v, 1, ' dB'), c.previous ? 'How each key’s loudness against its neighbours changed since the last test: red louder now, blue softer. Only keys that moved 2 dB, 10 ms or more are coloured.' : 'The first test: there is nothing to compare with yet.'],
    ];
    const tabs = h('div', { class: 'segmented listen-metrics', role: 'group', 'aria-label': 'What the keys show' });
    function draw() {
      const [, , get, scale, fmt, words] = metrics.find((x) => x[0] === calMetric);
      U.fill(tabs, metrics.map(([m, label]) => {
        const b = h('button', { type: 'button', 'aria-pressed': String(m === calMetric) }, label);
        b.addEventListener('click', () => { calMetric = m; draw(); });
        return b;
      }));
      U.fill(strip, keyStrip(c.keys.map((k) => ({ key: k.key, v: get(k), title: `${U.noteName(k.key)}: ${calKeyWords(k, c)}`, flag: k.flags.length > 0 })), scale, fmt));
      U.setText(legend, words);
    }
    draw();
    const regs = c.registers || [];
    const table = h('div', { class: 'table-wrap' }, h('table', { class: 'listen-table cal-table' },
      h('thead', null, h('tr', null, h('th', null, ''), c.names.map((n, i) => h('th', { class: 'num', title: `velocity ${c.levels[i]}` }, n)), h('th', { class: 'num' }, 'ff to pp'))),
      h('tbody', null, regs.map((r) => h('tr', null, h('td', null, r.name),
        r.level.map((x) => h('td', { class: 'num' }, Number.isFinite(x) && x !== 0 ? `${x.toFixed(0)} dB` : '—')),
        h('td', { class: 'num' }, r.level[0] && r.level[r.level.length - 1] ? `${(r.level[0] - r.level[r.level.length - 1]).toFixed(0)} dB` : '—'))))));
    const pedal = (c.pedal || []).map((p) => `${p.register} ${p.ms.length ? `${Math.round(p.ms.reduce((a, b) => a + b, 0) / p.ms.length)} ms` : '—'}`).join(' · ');
    const bad = c.keys.filter((k) => k.flags.length);
    const moved = (c.changes || []).filter((x) => Math.abs(x.even_db) >= 2 || Math.abs(x.strike_ms) >= 10 || Math.abs(x.release_ms) >= 30);
    return h('section', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { class: 'card-title' }, 'Calibration test')),
      h('p', null, `${bad.length ? `${bad.length} key${bad.length === 1 ? '' : 's'} out of line with ${bad.length === 1 ? 'its' : 'their'} neighbours` : 'No key out of line with its neighbours'}. `,
        c.previous ? h('span', null, `${moved.length} key${moved.length === 1 ? '' : 's'} changed since `, h('a', { href: '#/listen/' + encodeURIComponent(c.previous) }, 'the last test'), '.')
          : 'The first test: record it again in a month or so, from the same place, to see what changes.'),
      tabs, strip, legend,
      h('h3', { class: 'small' }, 'Loudness by register'),
      table,
      h('p', { class: 'muted small' }, 'The level heard at each loudness asked for (the median of the register’s keys). The span from ff to pp is the range the piano gives.'),
      h('h3', { class: 'small' }, 'Dampers as the pedal lifts'),
      h('p', { class: 'small' }, pedal || '—'),
      h('h3', { class: 'small' }, 'Keys out of line'),
      bad.length ? h('ul', { class: 'flag-list small' }, bad.map((k) => h('li', null, h('strong', null, U.noteName(k.key)), ': ', calFlagWords(k, c))))
        : h('p', { class: 'muted small' }, 'None.'),
      moved.length > 0 && [h('h3', { class: 'small' }, 'Changed since the last test'),
        h('ul', { class: 'flag-list small' }, moved.map((x) => h('li', null, h('strong', null, U.noteName(x.key)), ': ', calChangeWords(x))))],
      h('p', { class: 'muted small' }, 'These figures include the room and the iPhone’s microphone, so they mean most from one test to the next, recorded from the same place. Nothing on the piano is changed: a suggested trim is for Piano → Voicing, to try by ear.'));
  }

  function chartCard(res) {
    const canvas = h('canvas', { class: 'listen-chart', height: 160 });
    requestAnimationFrame(() => drawCurve(canvas, res));
    return h('section', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { class: 'card-title' }, 'Loudness over the recording')),
      canvas,
      h('p', { class: 'muted small' }, 'The recording’s level, every quarter second; the marks are where each piece was found.'));
  }

  async function reanalyse() {
    try {
      await api('POST', '/listen/' + encodeURIComponent(id) + '/analyse');
      toast('It will be analysed again once the piano is idle.');
      load();
    } catch (err) { toast(err.message, 'error'); }
  }

  async function remove() {
    const ok = await U.confirmDialog({ title: 'Delete this recording?', text: 'Its audio and its result are removed from the piano. The original on your phone or computer stays.', ok: 'Delete', danger: true });
    if (!ok) return;
    try {
      await api('DELETE', '/listen/' + encodeURIComponent(id));
      location.hash = '#/listen';
    } catch (err) { toast(err.message, 'error'); }
  }

  return { unmount() { alive = false; clearTimeout(timer); }, onListen: load };
}

let calMetric = 'even';

function calKeyWords(k, c) {
  const heard = k.heard.filter(Boolean).length;
  const parts = [`heard at ${heard} of ${k.heard.length} loudnesses`];
  if (heard) parts.push(`loudness ${signed(k.even_db, 1, ' dB')} against its neighbours`);
  if (k.strike_ms > -999) parts.push(`strike ${signed(k.strike_off, 0, ' ms')}`);
  if (k.release_ms > -999) parts.push(`release ${Math.round(k.release_ms)} ms (${signed(k.release_off, 0, ' ms')})`);
  if (k.slope) parts.push(`${k.slope.toFixed(1)} dB for each doubling of the hammer speed`);
  return parts.join(', ');
}

function calFlagWords(k, c) {
  const out = [];
  for (const f of k.flags) {
    if (f === 'uneven') out.push(`${k.even_db > 0 ? 'louder' : 'softer'} than its neighbours by ${Math.abs(k.even_db).toFixed(1)} dB` + (k.trim ? ` (a voicing trim of ${k.trim > 0 ? '+' : '−'}${Math.abs(k.trim)} would even it at mf)` : ''));
    if (f === 'strike') out.push(`its hammer heard ${Math.abs(Math.round(k.strike_off))} ms ${k.strike_off > 0 ? 'later' : 'earlier'} than its neighbours’`);
    if (f === 'release') out.push(`its sound stops ${Math.abs(Math.round(k.release_off))} ms ${k.release_off > 0 ? 'later' : 'sooner'} after it is let go`);
    if (f === 'silent') {
      const quiet = k.heard.map((x, i) => (x ? null : c.names[i])).filter(Boolean);
      out.push(quiet.length === c.names.length ? 'never heard, at any loudness: is it playing?' : `not heard at ${quiet.join(', ')}, where its neighbours were`);
    }
  }
  return out.join('; ');
}

function calChangeWords(x) {
  const out = [];
  if (Math.abs(x.even_db) >= 2) out.push(`${x.even_db > 0 ? 'louder' : 'softer'} by ${Math.abs(x.even_db).toFixed(1)} dB`);
  if (Math.abs(x.strike_ms) >= 10) out.push(`hammer ${Math.abs(Math.round(x.strike_ms))} ms ${x.strike_ms > 0 ? 'later' : 'earlier'}`);
  if (Math.abs(x.release_ms) >= 30) out.push(`damper ${Math.abs(Math.round(x.release_ms))} ms ${x.release_ms > 0 ? 'slower' : 'quicker'}`);
  return out.join(', ');
}

// depthList: one pair's figures in words (listen/depth.go).
function depthList(d, c) {
  const { h } = U;
  const items = [];
  items.push(`Notes: ${d.missing ? `${d.missing.toLocaleString()} of the original’s ${c.notes_a.toLocaleString()} missing (${pct(d.missing / Math.max(1, c.notes_a))}), ${pct(d.missing_repeats)} of them a key struck again within 0.2 s, asked ${Math.abs(Math.round(d.missing_softer_pct))}% ${d.missing_softer_pct >= 0 ? 'softer' : 'louder'} than the rest` : 'none of the original’s missing'}; ${d.extra} extra.`);
  items.push(`Timing: half the notes start within ${Math.round(d.onset_ms)} ms of each other, nine in ten within ${Math.round(d.onset90_ms)} ms; chords spread ${Math.round(d.chord_ms_a)} ms / ${Math.round(d.chord_ms_b)} ms from first note to last.`);
  if ((d.registers || []).length) {
    items.push(h('span', null, 'Loudness by register, the second against the first: ',
      d.registers.map((r) => `${r.name} ${signed(r.level_db, 1, ' dB')} heard, ${signed(r.speed_pct, 0, '%')} hammer speed asked`).join(' · '), '.'));
  }
  items.push(`Chords: their notes ${num(d.balance_a_db, 1)} dB / ${num(d.balance_b_db, 1)} dB from the chord’s level; the top note ${signed(d.top_a_db, 1, ' dB')} / ${signed(d.top_b_db, 1, ' dB')} over the rest.`);
  items.push(`Tone: the second ${signed(d.tone_db, 1, ' dB')} against the first (upper partials against the lower; more is brighter)` +
    (d.tone_soft_n ? `; ${signed(d.tone_soft_db, 1, ' dB')} where its soft pedal was down (${d.tone_soft_n} notes)` : '') +
    `. Soft pedal down ${pct(d.soft_a)} / ${pct(d.soft_b)} of the time.`);
  items.push(`The sound over time: alike ${num(d.sound)}; quiet moments ${signed(d.quiet_db, 1, ' dB')}, loud moments ${signed(d.loud_db, 1, ' dB')}` +
    (d.falls ? `; after the first’s pedal lifts it falls ${num(d.fall_a_db, 1)} dB / ${num(d.fall_b_db, 1)} dB in 0.3 s (${d.falls} lift${d.falls === 1 ? '' : 's'})` : '') + '.');
  return h('ul', { class: 'depth-list small' }, items.map((x) => h('li', null, x)));
}

function keyWords(k) {
  const parts = [`${k.heard}/${k.notes} heard`];
  if (k.heard >= 8) parts.push(`loudness ${signed(k.level_off, 1, ' dB')}`, `strike ${signed(k.strike_off, 0, ' ms')}`);
  if (k.releases >= 3) parts.push(`release ${Math.round(k.release_ms)} ms (${signed(k.release_off, 0, ' ms')})`);
  return parts.join(', ');
}

function flagWords(k) {
  const out = [];
  for (const f of k.flags || []) {
    if (f === 'level') out.push(`${k.level_off > 0 ? 'louder' : 'softer'} than its neighbours by ${Math.abs(k.level_off).toFixed(1)} dB`);
    if (f === 'strike') out.push(`strikes ${Math.abs(Math.round(k.strike_off))} ms ${k.strike_off > 0 ? 'later' : 'earlier'}`);
    if (f === 'release') out.push(`its sound stops ${Math.abs(Math.round(k.release_off))} ms ${k.release_off > 0 ? 'later' : 'sooner'} after a release`);
    if (f === 'unheard') out.push(`heard in ${k.heard} of ${k.notes} notes, far fewer than its neighbours`);
  }
  return out.join('; ') + ` (${k.heard} notes heard)`;
}

// An 88-key strip, each key coloured by v (blue below 0, red above, full
// at ±scale); null: no figure.
function keyStrip(items, scale, fmt) {
  const { h } = U;
  return h('div', { class: 'keystrip', role: 'list' }, items.map((it) => {
    let bg = '';
    if (it.v !== null && Number.isFinite(it.v)) {
      const x = Math.max(-1, Math.min(1, it.v / scale));
      bg = x >= 0 ? `hsl(12 80% ${96 - 46 * x}%)` : `hsl(215 75% ${96 + 46 * x}%)`;
    }
    return h('div', {
      class: 'ks-key' + (U.isBlackKey(it.key) ? ' ks-black' : '') + (it.flag ? ' ks-flag' : '') + (it.v === null ? ' ks-none' : ''),
      role: 'listitem', title: it.title + (it.v !== null && Number.isFinite(it.v) ? ` (${fmt(it.v)})` : ''),
      style: bg ? `background:${bg}` : '',
    });
  }));
}

function drawCurve(canvas, res) {
  const dpr = window.devicePixelRatio || 1;
  const w = canvas.clientWidth || 600;
  const hgt = canvas.clientHeight || 160;
  canvas.width = w * dpr;
  canvas.height = hgt * dpr;
  const g = canvas.getContext('2d');
  g.scale(dpr, dpr);
  const pts = res.curve || [];
  if (!pts.length) return;
  const t1 = pts[pts.length - 1][0] || 1;
  let lo = Infinity, hi = -Infinity;
  for (const [, v] of pts) { lo = Math.min(lo, v); hi = Math.max(hi, v); }
  lo = Math.max(lo, hi - 60);
  const x = (t) => (t / t1) * (w - 8) + 4;
  const y = (v) => hgt - 14 - ((Math.max(v, lo) - lo) / Math.max(1, hi - lo)) * (hgt - 24);
  const css = getComputedStyle(canvas);
  g.strokeStyle = css.getPropertyValue('--muted') || '#888';
  g.fillStyle = g.strokeStyle;
  g.font = '11px system-ui, sans-serif';
  g.lineWidth = 1;
  res.tracks.forEach((t, i) => {
    if (!t.found) return;
    const xx = x(t.audio_start_s);
    g.beginPath();
    g.moveTo(xx, 0);
    g.lineTo(xx, hgt - 12);
    g.globalAlpha = 0.35;
    g.stroke();
    g.globalAlpha = 1;
    g.fillText(String(i + 1), xx + 2, 10);
  });
  g.strokeStyle = css.getPropertyValue('--accent') || '#b5651d';
  g.lineWidth = 1.2;
  g.beginPath();
  pts.forEach(([t, v], i) => (i ? g.lineTo(x(t), y(v)) : g.moveTo(x(t), y(v))));
  g.stroke();
  g.fillStyle = css.getPropertyValue('--muted') || '#888';
  g.fillText(`${Math.round(t1 / 60)} min`, w - 40, hgt - 2);
}

function compareHref(a, at, b, bt) {
  return `#/listen/compare/${encodeURIComponent(a)}/${at}/${encodeURIComponent(b)}/${bt}`;
}

// ================================================================ Compare

export function listenCompareScreen(root, params, ui) {
  U = ui;
  const { h, fill, api } = U;
  const [a, at, b, bt] = [decodeURIComponent(params[0]), params[1], decodeURIComponent(params[2]), params[3]];
  let alive = true;
  const body = h('div', null, h('p', { class: 'muted center' }, 'Comparing…'));
  root.append(h('h1', { class: 'screen-title' }, 'Two pieces, note by note'), body);
  load();

  async function load() {
    try {
      const r = await api('GET', `/listen/compare?a=${encodeURIComponent(a)}&at=${at}&b=${encodeURIComponent(b)}&bt=${bt}`);
      if (!alive) return;
      const c = r.compare;
      const side = (s) => `${s.track + 1}. ${s.title} (${recName(s.recording)})`;
      const strip = keyStrip(Array.from({ length: 88 }, (_, i) => {
        const k = 21 + i;
        const d = (c.keys || []).find((x) => x.key === k);
        return { key: k, v: d ? d.diff_db : null, title: d ? `${U.noteName(k)}: ${d.n} notes, B against A` : U.noteName(k), flag: d && Math.abs(d.diff_db) >= 3 };
      }), 6, (v) => signed(v, 1, ' dB'));
      fill(body,
        h('p', null, h('strong', null, 'A: '), side(r.a)),
        h('p', null, h('strong', null, 'B: '), side(r.b)),
        h('section', { class: 'card' },
          h('ul', { class: 'loud-points' },
            h('li', null, `${c.matched.toLocaleString()} notes matched, of ${c.notes_a.toLocaleString()} and ${c.notes_b.toLocaleString()}; the files ${Math.abs(c.shift_s) < 0.05 ? 'line up' : `are ${Math.abs(c.shift_s).toFixed(2)} s apart`}.`),
            h('li', null, `How alike the two files ask for loudness: ${num(c.files_alike)}.`),
            h('li', null, `How alike they sounded, note by note: ${num(c.level)} (1 is the same).`),
            h('li', null, `B against A: ${signed(c.level_diff_db, 1, ' dB')} overall; half the notes within ${num(c.spread_db, 1)} dB of that.`),
            h('li', null, `From the softest 5% to the loudest 5%: A ${num(c.range_a_db, 1)} dB, B ${num(c.range_b_db, 1)} dB.`))),
        h('section', { class: 'card' },
          h('div', { class: 'card-head' }, h('h2', { class: 'card-title' }, 'Key by key: B against A')),
          strip,
          h('p', { class: 'muted small' }, 'Each key’s matched notes, B’s level against A’s beyond the overall difference: red louder in B, blue softer.')));
    } catch (err) {
      if (alive) fill(body, U.loadFailed('the comparison', err, load));
    }
  }
  return { unmount() { alive = false; } };
}
