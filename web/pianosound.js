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
// The pedals are played as the piano has them, not on or off:
//   - the damper's depth (0-255) decides each note's end: below DAMPED the
//     dampers are on the strings (the note stops at key-up), from LIFTED
//     they are clear (it rings on), between them a part-lifted damper
//     lets it fade slowly; the top strings have no dampers;
//   - the sostenuto holds the notes whose keys are down as it goes down;
//   - the soft pedal (una corda) makes a note a little softer and duller.
// It is a stand-in for hearing which notes sound, when, and how loud
// against each other: a Steinway B, not this piano's D, and without the
// corrections the Pi applies as it plays.

const TICK_HZ = 800;
const LEAD = 0.25; // s: from the tap to the first note
const AHEAD = 1.5; // s: notes are scheduled this far ahead
const NAMES = ['C', 'C#', 'D', 'D#', 'E', 'F', 'F#', 'G', 'G#', 'A', 'A#', 'B'];
const SILENT = 640; // this velocity or more (or 0) is a silent press
const DAMPED = 96; // damper depth below which the dampers rest on the strings
const LIFTED = 160; // and from which they are clear of them
const NO_DAMPER = 89; // F6 and up: a grand's top strings have no dampers
const TAU_DAMPED = 0.07; // s: how fast a damped string falls silent
const LOUDEST = 24; // velocity: the loudest a note is played (piano.LoudnessGuard)
// dB between velocity 24 and 24 × 10. Measured 2026-12-15 (middle C, one
// note at a time): with 30 the range was 38 dB and a medium note (160) came
// out at −40 dB, too quiet for a laptop or phone; 21 gives about 26 dB from
// the loudest to the softest, with MASTER lifting the whole.
const RANGE_DB = 21;
const MASTER = 2.5; // measured: Liebesleid's first 16 s peak at −5.3 dB, median −25.8 dB

