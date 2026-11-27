#!/usr/bin/env python3
"""Real loopback uploads, restart-resume and download verification; no hardware claim."""
from pathlib import Path
import tempfile,subprocess,os,time,json,urllib.request,http.cookiejar,hashlib,signal
R=Path(__file__).resolve().parents[1]
report={"scope":"loopback filesystem integration only; not a Brick Pro Wi-Fi benchmark"}
with tempfile.TemporaryDirectory() as td:
 card=Path(td)/'card';card.mkdir();(card/'Downloads').mkdir();data=Path(td)/'data';data.mkdir();ready=data/'ready'
 def launch():
  global proc,port,token,lan,client
  if ready.exists():ready.unlink()
  command=json.loads(os.environ.get('NXT_TEST_WORKER_COMMAND','null')) or [str(R/'build/nxt-file-worker-host')]
  proc=subprocess.Popen(command+['-root',str(card),'-data',str(data),'-port','0','-ready',str(ready)],stdout=subprocess.DEVNULL,stderr=subprocess.PIPE)
  for _ in range(100):
   if ready.exists():break
   if proc.poll() is not None:raise RuntimeError(proc.stderr.read().decode())
   time.sleep(.02)
  port,token,lan=ready.read_text().split();client=urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
  api('/native/share',{'enabled':True},native=True)
  st=api('/native/state',native=True);api('/auth',{'pin':st['pin']})
 def api(route,body=None,native=False,ticket='',method=None):
  h={'Content-Type':'application/json','X-NXT-Request':'1'}
  if native:h['X-NXT-Token']=token
  if ticket:h['X-NXT-Upload']=ticket
  b=body if isinstance(body,bytes) else json.dumps(body).encode() if body is not None else None
  q=urllib.request.Request('http://127.0.0.1:'+(port if native else lan)+route,data=b,headers=h,method=method)
  with client.open(q,timeout=30) as res:return json.load(res)
 launch()
 try:
  size=64*1024*1024;chunk=os.urandom(1024*1024);expected=hashlib.sha256(chunk*64).hexdigest()
  start=time.perf_counter();v=api('/api/uploads',{'name':'transfer64.bin','dest':'/Downloads','size':size,'fingerprint':'test-64'});uid,ticket=v['upload']['id'],v['ticket'];api('/native/receive',{'id':uid,'accept':True},native=True)
  for off in range(0,size,len(chunk)):api('/api/uploads/'+uid+'?offset='+str(off),chunk,ticket=ticket,method='PUT')
  result=api('/api/uploads/'+uid+'?finish=1&sha256=1',{},ticket=ticket)
  elapsed=time.perf_counter()-start
  assert result['sha256']==expected
  with client.open('http://127.0.0.1:'+lan+'/api/download?path=/Downloads/transfer64.bin') as f:
   digest=hashlib.sha256()
   while b:=f.read(1024*1024):digest.update(b)
  assert digest.hexdigest()==expected
  report['upload_download_64MiB_sha256']='passed';report['loopback_upload_seconds_including_sha256']=round(elapsed,3);report['loopback_MiB_per_s']=round(64/elapsed,2)
  v=api('/api/uploads',{'name':'restart.bin','dest':'/Downloads','size':len(chunk)*2,'fingerprint':'restart'});uid,ticket=v['upload']['id'],v['ticket'];api('/native/receive',{'id':uid,'accept':True},native=True);api('/api/uploads/'+uid+'?offset=0',chunk,ticket=ticket,method='PUT')
  proc.terminate();proc.wait(timeout=8);launch()
  v=api('/api/uploads',{'name':'restart.bin','dest':'/Downloads','size':len(chunk)*2,'fingerprint':'restart','resume_id':uid,'ticket':ticket});assert v['upload']['offset']==len(chunk)
  api('/api/uploads/'+uid+'?offset='+str(len(chunk)),chunk,ticket=ticket,method='PUT');v=api('/api/uploads/'+uid+'?finish=1',{},ticket=ticket);assert v['state']=='done';assert (card/'Downloads/restart.bin').read_bytes()==chunk*2
  report['worker_restart_resume']='passed'
 finally:
  proc.terminate();proc.wait(timeout=8)
(R/('build/'+os.environ.get('NXT_TEST_REPORT','transfer-report.json'))).write_text(json.dumps(report,ensure_ascii=False,indent=2))
print(json.dumps(report,ensure_ascii=False))
