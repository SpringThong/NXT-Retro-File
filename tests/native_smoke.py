#!/usr/bin/env python3
"""Exercise production control dispatch and real native raster output."""
from pathlib import Path
import os,sys,json,tempfile,subprocess,time,urllib.request,zipfile
from PIL import Image
R=Path(__file__).resolve().parents[1];out=R/os.getenv('NXT_TEST_PREVIEWS','build/previews');out.mkdir(exist_ok=True)
command=sys.argv[1:] or [str(R/'build/nxt-file-host')]
worker=json.loads(os.getenv('NXT_TEST_WORKER_COMMAND','null')) or [str(R/'build/nxt-file-worker-host')]
report={}
with tempfile.TemporaryDirectory() as td:
 base=Path(td);card=base/'card';app=base/'app';card.mkdir();app.mkdir();(app/'data').mkdir();(app/'assets').symlink_to(R/'assets');(app/'vendor').symlink_to(R/'vendor');(app/'lib').mkdir()
 (app/'lib/libnxt-file-player.so').symlink_to(R/'vendor/player/libnxt-file-player.so')
 for d in ['Music','Movies','Downloads','Books','Music/Nhạc Việt','Music/Nhạc Việt/Acoustic','A','B']: (card/d).mkdir(exist_ok=True)
 for i in range(180):(card/f'Music/bài-{i:03}.txt').write_text('NXT Retro File · Kiểm tra tiếng Việt\n'*30)
 (card/'Music/config.json').write_text('{"name":"NXT Retro File", "version":"0.2"}\nDòng xem trước thứ hai.')
 Image.new('RGB',(640,400),'#d8ed98').save(card/'Music/cover.png')
 with zipfile.ZipFile(card/'Downloads/Test.zip','w') as z:
  prefix='Apps/Example' if os.getenv('NXT_FILE_ROM')=='Stock' else 'Tools/Example.pak'
  z.writestr(prefix+'/launch.sh','#!/bin/sh\nexit 0\n');z.writestr(prefix+'/pak.json',json.dumps({'version':'1.0','rom':os.getenv('NXT_FILE_ROM','NX Redux')}))
  if os.getenv('NXT_FILE_ROM')=='Stock':z.writestr(prefix+'/config.json','{"launch":"launch.sh"}')
 data=app/'data';ready=data/'ready';p=subprocess.Popen(worker+['-root',str(card),'-data',str(data),'-ready',str(ready),'-port','0'],stderr=subprocess.PIPE)
 try:
  for _ in range(200):
   if ready.exists():break
   if p.poll() is not None:raise RuntimeError(p.stderr.read().decode())
   time.sleep(.03)
  port,token,_=ready.read_text().split();env=os.environ|{'SDL_VIDEODRIVER':'dummy','SDL_AUDIODRIVER':'dummy','NXT_FILE_READY':str(ready)}
  def api(route,body=None):
   q=urllib.request.Request('http://127.0.0.1:'+port+route,data=json.dumps(body).encode() if body is not None else None,headers={'X-NXT-Token':token,'Content-Type':'application/json'});return json.load(urllib.request.urlopen(q))
  def run(name,actions='',screen='home',opened=None,expected=None):
   (data/'preferences.json').unlink(missing_ok=True)
   args=['--snapshot',str(out/(name+'.bmp')),'--screen',screen]
   if actions:args+=['--actions',actions]
   if opened:args+=['--open',opened]
   proc=subprocess.run(command+args,cwd=app,env=env,text=True,capture_output=True,timeout=45)
   if proc.returncode:raise RuntimeError(name+': '+proc.stdout+proc.stderr)
   if expected:
    for x in expected:assert x in proc.stdout,(name,x,proc.stdout)
   im=Image.open(out/(name+'.bmp'));assert im.size==tuple(json.loads(os.getenv('NXT_TEST_RESOLUTION','[1024,768]')));im.save(out/(name+'.png'));report[name]=proc.stdout.strip()
  run('usb_status','x',screen='share',expected=['modal=24'])
  run('settings_dpad','left,down,down,down,down,down,a',expected=['view=5','nav=0'])
  run('settings_l1','l1',expected=['view=5'])
  run('settings_theme','menu,a',expected=['view=5','dark=1'])
  run('settings_large','menu,down,down,a',expected=['large=1'])
  run('settings_split','menu,down,a',expected=['split=0'])
  run('settings_hidden','menu,down,down,down,down,a',expected=['view=5','hidden=1','modal=0'])
  run('settings_info','menu,down,down,down,down,down,a',expected=['modal=1'])
  run('settings_help','menu,down,down,down,down,down,down,a',expected=['modal=1'])
  run('folder_picker','y,down,down,a,y',screen='files',expected=['modal=14'])
  run('folder_create','y,down,down,a,y,y',screen='files',expected=['modal=5'])
  run('text_preview',opened='/Music/config.json')
  run('image_preview',opened='/Music/cover.png')
  run('zip_preview',opened='/Downloads/Test.zip')
  run('install_review','y,down,down,a',opened='/Downloads/Test.zip',expected=['modal=15'])
  run('delete_choice','y,down,down,down,down,down,a',screen='files',expected=['modal=7'])
  run('delete_permanent_confirm','y,down,down,down,down,down,a,down,a',screen='files',expected=['modal=19'])
  run('delete_cancel','y,down,down,down,down,down,a,down,a,b',screen='files',expected=['modal=7'])
  # Hidden entries: off by default, shown on request, editable; only this app's folders stay locked.
  for d in ['.system/lib','.userdata','.Spotlight-V100/Store','Music/.Trashes/501']:(card/d).mkdir(parents=True)
  for n in ['._cover.png','.DS_Store','.system/lib/core.so','Music/.Trashes/501/old.gba']:(card/n).write_bytes(b'hidden fixture')
  run('files_hidden_count','b',screen='files',expected=['hidden=0'])
  run('files_hidden_shown','b,y,up,a',screen='files',expected=['hidden=1','modal=0'])
  run('files_hidden_menu','b,y,up,a,y,up',screen='files',expected=['hidden=1','modal=2','modal_cursor=11'])
  run('files_hidden_off_again','b,y,up,a,y,up,a',screen='files',expected=['hidden=0'])
  listed=[e['name'] for e in api('/api/list?path=/&hidden=1')['entries']];locked=listed.index('.nxtfile');system=listed.index('.system')
  run('files_hidden_locked','b,y,up,a,'+'down,'*locked+'a',screen='files',expected=['hidden=1','modal=0'])
  assert json.loads((data/'preferences.json').read_text())['left']=='/','locked folder must not be opened'
  run('files_hidden_locked_delete','b,y,up,a,'+'down,'*locked+'y,down,down,down,down,down,a,down,a,a',screen='files',expected=['view=1','modal=19'])
  assert (card/'.nxtfile/trash').is_dir()
  run('files_system_open','b,y,up,a,'+'down,'*system+'a',screen='files',expected=['hidden=1','modal=0'])
  assert json.loads((data/'preferences.json').read_text())['left']=='/.system'
  run('files_system_delete_warning','b,y,up,a,'+'down,'*system+'y,down,down,down,down,down,a',screen='files',expected=['modal=7'])
  run('files_system_permanent_warning','b,y,up,a,'+'down,'*system+'y,down,down,down,down,down,a,down,a',screen='files',expected=['modal=19'])
  run('files_system_move_warning','b,y,up,a,'+'down,'*system+'y,down,down,down,a',screen='files',expected=['modal=3'])
  assert (card/'.system/lib/core.so').exists()
  run('files_system_delete','b,y,up,a,'+'down,'*system+'y,down,down,down,down,down,a,down,a,a',screen='files',expected=['view=3','modal=0'])
  for _ in range(200):
   if not (card/'.system').exists():break
   time.sleep(.01)
  assert not (card/'.system').exists() and (card/'.userdata').exists() and (card/'Music/cover.png').exists()
  run('files_hidden_delete','y,up,a,y,down,down,down,down,down,a,down,a,a',screen='files',expected=['view=3','modal=0'])
  for _ in range(200):
   if not (card/'Music/.Trashes').exists():break
   time.sleep(.01)
  assert not (card/'Music/.Trashes').exists() and (card/'Music/cover.png').exists()
  api('/api/trash',{'paths':['/Music/config.json']})
  trash_actions='down,down,down,down,down,a'
  run('trash_list',trash_actions,expected=['modal=8'])
  run('trash_one_confirm',trash_actions+',x',expected=['modal=19'])
  run('trash_empty_confirm',trash_actions+',y',expected=['modal=19'])
  run('trash_cancel_empty',trash_actions+',y,b',expected=['modal=8'])
  run('trash_empty_execute',trash_actions+',y,a',expected=['view=3','modal=0'])
  for _ in range(200):
   if not api('/api/trash'):break
   time.sleep(.01)
  assert not api('/api/trash')
  run('files_scrolling',','.join(['down']*130),screen='files')
  api('/native/share',{'enabled':True});u=api('/api/folders',{'name':'Album Acoustic','dest':'/Music/Nhạc Việt','entries':[{'path':'Disc 1/a.flac','size':200000000}],'fingerprint':'screenshot'})['upload']
  run('folder_receive','down,down,a',screen='share',expected=['modal=6'])
  run('receive_browse','down,down,a,y',screen='share',expected=['modal=14'])
  run('folder_accept','down,down,a,a',screen='share',expected=['modal=0'])
  run('folder_task_options','down,down,a',screen='share',expected=['modal=20'])
  run('folder_pause','a,a',screen='tasks',expected=['modal=0'])
  assert api('/native/state')['incoming'][0]['state']=='paused'
  run('folder_resume','a,a',screen='tasks',expected=['modal=0'])
  assert api('/native/state')['incoming'][0]['state']=='accepted'
  run('folder_cancel','a,down,a',screen='tasks',expected=['modal=0'])
  assert not api('/native/state')['incoming']
  u=api('/api/uploads',{'name':'Wi-Fi.bin','dest':'/Downloads','size':1024,'fingerprint':'native-controls'})['upload']
  run('wifi_accept','a,a',screen='tasks',expected=['modal=0'])
  run('wifi_task_options','y',screen='tasks',expected=['modal=20'])
  run('wifi_pause','a,a',screen='tasks',expected=['modal=0'])
  assert api('/native/state')['incoming'][0]['state']=='paused'
  run('wifi_cancel_paused','a,down,a',screen='tasks',expected=['modal=0'])
  assert not api('/native/state')['incoming']
  assert not (card/'.nxtfile/staging'/(u['id']+'.part')).exists()
  api('/api/uploads',{'name':'Pending.bin','dest':'/Downloads','size':8,'fingerprint':'pending-controls'})
  run('wifi_cancel_pending','a,down,a',screen='tasks',expected=['modal=0'])
  assert not api('/native/state')['incoming']
  with (card/'A/menu.bin').open('wb') as f:f.truncate(128*1024*1024)
  job=api('/api/copy',{'paths':['/A/menu.bin'],'dest':'/B'})['id']
  api('/api/task',{'id':job,'action':'pause'})
  run('copy_task_options','a',screen='tasks',expected=['modal=20'])
  run('copy_cancel_paused','a,down,a',screen='tasks',expected=['modal=0'])
  assert not any(t['id']==job for t in api('/native/state')['tasks'])
  for _ in range(200):
   if not list((card/'B').glob('.nxt-copy-'+job+'*')):break
   time.sleep(.01)
  assert not list((card/'B').glob('.nxt-copy-'+job+'*'))
  assert (card/'A/menu.bin').stat().st_size==128*1024*1024
 finally:p.terminate();p.wait(timeout=8)
(R/os.getenv('NXT_NATIVE_REPORT','build/native-smoke.json')).write_text(json.dumps(report,ensure_ascii=False,indent=2));print(json.dumps(report,ensure_ascii=False,indent=2))
