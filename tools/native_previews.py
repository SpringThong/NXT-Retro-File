#!/usr/bin/env python3
import os,sys,tempfile,subprocess,time,json,urllib.request,signal
from pathlib import Path
from PIL import Image
R=Path(__file__).resolve().parents[1]
out=R/'build/previews';out.mkdir(exist_ok=True)
with tempfile.TemporaryDirectory() as td:
 root=Path(td)/'card';root.mkdir()
 samples={'Music':['Albums/','Có Chàng Trai Viết Lên Cây.flac','Một Đời.flac','Nàng Thơ.flac','Acoustic đêm muộn.m3u'],'Movies':['Lãng Khách Kenshin.mp4','Những ngày bình yên.mp4'],'Books':['Nhà Giả Kim.epub','Doraemon — Tập 01.pdf','Mắt Biếc.epub'],'Downloads':['Bộ sưu tập EPUB.zip','NXT_Retro_Music_Soloist_v1.1.zip'],'Roms':['Super Mario World.sfc'],'Saves':['Super Mario World.srm']}
 for folder,files in samples.items():
  d=root/folder;d.mkdir()
  for name in files:
   if name.endswith('/'):(d/name).mkdir()
   else:
    with open(d/name,'wb') as f:f.truncate(3*1024*1024)
 data=Path(td)/'data';data.mkdir();ready=data/'ready'
 p=subprocess.Popen([str(R/'build/nxt-file-worker-host'),'-root',str(root),'-data',str(data),'-port','0','-ready',str(ready)],stdout=subprocess.DEVNULL,stderr=subprocess.PIPE)
 try:
  for i in range(100):
   if ready.exists():break
   if p.poll() is not None:raise RuntimeError(p.stderr.read().decode())
   time.sleep(.05)
  port,token,lanport=ready.read_text().split()
  def api(route,body=None):
   b=json.dumps(body).encode() if body is not None else None
   return json.load(urllib.request.urlopen(urllib.request.Request('http://127.0.0.1:'+port+route,data=b,headers={'X-NXT-Token':token,'Content-Type':'application/json'})))
  api('/native/share',{'enabled':True})
  env=os.environ|{'SDL_VIDEODRIVER':'dummy','SDL_AUDIODRIVER':'dummy','NXT_FILE_READY':str(ready)}
  binary=sys.argv[1:] or [str(R/'build/nxt-file-host')]
  for name in ['home','files','share','tasks','nxt','settings']:
   path=out/(name+'.bmp');subprocess.run(binary+['--snapshot',str(path),'--screen',name],cwd=R,env=env,check=True,timeout=40)
   Image.open(path).save(out/(name+'.png'))
 finally:
  p.terminate();p.wait(timeout=8)
print(out)
