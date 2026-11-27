#!/usr/bin/env python3
"""ARM64 worker/frontend startup and standard content paths through QEMU.

Uses a test-only SDL dummy driver; no panel, audio or physical controls claim.
"""
from pathlib import Path
import argparse,json,os,subprocess,tempfile,time
R=Path(__file__).resolve().parents[1]
def main():
 p=argparse.ArgumentParser();p.add_argument('--qemu',required=True);p.add_argument('--sysroot',required=True);p.add_argument('--sdl',required=True);a=p.parse_args()
 frontend=[a.qemu,'-L',a.sysroot,'-E','LD_LIBRARY_PATH='+a.sdl,str(R/'build/nxt-file.elf')]
 worker=[a.qemu,str(R/'build/nxt-file-worker')]
 out={}
 for kind,command in [('frontend',frontend+['--version']),('worker',worker+['-version'])]:
  got=subprocess.run(command,cwd=R,capture_output=True,text=True,timeout=8);assert got.returncode==0 and json.loads((R/'release.json').read_text())['version'] in got.stdout,(kind,got.stdout,got.stderr);out[kind+'_version']=got.stdout.strip()
 for profile in json.loads((R/'packaging/profiles.json').read_text()):
  with tempfile.TemporaryDirectory(prefix='nxt-arm-') as td:
   card=Path(td)/'card';app=card/profile['app'];data=app/'data';data.mkdir(parents=True)
   game='roms' if profile['key']=='knulli' else 'ROMS' if profile['key']=='muos' else 'Roms'
   saves='saves' if profile['key']=='knulli' else 'MUOS/save' if profile['key']=='muos' else 'Saves'
   for folder in ['Music','Movies','Books','Downloads',game,saves]:(card/folder).mkdir(parents=True,exist_ok=True)
   (app/'assets').symlink_to(R/'assets');(app/'lib').mkdir()
   for lib,folder in [('libnxt-file-player.so','player'),('libnxt-file-doc.so','doc')]: (app/'lib'/lib).symlink_to(R/'vendor'/folder/lib)
   ready=data/'ready';env=os.environ|{'NXT_FILE_READY':str(ready),'NXT_FILE_ROOT':str(card),'NXT_FILE_ROM':profile['rom'],'SDL_VIDEODRIVER':'dummy','SDL_AUDIODRIVER':'dummy'}
   child=subprocess.Popen(worker+['-root',str(card),'-data',str(data),'-ready',str(ready),'-port','0'],env=env,stdout=subprocess.DEVNULL,stderr=subprocess.PIPE)
   try:
    for _ in range(300):
     if ready.exists():break
     if child.poll() is not None:raise RuntimeError(child.stderr.read().decode())
     time.sleep(.02)
    assert ready.exists(),'ARM worker handshake timed out'
    for flag in ['--runtime-info','--startup-test']:
     got=subprocess.run(frontend+[flag],cwd=app,env=env,capture_output=True,text=True,timeout=20)
     assert got.returncode==0,(profile['rom'],flag,got.stdout,got.stderr)
    got=subprocess.run(frontend+['--startup-test','--actions','down,a'],cwd=app,env=env,capture_output=True,text=True,timeout=20)
    assert got.returncode==0 and 'view=1' in got.stdout,(profile['rom'],got.stdout,got.stderr)
    prefs=json.loads((data/'preferences.json').read_text());assert prefs['left']=='/'+game,(profile['rom'],prefs)
    out[profile['rom']]={'startup':'passed','runtime_assets_check':'passed','private_worker_handshake':'passed','games_shortcut':prefs['left'],'rom':profile['rom'],'scope':'QEMU ARM64 with dummy SDL; not physical firmware'}
   finally:child.terminate();child.wait(timeout=8)
 (R/'build/arm64-programs.json').write_text(json.dumps(out,ensure_ascii=False,indent=2)+'\n');print(json.dumps(out,ensure_ascii=False,indent=2))
if __name__=='__main__':main()
