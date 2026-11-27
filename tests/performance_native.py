#!/usr/bin/env python3
"""Actual native redraw timings + input response while a fake backend is stalled."""
from pathlib import Path
import tempfile,subprocess,os,json,time,threading,re,urllib.parse
from http.server import ThreadingHTTPServer,BaseHTTPRequestHandler
R=Path(__file__).resolve().parents[1];root=R.parents[1];sdk=root/'v02-sdk';stateCalls=0;slowCalls=0
class Handler(BaseHTTPRequestHandler):
 def log_message(self,*args):pass
 def do_GET(self):
  global stateCalls,slowCalls
  q=urllib.parse.urlparse(self.path)
  if q.path=='/native/state':
   stateCalls+=1
   if 'probe' in mode and stateCalls>1:time.sleep(.9)
   value={'revision':0,'disk':{'total':64000000000,'free':32000000000,'available':32000000000,'readonly':False},'share':False,'pin':'123456','port':8080,'ips':[],'scan':{'counts':[4]*6,'bytes':[10000000]*6,'complete':True},'tasks':[],'incoming':[]}
  else:
   path=urllib.parse.parse_qs(q.query).get('path',['/'])[0]
   if path=='/Slow':slowCalls+=1;time.sleep(1.3)
   entries=[{'name':f'Bài hát thử nghiệm số {i:03d}.flac','path':path+f'/song{i}.flac','kind':'audio','size':30000000,'modified':0} for i in range(128)]
   value={'entries':entries,'total':128,'offset':0,'bytes':3840000000}
  b=json.dumps(value,ensure_ascii=False).encode();self.send_response(200);self.send_header('Content-Type','application/json');self.send_header('Content-Length',str(len(b)));self.end_headers()
  try:self.wfile.write(b)
  except BrokenPipeError:pass
report={};mode='bench';server=ThreadingHTTPServer(('127.0.0.1',0),Handler);t=threading.Thread(target=server.serve_forever,daemon=True);t.start()
with tempfile.TemporaryDirectory() as td:
 app=Path(td);(app/'data').mkdir();(app/'assets').symlink_to(R/'assets');ready=app/'data/ready';ready.write_text(str(server.server_port)+'\ntest\n8080\n');env=os.environ|{'SDL_VIDEODRIVER':'dummy','SDL_AUDIODRIVER':'dummy','NXT_FILE_READY':str(ready)}
 emulator=[str(sdk/'qemu-aarch64-static'),'-L',str(sdk/'aarch64-linux-gnu-7.5.0-linaro/aarch64-linux-gnu/libc'),'-E','LD_LIBRARY_PATH='+str(sdk/'sdl-dummy/lib')]
 for name,exe in [('v0.2',root/'v03-sdk/nxt-file-v02-bench'),('v0.3',R/'build/nxt-file.elf')]:
  if not exe.exists():continue
  p=subprocess.run(emulator+[str(exe),'--screen','files','--bench-frames','50'],cwd=app,env=env,text=True,capture_output=True,timeout=60);assert p.returncode==0,(p.stdout,p.stderr);m=re.search(r'avg_ms=([\d.]+) max_ms=([\d.]+)',p.stdout);assert m,p.stdout;report[name]={'avg_render_ms':float(m[1]),'max_render_ms':float(m[2]),'scope':'same ARM64 QEMU software raster test, not physical handheld FPS'}
 mode='probe';stateCalls=0;p=subprocess.run([str(R/'build/nxt-file-host'),'--screen','files','--probe-io'],cwd=app,env=env,text=True,capture_output=True,timeout=15);assert p.returncode==0,(p.stdout,p.stderr);m=re.search(r'avg_ms=([\d.]+) max_ms=([\d.]+)',p.stdout);assert m,p.stdout;assert slowCalls>=1;maximum=float(m[2]);assert maximum<200,maximum;report['input_while_directory_backend_stalls_1300ms']={'steps':120,'avg_action_and_draw_ms':float(m[1]),'max_action_and_draw_ms':maximum,'scope':'host native frontend with background I/O; fake backend delay; not controller latency on hardware'}
server.shutdown();server.server_close();(R/'build/performance.json').write_text(json.dumps(report,indent=2));print(json.dumps(report,indent=2))
