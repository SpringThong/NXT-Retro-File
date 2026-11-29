#!/usr/bin/env python3
"""Native UI proof for complete notes, scrolling, confirmation and original QR."""
from pathlib import Path
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
from PIL import Image
import hashlib,json,os,re,subprocess,tempfile,threading
R=Path(__file__).resolve().parents[1]
def main():
 notes='BẢN CẬP NHẬT 1.3\n\nTHAY ĐỔI ĐẦU\n'+''.join(f'{i}. Sửa lỗi tiếng Việt, quản lý tệp và cập nhật OTA. Nội dung đầy đủ của mục {i}.\n' for i in range(1,81))+'\nTHAY ĐỔI CUỐI — KHÔNG BỊ CẮT\n'
 ota={'state':'available','current':'1.2','latest':'1.3','rom':'NX Redux','repository':'SpringThong/NXT-Retro-File','published':'2026-11-28T10:30:00Z','notes':notes,'message':'Có bản mới. Đọc thay đổi trước khi cập nhật.','error':'','size':12345678,'done':0,'available':True}
 class Handler(BaseHTTPRequestHandler):
  def log_message(self,*a):pass
  def do_GET(self):
   if self.path=='/native/wired':v={'available':True,'connected':True,'message':'Phát hiện ADB của ROM. Cắm cáp dữ liệu và chạy script trên PC.','device_port':8080}
   elif self.path=='/native/state':v={'revision':0,'disk':{'total':32000000000,'free':20000000000,'available':19000000000,'readonly':False},'share':False,'pin':'123456','port':8080,'ips':[],'incoming':[],'tasks':[],'scan':{'counts':[0]*6,'bytes':[0]*6,'complete':True,'files':0},'ota':ota}
   else:v={'entries':[],'total':0,'bytes':0}
   body=json.dumps(v,ensure_ascii=False).encode();self.send_response(200);self.send_header('Content-Type','application/json');self.send_header('Content-Length',str(len(body)));self.end_headers();self.wfile.write(body)
  def do_POST(self):self.send_response(200);self.end_headers();self.wfile.write(b'{"ok":true}')
 server=ThreadingHTTPServer(('127.0.0.1',0),Handler);thread=threading.Thread(target=server.serve_forever,daemon=True);thread.start()
 out=R/os.getenv('NXT_TEST_PREVIEWS','build/previews');out.mkdir(parents=True,exist_ok=True);report={}
 try:
  with tempfile.TemporaryDirectory(prefix='nxt-ota-ui-') as td:
   app=Path(td);(app/'assets').symlink_to(R/'assets');(app/'vendor').symlink_to(R/'vendor');(app/'data').mkdir();ready=app/'data/ready';ready.write_text(f'{server.server_port}\nfixture\n')
   env=os.environ|{'NXT_FILE_READY':str(ready),'SDL_VIDEODRIVER':'dummy','SDL_AUDIODRIVER':'dummy'}
   def run(name,actions):
    (app/'data/preferences.json').unlink(missing_ok=True)
    result=subprocess.run((json.loads(os.environ['NXT_TEST_FRONTEND_COMMAND']) if os.getenv('NXT_TEST_FRONTEND_COMMAND') else [str(R/'build/nxt-file-host')])+['--actions',actions,'--snapshot',str(out/(name+'.bmp'))],cwd=app,env=env,capture_output=True,text=True,timeout=12)
    assert result.returncode==0,(name,result.stdout,result.stderr)
    with Image.open(out/(name+'.bmp')) as im:assert im.size==tuple(json.loads(os.getenv('NXT_TEST_RESOLUTION','[1024,768]')));im.save(out/(name+'.png'))
    report[name]=result.stdout.strip();return result.stdout
   begin='menu,'+','.join(['down']*6)+',a'
   first=run('ota_release_notes',begin);last=run('ota_release_notes_last',begin+','+','.join(['r1']*40))
   a=re.search(r'ota_note_lines=(\d+) ota_scroll=(\d+)',first);b=re.search(r'ota_note_lines=(\d+) ota_scroll=(\d+)',last)
   assert a and b and int(a[1])>=84 and int(a[2])==0 and int(b[2])==int(b[1])-10,(first,last)
   report['long_notes_scrolling']=True
   ota['notes']='<&>\n'*32768
   maximal=run('ota_max_notes',begin)
   assert 'ota_notes_bytes=131072' in maximal,maximal
   report['maximum_notes_complete']=True
   ota['notes']=notes
   ota['state']='ready';run('ota_install_confirm',begin+',a')
   info='menu,'+','.join(['down']*7)+',a'
   assert 'modal=23' in run('about_author',info)
   run('about_donate',info+',r1');run('about_donate_zoom',info+',r1,x')
   expected=(R/'packaging/donate-qr.sha256').read_text().strip();got=hashlib.sha256((R/'assets/donate-qr.png').read_bytes()).hexdigest();assert expected==got
   assert 'modal=24' in run('usb_windows','left,down,down,a,x')
   report['usb_windows_screen']=True
   report['about_qr_original_bytes']=True;report['donate_qr_sha256']=got
 finally:server.shutdown();server.server_close();thread.join()
 (R/os.getenv('NXT_OTA_REPORT','build/ota-native.json')).write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n');print(json.dumps(report,ensure_ascii=False,indent=2))
if __name__=='__main__':main()
