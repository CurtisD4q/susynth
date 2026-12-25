#!/usr/bin/env python3
"""night.py OUT MINUTES SET --bin SUSYNTH --home HOME [--change] [--every S] [--fps 15|30|60] [--seed N] [--env K=V]...
Plays SET in susynth's editor, in a terminal of our own, and each minute
writes a line to OUT.csv. With --change it also plays as a person would,
from a list made by the seed; what it did goes to OUT.keys. --fps is the
screen redraw rate of Settings. HOME is a home
folder with both modules added: it is copied, and nothing in it is changed.
It needs Linux and pyte (pip install pyte)."""
import argparse,csv,fcntl,json,os,pty,random,re,select,shutil,signal,struct,sys,termios,time
import pyte
A=argparse.ArgumentParser(); A.add_argument('out'); A.add_argument('minutes',type=float); A.add_argument('set')
A.add_argument('--change',action='store_true'); A.add_argument('--every',type=float,default=4); A.add_argument('--step',type=float,default=60)
A.add_argument('--bin',required=True); A.add_argument('--home',required=True); A.add_argument('--fps',type=int); A.add_argument('--seed',type=int,default=20261225); A.add_argument('--env',action='append',default=[])
a=A.parse_args(); a.bin=os.path.abspath(a.bin); out=os.path.abspath(a.out)
home=out+'.home'; shutil.rmtree(home,ignore_errors=True); shutil.copytree(a.home,home,ignore=shutil.ignore_patterns('samples'))
if a.fps:
    cf=home+'/.config/susynth/config.json'; os.makedirs(os.path.dirname(cf),exist_ok=True)
    c=json.load(open(cf)) if os.path.exists(cf) else {}
    c['frame_hz']=a.fps; json.dump(c,open(cf,'w'))
sets=home+'/sets'; os.makedirs(sets); work=sets+'/play.glicol'; shutil.copy(a.set,work)
W,H=170,50
scr=pyte.Screen(W,H); st=pyte.ByteStream(scr); tail=b''
pid,fd=pty.fork()
if pid==0:
    e=os.open(out+'.err',os.O_WRONLY|os.O_CREAT|os.O_TRUNC); os.dup2(e,2)
    os.environ.update(TERM='xterm-256color',COLORTERM='truecolor',LC_ALL='C.UTF-8',HOME=home,GODEBUG='gctrace=1',GOTRACEBACK='all')
    for kv in a.env: k,v=kv.split('=',1); os.environ[k]=v
    os.execv(a.bin,[a.bin,'-no-recovery','-sink','none',work])
fcntl.ioctl(fd,termios.TIOCSWINSZ,struct.pack('HHHH',H,W,0,0))
gone=False; drawn=0
def run(sec):
    global gone,drawn
    end=time.time()+sec
    while not gone:
        left=end-time.time()
        if left<=0: break
        if select.select([fd],[],[],min(left,.05))[0]:
            try: b=os.read(fd,65536); drawn+=b.count(b'\x1b[?2026h'); st.feed(b)
            except OSError: gone=True
def key(b,sec=.15): 
    if not gone:
        end=time.time()+60
        while b and time.time()<end and not gone: # read while writing: susynth may wait for its screen to be read
            r,w_,_=select.select([fd],[fd],[],.05)
            if r: run(0.001)
            elif w_:
                try: b=b[os.write(fd,b[:512]):]
                except OSError: return
        run(sec)
def rows(): return [r.rstrip() for r in scr.display]
def kids(p):
    r=[]
    try:
        for t in os.listdir(f'/proc/{p}/task'):
            for c in open(f'/proc/{p}/task/{t}/children').read().split(): r+=[int(c)]+kids(int(c))
    except OSError: pass
    return r
TCK=os.sysconf('SC_CLK_TCK')
def look(p):
    try:
        s=open(f'/proc/{p}/status').read(); g=lambda k:int(re.search(k+r':\s+(\d+)',s)[1])
        f=open(f'/proc/{p}/stat').read().rsplit(')',1)[1].split()
        return dict(rss=g('VmRSS')/1024,threads=g('Threads'),fds=len(os.listdir(f'/proc/{p}/fd')),cpu=(int(f[11])+int(f[12]))/TCK)
    except (OSError,TypeError): return dict(rss=0,threads=0,fds=0,cpu=0)
def heap():
    try:
        with open(out+'.err','rb') as f:
            f.seek(0,2); f.seek(max(0,f.tell()-20000)); m=re.findall(rb'gc (\d+) @[^\n]*?(\d+)->(\d+)->(\d+) MB',f.read())
        return int(m[-1][0]),int(m[-1][3])
    except (OSError,IndexError): return 0,0
drops=0; restarts=0; last=[]; said=set(); prev={}
def note():
    global drops
    for r in rows():
        m=re.search(r'dropouts (\d+)|(\d+) dropouts',r)
        if m: drops=int(m[1] or m[2])
