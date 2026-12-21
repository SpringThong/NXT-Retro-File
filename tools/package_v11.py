#!/usr/bin/env python3
"""Stage and package NXT Retro File releases for the five Brick Pro ROM layouts."""
from pathlib import Path
from zipfile import ZipFile,ZipInfo,ZIP_DEFLATED
import argparse,hashlib,json,os,re,shutil,subprocess
R=Path(__file__).resolve().parents[1]
PROFILES=json.loads((R/'packaging/profiles.json').read_text())
VERSION=json.loads((R/'release.json').read_text())['version']
def sha(b):return hashlib.sha256(b).hexdigest()
def datajson(v):return (json.dumps(v,ensure_ascii=False,indent=2)+'\n').encode()
def manifest(app):
 rows=[]
 for p in sorted(app.rglob('*')):
  if not p.is_file():continue
  rel=p.relative_to(app).as_posix()
  if rel=='checksums.sha256' or rel.startswith('data/'):continue
  rows.append(sha(p.read_bytes())+'  '+rel+'\n')
 (app/'checksums.sha256').write_text(''.join(rows))
def stage(final=False):
 for name in ['build/nxt-file.elf','build/nxt-file-worker','vendor/player/libnxt-file-player.so','vendor/doc/libnxt-file-doc.so']:
  b=(R/name).read_bytes();assert b[:4]==b'\x7fELF' and int.from_bytes(b[18:20],'little')==183,name
  if not name.endswith('worker'):
   vers=set(re.findall(r'GLIBC_([0-9.]+)',subprocess.check_output(['readelf','-V',str(R/name)],text=True)))
   assert vers and max(tuple(map(int,v.split('.'))) for v in vers)<=(2,17),(name,vers)
 reports={}
 if final:
  assert re.search(r'^ok\s+nxtretrofile/worker',(R/'build/tests-race.log').read_text(),re.M)
  assert not (R/'build/vet.log').read_text().strip()
  for name in ['rom-launchers.json','native-smoke-host.json','arm64-programs.json','ota-native.json','performance-native.json','web-e2e.json','transfer-controls-web.json','usb-web.json','conflicts-native.json','conflicts-web.json']:
   reports[name]=json.loads((R/'build'/name).read_text())
  assert len(reports['rom-launchers.json'])==5 and all(v['cold_start'] and v['preflight'] and v['root_correct'] and v['cleanup'] and v['user_data_preserved'] and v['ota_apply_restart'] and v['ota_recovery_before_integrity'] for v in reports['rom-launchers.json'].values())
  assert 'wifi_cancel_paused' in reports['native-smoke-host.json'] and 'files_hidden_delete' in reports['native-smoke-host.json']
  assert reports['conflicts-native.json']['native_overwrite_and_apply_all'] and reports['conflicts-native.json']['native_keep_skip_cancel']
  assert reports['conflicts-web.json']['folder_merge_preserves_unmatched_data'] and reports['conflicts-web.json']['overwrite_all_SHA256'] and not reports['conflicts-web.json']['javascript_errors']
  assert reports['ota-native.json']['about_qr_original_bytes'] and reports['ota-native.json']['long_notes_scrolling'] and reports['ota-native.json']['maximum_notes_complete'] and reports['ota-native.json']['usb_windows_screen']
  assert reports['usb-web.json']['transfer_40MiB_SHA256'] and reports['usb-web.json']['PIN_required'] and reports['usb-web.json']['disable_closes_access']
  assert reports['performance-native.json']['control_stall']['pending_command_drained_on_exit']
  assert reports['web-e2e.json']['hidden_files_toggle']=='passed'
  assert not reports['web-e2e.json']['javascript_errors'] and not reports['transfer-controls-web.json']['javascript_errors']
 inventory=[]
 for profile in PROFILES:
  package=R/'build/packages'/profile['slug']
  if package.exists():shutil.rmtree(package)
  app=package/profile['app'];app.mkdir(parents=True)
  for name in ['launch.sh','check-startup.sh','icon.png','HUONG_DAN_VI.md','LICENSE','ota.json']:shutil.copyfile(R/name,app/name)
  for dest,source in [('nxt-file.elf','build/nxt-file.elf'),('nxt-file-worker','build/nxt-file-worker'),('lib/libnxt-file-player.so','vendor/player/libnxt-file-player.so'),('lib/libnxt-file-doc.so','vendor/doc/libnxt-file-doc.so')]:
   (app/dest).parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(R/source,app/dest)
  (app/'assets').mkdir()
  for name in ['sans.ttf','sans-bold.ttf','symbols.ttf','icons.bmp','cacert.pem','donate-qr.png','release-notes.txt']:shutil.copyfile(R/'assets'/name,app/'assets'/name)
  shutil.copytree(R/'licenses',app/'licenses')
  (app/'rom.conf').write_text("NXT_FILE_ROM='"+profile['rom']+"'\nNXT_ROM_KEY='"+profile['key']+"'\n")
  pak={'name':'NXT Retro File','version':VERSION,'description':'File manager and Wi-Fi transfers for TrimUI Brick Pro','author':'Nguyễn Xuân Thông','rom':profile['rom'],'platform':'tg5040' if profile['key'] in ['nxredux','nextui'] else 'tg4040','launch':'launch.sh','icon':'icon.png'}
  (app/'pak.json').write_bytes(datajson(pak))
  if profile['key']=='stock':
   (app/'config.json').write_bytes(datajson({'label':'NXT Retro File','icon':'icon.png','iconsel':'icon.png','icontop':'icon.png','launch':'launch.sh','description':'Quan ly tep va truyen Wi-Fi'}))
  if profile['key']=='muos':
   shutil.copyfile(R/'packaging/mux_launch.sh',app/'mux_launch.sh')
   (app/'glyph').mkdir();shutil.copyfile(R/'icon.png',app/'glyph/nxt_file.png')
   (app/'mux_lang.ini').write_text('[full]\nEnglish=NXT Retro File\nVietnamese=NXT Retro File\n\n[grid]\nEnglish=NXT File\nVietnamese=NXT File\n\n[help]\nEnglish=File manager and Wi-Fi transfers\nVietnamese=Quan ly tep va truyen Wi-Fi\n')
  if profile['key']=='knulli':
   wrapper=package/profile['entry'];wrapper.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(R/'packaging/knulli.sh',wrapper)
  (app/'data').mkdir();(app/'data/README.txt').write_text('Giữ nguyên dữ liệu của bạn khi cập nhật. Không chép nhật ký hoặc phiên riêng vào gói phát hành.\n')
  info={'app':'NXT Retro File','version':VERSION,'base':'0.3.1-Fix1','rom':profile['rom'],'device':'TrimUI Brick Pro TG4040','architecture':'aarch64','app_path':profile['app'],'entry_path':profile['entry'],'frontend_sha256':sha((app/'nxt-file.elf').read_bytes()),'worker_sha256':sha((app/'nxt-file-worker').read_bytes()),'glibc_max':'2.17','worker_static':True,'physical_canvas':[1024,768],'actual_handheld_tested':False}
  validation={'version':VERSION,'rom':profile['rom'],'status':'validated' if final else 'candidate','reports':reports,'physical_handheld_tested':False,'notes':'Base Fix1 was confirmed working by the user on NX Redux. These '+VERSION+' per-ROM packages have software/fixture checks; physical firmware behavior remains to be tested. No SDK libc, loader or SDL is shipped.'}
  (app/'build-info.json').write_bytes(datajson(info));(app/'validation.json').write_bytes(datajson(validation))
  for p in app.rglob('*'):
   if p.is_file():p.chmod(0o755 if p.name in ['nxt-file.elf','nxt-file-worker'] or p.suffix=='.sh' else 0o644)
  entry=package/profile['entry'];entry.chmod(0o755)
  for p in package.rglob('*.sh'):subprocess.run(['sh','-n',str(p)],check=True)
  manifest(app)
  location='gốc phân vùng SHARE (tức /userdata trên máy)' if profile['key']=='knulli' else 'gốc thẻ nhớ'
  extra='Mở Apps trên Stock.\n' if profile['key']=='stock' else 'Mở Applications trên muOS.\n' if profile['key']=='muos' else 'Cập nhật danh sách game, mở Ports → NXT Retro File.\n' if profile['key']=='knulli' else 'Mở Tools → NXT Retro File.\n'
  (package/'CAI_DAT.txt').write_text('NXT Retro File '+VERSION+' — '+profile['rom']+' / TrimUI Brick Pro\n\nThoát app trước khi cập nhật. Giải nén toàn bộ gói vào '+location+'.\nĐường dẫn sau khi chép: '+profile['entry']+'\n'+extra+'Giữ nguyên thư mục '+profile['app']+'/data của bạn.\nKhông đổi tên hoặc tách các tệp trong gói; checksums.sha256 kiểm tra gói khi mở.\nGiữ bản sửa khởi động Fix1 và Tạm dừng / Tiếp tục / Hủy.\nCác gói '+VERSION+' chưa được thử trực tiếp trên tất cả ROM của máy thật.\n')
  inventory.append(profile|{'package_root':str(package)})
 (R/'build/packages.json').write_bytes(datajson(inventory))
 return inventory

