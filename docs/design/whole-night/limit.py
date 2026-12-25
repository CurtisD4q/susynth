#!/usr/bin/env python3
"""limit.py builtin|module SUSYNTH HOME: doubles one thing until a soak of 15 s has a
dropout, then halves the gap; prints each soak. Run it with nothing else on."""
import os,re,subprocess,sys
which,S,home=sys.argv[1:4]; S=os.path.abspath(S)
env=dict(os.environ,HOME=home); 
if which=='module': env['SUSYNTH_GLICOL']='module'
def parts(n): return '// bpm 120\n'+''.join(f'c{i}: speed 2 >> seq {36+i%48} _ {48+i%36} 60 >> sawsynth 0.01 0.2 >> lpf 900 1.0 >> mul {0.5/n:.5f}\n' for i in range(n))
FX=['reverb mix 0.4','echo mix 0.4','distortion mix 0.3','flanger mix 0.4','slicer mix 0.5','krush mix 0.3','wobble mix 0.5','ping_pong mix 0.3']
def effects(n):   # eight parts, n effects shared among them
    return '// bpm 120\n'+''.join(f'// c{i%8} through {FX[i//8%8]}\n' for i in range(n))+parts(8).split('\n',1)[1]
def reverbs(n): return '// bpm 120\n'+''.join(f'// c{i%8} through reverb mix 0.4\n' for i in range(n))+parts(8).split('\n',1)[1]
def notes(n):     # eight parts, n steps a bar in each
    return '// bpm 120\n'+''.join(f'c{i}: seq '+' '.join(['60']*n)+' >> sawsynth 0.001 0.05 >> mul 0.05\n' for i in range(8))
def soak(name,f,n,secs=15):
    p=f'/tmp/limit-{which}-{name}.glicol'; open(p,'w').write(f(n))
    r=subprocess.run([S,'soak','-seconds',str(secs),p],env=env,capture_output=True,text=True,timeout=300); o=r.stdout+r.stderr
    g=lambda x:(re.search(x,o) or [0,'?'])[1]
    d=g(r'dropouts +(\d+.*?) \(the output'); print(f"{which}\t{name}\t{n}\tkept up {g(r'kept up +(\d+)')}%\tload {g(r'load +(\d+)')}%\t99% under {g(r'99% under ([\d.]+ ms)')}\tlongest {g(r'longest ([\d.]+ ms) \(')}\tover a block {g(r'over a block +(\d+)')}\tdropouts {d}\ttracks {g(r'tracks +(\d+)')}",flush=True)
    if 'played' not in o: print('   ',o.strip()[:400].replace('\n',' | '),flush=True); return None
    return d.split()[0]!='0' or int(g(r'kept up +(\d+)'))<99
for name,f,n,top in [('parts',parts,16,4096),('effects',effects,8,1024),('reverbs',reverbs,4,512),('notes in a bar in each of 8 parts',notes,16,8192)]:
    good=0
    while n<=top:
        b=soak(name.split()[0],f,n)
        if b is None or b: break
        good=n; n*=2
    if n>top or b is None: continue
    bad=n
    while bad-good>max(1,good//8):
        m=(good+bad)//2; b=soak(name.split()[0],f,m)
        if b is None: break
        if b: bad=m
        else: good=m
    print(f'== {which}: {name}: good at {good}, late at {bad}',flush=True)
