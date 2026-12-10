import pickle, sys, os, numpy as np
sys.argv=[sys.argv[0], sys.argv[1]]
exec(open(sys.argv[1]+'/restrike.py').read().split("settings = [3")[0])
t=[x for x in data['rach'] if x['track']=='5'][0]; sh=t['shift']
E=key_energy(decode(os.path.join(CDS['rach'], os.path.splitext(t['audio'])[0]+'.wav')))
def modulation(k, t0, t1):
    f0, f1 = int((t0+sh)/FR), int((t1+sh)/FR)
    e = E[f0:f1, k-21].astype(float); e = e - np.convolve(e, np.ones(31)/31, 'same')  # take the slow change away
    sp = np.abs(np.fft.rfft(e*np.hanning(len(e))))**2; fq = np.fft.rfftfreq(len(e), FR)
    band = (fq>=6)&(fq<=16); ref=(fq>=2)&(fq<=30)
    i = np.argmax(np.where(band, sp, 0))
    return fq[i], sp[band].sum()/sp[ref].sum(), e
for lab,(t0,t1) in (('trill 105-107 s',(105,107)),('trill 110-112 s',(110,112)),('no trill 20-22 s',(20,22)),('no trill 60-62 s',(60,62))):
    out=[]
    for k in (72,73):
        f, share, e = modulation(k,t0,t1)
        out.append((k, round(f,1), round(share,2), e))
    ea, eb = out[0][3], out[1][3]
    # antiphase: correlation of the two keys' fast changes
    c = np.corrcoef(ea, eb)[0,1]
    print(f'{lab:17} C5: peak {out[0][1]} Hz, {out[0][2]:.0%} of the 2-30 Hz modulation in 6-16 Hz | C#5: {out[1][1]} Hz, {out[1][2]:.0%} | the two keys together r {c:+.2f}')
