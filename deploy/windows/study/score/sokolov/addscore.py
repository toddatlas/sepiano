"""The corrected copy plus the score-only inner notes (scoreonly.json),
each at the soft end (10th percentile) of the loudness around it."""
import json, sys, bisect, numpy as np
src, so_path, out = sys.argv[1], sys.argv[2], sys.argv[3]
doc = json.load(open(src, encoding='utf-8'))
notes = [list(n) for n in doc['notes']]
on = sorted((n[0], n[3]) for n in notes); ont = [x[0] for x in on]
floor = float(np.percentile([n[3] for n in notes], 2))
added = 0
for t, p, end, b in json.load(open(so_path)):
    a, z = bisect.bisect_left(ont, t - 0.4), bisect.bisect_right(ont, t + 0.4)
    vel = max(floor, float(np.percentile([x[1] for x in on[a:z]] or [30], 10)))
    nxt = [n[0] for n in notes if n[2] == p and n[0] > t]
    e = min([end] + [x - 0.01 for x in nxt])
    notes.append([t, round(max(e, t + 0.08), 3), p, round(vel, 4)]); added += 1
notes.sort()
doc['notes'] = notes
doc['corrected'] = doc['corrected'] + f' Also {added} soft inner notes from the score that neither transcriber hears (in the bars the score was read well, none whose sharp or flat clashes with what is played around it, none inside a held note), at the soft end of the loudness around them.'
json.dump(doc, open(out, 'w', encoding='utf-8'))
print(len(notes), 'notes;', added, 'inner notes added')
