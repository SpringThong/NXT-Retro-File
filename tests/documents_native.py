#!/usr/bin/env python3
"""Exercise native MuPDF/EPUB page rendering, controls and memory-bounded output."""
from pathlib import Path
import tempfile,subprocess,os,time,json,re,shutil
from PIL import Image
R=Path(__file__).resolve().parents[1];root=R.parents[1];sdk=root/'v02-sdk';command=[str(sdk/'qemu-aarch64-static'),'-L',str(sdk/'aarch64-linux-gnu-7.5.0-linaro/aarch64-linux-gnu/libc'),'-E','LD_LIBRARY_PATH='+str(sdk/'sdl-dummy/lib'),str(R/'build/nxt-file.elf')];report={}
command=json.loads(os.getenv('NXT_TEST_FRONTEND_COMMAND','null')) or command
preview=R/os.getenv('NXT_TEST_PREVIEWS','build/previews');preview.mkdir(parents=True,exist_ok=True)
with tempfile.TemporaryDirectory() as td:
 d=Path(td);card=d/'card';app=d/'app';card.mkdir();app.mkdir();(app/'data').mkdir();(app/'assets').symlink_to(R/'assets');(app/'lib').mkdir();(app/'lib/libnxt-file-doc.so').symlink_to(R/'vendor/doc/libnxt-file-doc.so');(app/'lib/libnxt-file-player.so').symlink_to(R/'vendor/player/libnxt-file-player.so');ready=app/'data/ready'
 for p in (R/'tests/fixtures').glob('*'):
  if p.suffix in ['.pdf','.epub','.pub','.rar']:shutil.copyfile(p,card/p.name)
 worker=subprocess.Popen((json.loads(os.getenv('NXT_TEST_WORKER_COMMAND','null')) or [str(R/'build/nxt-file-worker-host')])+['-root',str(card),'-data',str(app/'data'),'-ready',str(ready),'-port','0'],stderr=subprocess.PIPE)
 try:
  for _ in range(100):
   if ready.exists():break
   time.sleep(.02)
  env=os.environ|{'SDL_VIDEODRIVER':'dummy','SDL_AUDIODRIVER':'dummy','NXT_FILE_READY':str(ready)}
  for name,file,actions in [('pdf_page1','sample.pdf',''),('pdf_page2','sample.pdf','r1'),('pdf_zoom','sample.pdf','x,x,down,right'),('epub_page1','sample.epub',''),('epub_page2','sample.epub','r1'),('epub_large','sample.epub','x'),('epub_alias','alias.pub',''),('rar_browser','nested-rar4.rar',''),('rar_extract_destination','nested-rar4.rar','x'),('rar_actions','nested-rar4.rar','y')]:
   target=preview/(name+'.bmp');args=command+['--snapshot',str(target),'--open','/'+file]
   args+=['--actions',actions or 'noop']
   before=time.perf_counter();p=subprocess.run(args,cwd=app,env=env,text=True,capture_output=True,timeout=60);elapsed=time.perf_counter()-before;assert p.returncode==0,(name,p.stdout,p.stderr)
   if file.endswith('.rar'):
    assert 'preview=1' in p.stdout,(name,p.stdout,p.stderr)
    if name=='rar_extract_destination':assert 'modal=13' in p.stdout,(name,p.stdout)
    if name=='rar_actions':assert 'modal=18' in p.stdout,(name,p.stdout)
   if file.endswith(('.pdf','.epub','.pub')):
    match=re.search(r'document_state pages=(\d+) page=(\d+) error=(.*)',p.stdout);assert match,(name,p.stdout,p.stderr);pages,page,error=match.groups();assert int(pages)>=2 and not error,(name,p.stdout,p.stderr)
    if name.endswith('page2'):assert int(page)==1,(name,p.stdout)
    if name=='pdf_zoom':assert int(page)==0,(name,p.stdout)
   image=Image.open(target);assert image.size==tuple(json.loads(os.getenv('NXT_TEST_RESOLUTION','[1024,768]')));image.save(target.with_suffix('.png'));report[name]={'stdout':p.stdout.strip(),'stderr':p.stderr.strip(),'qemu_seconds':round(elapsed,3)}
 finally:worker.terminate();worker.wait(timeout=8)
(R/os.getenv('NXT_DOCUMENT_REPORT','build/documents-native.json')).write_text(json.dumps(report,ensure_ascii=False,indent=2));print(json.dumps(report,ensure_ascii=False,indent=2))
