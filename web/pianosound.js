// A piano sound in the browser, for hearing edits away from the piano (the
// owner, 2026-12-12: "a lightweight synth ... would allow remote editing
// away from the piano"; docs/PIANO-SOUND.md).
//
// It plays the editor's own notes and pedals through Web Audio, from
// recordings of a grand piano: VCSL's Steinway B (CC0), every other key at
// three loudnesses, kept in sepianod's data folder (never in the
// repository) and served at /sounds/. No MIDI: notes are times in ticks
// (1/800 s) and SE velocities (bigger is softer), as in the editor.
//
// The owner corrects loudness and pedals in the editor (2026-12-15), so
// both follow this piano as measured, not a pleasant guess: its loudness
// for each velocity and its dampers come from Zenph's Rachmaninoff CD,
// recorded on this piano, against Zenph's SE files for it (the exact
// notes), with the same analysis run on this player's own rendering
// (docs/PIANO-SOUND.md, "Calibrated against this piano").
//
// The pedals are played as the piano has them, not on or off:
//   - the damper's depth (0-255) decides each note's end: below `damped`
//     the dampers are on the strings (the note stops at key-up), from
//     `lifted` they are clear (it rings on), between them a part-lifted
//     damper lets it fade slowly; the top strings have no dampers;
//   - the sostenuto holds the notes whose keys are down as it goes down;
//   - the soft pedal (una corda) makes a note a little softer and duller.
// It is a Steinway B, not this piano's D, and plays the notes as drawn,
// without the corrections the Pi applies as it plays.

const TICK_HZ = 800;
const LEAD = 0.25; // s: from the tap to the first note
const AHEAD = 1.5; // s: notes are scheduled this far ahead
const NAMES = ['C', 'C#', 'D', 'D#', 'E', 'F', 'F#', 'G', 'G#', 'A', 'A#', 'B'];
const SILENT = 640; // this velocity or more (or 0) is a silent press
const NO_DAMPER = 89; // F6 and up: a grand's top strings have no dampers
const LOUDEST = 24; // velocity: the loudest a note is played (piano.LoudnessGuard)

// Each key's level against the others (dB at MIDI keys, straight lines
// between): the player's own rendering of five of the CD's pieces against
// the CD, note by note (8,440 notes heard in both), three rounds
// (2026-12-15). Without it the bass came out 1.5 to 2.5 dB too soft and
// the treble 1.6 to 5 dB too loud.
const KEY_DB = { 21: 4.0, 27: 2.9, 33: 0.8, 39: 4.0, 45: 3.6, 51: 2.6, 57: 3.1, 63: 3.3, 69: 0.6, 75: 0.7, 81: -2.2, 87: -1.9, 93: 2.0, 99: -1.7, 105: 0, 108: 0 };

// keyLevels turns breakpoints ({ key: dB }) into a level for every key.
export function keyLevels(bp) {
  const pts = Object.entries(bp).map(([k, v]) => [Number(k), v]).sort((a, b) => a[0] - b[0]);
  const out = new Array(128).fill(0);
  for (let k = 0; k < 128; k++) {
    if (k <= pts[0][0]) out[k] = pts[0][1];
    else if (k >= pts[pts.length - 1][0]) out[k] = pts[pts.length - 1][1];
    else {
      const i = pts.findIndex(([x]) => x >= k);
      const [a, va] = pts[i - 1];
      const [b, vb] = pts[i];
      out[k] = va + ((vb - va) * (k - a)) / (b - a);
    }
  }
  return out;
}

