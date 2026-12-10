"""A MusicXML score as notes: each struck note with its onset and length in
quarter notes, repeats played out (forward and backward repeats, first and
second endings), and what the MIDI copies lose: a tie's continuation (not
struck again), grace notes, and trill, mordent, turn and tremolo signs."""
import xml.etree.ElementTree as ET

STEP = {'C': 0, 'D': 2, 'E': 4, 'F': 5, 'G': 7, 'A': 9, 'B': 11}


def _measures(part):
    """Each measure's notes (onset and length in quarters from its start),
    its length, and its repeat and ending marks."""
    out = []
    div = 1
    for m in part.findall('measure'):
        cur = 0.0
        notes = []
        maxpos = 0.0
        last_on = 0.0
        rep_fwd = rep_back = False
        times = 2
        endings = None
        for el in m:
            tag = el.tag
            if tag == 'attributes':
                d = el.find('divisions')
                if d is not None:
                    div = float(d.text)
            elif tag == 'backup':
                cur -= float(el.find('duration').text) / div
            elif tag == 'forward':
                cur += float(el.find('duration').text) / div
                maxpos = max(maxpos, cur)
            elif tag == 'barline':
                r = el.find('repeat')
                if r is not None:
                    if r.get('direction') == 'forward':
                        rep_fwd = True
                    else:
                        rep_back = True
                        times = int(r.get('times', '2'))
                e = el.find('ending')
                if e is not None and e.get('type') == 'start':
                    endings = [int(x) for x in e.get('number', '1').replace(' ', '').split(',') if x.isdigit()]
            elif tag == 'note':
                grace = el.find('grace') is not None
                chord = el.find('chord') is not None
                dur_el = el.find('duration')
                dur = float(dur_el.text) / div if dur_el is not None else 0.0
                on = last_on if chord else cur
                if not chord and not grace:
                    last_on = cur
                    cur += dur
                    maxpos = max(maxpos, cur)
                elif grace and not chord:
                    last_on = cur
                p = el.find('pitch')
                if p is None or el.find('rest') is not None:
                    continue
                midi = 12 * (int(p.find('octave').text) + 1) + STEP[p.find('step').text] + int(float(p.findtext('alter', '0')))
                ties = {t.get('type') for t in el.findall('tie')}
                orn = set()
                for o in el.iter():
                    if o.tag in ('trill-mark', 'wavy-line', 'mordent', 'inverted-mordent', 'turn', 'inverted-turn', 'shake'):
                        orn.add(o.tag)
                    if o.tag == 'tremolo':
                        orn.add('tremolo-' + (o.get('type') or 'single') + '-' + (o.text or '3').strip())
                notes.append(dict(pitch=midi, on=on, dur=dur, grace=grace, tie_stop='stop' in ties, tie_start='start' in ties,
                                  orn=sorted(orn), staff=el.findtext('staff', '1'), voice=el.findtext('voice', '1')))
        length = maxpos
        out.append(dict(notes=notes, len=length, fwd=rep_fwd, back=rep_back, times=times, endings=endings))
    return out


def _unfold(ms):
    """The order the measures are played in."""
    order = []
    i = 0
    start = 0
    passes = {}
    guard = 0
    current_pass = 1
    while i < len(ms) and guard < 20 * len(ms) + 100:
        guard += 1
        m = ms[i]
        if m['fwd']:
            if start != i:
                current_pass = 1
            start = i
        if m['endings'] is not None and current_pass not in m['endings']:
            # Skip this ending (and the measures of it until the next ending or a repeat).
            i += 1
            continue
        order.append(i)
        if m['back']:
            done = passes.get(i, 1)
            if done < m['times']:
                passes[i] = done + 1
                current_pass = done + 1
                i = start
                continue
            current_pass = 1
        i += 1
    return order


def read(path):
    """Notes (pitch, onset, length in quarters, and marks), in order, the
    piano's parts together."""
    if path.lower().endswith('.mxl'):
        import zipfile
        with zipfile.ZipFile(path) as z:
            names = [n for n in z.namelist() if n.lower().endswith(('.xml', '.musicxml')) and not n.startswith('META-INF')]
            root = ET.fromstring(z.read(names[0]))
    else:
        root = ET.parse(path).getroot()
    notes = []
    for part in root.findall('part'):
        ms = _measures(part)
        t = 0.0
        for i in _unfold(ms):
            for n in ms[i]['notes']:
                x = dict(n)
                x['on'] = t + n['on']
                x['measure'] = i
                notes.append(x)
            t += ms[i]['len']
    notes.sort(key=lambda n: (n['on'], n['pitch']))
    return notes


if __name__ == '__main__':
    import sys
    ns = read(sys.argv[1])
    struck = [n for n in ns if not n['tie_stop']]
    print(len(ns), 'notes,', len(struck), 'struck,', sum(n['grace'] for n in ns), 'grace,', sum(1 for n in ns if n['orn']), 'with signs')