t0=time.time(); csvf=open(out+'.csv','w'); w=csv.writer(csvf)
w.writerow('minute rss_mb heap_mb gcs threads fds cpu_pct helper_n helper_rss_mb helper_threads helper_fds helper_cpu_pct dropouts changes drawn_a_second'.split())
pt=t0; pc={}; n=0
pd=0
def sample():
    global pt,pc,pd
    note(); me=look(pid); now=time.time(); ks=[k for k in kids(pid)]; hs=[look(k) for k in ks]
    cpu={pid:me['cpu'],**{k:h['cpu'] for k,h in zip(ks,hs)}}; d=max(now-pt,.001)
    pct=lambda k:100*(cpu[k]-pc.get(k,0 if k!=pid else 0))/d
    g,hp=heap()
    w.writerow([f'{(now-t0)/60:.2f}',f"{me['rss']:.1f}",hp,g,me['threads'],me['fds'],f'{pct(pid):.1f}',len(ks),f"{sum(h['rss'] for h in hs):.1f}",sum(h['threads'] for h in hs),sum(h['fds'] for h in hs),f"{sum(map(pct,ks)):.1f}",drops,n,f'{(drawn-pd)/d:.0f}']); pd=drawn; csvf.flush()
    pt,pc=now,cpu
R=random.Random(a.seed); keyf=open(out+'.keys','w')
other=['a','b','c']
FX=['reverb mix 0.4','echo phase 0.25 mix 0.4','distortion mix 0.3','flanger mix 0.4','slicer phase 0.125 mix 0.5','bitcrusher bits 6 mix 0.4','krush mix 0.3','wobble phase 2 mix 0.5','ping_pong mix 0.3','tremolo mix 0.6','octaver mix 0.3','nosuchfx mix 0.5']
for i,nme in enumerate(other):
    t=open(a.set).read().replace('bpm 122',f'bpm {100+20*i}').replace('seq 36','seq '+str(33+i))
    open(f'{sets}/{nme}.glicol','w').write(t)
base=open(a.set).read(); cur=base
def paste(text):
    global cur
    cur=text; key(b'\x01',.05); key(b'\x1b[200~'+text.encode()+b'\x1b[201~',.4)
def go(): key(b'\x1b\r',.3)
def act():
    k=R.random(); lines=cur.rstrip('\n').split('\n')
    chains=[i for i,l in enumerate(lines) if re.match(r'[a-z~]\w*:',l)]
    if k<.42 and chains:      # change notes or a number
        i=R.choice(chains); lines[i]=re.sub(r'\b(3|4|5|6|7)\d\b',lambda m:str(R.randint(33,84)) if R.random()<.5 else m[0],lines[i]); paste('\n'.join(lines)+'\n'); go(); return 'notes '+lines[i][:60]
    if k<.54:                 # a mistake, heard as nothing new; mended by the next change
        keep=cur; bad=R.choice(['kick: seq 60 >> nosuchnode 3','bass: speed 2 >> seq 36 >> ','x: sin >> mul','pad: seq 60 >> ( mul','hat hat hat','// section q -3 bars: nosuch','keys: sp \\nosuch >> mul 0.2'])
        paste(cur+bad+'\n'); go(); r='mistake '+bad; run(1.5); paste(keep); go(); return r
    if k<.64:
        i=R.choice(['kick','bass','keys','arp','pad','voice','snare']); f=R.choice(FX); paste('\n'.join([f'// {i} through {f}']+lines)+'\n'); go(); return f'effect + {i} {f}'
    if k<.74:
        fx=[i for i,l in enumerate(lines) if ' through ' in l]
        if fx: i=R.choice(fx); l=lines.pop(i); paste('\n'.join(lines)+'\n'); go(); return 'effect - '+l
    if k<.80:
        b=R.randint(70,170); paste(re.sub(r'// bpm \d+',f'// bpm {b}',cur)); go(); return f'tempo {b}'
    if k<.86: key(R.choice([b'\x1bj',b'\x1bJ',b'\x1b}',b'\x1b{']),.3); return 'section'
    if k<.92: d=str(R.randint(1,8)).encode(); c=R.choice([b'\x1bu',b'\x1bk']); key(c+d,.2); run(.5); key(b'\x1bu'+d,.2) if c==b'\x1bk' else None; return 'mute '+d.decode()
    if k<.96: d=str(R.randint(1,8)).encode(); key(b'\x1bs'+d,.2); run(1); key(b'\x1bs0',.2); return 'solo '+d.decode()
    s=R.choice(other); key(b'\x13',.4); key(b'\x0f',.4); key(b'\x15',.05); key((sets+'/'+s+'.glicol').encode(),.3); key(b'\r',.8); 
    txt='\n'.join(rows()); globals()['cur']=open(f'{sets}/{s}.glicol').read()
    go(); return 'open '+s
run(6); go(); run(4); sample()
nxt=t0+a.step; end=t0+a.minutes*60; na=time.time()
shots=0
while time.time()<end and not gone:
    if a.change and time.time()>=na:
        t=time.time(); what=act(); n+=1; keyf.write(f'{t-t0:.1f}\t{what}\n'); keyf.flush()
        if len(cur)>12000: paste(base); go()
        na=t+R.uniform(.5,1.5)*a.every
    else: run(.25); 
    if time.time()>=nxt: sample(); nxt+=a.step; open(out+'.screen','w').write('\n'.join(rows()))
sample(); open(out+'.screen','w').write('\n'.join(rows()))
print(f'{out}: played {(time.time()-t0)/60:.1f} min, {n} changes, {drops} dropouts, ended by itself: {gone}')
if not gone:
    os.kill(pid,signal.SIGQUIT); t=time.time()
    while time.time()-t<8 and not gone: run(.2)
    try: os.kill(pid,signal.SIGKILL)
    except OSError: pass
try: print('status',os.waitpid(pid,0)[1])
except OSError: pass
e=open(out+'.err','rb').read(); print('goroutines at the end:',len(re.findall(rb'^goroutine \d+',e,re.M)),'races:',e.count(b'WARNING: DATA RACE'),'panics:',len(re.findall(rb'^panic:',e,re.M)))