// The settings, measured against this piano: Zenph's Rachmaninoff CD,
// recorded on it, and Zenph's SE files for the same performances (the
// exact notes), the player's own rendering put through the same analysis
// (sepianod listen-check). tune() changes them for a calibration run.
// Where they ended (docs/PIANO-SOUND.md, "Calibrated against this piano"):
// note by note the player agrees with the CD at 0.82 (notes clearly heard
// in both), closer than the CD's second recording of the same
// performances does (0.75).
const P = {
  // Loudness: dB for each tenfold of velocity (SE velocity is a time, so
  // the hammer's speed is its inverse). This piano on the CD: 28.4 dB over
  // all the notes heard (31.1 for notes struck alone); the player, at 28.9,
  // measures 28.3. About 35 dB from velocity 400 to 24, the piano's own
  // range (a first try had squeezed it to 26 dB: the owner, 2026-12-15,
  // corrects loudness in the editor, so it must be the piano's).
  rangeDb: 28.9,
  // The whole level: the loudest chords (the C-sharp minor Prelude) just
  // under full scale; the limiter only catches what would clip.
  master: 2.5,
  keyDb: keyLevels(KEY_DB),
  // The dampers: below `damped` on the strings, from `lifted` clear; a
  // damped string falls silent with this time constant (s): on the CD a
  // note falls 12 dB 231 ms after its key-up, the player's 224 ms (at
  // 0.07, 115 ms); a part-lifted damper fades between partMin and partMax.
  damped: 96,
  lifted: 160,
  tauDamped: 0.14,
  partMin: 0.25,
  partMax: 1.75,
  // The room: a little reverberation, as the close-miked samples lack.
  // (More made no difference to the comparison.)
  room: 0.16,
};

// tune changes settings for a calibration run: { rangeDb, master, keyDb, ... }.
export function tune(p) { Object.assign(P, p); }
export function settings() { return JSON.parse(JSON.stringify(P)); }

// gainOf is a note's level from its SE velocity and key.
function gainOf(vel, key) {
  return Math.pow(10, (P.rangeDb * Math.log10(LOUDEST / Math.max(vel, LOUDEST)) + (P.keyDb[key] || 0)) / 20);
}

// layerOf chooses among VCSL's loudness layers (2 soft, 3 medium, 4 loud;
// each recorded at the same peak, so gainOf sets the level): the
// recording's tone follows the loudness.
function layerOf(vel, layers) {
  const want = vel <= 80 ? 4 : vel <= 180 ? 3 : 2;
  let best = layers[0];
  for (const l of layers) if (Math.abs(l - want) < Math.abs(best - want)) best = l;
  return best;
}

