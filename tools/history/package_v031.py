#!/usr/bin/env python3
"""Package the 0.3.1 task-controls fix after its current regression checks."""
from pathlib import Path
import hashlib,json,os,re,shutil,subprocess,zipfile
R=Path(__file__).resolve().parents[1]
OUT=Path(os.environ.get('NXT_RELEASE_DIR',R.parent/'release')).resolve()
OUT.mkdir(parents=True,exist_ok=True)
VERSION='0.3.1'; PREFIX='Tools/NXT Retro File.pak/'
def readjson(name):return json.loads((R/'build'/name).read_text())
def sha(data):return hashlib.sha256(data).hexdigest()
assert re.search(r'^ok\s+nxtretrofile/worker', (R/'build/tests-race.log').read_text(),re.M)
assert not (R/'build/vet.log').read_text().strip()
controls_host=readjson('native-smoke-host.json');controls_arm=readjson('native-smoke-arm.json')
for controls in [controls_host,controls_arm]:
 for n in ['folder_task_options','folder_pause','folder_resume','folder_cancel','wifi_task_options','wifi_pause','wifi_cancel_paused','wifi_cancel_pending','copy_task_options','copy_cancel_paused']:
  assert n in controls and 'native_startup=ok' in controls[n],n
assert 'Traceback' not in (R/'build/native-smoke-arm.log').read_text()
web=readjson('web-e2e.json');web_controls=readjson('task-controls-web.json')
assert web['folder_single_approval']=='passed' and not web['javascript_errors']
assert all(v=='passed' for k,v in web_controls.items() if k!='javascript_errors') and not web_controls['javascript_errors']
for n in ['web-e2e-errors.log','task-controls-web-errors.log']:assert not (R/'build'/n).read_text().strip(),n
transfer=readjson('transfer-arm64-qemu-report.json')
for name in ['build/nxt-file.elf','build/nxt-file-worker','vendor/player/libnxt-file-player.so','vendor/doc/libnxt-file-doc.so']:
 data=(R/name).read_bytes();assert data[:4]==b'\x7fELF' and int.from_bytes(data[18:20],'little')==183,name
 if not name.endswith('worker'):
  versions=set(re.findall(r'GLIBC_([0-9.]+)',subprocess.check_output(['readelf','-V',str(R/name)],text=True)))
  assert versions and max(tuple(map(int,v.split('.'))) for v in versions)<=(2,17),(name,versions)
subprocess.run(['sh','-n',str(R/'launch.sh')],check=True)
files={n:(R/n).read_bytes() for n in ['launch.sh','check-startup.sh','pak.json','icon.png','HUONG_DAN_VI.md','LICENSE']}
for n,p in [('nxt-file.elf','build/nxt-file.elf'),('nxt-file-worker','build/nxt-file-worker'),('lib/libnxt-file-player.so','vendor/player/libnxt-file-player.so'),('lib/libnxt-file-doc.so','vendor/doc/libnxt-file-doc.so')]:files[n]=(R/p).read_bytes()
for n in ['sans.ttf','sans-bold.ttf','symbols.ttf','icons.bmp']:files['assets/'+n]=(R/'assets'/n).read_bytes()
for p in sorted((R/'licenses').iterdir()):
 if p.is_file():files['licenses/'+p.name]=p.read_bytes()
files['data/README.txt']='Giữ dữ liệu cũ của bạn khi nâng cấp lên v0.3.1. App tự tạo cấu hình và nhật ký tại đây.\n'.encode()
info=json.loads((R/'build-info.json').read_text())
info.update(version=VERSION,previous_version='0.3',frontend_sha256=sha(files['nxt-file.elf']),worker_sha256=sha(files['nxt-file-worker']),features_added=['Explicit pause/resume/cancel menu for copy, move and Wi-Fi file/folder transfers','Terminal cancellation with partial-upload cleanup and no stale progress','Companion page clears canceled transfer turns'],actual_handheld_tested=False)
validation={'version':VERSION,'worker_test_count':len(re.findall(r'^func Test', ''.join(p.read_text() for p in (R/'worker').glob('*test.go')),re.M)),'worker_race_detector':'passed','go_vet':'passed','native_controls_host':controls_host,'native_controls_arm64_qemu':controls_arm,'browser_folder_integration':web,'browser_task_controls':web_controls,'transfer_arm64_qemu':transfer,'shell_syntax':'passed','javascript_syntax':'passed','actual_handheld_tested':False,'notes':'Native ARM64 control checks use QEMU and a test-only dummy SDL library that is not shipped. Physical buttons, panel and Wi-Fi remain untested. Historical 0.3 evidence is retained under docs/baseline-v0.3; unchanged media/document plugins were not rebuilt.'}
for n,v in [('build-info.json',info),('validation.json',validation)]:
 data=(json.dumps(v,ensure_ascii=False,indent=2)+'\n').encode();(R/n).write_bytes(data);files[n]=data
