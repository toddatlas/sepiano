"""Notes from the score, from MusicXML: ties never struck again, grace
notes left alone, real repeats kept, and written trills played out at the
rate the transcription's own trill notes show. Tried as restore2.py was
(Transkun's misses applied to ASAP's performances)."""
import bisect
import collections
import glob
import os
import random
import sys
import warnings

import numpy as np

warnings.filterwarnings('ignore')
SCR = sys.argv[1]
LIM = int(sys.argv[2]) if len(sys.argv) > 2 else 120
sys.path.insert(0, SCR)
sys.argv = [sys.argv[0], SCR, '0']
exec(open(SCR + '/restore.py').read().split("rng = random.Random(7)")[0])
exec(open(SCR + '/dtwmap.py').read())
import pretty_midi  # noqa: E402
import xmlscore  # noqa: E402

QS = 0.5  # seconds a quarter, for the score's own clock (the warping takes the tempo)


def score_of(xp, mp):
    """The struck notes (pitch, on, off, 64) and their marks; None when the
    played-out repeats do not match ASAP's own MIDI copy."""
    ns = xmlscore.read(xp)
    struck = [n for n in ns if not n['tie_stop'] and not n['grace']]
    m = pretty_midi.PrettyMIDI(mp)
    mn = sum(len(i.notes) for i in m.instruments)
    if not 0.97 <= len(struck) / mn <= 1.03:
        return None, None
    # A tied note sounds to the end of its last tie.
    lengths = []
    for n in struck:
        lengths.append(n['dur'])
    notes = [(n['pitch'], n['on'] * QS, (n['on'] + max(n['dur'], 0.1)) * QS, 64) for n in struck]
    return notes, struck


def trills(score, marks, trans, mapf, pairs):
    """Written trills played out: in each trilled note's span, the
    transcription's notes of the note and its upper neighbour show the
    rate; the missing ones of the regular alternation are added."""
    byp = collections.defaultdict(list)
    for j, n in enumerate(trans):
        byp[n[0]].append((n[1], n[3]))
    for p in byp:
        byp[p].sort()
    adds = []
    for i, (n, mk) in enumerate(zip(score, marks)):
        if not any(o in ('trill-mark', 'wavy-line', 'shake') for o in mk['orn']):
            continue
        p = n[0]
        t0, t1 = mapf(n[1]), mapf(n[2])
        if t1 - t0 < 0.15:
            continue
        best = None
        for u in (p + 1, p + 2):
            k = sum(1 for t, v in byp.get(u, []) if t0 - 0.05 <= t <= t1)
            if best is None or k > best[1]:
                best = (u, k)
        u = best[0]
        seq = sorted([(t, p, v) for t, v in byp.get(p, []) if t0 - 0.05 <= t <= t1] +
                     [(t, u, v) for t, v in byp.get(u, []) if t0 - 0.05 <= t <= t1])
        if len(seq) < 3 or best[1] == 0:
            continue
        # The step: half the gap between strikes of one pitch, or the gap between alternate ones.
        gaps = [b[0] - a[0] for a, b in zip(seq, seq[1:]) if a[1] != b[1]]
        same = [(b[0] - a[0]) / 2 for a, b in zip(seq, seq[1:]) if a[1] == b[1]]
        cand = [g for g in gaps + same if 0.035 <= g <= 0.15]
        if len(cand) < 2:
            continue
        d = float(np.median(cand))
        vel = int(np.median([s[2] for s in seq]))
        have = collections.defaultdict(list)
        for t, q, v in seq:
            have[q].append(t)
        # Walk the alternation from the first note to the last.
        t, q = seq[0][0], seq[0][1]
        end = seq[-1][0]
        while t < end - d * 0.5:
            t += d
            q = u if q == p else p
            # Snap to a note there if there is one.
            near = [x for x in have[q] if abs(x - t) < 0.4 * d]
            if near:
                t = near[0]
                continue
            other = [x for x in have[p if q == u else u] if abs(x - t) < 0.4 * d]
            if other:  # the alternation is out of step: follow the note
                t = other[0]
                q = p if q == u else u
                continue
            adds.append((q, t, vel))
    return adds


