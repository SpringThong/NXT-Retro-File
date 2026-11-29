#!/usr/bin/env python3
"""Exercise each staged ROM entry from its real directory layout.

The shell scripts are production files. Worker/UI processes are controlled host
fixtures so startup timing, chosen root, ROM, cleanup and metadata can be checked.
"""
from pathlib import Path
import hashlib,json,os,shutil,subprocess,sys,tempfile
R=Path(__file__).resolve().parents[1]
WORKER='''import json,os,pathlib,sys,time
if '-version' in sys.argv: print('NXT Retro File worker 1.0 fixture');sys.exit(0)
data=pathlib.Path(sys.argv[sys.argv.index('-data')+1])
(data/'fixture-worker.pid').write_text(str(os.getpid()))
(data/'fixture-worker-state.json').write_text(json.dumps({'root':sys.argv[sys.argv.index('-root')+1],'rom':os.environ.get('NXT_FILE_ROM'),'cwd':os.getcwd()}))
time.sleep(.7)
pathlib.Path(sys.argv[sys.argv.index('-ready')+1]).write_text('12345 fixture 8080\\n')
while True:time.sleep(1)
'''
UI='''import os,pathlib,sys
if '--version' in sys.argv or '--runtime-info' in sys.argv:print('NXT Retro File 1.0 fixture');sys.exit(0)
ready=pathlib.Path(os.environ['NXT_FILE_READY'])
assert ready.exists() and ready.read_text()
pathlib.Path('data/fixture-ui-opened').write_text('opened')
if os.environ.get('NXT_FIXTURE_OTA')=='apply':
 counter=pathlib.Path('data/fixture-ui-count');n=int(counter.read_text())+1 if counter.exists() else 1;counter.write_text(str(n))
 if n==1:pathlib.Path('data/ota/apply.request').write_text('apply')
'''
def program(body):return ('#!'+sys.executable+'\n'+body).encode()
HELPER='''import os,pathlib,sys
app=pathlib.Path(sys.argv[2]);data=app/'data';ota=data/'ota'
if sys.argv[1]=='-ota-apply':
 pid=int((data/'fixture-worker.pid').read_text())
 try:os.kill(pid,0);raise AssertionError('OTA started before worker was reaped')
 except ProcessLookupError:pass
 (ota/'apply.request').unlink();(data/'fixture-ota-applied').write_text('old worker stopped before apply')
elif sys.argv[1]=='-ota-recover':
 (app/'icon.png').write_bytes((ota/'recovery-icon.png').read_bytes());(ota/'journal.json').unlink();(data/'fixture-ota-recovered').write_text('recovered before checksum')
else:raise AssertionError(sys.argv)
'''
def check(profile,preflight=False,runtime=False,ota_mode=None):
 with tempfile.TemporaryDirectory(prefix='nxt-rom-') as td:
  base=Path(td);card=base/'card';shutil.copytree(profile['package_root'],card)
  app=card/profile['app'];entry=card/profile['entry']
  if runtime:
   appcopy=base/'run/muos/storage/application/NXT_Retro_File';appcopy.parent.mkdir(parents=True);shutil.copytree(app,appcopy)
   app=appcopy;entry=app/'mux_launch.sh'
  for n,body in [('nxt-file-worker',WORKER),('nxt-file.elf',UI)]:
   (app/n).write_bytes(program(body));(app/n).chmod(0o755)
  rows=[]
  for row in (app/'checksums.sha256').read_text().splitlines():
   _,name=row.split('  ',1);rows.append(hashlib.sha256((app/name).read_bytes()).hexdigest()+'  '+name+'\n')
  (app/'checksums.sha256').write_text(''.join(rows))
  prefs=app/'data/preferences.json';prefs.write_text('{"keep":"existing user data"}\n');prior=prefs.read_bytes()
  binpath=base/'bin';binpath.mkdir();(binpath/'uname').write_text('#!/bin/sh\nprintf "aarch64\\n"\n');(binpath/'uname').chmod(0o755)
  if ota_mode:
   ota=app/'data/ota';ota.mkdir();(ota/'helper').write_bytes(program(HELPER));(ota/'helper').chmod(0o755)
   if ota_mode=='recover':
    (ota/'journal.json').write_text('{}');(ota/'recovery-icon.png').write_bytes((app/'icon.png').read_bytes());(app/'icon.png').write_bytes(b'interrupted update')
  env=os.environ.copy()
  for name in ['SDCARD_PATH','NXT_FILE_ROOT','NXT_FILE_ROM','NXT_ROM_KEY','SYSTEM_PATH']:env.pop(name,None)
  env.update(PATH=str(binpath)+os.pathsep+env['PATH'],DEVICE='brick',PLATFORM='tg5040')
  if ota_mode:env['NXT_FIXTURE_OTA']=ota_mode
  args=['sh',str(entry)]
  if profile['key']=='stock':
   conf=json.loads((app/'config.json').read_text())
   assert conf['launch']=='launch.sh' and all((app/conf[k]).is_file() for k in ['icon','iconsel','icontop'])
  if profile['key']=='muos':
   functions=base/'muos-functions';functions.mkdir()
   (functions/'func.sh').write_text('SETUP_APP() { printf "%s\\n" "$1" > "$NXT_FIXTURE_SETUP"; }\nGET_VAR() { [ "$1:$2" != "device:storage/rom/mount" ] || printf "%s\\n" "$NXT_FIXTURE_ROOT"; }\n')
   env.update(MUOS_VAR_DIR=str(functions),NXT_FIXTURE_SETUP=str(base/'setup.txt'),NXT_FIXTURE_ROOT=str(card))
   args.append(str(app))
  if preflight:args.append('--check-startup')
  proc=subprocess.run(args,cwd=base,env=env,capture_output=True,text=True,timeout=8)
  log=(app/'data/launch.log').read_text()
  assert proc.returncode==0,(profile['rom'],preflight,runtime,proc.returncode,log,proc.stderr)
  opened=(app/'data/fixture-ui-opened').exists();assert opened != preflight
  report=(app/'data/startup-report.txt').read_text()
  assert 'version='+json.loads((R/'release.json').read_text())['version']+'\n' in report and 'rom='+profile['rom']+'\n' in report,report
  if profile.get('device'):assert 'device='+profile['device']+'\n' in report,report
  if not preflight:
   state=json.loads((app/'data/fixture-worker-state.json').read_text())
   assert Path(state['root']).resolve()==card.resolve(),state
   assert state['rom']==profile['rom'] and Path(state['cwd']).resolve()==app.resolve(),state
   try:os.kill(int((app/'data/fixture-worker.pid').read_text()),0);raise AssertionError('orphan worker')
   except ProcessLookupError:pass
  if ota_mode=='apply':assert (app/'data/fixture-ui-count').read_text()=='2' and (app/'data/fixture-ota-applied').exists()
  if ota_mode=='recover':assert (app/'data/fixture-ota-recovered').exists()
  assert not list((app/'data').glob('.worker-*.ready')) and prefs.read_bytes()==prior
  assert 'sleep: invalid' not in log
  if profile['key']=='muos':assert (base/'setup.txt').read_text().strip()=='nxt-file.elf'
  return True

def main():
 profiles=json.loads((R/'build/packages.json').read_text());result={}
 for profile in profiles:
  cold=check(profile);preflight=check(profile,preflight=True)
  runtime=check(profile,runtime=True) if profile['key']=='muos' else None
  ota_apply=check(profile,runtime=profile['key']=='muos',ota_mode='apply');ota_recovery=check(profile,runtime=profile['key']=='muos',ota_mode='recover')
  result[profile['rom']]={'ota_apply_restart':ota_apply,'ota_recovery_before_integrity':ota_recovery,'entry':profile['entry'],'cold_start':cold,'preflight':preflight,'root_correct':True,'cleanup':True,'user_data_preserved':True,'muos_runtime_bind_mount':runtime,'scope':'production shell entries with delayed host worker/UI fixtures; no physical firmware test'}
 (R/'build/rom-launchers.json').write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n');print(json.dumps(result,ensure_ascii=False,indent=2))
if __name__=='__main__':main()
