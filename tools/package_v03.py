#!/usr/bin/env python3
"""Package verified ARM64 artifacts, excluding development/user state."""
from pathlib import Path
import zipfile,hashlib,json,shutil,subprocess,re,os
R=Path(__file__).resolve().parents[1];out=R.parent/'release';out.mkdir(exist_ok=True)
version='0.3';prefix='Tools/NXT Retro File.pak/'
for name in ['build/nxt-file.elf','build/nxt-file-worker','vendor/player/libnxt-file-player.so','vendor/doc/libnxt-file-doc.so']:
 data=(R/name).read_bytes();assert data[:4]==b'\x7fELF' and int.from_bytes(data[18:20],'little')==183,name
 if not name.endswith('worker'):
  symbols=subprocess.check_output(['readelf','-V',str(R/name)],text=True);versions=set(re.findall(r'GLIBC_([0-9.]+)',symbols));assert versions and max(tuple(map(int,v.split('.'))) for v in versions)<=(2,17),(name,versions)
assert 'ok ' in (R/'build/tests-race.log').read_text();assert not (R/'build/vet.log').read_text().strip()
web=json.loads((R/'build/web-e2e.json').read_text());assert web['folder_single_approval']=='passed' and not web['javascript_errors'];assert not (R/'build/web-e2e-errors.log').read_text().strip()
controls=json.loads((R/'build/native-smoke.json').read_text());assert len(controls)>=25
for name in ['delete_choice','delete_permanent_confirm','trash_list','trash_one_confirm','trash_empty_confirm','trash_empty_execute']:assert name in controls
documents=json.loads((R/'build/documents-native.json').read_text());assert len(documents)==10
archives=json.loads((R/'build/archives-arm64.json').read_text());assert len(archives)==4 and all(v.startswith('passed') for v in archives.values())
performance=json.loads((R/'build/performance.json').read_text());assert performance['v0.3']['avg_render_ms']<performance['v0.2']['avg_render_ms']
media=json.loads((R/'build/media-smoke.json').read_text());assert len(media)==4 and all(v['returncode']==0 and 'opened in' in v['log'] for v in media.values())
files={n:(R/n).read_bytes() for n in ['launch.sh','check-startup.sh','pak.json','icon.png','HUONG_DAN_VI.md','LICENSE']}
files['nxt-file.elf']=(R/'build/nxt-file.elf').read_bytes();files['nxt-file-worker']=(R/'build/nxt-file-worker').read_bytes();files['lib/libnxt-file-player.so']=(R/'vendor/player/libnxt-file-player.so').read_bytes()
files['lib/libnxt-file-doc.so']=(R/'vendor/doc/libnxt-file-doc.so').read_bytes()
for n in ['sans.ttf','sans-bold.ttf','symbols.ttf','icons.bmp']:files['assets/'+n]=(R/'assets'/n).read_bytes()
for p in (R/'licenses').iterdir():
 if p.is_file():files['licenses/'+p.name]=p.read_bytes()
files['data/README.txt']='App tự tạo cấu hình và log tại đây. Khi nâng từ v0.1 hoặc v0.2 lên v0.3, giữ dữ liệu của bạn. Không chép phiên riêng cho người khác.\n'.encode()
info={'app':'NXT Retro File','version':version,'rom':'NX Redux','device':'TrimUI Brick Pro','architecture':'aarch64','ui_reference':'Demo 02, enlarged for physical display','physical_canvas':[1024,768],'logical_layout':[640,480],'native_glibc_max':'2.17','worker_static':True,'external_nxt_core_required':False,'frontend_sha256':hashlib.sha256(files['nxt-file.elf']).hexdigest(),'worker_sha256':hashlib.sha256(files['nxt-file-worker']).hexdigest(),'player_sha256':hashlib.sha256(files['lib/libnxt-file-player.so']).hexdigest(),'document_engine_sha256':hashlib.sha256(files['lib/libnxt-file-doc.so']).hexdigest(),'document_engine':'MuPDF 1.28.3','rar_decoder':'rardecode v2.4.5','features_added':['Full Vietnamese navigation labels','PDF / EPUB reader','Generic ZIP / RAR browser and extraction','Permanent deletion / trash purge','Background I/O and raster caches'],'actual_handheld_tested':False}
validation={'worker_tests':len(re.findall(r'^func Test', ''.join(p.read_text() for p in (R/'worker').glob('*test.go')),re.M)),'race_detector':'passed','go_vet':'passed','arm64_native_control_and_preview_checks':controls,'documents_arm64_qemu':documents,'archives_arm64_qemu':archives,'render_and_input_benchmarks':performance,'media_arm64_qemu':media,'browser_real_worker_integration':web,'host_transfer':json.loads((R/'build/transfer-report.json').read_text()),'arm64_qemu_transfer':json.loads((R/'build/transfer-arm64-qemu-report.json').read_text()),'javascript_syntax':'passed','shell_syntax':'passed','physical_controller_panel_audio_wifi_tested':False,'notes':'Native screenshots use fixture files. QEMU uses test-only dummy SDL/audio, not shipped. Throughput is loopback, not handheld Wi-Fi. Render timings are comparative QEMU measurements, not handheld FPS.'}
for name,value in [('build-info.json',info),('validation.json',validation)]:
 data=(json.dumps(value,ensure_ascii=False,indent=2)+'\n').encode();files[name]=data;(R/name).write_bytes(data)
