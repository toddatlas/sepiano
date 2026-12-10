import sys, glob, os, warnings, collections
warnings.filterwarnings('ignore')
sys.path.insert(0, sys.argv[1])
import xmlscore, pretty_midi
A=r'C:\Users\todd\sepiano\datasets\downloads\asap\x\asap-dataset-master'
rows=[]; c=collections.Counter()
for xp in sorted(glob.glob(A+r'\**\xml_score.musicxml', recursive=True)):
    mp=os.path.join(os.path.dirname(xp),'midi_score.mid')
    try: ns=xmlscore.read(xp)
    except Exception as e: c['unreadable']+=1; continue
    struck=[n for n in ns if not n['tie_stop']]
    nograce=[n for n in struck if not n['grace']]
    m=pretty_midi.PrettyMIDI(mp); mn=sum(len(i.notes) for i in m.instruments)
    r1=len(struck)/mn; r2=len(nograce)/mn
    rows.append((r1,r2,os.path.relpath(xp,A)))
    if abs(r2-1)<0.005: c['struck, no grace = the MIDI (within 0.5%)']+=1
    elif abs(r1-1)<0.005: c['struck with grace = the MIDI']+=1
    elif r2<0.9: c['fewer than the MIDI (repeats?)']+=1
    elif r2>1.1: c['more than the MIDI']+=1
    else: c['within 10%']+=1
print(dict(c))
for r1,r2,p in sorted(rows, key=lambda x: abs(x[1]-1))[-8:]: print(f'  {r2:.3f}  {p}')