function midiOf(name) {
  const m = /_([A-G]#?)(-?\d+)_vl(\d+)/.exec(name);
  if (!m) return null;
  return { midi: NAMES.indexOf(m[1]) + 12 * (parseInt(m[2], 10) + 1), layer: parseInt(m[3], 10) };
}

// A phone keeps less in memory (Safari closes pages that hold too much):
// shorter samples, one decoded at a time.
function onPhone() {
  return (navigator.maxTouchPoints || 0) > 0 && window.matchMedia('(max-width: 900px)').matches;
}

// pianoSound returns the player. `fetchJSON(path)` reads the API (a path
// after /api/v1).
export function pianoSound(fetchJSON) {
  let ctx = null;
  let master = null;
  let set = null; // { name, notes: Map midi -> Map layer -> url, sampled: [midi], releases: same }
  const buffers = new Map(); // url -> Promise<AudioBuffer>
  let current = null; // the playing: { stop, position, done }
  const maxSec = onPhone() ? 8 : 14;
  const parallel = onPhone() ? 1 : 4;

  // available says whether this server has a sample set (fetched at install).
  async function available() {
    if (set) return true;
    const r = await fetchJSON('/sounds');
    const s = r && r.sets && r.sets[0];
    if (!s) return false;
    const index = (files, part) => {
      const m = new Map();
      for (const f of files) {
        const n = midiOf(f);
        if (!n) continue;
        if (!m.has(n.midi)) m.set(n.midi, new Map());
        m.get(n.midi).set(n.layer, `/sounds/${encodeURIComponent(s.name)}/${part}/${encodeURIComponent(f)}`);
      }
      return m;
    };
    const notes = index(s.notes, 'NoSus');
    set = { name: s.name, notes, sampled: [...notes.keys()].sort((a, b) => a - b), releases: index(s.releases, 'Rel') };
    return set.sampled.length > 0;
  }

  // The live audio context: made (or woken) from the tap that starts
  // playing, as browsers ask.
  function context() {
    if (!ctx) {
      try { if (navigator.audioSession) navigator.audioSession.type = 'playback'; } catch { /* older browsers */ }
      const AC = window.AudioContext || window.webkitAudioContext;
      try { ctx = new AC({ latencyHint: 'playback' }); } catch { ctx = new AC(); }
      master = chain(ctx);
    }
    return ctx;
  }
  function wake() {
    context();
    if (ctx.state !== 'running') ctx.resume();
  }

  // The nearest sampled key (a semitone at most, more at the very top).
  function sampleFor(key) {
    let best = set.sampled[0];
    for (const m of set.sampled) if (Math.abs(m - key) < Math.abs(best - key) || (Math.abs(m - key) === Math.abs(best - key) && m < best)) best = m;
    return best;
  }

  function urlFor(key, vel) {
    const s = sampleFor(key);
    const layers = set.notes.get(s);
    return { midi: s, url: layers.get(layerOf(vel, [...layers.keys()])) };
  }

  function releaseFor(key) {
    const layers = set.releases.get(sampleFor(key)) || set.releases.get(key);
    return layers ? layers.get(3) || layers.values().next().value : null;
  }

  // load fetches and decodes the samples needed, a few at a time (one on a
  // phone), each made mono and at most maxSec long, faded at the cut.
  async function load(urls, progress) {
    const todo = [...urls].filter((u) => !buffers.has(u));
    let done = urls.size - todo.length;
    if (progress) progress(done, urls.size);
    const one = async (u) => {
      const p = fetch(u).then((r) => {
        if (!r.ok) throw new Error(`the piano sound could not be loaded (${r.status})`);
        return r.arrayBuffer();
      }).then((ab) => decode(ab)).then((b) => shrink(b));
      buffers.set(u, p);
      try { await p; } catch (err) { buffers.delete(u); throw err; }
      done++;
      if (progress) progress(done, urls.size);
    };
    let next = 0;
    const worker = async () => { while (next < todo.length) await one(todo[next++]); };
    await Promise.all(Array.from({ length: Math.min(parallel, todo.length) }, worker));
    const resolved = new Map();
    for (const u of urls) resolved.set(u, await buffers.get(u));
    return resolved;
  }

  function decode(ab) {
    return new Promise((res, rej) => {
      const p = context().decodeAudioData(ab, res, rej);
      if (p && p.then) p.then(res, rej);
    });
  }

  function shrink(buf) {
    const n = Math.min(buf.length, Math.round(maxSec * buf.sampleRate));
    const out = context().createBuffer(1, n, buf.sampleRate);
    const o = out.getChannelData(0);
    const ch = buf.numberOfChannels;
    for (let c = 0; c < ch; c++) {
      const d = buf.getChannelData(c);
      for (let i = 0; i < n; i++) o[i] += d[i] / ch;
    }
    if (n < buf.length) {
      const fade = Math.min(n, Math.round(0.5 * buf.sampleRate));
      for (let i = 0; i < fade; i++) o[n - fade + i] *= 1 - i / fade;
    }
    return out;
  }

  // What a stretch needs: its notes (not silent presses), and the samples.
  function prepare(doc, from, to) {
    const notes = doc.notes.filter((n) => n.on >= from && n.on < to && n.vel > 0 && n.vel < SILENT)
      .sort((a, b) => a.on - b.on);
    const want = new Set();
    for (const n of notes) {
      want.add(urlFor(n.key, n.vel).url);
      const r = releaseFor(n.key);
      if (r && n.key < NO_DAMPER) want.add(r);
    }
    return { notes, want };
  }

  // scheduler sets up the notes of doc from tick `from` (at time t0 of
  // context c) to tick `to`, into `out`: voice(n) schedules one note.
  function scheduler(c, out, doc, from, to, t0, resolved) {
    const sost = sostenuto(doc.others || []);
    const damper = doc.damper || [];
    const soft = doc.soft || [];
    const at = (arr, period, tick) => (arr.length ? arr[Math.min(arr.length - 1, Math.max(0, Math.floor(tick / period)))] : 0);
    const timeOf = (tick) => t0 + (tick - from) / TICK_HZ;
    const sounding = new Map(); // key -> the voice still sounding
    const st = { timeOf, lastEnd: timeOf(from) };
    // Bass to the left, treble to the right, as at the keyboard: one
    // channel per register, shared by its notes (a panner per note cost
    // the audio thread more and more as a piece went on).
    const regs = [];
    const regOf = (key) => {
      const i = Math.max(0, Math.min(10, Math.floor((key - 21) / 8)));
      if (!regs[i]) {
        const g = c.createGain();
        if (c.createStereoPanner) {
          const pan = c.createStereoPanner();
          pan.pan.value = Math.max(-0.6, Math.min(0.6, (21 + 8 * i + 4 - 64) / 50));
          g.connect(pan);
          pan.connect(out);
        } else {
          g.connect(out);
        }
        regs[i] = g;
      }
      return regs[i];
    };
    // A note's nodes are let go when it ends, so the audio thread only
    // works on the notes still sounding.
    const release = (src, nodes) => { src.onended = () => { for (const x of nodes) x.disconnect(); }; };

    st.voice = (n) => {
      const s = urlFor(n.key, n.vel);
      const buf = resolved.get(s.url);
      if (!buf) return;
      const t = timeOf(n.on);
      const src = c.createBufferSource();
      src.buffer = buf;
      src.playbackRate.value = Math.pow(2, (n.key - s.midi) / 12);
      const g = c.createGain();
      let level = gainOf(n.vel, n.key);
      let head = src;
      const nodes = [src, g];
      const sp = at(soft, doc.sp || 16, n.on);
      if (sp > 32) { // una corda: softer and duller
        const amt = Math.min(1, sp / 200);
        level *= Math.pow(10, (-3 * amt) / 20);
        const lp = c.createBiquadFilter();
        lp.type = 'lowpass';
        lp.frequency.value = 16000 * Math.pow(2, -1.4 * amt);
        lp.Q.value = 0.5;
        src.connect(lp);
        head = lp;
        nodes.push(lp);
      }
      head.connect(g);
      g.connect(regOf(n.key));
      release(src, nodes);
      g.gain.setValueAtTime(level, t);
      src.start(t);
      // The same key struck again: the earlier sound gives way.
      const prev = sounding.get(n.key);
      if (prev && prev.until > t) {
        prev.g.gain.setTargetAtTime(0, t, 0.03);
        try { prev.src.stop(t + 0.25); } catch { /* already stopped */ }
      }
      // Its end: the key's release (held on by the sostenuto), then the
      // damper's depth from then on.
      let keyUp = n.off;
      for (const [a, b] of sost) if (n.on <= a && a < n.off) keyUp = Math.max(keyUp, b);
      keyUp = Math.min(keyUp, to);
      const sampleEnd = t + buf.duration / src.playbackRate.value;
      let until = sampleEnd;
      let extra = null; // the dampers' sound, if any
      if (n.key < NO_DAMPER) {
        const period = doc.dp || 8;
        let tau; // the fade now: null while the damper is clear
        let since = 0;
        for (let k = Math.floor(keyUp / period); ; k++) {
          const tick = Math.max(keyUp, k * period);
          const when = timeOf(tick);
          if (when >= sampleEnd) break;
          const d = tick >= to ? 0 : at(damper, period, tick);
          const next = d < P.damped ? P.tauDamped
            : d < P.lifted ? P.partMin + ((P.partMax - P.partMin) * (d - P.damped)) / (P.lifted - P.damped) : null;
          if (next !== tau) {
            if (tau) { // the level reached under the last fade, held from here
              level *= Math.exp(-(when - since) / tau);
              g.gain.setValueAtTime(level, when);
            }
            if (next) g.gain.setTargetAtTime(0, when, next);
            tau = next;
            since = when;
          }
          if (next === P.tauDamped) {
            until = when + 10 * P.tauDamped;
            const r = releaseFor(n.key);
            const rb = r && resolved.get(r);
            // The dampers' own sound, as loud as the note they stop: VCSL's
            // release samples keep their recorded level (40 to 60 dB under
            // its notes, which are each brought to the same peak), so they
            // belong with a note at full level and go down with it. At full
            // level for every note, a soft note's damper thud or buzz was
            // as loud as the note itself (the owner, 2026-12-15: "almost
            // sounds like the piano is prepared").
            if (rb && level > 0.001) {
              const rs = c.createBufferSource();
              rs.buffer = rb;
              const rg = c.createGain();
              rg.gain.value = level;
              rs.connect(rg);
              rg.connect(regOf(n.key));
              rs.start(when);
              release(rs, [rs, rg]);
              extra = { node: rg, until: when + rb.duration };
            }
            break;
          }
        }
      }
      try { src.stop(Math.max(t + 0.05, until)); } catch { /* old Safari */ }
      sounding.set(n.key, { g, src, until });
      st.lastEnd = Math.max(st.lastEnd, until);
      const end = Math.max(t + 0.05, until);
      return extra ? { until: Math.max(end, extra.until), nodes: [...nodes, extra.node] } : { until: end, nodes };
    };
    return st;
  }

  // play sounds the notes from tick `from` to `to` (the end if not given),
  // with the pedals: doc is the editor's { notes, damper, dp, soft, sp,
  // others, end }. `progress(done, all)` reports the loading. It returns
  // { stop(), position() (a tick, or null once ended), done (a promise) }.
  async function play(doc, from, to, progress) {
    wake();
    stop();
    if (!(await available())) throw new Error('This server has no piano sound yet.');
    to = to == null ? doc.end : to;
    const { notes, want } = prepare(doc, from, to);
    const ticket = {};
    current = ticket;
    const resolved = await load(want, progress);
    if (current !== ticket) return null; // stopped, or played again, while loading
    const out = ctx.createGain();
    out.connect(master);
    const t0 = ctx.currentTime + LEAD;
    const s = scheduler(ctx, out, doc, from, to, t0, resolved);
    let i = 0;
    let resolveDone;
    const done = new Promise((r) => { resolveDone = r; });
    const pump = () => {
      if (current !== ticket) return;
      const horizon = ctx.currentTime + AHEAD;
      while (i < notes.length && s.timeOf(notes[i].on) < horizon) s.voice(notes[i++]);
      if (i >= notes.length && ctx.currentTime > Math.min(s.lastEnd, s.timeOf(to) + 2)) finish();
    };
    const timer = setInterval(pump, 100);
    pump();
    function finish() {
      clearInterval(timer);
      if (current === ticket) current = null;
      out.gain.setTargetAtTime(0, ctx.currentTime, 0.04);
      setTimeout(() => out.disconnect(), 400);
      resolveDone();
    }
    ticket.stop = finish;
    ticket.position = () => (current === ticket ? Math.min(to, from + (ctx.currentTime - t0) * TICK_HZ) : null);
    ticket.done = done;
    return ticket;
  }

  // render makes the same sound without playing it, faster than real time
  // (an OfflineAudioContext): for measuring it against recordings of the
  // piano. Returns an AudioBuffer (stereo, `rate`).
  async function render(doc, from = 0, to = null, rate = 44100) {
    if (!(await available())) throw new Error('This server has no piano sound yet.');
    to = to == null ? doc.end : to;
    const { notes, want } = prepare(doc, from, to);
    const resolved = await load(want, null);
    const seconds = (to - from) / TICK_HZ + 8;
    const oc = new OfflineAudioContext(2, Math.ceil(seconds * rate), rate);
    const out = oc.createGain();
    out.connect(chain(oc));
    const s = scheduler(oc, out, doc, from, to, 0.5, resolved);
    // Rendered a stretch at a time, as it plays live: the notes ahead
    // scheduled, those ended let go (all at once, the audio thread's work
    // grew with every note already played: 60 s took 8 s, a whole piece
    // minutes).
    const STEP = 2;
    let i = 0;
    let live = [];
    const ahead = (t) => {
      while (i < notes.length && s.timeOf(notes[i].on) < t) {
        const v = s.voice(notes[i++]);
        if (v) live.push(v);
      }
    };
    const tidy = (t) => {
      const keep = [];
      for (const v of live) {
        if (v.until < t - 0.05) for (const x of v.nodes) x.disconnect();
        else keep.push(v);
      }
      live = keep;
    };
    ahead(STEP + 1);
    for (let t = STEP; t < seconds - 0.1; t += STEP) {
      oc.suspend(t).then(() => { tidy(t); ahead(t + STEP + 1); oc.resume(); });
    }
    return oc.startRendering();
  }

  function stop() {
    const c = current;
    current = null;
    if (c && c.stop) c.stop();
  }

  return {
    available,
    play,
    render,
    stop,
    playing: () => !!(current && current.stop),
    position: () => (current && current.position ? current.position() : null),
  };
}

// chain is the output of a context: the master level, a little room
// reverberation, and a limiter that only catches what would clip, so the
// dynamics are kept. Returns the node voices go into.
function chain(c) {
  const limiter = c.createDynamicsCompressor();
  limiter.threshold.value = -1;
  limiter.knee.value = 0;
  limiter.ratio.value = 20;
  limiter.attack.value = 0.001;
  limiter.release.value = 0.1;
  // The browser's limiter adds a little gain of its own after limiting:
  // the loudest pieces peaked 0.1 to 0.7 dB over full scale without this.
  const trim = c.createGain();
  trim.gain.value = 0.84;
  limiter.connect(trim);
  trim.connect(c.destination);
  const master = c.createGain();
  master.gain.value = P.master;
  master.connect(limiter);
  if (P.room > 0) {
    const room = c.createConvolver();
    room.buffer = roomImpulse(c, 1.8);
    const wet = c.createGain();
    wet.gain.value = P.room;
    master.connect(room);
    room.connect(wet);
    wet.connect(limiter);
  }
  return master;
}

// sostenuto turns the sostenuto's presses (others with key 0) into
// [down, up] spans in ticks.
function sostenuto(others) {
  const spans = [];
  let down = null;
  for (const e of [...others].filter((o) => o.key === 0).sort((a, b) => a.tick - b.tick)) {
    if (e.on && down === null) down = e.tick;
    else if (!e.on && down !== null) { spans.push([down, e.tick]); down = null; }
  }
  if (down !== null) spans.push([down, Infinity]);
  return spans;
}

// roomImpulse is a short, soft room's echo: decaying noise, a little
// different in each ear.
function roomImpulse(c, seconds) {
  const n = Math.round(seconds * c.sampleRate);
  const b = c.createBuffer(2, n, c.sampleRate);
  for (let ch = 0; ch < 2; ch++) {
    const d = b.getChannelData(ch);
    for (let i = 0; i < n; i++) {
      const t = i / c.sampleRate;
      d[i] = (Math.random() * 2 - 1) * Math.exp(-t / 0.45) * (t < 0.01 ? t / 0.01 : 1);
    }
  }
  return b;
}

// wavOf encodes an AudioBuffer as a 16-bit WAV file (for measuring a
// rendering with the listening analysis).
export function wavOf(buf) {
  const ch = buf.numberOfChannels;
  const n = buf.length;
  const out = new DataView(new ArrayBuffer(44 + n * ch * 2));
  const str = (o, s) => { for (let i = 0; i < s.length; i++) out.setUint8(o + i, s.charCodeAt(i)); };
  str(0, 'RIFF'); out.setUint32(4, 36 + n * ch * 2, true); str(8, 'WAVE'); str(12, 'fmt ');
  out.setUint32(16, 16, true); out.setUint16(20, 1, true); out.setUint16(22, ch, true);
  out.setUint32(24, buf.sampleRate, true); out.setUint32(28, buf.sampleRate * ch * 2, true);
  out.setUint16(32, ch * 2, true); out.setUint16(34, 16, true); str(36, 'data'); out.setUint32(40, n * ch * 2, true);
  const data = Array.from({ length: ch }, (_, c) => buf.getChannelData(c));
  let o = 44;
  for (let i = 0; i < n; i++) {
    for (let c = 0; c < ch; c++) {
      out.setInt16(o, Math.max(-1, Math.min(1, data[c][i])) * 32767, true);
      o += 2;
    }
  }
  return new Blob([out.buffer], { type: 'audio/wav' });
}