files['checksums.sha256']=''.join(sha(data)+'  '+n+'\n' for n,data in sorted(files.items()) if not n.startswith('data/')).encode()
for n in ['tests-race.log','vet.log','native-smoke-host.json','native-smoke-arm.json','native-smoke-arm.log','web-e2e.json','task-controls-web.json','transfer-arm64-qemu-report.json']:
 shutil.copyfile(R/'build'/n,R/'docs'/n)
for n in ['folder_task_options','wifi_task_options','copy_task_options']:
 shutil.copyfile(R/'build/previews'/f'{n}.png',R/'docs'/f'native_{n}.png')
def add(z,name,data,executable=False):
 zi=zipfile.ZipInfo(name,date_time=(2026,11,27,0,0,0));zi.create_system=3;zi.external_attr=(0o100755 if executable else 0o100644)<<16;zi.compress_type=zipfile.ZIP_DEFLATED;z.writestr(zi,data)
installer=OUT/f'NXT_Retro_File_v{VERSION}_BrickPro_NXRedux.zip'
install_text='''NXT Retro File v0.3.1 — TrimUI Brick Pro / NX Redux

Thoát NXT Retro File trước khi thay tệp.
Giải nén ZIP, chép thư mục Tools vào gốc thẻ, đồng ý thay thế tệp ứng dụng.
Giữ nguyên thư mục Tools/NXT Retro File.pak/data của bạn.
Mở Tools → NXT Retro File; thanh trên phải ghi v0.3.1.

START → chọn tác vụ → A hoặc Y → chọn Tạm dừng / Tiếp tục hoặc Hủy tác vụ.
Hủy sẽ dừng hẳn và bỏ tiến trình khỏi danh sách; không còn kẹt Tạm dừng.
File Wi-Fi đang tải dở được xóa. File đã hoàn tất được giữ lại.
Hủy di chuyển không hoàn tác các mục đã di chuyển xong.
Với Wi-Fi, sau khi tiếp tục trên Brick, bấm Tiếp tục tệp đang gửi trên web nếu cần.
Khi hủy, trang web kết thúc lượt gửi; muốn gửi lại hãy chọn tệp từ đầu.

Bản này đã kiểm thử tự động và giả lập ARM64; chưa thử trực tiếp trên Brick Pro.
Hướng dẫn đầy đủ: HUONG_DAN_VI.md trong thư mục app.
'''
with zipfile.ZipFile(installer,'w',compresslevel=6) as z:
 add(z,'CAI_DAT.txt',install_text.encode())
 for n,data in files.items():add(z,PREFIX+n,data,n in ['launch.sh','check-startup.sh','nxt-file.elf','nxt-file-worker'])
with zipfile.ZipFile(installer) as z:
 assert z.testzip() is None
 for row in z.read(PREFIX+'checksums.sha256').decode().splitlines():
  digest,n=row.split('  ',1);assert sha(z.read(PREFIX+n))==digest
 assert [n for n in z.namelist() if n.startswith(PREFIX+'data/')]==[PREFIX+'data/README.txt']
 assert not any(any(k in n for k in ['worker.ready','preferences.json','uploads.json','trash.json','libSDL2','libc.so','ld-linux']) for n in z.namelist())
source=OUT/f'NXT_Retro_File_v{VERSION}_Source.zip';top=f'NXT_Retro_File_v{VERSION}_Source/'
with zipfile.ZipFile(source,'w',compresslevel=6) as z:
 for n in ['README.md','HUONG_DAN_VI.md','LICENSE','go.mod','go.sum','pak.json','launch.sh','check-startup.sh','icon.png','build-info.json','validation.json']:
  add(z,top+n,(R/n).read_bytes(),n.endswith('.sh'))
 for folder in ['src','worker','assets','licenses','vendor','tools','tests','docs']:
  for p in sorted((R/folder).rglob('*')):
   if p.is_file() and '__pycache__' not in p.parts and p.suffix!='.pyc':
    add(z,top+p.relative_to(R).as_posix(),p.read_bytes(),p.suffix in ['.sh','.py'])
with zipfile.ZipFile(source) as z:assert z.testzip() is None
for p in [installer,source]:print(json.dumps({'path':str(p),'bytes':p.stat().st_size,'sha256':sha(p.read_bytes())}))
