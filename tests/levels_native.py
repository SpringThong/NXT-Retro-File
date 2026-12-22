#!/usr/bin/env python3
"""Device volume, clock minute and music redraws, checked in the app's real main loop.

Each case runs in its own namespace with a private IPC table, /tmp and /usr,
so the paths and keys are the ones used on the handheld. The hardware service and
the volume message script are fixtures; no physical sound, panel or key is claimed.
"""
from pathlib import Path
import argparse,concurrent.futures,ctypes,json,os,re,resource,subprocess,sys,threading,time,wave
R=Path(__file__).resolve().parents[1]
KEY=0x4E4F4D4B
CASES={
 # name: (ROM, table (level, mute) or None, keys, clock start, file, seconds)
 'stock_steps':('Stock',(10,0),'500:Up,540:Up,580:Up,1700:Down,2600:quit',None,'/song.wav'),
 'stock_mute':('Stock',(5,1),'500:Up,1500:quit',None,'/song.wav'),
 'stock_top':('Stock',(20,0),'500:Up,1300:quit',None,'/song.wav'),
 'stock_bottom':('Stock',(1,0),'500:Down,1000:Down,1700:quit',None,'/song.wav'),
 'stock_quit_at_once':('Stock',(10,0),'500:Up,560:Up,570:quit',None,'/song.wav'),
 'stock_side_keys':('Stock',(10,0),'2200:quit',None,'/song.wav'),
 'stock_no_table':('Stock',None,'500:Up,1300:quit',None,'/song.wav'),
 'other_rom':('NX Redux',(10,0),'500:Up,1300:quit',None,'/song.wav'),
 'music_frames':('Stock',(10,0),'3000:Return,5200:quit',None,'/song.wav'),
 'video_frames':('Stock',(10,0),'3000:quit',None,'/clip.mp4'),
 'clock':('Stock',(10,0),'5000:quit',1800000000-1800000000%60+57,None),
}

