#!/usr/bin/env python3
"""Generic ZIP and RAR extraction through the exact compiled ARM64 worker."""
from pathlib import Path
import tempfile,subprocess,os,time,json,urllib.request,zipfile,hashlib
R=Path(__file__).resolve().parents[1];root=R.parents[1];sdk=root/'v02-sdk';command=json.loads(os.getenv('NXT_TEST_WORKER_COMMAND','null')) or [str(sdk/'qemu-aarch64-static'),str(R/'build/nxt-file-worker')];report={}
with tempfile.TemporaryDirectory() as td:
 d=Path(td);card=d/'card';(card/'Downloads').mkdir(parents=True);(card/'Output').mkdir();data=d/'data';data.mkdir();ready=data/'ready';p=subprocess.Popen(command+['-root',str(card),'-data',str(data),'-ready',str(ready),'-port','0'],stderr=subprocess.PIPE)
 try:
  for _ in range(150):
   if ready.exists():break
   if p.poll() is not None:raise RuntimeError(p.stderr.read().decode())
   time.sleep(.03)
  port,token,_=ready.read_text().split()
  def api(route,body=None):
   q=urllib.request.Request('http://127.0.0.1:'+port+route,data=json.dumps(body).encode() if body is not None else None,headers={'X-NXT-Token':token,'Content-Type':'application/json'});return json.load(urllib.request.urlopen(q,timeout=10))
  def extract(name):
   job=api('/api/extract',{'path':'/Downloads/'+name,'dest':'/Output'})['id']
   for _ in range(500):
    task=next(t for t in api('/native/state')['tasks'] if t['id']==job)
    if task['state'] in ['done','error']:break
    time.sleep(.02)
   assert task['state']=='done',(name,task)
  expected=json.loads((R/'tests/fixtures/rar-reference.json').read_text())
  for name,files in expected.items():
   (card/'Downloads'/name).write_bytes((R/'tests/fixtures'/name).read_bytes());extract(name);folder=card/'Output'/name.removesuffix('.rar')
   for rel,reference in files.items():
    data=(folder/rel).read_bytes();assert len(data)==reference['size'] and hashlib.sha256(data).hexdigest()==reference['sha256']
   report[name]='passed — SHA-256 matches independent libarchive output'
  name='ordinary-data.zip';files={'Tài liệu/sample.pdf':(R/'tests/fixtures/sample.pdf').read_bytes(),'Sách/sample.epub':(R/'tests/fixtures/sample.epub').read_bytes(),'Ảnh và ghi chú/readme.txt':'Dữ liệu thường, không có gói ứng dụng NXT'.encode()}
  with zipfile.ZipFile(card/'Downloads'/name,'w',compression=zipfile.ZIP_DEFLATED) as z:
   for rel,data in files.items():z.writestr(rel,data)
  extract(name)
  for rel,data in files.items():assert (card/'Output/ordinary-data'/rel).read_bytes()==data
  report[name]='passed — generic UTF-8 folders/PDF/EPUB/text, byte-for-byte comparison'
 finally:p.terminate();p.wait(timeout=8)
(R/'build/archives-arm64.json').write_text(json.dumps(report,ensure_ascii=False,indent=2));print(json.dumps(report,ensure_ascii=False,indent=2))