files['checksums.sha256']=''.join(hashlib.sha256(data).hexdigest()+'  '+n+'\n' for n,data in sorted(files.items()) if not n.startswith('data/')).encode()
def add(z,n,data,executable=False):
 zi=zipfile.ZipInfo(n,date_time=(2026,11,8,0,0,0));zi.create_system=3;zi.external_attr=(0o100755 if executable else 0o100644)<<16;zi.compress_type=zipfile.ZIP_DEFLATED;z.writestr(zi,data)
installer=out/f'NXT_Retro_File_v{version}_BrickPro_NXRedux.zip'
with zipfile.ZipFile(installer,'w',compresslevel=6) as z:
 add(z,'CAI_DAT.txt','NXT Retro File v0.3 — NX Redux / TrimUI Brick Pro\n\nThoát app. Chép thư mục Tools trong ZIP vào gốc thẻ, đồng ý thay tệp.\nGiữ dữ liệu cũ trong Tools/NXT Retro File.pak/data. Không xóa thư mục data khi nâng.\nMở Tools → NXT Retro File. Giữ nguyên cả assets, lib, licenses và hai chương trình.\nCài đặt: MENU hoặc L1/R1 tới bánh răng.\nPDF/EPUB: A mở, L1/R1 chuyển trang, X đổi zoom/cỡ chữ, B trở về.\nZIP/RAR: A xem nội dung, X chọn nơi giải nén, Y tùy chọn.\nXóa tệp: Y → Xóa tệp / thư mục → chọn thùng rác hoặc xóa vĩnh viễn.\nThùng rác: A khôi phục, X xóa vĩnh viễn mục chọn, Y dọn hết; có bước xác nhận.\nGửi thư mục: mở web LAN → Chọn thư mục → chọn nơi nhận → xác nhận một lần trên Brick.\nHướng dẫn và giới hạn định dạng: HUONG_DAN_VI.md trong thư mục .pak.\n'.encode())
 for n,data in files.items():add(z,prefix+n,data,n in ['launch.sh','check-startup.sh','nxt-file.elf','nxt-file-worker'])
with zipfile.ZipFile(installer) as z:
 assert z.testzip() is None
 assert not any(any(k in n for k in ['worker.ready','preferences.json','uploads.json','trash.json','libSDL2','libc.so','ld-linux']) for n in z.namelist())
 for row in z.read(prefix+'checksums.sha256').decode().splitlines():
  digest,n=row.split('  ',1);assert hashlib.sha256(z.read(prefix+n)).hexdigest()==digest
 # No old mutable preference/upload state is written by the upgrade ZIP.
 assert [n for n in z.namelist() if n.startswith(prefix+'data/')]==[prefix+'data/README.txt']
docs=R/'docs';docs.mkdir(exist_ok=True)
for p in docs.glob('*'):
 if p.is_file():p.unlink()
for name in ['home','files','share','tasks','nxt','settings_dpad','settings_theme','settings_large','folder_picker','folder_receive','receive_browse','install_review','text_preview','image_preview','media-flac','media-mp4','pdf_page1','pdf_page2','pdf_zoom','epub_page1','epub_page2','epub_large','rar_browser','rar_extract_destination','rar_actions','delete_choice','delete_permanent_confirm','trash_list','trash_one_confirm','trash_empty_confirm']:
 shutil.copyfile(R/f'build/previews/{name}.png',docs/f'native_{name}.png')
for name in ['tests-race.log','vet.log','native-smoke-arm.log','native-smoke.json','documents-native.json','archives-arm64.json','performance.json','media-smoke.json','web-e2e.json','transfer-report.json','transfer-arm64-qemu-report.json']:
 shutil.copyfile(R/'build'/name,docs/name)
source=out/f'NXT_Retro_File_v{version}_Source.zip';top=f'NXT_Retro_File_v{version}_Source/'
with zipfile.ZipFile(source,'w',compresslevel=6) as z:
 for n in ['README.md','HUONG_DAN_VI.md','LICENSE','go.mod','go.sum','pak.json','launch.sh','check-startup.sh','icon.png','build-info.json','validation.json']:
  add(z,top+n,(R/n).read_bytes(),n.endswith('.sh'))
 for folder in ['src','worker','assets','licenses','vendor','tools','tests','docs']:
  for p in sorted((R/folder).rglob('*')):
   if p.is_file() and '__pycache__' not in p.parts and p.suffix!='.pyc':
    n=p.relative_to(R).as_posix();add(z,top+n,p.read_bytes(),p.suffix in ['.sh','.py'])
with zipfile.ZipFile(source) as z:assert z.testzip() is None
preview=out/f'NXT_Retro_File_v{version}_Native_UI.png';shutil.copyfile(R/'build/previews/home.png',preview)
# Create a clean install tree for the final startup/manifest checks.
verify=out/'verify-install';verify.mkdir(exist_ok=True)
with zipfile.ZipFile(installer) as z:z.extractall(verify)
for n in ['launch.sh','check-startup.sh','nxt-file.elf','nxt-file-worker']:os.chmod(verify/prefix/n,0o755)
for p in [installer,source,preview]:print(str(p),p.stat().st_size,hashlib.sha256(p.read_bytes()).hexdigest())
