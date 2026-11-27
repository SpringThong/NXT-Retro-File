#!/usr/bin/env python3
"""Native render/input/async control checks; these are not handheld FPS or Wi-Fi speed."""
from pathlib import Path
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
import argparse,json,os,re,subprocess,tempfile,threading,time
R=Path(__file__).resolve().parents[1]
p=argparse.ArgumentParser();p.add_argument('--qemu');p.add_argument('--sysroot');p.add_argument('--sdl');a=p.parse_args()
mode='render';slow_calls=0;commands=0
class Handler(BaseHTTPRequestHandler):
 def log_message(self,*x):pass
 def do_POST(self):
  global commands
  length=int(self.headers.get('Content-Length','0'));body=self.rfile.read(length)
  if self.path=='/native/receive':
   assert json.loads(body)['action']=='cancel';commands+=1;time.sleep(1.2)
  self.send_response(200);self.end_headers();self.wfile.write(b'{"ok":true}')
 def do_GET(self):
  global slow_calls
  if self.path=='/native/state':value={'revision':0,'disk':{'total':64000000000,'free':32000000000,'available':32000000000,'readonly':False},'share':False,'pin':'123456','port':8080,'ips':[],'scan':{'counts':[4]*6,'bytes':[10000000]*6,'complete':True},'tasks':[],'incoming':[]}
  else:
   if 'path=%2FSlow' in self.path or 'path=/Slow' in self.path:slow_calls+=1;time.sleep(1.3)
   entries=[{'name':f'Bài hát thử nghiệm số {i:03d}.flac','path':f'/Music/song{i}.flac','kind':'audio','size':30000000,'modified':0} for i in range(128)]
   value={'entries':entries,'total':128,'bytes':3840000000}
  data=json.dumps(value,ensure_ascii=False).encode();self.send_response(200);self.send_header('Content-Type','application/json');self.send_header('Content-Length',str(len(data)));self.end_headers()
  try:self.wfile.write(data)
  except BrokenPipeError:pass
server=ThreadingHTTPServer(('127.0.0.1',0),Handler);thread=threading.Thread(target=server.serve_forever,daemon=True);thread.start();report={}
try:
 with tempfile.TemporaryDirectory(prefix='nxt-perf-') as td:
  app=Path(td);(app/'data').mkdir();(app/'assets').symlink_to(R/'assets');ready=app/'data/ready';ready.write_text(f'{server.server_port}\nfixture\n8080\n');env=os.environ|{'SDL_VIDEODRIVER':'dummy','SDL_AUDIODRIVER':'dummy','NXT_FILE_READY':str(ready)}
  def run(command,flags):
   proc=subprocess.run(command+['--screen','files']+flags,cwd=app,env=env,capture_output=True,text=True,timeout=40);assert proc.returncode==0,(proc.stdout,proc.stderr);return proc.stdout
  host=[str(R/'build/nxt-file-host')]
  targets=[('host',host)]
  if a.qemu:targets.append(('ARM64 QEMU',[a.qemu,'-L',a.sysroot,'-E','LD_LIBRARY_PATH='+a.sdl,str(R/'build/nxt-file.elf')]))
  for name,command in targets:
   out=run(command,['--bench-frames','80']);m=re.search(r'avg_ms=([\d.]+) max_ms=([\d.]+)',out);assert m,out
   report[name]={'avg_render_ms':float(m[1]),'max_render_ms':float(m[2]),'scope':'software raster benchmark, not physical handheld FPS'}
  for name,flag in [('directory_stall','--probe-io'),('control_stall','--probe-command')]:
   out=run(host,[flag]);m=re.search(r'input_probe steps=120 avg_ms=([\d.]+) max_ms=([\d.]+)',out);assert m,out
   assert float(m[2])<200,out
   report[name]={'avg_input_draw_ms':float(m[1]),'max_input_draw_ms':float(m[2]),'backend_directory_delay_ms':1300,'scope':'host UI with intentionally delayed private API'}
   if name=='control_stall':
    q=re.search(r'command_probe accepted=1 queue_ms=([\d.]+)',out);assert q and float(q[1])<20 and commands==1,(out,commands);report[name]|={'queue_ms':float(q[1]),'backend_control_delay_ms':1200,'pending_command_drained_on_exit':True}
  assert slow_calls>=1,slow_calls
finally:server.shutdown();server.server_close();thread.join()
(R/'build/performance-native.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n');print(json.dumps(report,ensure_ascii=False,indent=2))