// gainOf is a note's level from its SE velocity: a time, so the hammer's
// speed is its inverse; RANGE_DB for each tenfold.
function gainOf(vel) {
  return Math.pow(10, (RANGE_DB * Math.log10(LOUDEST / Math.max(vel, LOUDEST))) / 20);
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
  let bus = null; // this playing's output: faded and dropped at a stop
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

  // The audio context: made (or woken) from the tap that starts playing,
  // as browsers ask, with a little room reverberation (the samples are
  // close-miked) and a limiter for many notes at once.
  function wake() {
    if (!ctx) {
      try { if (navigator.audioSession) navigator.audioSession.type = 'playback'; } catch { /* older browsers */ }
      const AC = window.AudioContext || window.webkitAudioContext;
      try { ctx = new AC({ latencyHint: 'playback' }); } catch { ctx = new AC(); }
      const limiter = ctx.createDynamicsCompressor();
      limiter.threshold.value = -6;
      limiter.knee.value = 6;
      limiter.ratio.value = 12;
      limiter.attack.value = 0.003;
      limiter.release.value = 0.25;
      limiter.connect(ctx.destination);
      master = ctx.createGain();
      master.gain.value = MASTER;
      master.connect(limiter);
      const room = ctx.createConvolver();
      room.buffer = roomImpulse(ctx, 1.8);
      const wet = ctx.createGain();
      wet.gain.value = 0.16;
      master.connect(room);
      room.connect(wet);
      wet.connect(limiter);
    }
    if (ctx.state !== 'running') ctx.resume();
    return ctx;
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
  }

  function decode(ab) {
    return new Promise((res, rej) => {
      const p = ctx.decodeAudioData(ab, res, rej);
      if (p && p.then) p.then(res, rej);
    });
  }

  function shrink(buf) {
    const n = Math.min(buf.length, Math.round(maxSec * buf.sampleRate));
    const out = ctx.createBuffer(1, n, buf.sampleRate);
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

  // play sounds the notes from tick `from` to `to` (the end if not given),
  // with the pedals: doc is the editor's { notes, damper, dp, soft, sp,
  // others, end }. `progress(done, all)` reports the loading. It returns
  // { stop(), position() (a tick, or null once ended), done (a promise) }.
  async function play(doc, from, to, progress) {
    wake();
    stop();
    if (!(await available())) throw new Error('This server has no piano sound yet.');
    to = to == null ? doc.end : to;
    const notes = doc.notes.filter((n) => n.on >= from && n.on < to && n.vel > 0 && n.vel < SILENT)
      .sort((a, b) => a.on - b.on);
    const want = new Set();
    for (const n of notes) {
      want.add(urlFor(n.key, n.vel).url);
      const r = releaseFor(n.key);
      if (r && n.key < NO_DAMPER) want.add(r);
    }
    const ticket = {};
    current = ticket;
    await load(want, progress);
    if (current !== ticket) return null; // stopped, or played again, while loading
    const sost = sostenuto(doc.others || []);
    const damper = doc.damper || [];
    const soft = doc.soft || [];
    const at = (arr, period, tick) => (arr.length ? arr[Math.min(arr.length - 1, Math.max(0, Math.floor(tick / period)))] : 0);
    const out = ctx.createGain();
    out.connect(master);
    bus = out;
    const t0 = ctx.currentTime + LEAD;
    const timeOf = (tick) => t0 + (tick - from) / TICK_HZ;
    const resolved = new Map();
    for (const u of want) resolved.set(u, await buffers.get(u));
    const sounding = new Map(); // key -> the voice still sounding
    let i = 0;
    let lastEnd = timeOf(from);
    let resolveDone;
    const done = new Promise((r) => { resolveDone = r; });

    const voice = (n) => {
      const s = urlFor(n.key, n.vel);
      const buf = resolved.get(s.url);
      if (!buf) return;
      const t = timeOf(n.on);
      const src = ctx.createBufferSource();
      src.buffer = buf;
      src.playbackRate.value = Math.pow(2, (n.key - s.midi) / 12);
      const g = ctx.createGain();
      let level = gainOf(n.vel);
      let head = src;
      const sp = at(soft, doc.sp || 16, n.on);
      if (sp > 32) { // una corda: softer and duller
        const amt = Math.min(1, sp / 200);
        level *= Math.pow(10, (-3 * amt) / 20);
        const lp = ctx.createBiquadFilter();
        lp.type = 'lowpass';
        lp.frequency.value = 16000 * Math.pow(2, -1.4 * amt);
        lp.Q.value = 0.5;
        src.connect(lp);
        head = lp;
      }
      head.connect(g);
      let tail = g;
      if (ctx.createStereoPanner) { // bass to the left, treble to the right, as at the keyboard
        const pan = ctx.createStereoPanner();
        pan.pan.value = Math.max(-0.6, Math.min(0.6, (n.key - 64) / 50));
        g.connect(pan);
        tail = pan;
      }
      tail.connect(out);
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
      if (n.key < NO_DAMPER) {
        const period = doc.dp || 8;
        let tau = undefined; // the fade now: null while the damper is clear
        let since = 0;
        for (let k = Math.floor(keyUp / period); ; k++) {
          const tick = Math.max(keyUp, k * period);
          const when = timeOf(tick);
          if (when >= sampleEnd) break;
          const d = tick >= to ? 0 : at(damper, period, tick);
          const next = d < DAMPED ? TAU_DAMPED : d < LIFTED ? 0.25 + (1.5 * (d - DAMPED)) / (LIFTED - DAMPED) : null;
          if (next !== tau) {
            if (tau) { // the level reached under the last fade, held from here
              level *= Math.exp(-(when - since) / tau);
              g.gain.setValueAtTime(level, when);
            }
            if (next) g.gain.setTargetAtTime(0, when, next);
            tau = next;
            since = when;
          }
          if (next === TAU_DAMPED) {
            until = when + 0.6;
            const r = releaseFor(n.key);
            const rb = r && resolved.get(r);
            if (rb && level > 0.003) { // the dampers' own sound, quietly
              const rs = ctx.createBufferSource();
              rs.buffer = rb;
              const rg = ctx.createGain();
              rg.gain.value = 1;
              rs.connect(rg);
              rg.connect(out);
              rs.start(when);
            }
            break;
          }
        }
      }
      try { src.stop(Math.max(t + 0.05, until)); } catch { /* old Safari */ }
      sounding.set(n.key, { g, src, until });
      lastEnd = Math.max(lastEnd, until);
    };

    const pump = () => {
      if (current !== ticket) return;
      const horizon = ctx.currentTime + AHEAD;
      while (i < notes.length && timeOf(notes[i].on) < horizon) voice(notes[i++]);
      const end = Math.min(lastEnd, timeOf(to) + 2);
      if (i >= notes.length && ctx.currentTime > end) finish();
    };
    const timer = setInterval(pump, 100);
    pump();

    function finish() {
      clearInterval(timer);
      if (current === ticket) current = null;
      const b = out;
      b.gain.setTargetAtTime(0, ctx.currentTime, 0.04);
      setTimeout(() => b.disconnect(), 400);
      if (bus === b) bus = null;
      resolveDone();
    }
    ticket.stop = finish;
    ticket.position = () => (current === ticket ? Math.min(to, from + (ctx.currentTime - t0) * TICK_HZ) : null);
    ticket.done = done;
    return ticket;
  }

  function stop() {
    const c = current;
    current = null;
    if (c && c.stop) c.stop();
  }

  return {
    available,
    play,
    stop,
    playing: () => !!(current && current.stop),
    position: () => (current && current.position ? current.position() : null),
  };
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
function roomImpulse(ctx, seconds) {
  const n = Math.round(seconds * ctx.sampleRate);
  const b = ctx.createBuffer(2, n, ctx.sampleRate);
  for (let c = 0; c < 2; c++) {
    const d = b.getChannelData(c);
    for (let i = 0; i < n; i++) {
      const t = i / ctx.sampleRate;
      d[i] = (Math.random() * 2 - 1) * Math.exp(-t / 0.45) * (t < 0.01 ? t / 0.01 : 1);
    }
  }
  return b;
}