def add(z,name,data,mode):
 i=ZipInfo(name,date_time=(2026,11,28,0,0,0));i.create_system=3;i.external_attr=(0o100000|mode)<<16;i.compress_type=ZIP_DEFLATED;z.writestr(i,data)

def main():
 p=argparse.ArgumentParser();p.add_argument('--stage',action='store_true');p.add_argument('--out',type=Path,default=R.parent/'release');a=p.parse_args()
 inventory=stage(not a.stage)
 if a.stage: print(json.dumps({'staged':[x['entry'] for x in inventory]}));return
 a.out.mkdir(parents=True,exist_ok=True)
 for profile in inventory:
  package=Path(profile['package_root']);out=a.out/f"NXT_Retro_File_v{VERSION}_BrickPro_{profile['slug']}.zip"
  with ZipFile(out,'w',compresslevel=6) as z:
   for file in sorted(package.rglob('*')):
    if file.is_file():add(z,file.relative_to(package).as_posix(),file.read_bytes(),file.stat().st_mode&0o777)
  with ZipFile(out) as z:
   assert z.testzip() is None
   for row in z.read(profile['app']+'/checksums.sha256').decode().splitlines():
    h,n=row.split('  ',1);assert sha(z.read(profile['app']+'/'+n))==h,n
   assert z.getinfo(profile['entry']).external_attr>>16&0o111
   assert [n for n in z.namelist() if n.startswith(profile['app']+'/data/')]==[profile['app']+'/data/README.txt']
  print(json.dumps({'path':str(out.resolve()),'bytes':out.stat().st_size,'sha256':sha(out.read_bytes())}))
 env=os.environ|{'NXT_TEST_OTA_PACKAGES':str(a.out.resolve())}
 probe=subprocess.run([os.environ.get('GO','go'),'test','-buildvcs=false','-run','^TestOTABuiltPackages$','-count=1','-v','./worker'],cwd=R,env=env,capture_output=True,text=True)
 (R/'build/ota-packages.log').write_text(probe.stdout+probe.stderr)
 assert probe.returncode==0,probe.stdout+probe.stderr
 assert '--- PASS: TestOTABuiltPackages' in probe.stdout,probe.stdout
 print(probe.stdout.strip())
 shutil.copyfile(R/'build/ota-packages.log',R/'docs/ota-packages.log')
 for name in ['tests-race.log','vet.log','rom-launchers.json','native-smoke-host.json','arm64-programs.json','ota-native.json','performance-native.json','web-e2e.json','transfer-controls-web.json','usb-web.json','conflicts-native.json','conflicts-web.json']:shutil.copyfile(R/'build'/name,R/'docs'/name)
 (R/'build-info.json').write_bytes(datajson({'app':'NXT Retro File','version':VERSION,'base':'0.3.1-Fix1','profiles':PROFILES,'physical_handheld_tested':False}))
 (R/'validation.json').write_bytes(datajson({'version':VERSION,'rom_launchers':json.loads((R/'build/rom-launchers.json').read_text()),'arm64_programs':json.loads((R/'build/arm64-programs.json').read_text()),'physical_handheld_tested':False}))
 source=a.out/f'NXT_Retro_File_v{VERSION}_Source.zip';top=f'NXT_Retro_File_v{VERSION}_Source/'
 with ZipFile(source,'w',compresslevel=6) as z:
  for n in ['.gitignore','README.md','HUONG_DAN_VI.md','LICENSE','go.mod','go.sum','pak.json','launch.sh','check-startup.sh','icon.png','build-info.json','validation.json','ota.json','release.json','RELEASE_NOTES.md','OTA_GITHUB.md','AUTHORS.md']:add(z,top+n,(R/n).read_bytes(),0o755 if n.endswith('.sh') else 0o644)
  for folder in ['src','worker','assets','licenses','vendor','tools','tests','docs','packaging','.github','companion']:
   for file in sorted((R/folder).rglob('*')):
    if file.is_file() and '__pycache__' not in file.parts and file.suffix!='.pyc':add(z,top+file.relative_to(R).as_posix(),file.read_bytes(),0o755 if file.suffix in ['.py','.sh'] else 0o644)
 with ZipFile(source) as z:assert z.testzip() is None
 print(json.dumps({'path':str(source.resolve()),'bytes':source.stat().st_size,'sha256':sha(source.read_bytes())}))
 usb=a.out/f'NXT_Retro_File_v{VERSION}_USB_Windows.zip'
 with ZipFile(usb,'w',compresslevel=6) as z:
  for file in sorted((R/'companion').rglob('*')):
   if file.is_file():add(z,file.relative_to(R/'companion').as_posix(),(file.read_bytes().replace(b'\r\n',b'\n').replace(b'\n',b'\r\n') if file.suffix.lower()=='.bat' else file.read_bytes()),0o644)
 print(json.dumps({'path':str(usb.resolve()),'bytes':usb.stat().st_size,'sha256':sha(usb.read_bytes())}))
 sums=a.out/'SHA256SUMS';sums.write_text(''.join(sha(f.read_bytes())+'  '+f.name+'\n' for f in sorted(a.out.glob('*.zip'))));print(str(sums.resolve()))
 shutil.copyfile(R/'OTA_GITHUB.md',a.out/'OTA_GITHUB.md')
 shutil.copyfile(R/'RELEASE_NOTES.md',a.out/'RELEASE_NOTES.md')
if __name__=='__main__':main()