def restore3(score, marks, trans, guard=0.25, span=0.5, need=3, tol=0.03, with_trills=True, evidence=True, near=0.06, steady=None):
    mapf = dtw_map(score, trans)
    pairs = []
    for W in (0.4, 0.2, 0.1):
        pairs = match(score, trans, mapf, W)
        mapf = time_map(score, trans, pairs)
    mi = {i: j for i, j in pairs}
    mj = {j for i, j in pairs}
    anchors = sorted((score[i][1], trans[j][1]) for i, j in pairs)
    ax = [a[0] for a in anchors]
    byp = collections.defaultdict(list)
    for j, n in enumerate(trans):
        byp[n[0]].append((n[1], j))
    for p in byp:
        byp[p].sort()
    tv = sorted((n[1], n[3]) for n in trans)
    tvt = [x[0] for x in tv]
    bys = collections.defaultdict(list)
    for i, n in enumerate(score):
        bys[round(n[1], 4)].append(i)
    byps = collections.defaultdict(list)
    for i, n in enumerate(score):
        byps[n[0]].append(i)
    adds = []
    for i, n in enumerate(score):
        if i in mi:
            continue
        if marks[i]['orn']:
            continue  # ornaments: played out below, or not at all
        s = n[1]
        if evidence:
            mates = [k2 for k2 in bys[round(s, 4)] if k2 != i]
            ok = bool(mates) and sum(1 for k2 in mates if k2 in mi) >= max(1, len(mates) * 2 // 3)
            if not ok:
                seq = byps[n[0]]; q = seq.index(i)
                prev = seq[q - 1] if q > 0 else None; nxt = seq[q + 1] if q + 1 < len(seq) else None
                ok = prev is not None and nxt is not None and prev in mi and nxt in mi and score[nxt][1] - score[prev][1] <= 2.0
            if not ok:
                continue
        k = bisect.bisect_left(ax, s)
        lo = [a for a in anchors[max(0, k - 8):k] if s - a[0] <= span]
        hi = [a for a in anchors[k:k + 8] if a[0] - s <= span]
        if len(lo) < need or len(hi) < need:
            continue
        pts = lo + hi
        xs = np.array([a[0] for a in pts]); ys = np.array([a[1] for a in pts])
        slope, icpt = np.polyfit(xs, ys, 1)
        res = np.abs(ys - (slope * xs + icpt))
        if slope <= 0 or np.median(res) > tol:
            continue
        if steady is not None and res.max() > steady:
            continue
        (x0, y0), (x1, y1) = lo[-1], hi[0]
        t = y0 + (s - x0) * (y1 - y0) / (x1 - x0) if x1 > x0 else y0
        lst = byp.get(n[0], [])
        a = bisect.bisect_left(lst, (t - guard, -1))
        clash = False
        for tt, j in lst[a:]:
            if tt > t + guard:
                break
            if j not in mj or abs(tt - t) < near:
                clash = True
                break
        if clash:
            continue
        a, b = bisect.bisect_left(tvt, t - 0.4), bisect.bisect_right(tvt, t + 0.4)
        vs = [v for _, v in tv[a:b]] or [64]
        adds.append((n[0], t, int(np.percentile(vs, 25)), 'note'))
    if with_trills:
        adds += [(p, t, v, 'trill') for p, t, v in trills(score, marks, trans, mapf, pairs)]
    return adds


A = ASAP
CONFIGS = [('evidence, tol 30 ms', dict()), ('evidence, tol 20 ms', dict(tol=0.02)), ('no evidence, tol 20 ms', dict(evidence=False, tol=0.02))]
for label, kw in CONFIGS:
  rng = random.Random(7)
  tot = collections.Counter()
  errs = []
  drop_k = collections.Counter(); got_k = collections.Counter()
  add_src = collections.Counter(); right_src = collections.Counter()
  done = 0
  for xp in sorted(glob.glob(A + r'\**\xml_score.musicxml', recursive=True)):
      if done >= LIM:
          break
      d = os.path.dirname(xp)
      score, marks = score_of(xp, os.path.join(d, 'midi_score.mid'))
      if score is None:
          continue
      for path in sorted(glob.glob(os.path.join(d, '*.mid'))):
          if path.endswith('midi_score.mid') or done >= LIM:
              continue
          done += 1
          perf = notes_of(path)
          kd = kinds(perf)
          kept, dropped = [], []
          for n, k in zip(perf, kd):
              (dropped if rng.random() < (MODEL.get(k) or 0) else kept).append((n, k.split('/')[0]))
          trans = [n for n, k in kept]
          adds = restore3(score, marks, trans, **kw)
          byp = collections.defaultdict(list)
          for idx, (n, k) in enumerate(dropped):
              byp[n[0]].append((n[1], idx, k))
              drop_k[k] += 1
          used = set()
          for p, t, v, src in adds:
              add_src[src] += 1
              for tt, idx, k in byp.get(p, []):
                  if idx not in used and abs(tt - t) <= 0.06:
                      used.add(idx); got_k[k] += 1; right_src[src] += 1; errs.append(abs(tt - t) * 1000)
                      break
          tot['dropped'] += len(dropped); tot['notes'] += len(perf)
  print(label); print(f"{done} performances, {tot['notes']:,} notes, {tot['dropped']:,} dropped as Transkun would")
  for src in ('note', 'trill'):
      print(f"  {src:6} added {add_src[src]:5}, right {right_src[src]:5} ({right_src[src] / max(1, add_src[src]):.0%})")
  a, r = sum(add_src.values()), sum(right_src.values())
  print(f"  all    added {a:5}, right {r:5} ({r / max(1, a):.0%}); recovered {r / max(1, tot['dropped']):.0%} of the dropped; timing median {np.median(errs):.0f} ms")
  print('  by kind:', '  '.join(f'{k}: {got_k[k]}/{drop_k[k]} ({got_k[k] / max(1, drop_k[k]):.0%})' for k in ('trill', 'repeat', 'quick', 'other')))