def inside(name,args):
 libc=ctypes.CDLL(None,use_errno=True);libc.shmat.restype=ctypes.c_void_p
 rom,table,keys,clock,opened=CASES[name]
 levels=None
 if table:
  ident=libc.shmget(KEY,112,0o1666);assert ident>=0,'private table'
  levels=ctypes.cast(ctypes.c_void_p(libc.shmat(ident,None,0)),ctypes.POINTER(ctypes.c_int));levels[0],levels[3],levels[1]=table[0],table[1],7
 base=Path('/tmp/case');card=base/'card';app=base/'app';data=app/'data'
 for d in(card,data,app/'lib',Path('/tmp/system')):d.mkdir(parents=True)
 with wave.open(str(card/'song.wav'),'wb') as w:w.setparams((2,2,48000,0,'NONE',''));w.writeframes(bytes(48000*4*20))
 (card/'clip.mp4').write_bytes(bytes(4096))
 (app/'assets').symlink_to(R/'assets')
 (app/'lib/libnxt-file-player.so').symlink_to(R/'vendor/player/libnxt-file-player.so' if args.qemu else args.tools/'fake-player.so')
 toast=Path('/usr/trimui/osd/show_volume_msg.sh');toast.parent.mkdir(parents=True);toast.write_text('#!/bin/sh\nsleep 0.03\necho "$1" >> /tmp/toast.log\n');toast.chmod(0o755)
 requests=[];stop=threading.Event()
 def service():
  while not stop.wait(.2):
   p=Path('/tmp/system/set_volume')
   if p.exists():
    value=p.read_text();assert re.fullmatch(r'\d+\n',value),repr(value);time.sleep(.01);levels[0]=int(value);p.unlink();requests.append(int(value))
 if levels:threading.Thread(target=service,daemon=True).start()
 env=os.environ|{'NXT_FILE_READY':str(data/'ready'),'NXT_FILE_ROM':rom,'SDL_VIDEODRIVER':'dummy','SDL_AUDIODRIVER':'dummy','SDL_RENDER_DRIVER':'software','TZ':'UTC'}
 worker=subprocess.Popen([str(R/'build/nxt-file-worker-host'),'-root',str(card),'-data',str(data),'-ready',str(data/'ready'),'-port','0'],env=env,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
 try:
  for _ in range(300):
   if (data/'ready').exists() and (data/'ready').stat().st_size:break
   time.sleep(.02)
  shim=['NXT_SHIM_KEYS='+keys.replace(',','+')]+(['NXT_SHIM_CLOCK='+str(clock)] if clock else [])
  if args.qemu:command=[args.qemu,'-L',args.sysroot,'-E','LD_LIBRARY_PATH='+args.sdl,'-E','LD_PRELOAD='+str(args.tools/'loop-shim-arm64.so')]+[x for s in shim for x in('-E',s)]+[args.ui]
  else:command=['env','LD_PRELOAD='+str(args.tools/'loop-shim.so'),*shim,args.ui]
  child=subprocess.Popen(command+(['--open',opened] if opened else []),cwd=app,env=env,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
  if name=='stock_side_keys':
   timer=threading.Timer(1.2,lambda:levels.__setitem__(0,14));timer.start()
  out,err=child.communicate(timeout=40);used=resource.getrusage(resource.RUSAGE_CHILDREN)
  assert child.returncode==0,(child.returncode,out,err[-2000:])
  time.sleep(.45)
 finally:stop.set();worker.terminate();worker.wait(timeout=8)
 log=Path('/tmp/toast.log')
 frames=[(int(a),b,c) for a,b,c in re.findall(r'^shim frame (\d+) (\w+) (\w+)$',err,re.M)]
 return {'gains':[float(x) for x in re.findall(r'^fake gain ([\d.]+)$',err,re.M)],'requests':requests,
  'toasts':[int(x) for x in log.read_text().split()] if log.exists() else [],'level':levels[0] if levels else None,'mute':levels[3] if levels else None,'light':levels[1] if levels else None,
  'left':sorted(p.name for p in Path('/tmp').iterdir() if p.name not in('case','system','toast.log'))+sorted(p.name for p in Path('/tmp/system').iterdir()),'frames':frames,'ui_cpu_ms':round(1000*(used.ru_utime+used.ru_stime)),'ui_peak_kb':used.ru_maxrss}

def count(frames,a,b):return sum(a<=t<b for t,_,_ in frames)
def check(name,r,real_player):
 f=r['frames'];stock=name.startswith('stock_') and name!='stock_no_table'
 def eq(key,value):assert r[key]==value,(name,key,r[key],'expected',value)
 eq('left',[]);
 if r['light'] is not None:eq('light',7)
 if stock and not real_player:eq('gains',[1.0])
 if name=='stock_steps':
  eq('level',12);assert r['requests'][-2:]==[13,12] and len(r['requests'])<=4,r['requests'];assert r['toasts'][-1]==12 and 13 in r['toasts'],r['toasts']
 if name=='stock_mute':eq('level',6);eq('mute',0);eq('requests',[6]);eq('toasts',[6])
 if name=='stock_top':eq('level',20);eq('requests',[]);eq('toasts',[20])
 if name=='stock_bottom':eq('level',0);eq('requests',[0]);eq('toasts',[0,0])
 if name=='stock_quit_at_once':eq('level',12);assert r['requests'][-1]==12,r['requests']
 if name=='stock_side_keys':
  eq('level',14);eq('requests',[]);eq('toasts',[])
 if name in('stock_no_table','other_rom'):
  eq('requests',[]);eq('toasts',[])
  if not real_player:eq('gains',[.8,.85])
  if name=='other_rom':eq('level',10)
 if name=='music_frames':
  playing=count(f,1000,3000)/2;paused=count(f,3300,5200);r['playing_fps']=playing;r['paused_frames']=paused
  assert 1<=playing<=(21 if real_player else 8),(name,'frames per second while playing',playing);assert paused<=2,(name,'frames while paused',paused)
 if name=='video_frames' and not real_player:
  r['video_fps']=count(f,1000,3000)/2;assert r['video_fps']>=24,(name,'video must not slow down to the music redraw rate',r['video_fps'])
 if name=='clock':
  faces=[c for _,_,c in f];turn=next((t for i,(t,_,c) in enumerate(f) if i and c!=faces[i-1] and t>1000),None);r['minute_at_ms']=turn;r['idle_frames']=count(f,1000,5000)
  assert turn is not None and 2950<=turn<=3500,(name,'minute drawn at',turn,'expected about 3000 ms')

def main():
 p=argparse.ArgumentParser();p.add_argument('--ui',default=str(R/'build/nxt-file-host'));p.add_argument('--tools',type=Path,default=R/'build/level-tools')
 p.add_argument('--qemu');p.add_argument('--sysroot');p.add_argument('--sdl');p.add_argument('--case');p.add_argument('--jobs',type=int,default=4);p.add_argument('--report',type=Path);a=p.parse_args()
 a.ui=str(Path(a.ui).resolve());a.tools=a.tools.resolve()
 if a.case:print(json.dumps(inside(a.case,a)));return
 passthrough=[x for k in('qemu','sysroot','sdl') if getattr(a,k) for x in('--'+k,getattr(a,k))]
 private=['unshare','--user','--map-root-user','--mount','--ipc']
 # Where unprivileged namespaces are turned off, CI has password-free sudo.
 if subprocess.run([*private,'true'],capture_output=True).returncode:private=['sudo','-n','unshare','--mount','--ipc']
 def run(name):
  # /usr becomes a private directory of bind mounts, so /usr/trimui can be added to it.
  script='set -e; mount -t tmpfs t /tmp; mkdir /tmp/u; mount -t tmpfs u /tmp/u; for p in /usr/*; do n=/tmp/u/${p##*/}; if [ -L "$p" ]; then cp -P "$p" "$n"; else mkdir "$n"; mount --rbind "$p" "$n"; fi; done; mount --rbind /tmp/u /usr; umount -l /tmp/u; rmdir /tmp/u; exec "$@"'
  got=subprocess.run([*private,'sh','-c',script,'sh',sys.executable,__file__,'--case',name,'--ui',a.ui,'--tools',str(a.tools),*passthrough],capture_output=True,text=True,timeout=90)
  if got.returncode:return name,None,(got.stderr or got.stdout).strip()[-600:]
  r=json.loads(got.stdout)
  try:check(name,r,bool(a.qemu));return name,r,None
  except AssertionError as e:return name,r,str(e)
 report={};failed=0
 # Loops are timed, so only a few run side by side.
 with concurrent.futures.ThreadPoolExecutor(a.jobs) as pool:
  for name,r,problem in pool.map(run,CASES):
   failed+=bool(problem);print(('FAIL ' if problem else 'ok   ')+name+(': '+problem if problem else ''))
   if r:
    r['frames']=len(r['frames']);report[name]=r|({'problem':problem} if problem else {})
 out=a.report or R/'build/levels-native.json';out.write_text(json.dumps(report,ensure_ascii=False,indent=1)+'\n')
 for name,keys in(('music_frames',('playing_fps','paused_frames')),('video_frames',('video_fps',)),('clock',('minute_at_ms','idle_frames'))):print(name,{k:report.get(name,{}).get(k) for k in(*keys,'ui_cpu_ms','ui_peak_kb')})
 if failed:sys.exit(f'{failed} level/clock checks failed')
if __name__=='__main__':main()
