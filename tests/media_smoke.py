#!/usr/bin/env python3
"""ARM64 plugin decode + SDL dummy output, not a handheld sound/video test."""
from pathlib import Path
import tempfile,subprocess,os,time,json,urllib.request
from PIL import Image
R=Path(__file__).resolve().parents[1];task=R.parents[1];sdk=task/'v02-sdk';q=sdk/'qemu-aarch64-static';sysroot=sdk/'aarch64-linux-gnu-7.5.0-linaro/aarch64-linux-gnu/libc';command=[str(q),'-L',str(sysroot),'-E','LD_LIBRARY_PATH='+str(sdk/'sdl-dummy/lib'),str(R/'build/nxt-file.elf')]
report={}
with tempfile.TemporaryDirectory() as td:
 base=Path(td);card=base/'card';card.mkdir();app=base/'app';app.mkdir();data=app/'data';data.mkdir();(app/'assets').symlink_to(R/'assets');(app/'lib').mkdir();(app/'lib/libnxt-file-player.so').symlink_to(R/'vendor/player/libnxt-file-player.so');ready=data/'ready'
 for name,extra in [('sample.flac',[]),('sample.wav',[]),('sample.mp3',[]),('sample.mp4',['-f','lavfi','-i','testsrc2=size=320x240:rate=24','-c:v','libx264','-pix_fmt','yuv420p'])]:
  args=['ffmpeg','-v','error','-f','lavfi','-i','sine=frequency=440:sample_rate=48000',*extra,'-t','3',str(card/name)];subprocess.run(args,check=True,timeout=30)
 worker=subprocess.Popen([str(q),str(R/'build/nxt-file-worker'),'-root',str(card),'-data',str(data),'-ready',str(ready),'-port','0'],stderr=subprocess.PIPE)
 try:
  for _ in range(150):
   if ready.exists():break
   if worker.poll() is not None:raise RuntimeError(worker.stderr.read().decode())
   time.sleep(.03)
  env=os.environ|{'SDL_VIDEODRIVER':'dummy','SDL_AUDIODRIVER':'dummy','NXT_FILE_READY':str(ready)}
  for name in ['sample.flac','sample.wav','sample.mp3','sample.mp4']:
   dest=R/'build/previews'/('media-'+name.split('.')[-1]+'.bmp');result=subprocess.run(command+['--snapshot',str(dest),'--open','/'+name],cwd=app,env=env,text=True,capture_output=True,timeout=60);report[name]={'returncode':result.returncode,'log':result.stderr};assert result.returncode==0,(name,result.stderr);assert 'opened in' in result.stderr and 'audio out' in result.stderr,(name,result.stderr);Image.open(dest).save(dest.with_suffix('.png'))
 finally:worker.terminate();worker.wait(timeout=8)
(R/'build/media-smoke.json').write_text(json.dumps(report,ensure_ascii=False,indent=2));print(json.dumps(report,ensure_ascii=False,indent=2))
