#!/usr/bin/env python3
"""Repackage the single-line 0.3.1 launcher fix without rebuilding binaries."""
from pathlib import Path
from zipfile import ZipFile, ZipInfo, ZIP_DEFLATED
import argparse, hashlib, json, shutil, subprocess

R=Path(__file__).resolve().parents[1]
PREFIX='Tools/NXT Retro File.pak/'
BUILD='0.3.1-Fix1'
def digest(data): return hashlib.sha256(data).hexdigest()
def encoded(value): return (json.dumps(value,ensure_ascii=False,indent=2)+'\n').encode()
def add(z,name,data,mode=0o644):
    zi=ZipInfo(name,date_time=(2026,11,27,0,0,0));zi.create_system=3
    zi.external_attr=(0o100000|mode)<<16;zi.compress_type=ZIP_DEFLATED
    z.writestr(zi,data)

def main():
    p=argparse.ArgumentParser()
    p.add_argument('--base-package',required=True,type=Path)
    p.add_argument('--out',required=True,type=Path)
    args=p.parse_args();args.out.mkdir(parents=True,exist_ok=True)
    report=json.loads((R/'build/launcher-smoke.json').read_text())
    assert report['broken_0_3_1_reproduced']['invalid_sleep']
    assert not report['broken_0_3_1_reproduced']['ui_opened']
    assert report['fix1_cold_start']['exit_code']==0 and report['fix1_cold_start']['ui_opened']
    for key,value in report.items():
        if isinstance(value,dict):
            assert value['worker_reaped'] and value['ready_file_removed'] and value['user_data_preserved'],key
    with ZipFile(args.base_package) as z:
        assert z.testzip() is None
        files={n:z.read(n) for n in z.namelist()}
        modes={i.filename:(i.external_attr>>16)&0o777 for i in z.infolist()}
    original=files.copy()
    launcher=(R/'launch.sh').read_bytes()
    assert original[PREFIX+'launch.sh'].count(b'sleep 0.3.1\n')==1
    assert launcher==original[PREFIX+'launch.sh'].replace(b'sleep 0.3.1\n',b'sleep 0.3\n')
    subprocess.run(['sh','-n',str(R/'launch.sh')],check=True)
    files[PREFIX+'launch.sh']=launcher
    files[PREFIX+'HUONG_DAN_VI.md']=(R/'HUONG_DAN_VI.md').read_bytes()
    binaries={n:digest(data) for n,data in files.items() if n.endswith(('.elf','.so')) or n.endswith('/nxt-file-worker')}
    info=json.loads(files[PREFIX+'build-info.json'])
    info.update(build=BUILD,startup_fix='Restore sleep 0.3 readiness polling; previous 0.3.1 used invalid sleep 0.3.1.',unchanged_binaries=binaries,actual_handheld_tested=False)
    validation=json.loads(files[PREFIX+'validation.json'])
    validation.update(build=BUILD,startup_launcher_regression=report,unchanged_binaries=binaries)
    validation['notes']+=' Fix1 adds production launch.sh integration using controlled host worker/UI fixtures. ARM64 executables and shared libraries are byte-identical to the original 0.3.1 installer; those earlier test results were retained, not rerun. No physical handheld test.'
    for name,value in [('build-info.json',info),('validation.json',validation)]:
        data=encoded(value);files[PREFIX+name]=data;(R/name).write_bytes(data)
    files[PREFIX+'checksums.sha256']=''.join(digest(data)+'  '+n[len(PREFIX):]+'\n' for n,data in sorted(files.items()) if n.startswith(PREFIX) and n!=PREFIX+'checksums.sha256' and not n.startswith(PREFIX+'data/')).encode()
    files['CAI_DAT.txt']='''NXT Retro File v0.3.1 Fix1 — TrimUI Brick Pro / NX Redux

Sửa lỗi mở app bị trở về menu do lệnh chờ bộ xử lý ghi sai.
Giữ nguyên bản sửa Tạm dừng / Tiếp tục / Hủy của 0.3.1.

Thoát app, giải nén gói này rồi chép đè toàn bộ thư mục Tools vào gốc thẻ.
Giữ nguyên thư mục Tools/NXT Retro File.pak/data của bạn.
Không chỉ chép launch.sh vì checksums.sha256 cũng đã được cập nhật.
Trong app vẫn hiển thị v0.3.1. Bản này được nhận diện là Fix1 trong build-info.json.

Đã tái hiện lỗi cũ và kiểm tra tập lệnh mở app với tiến trình khởi động chậm;
chưa thử trực tiếp trên Brick Pro. Các chương trình ARM64 được giữ nguyên.
'''.encode()
    (R/'docs').mkdir(exist_ok=True)
    shutil.copyfile(R/'build/launcher-smoke.json',R/'docs/launcher-smoke.json')
    installer=args.out/'NXT_Retro_File_v0.3.1_Fix1_BrickPro_NXRedux.zip'
    with ZipFile(installer,'w',compresslevel=6) as z:
        for n,data in files.items(): add(z,n,data,modes.get(n,0o644))
    with ZipFile(installer) as z:
        assert z.testzip() is None
        for row in z.read(PREFIX+'checksums.sha256').decode().splitlines():
            sha,name=row.split('  ',1);assert digest(z.read(PREFIX+name))==sha,name
        for n in binaries: assert z.read(n)==original[n],n
        assert [n for n in z.namelist() if n.startswith(PREFIX+'data/')]==[PREFIX+'data/README.txt']
        assert z.read(PREFIX+'launch.sh')==launcher
    source=args.out/'NXT_Retro_File_v0.3.1_Fix1_Source.zip'
    top='NXT_Retro_File_v0.3.1_Fix1_Source/'
    with ZipFile(source,'w',compresslevel=6) as z:
        for n in ['README.md','HUONG_DAN_VI.md','LICENSE','go.mod','go.sum','pak.json','launch.sh','check-startup.sh','icon.png','build-info.json','validation.json']:
            add(z,top+n,(R/n).read_bytes(),0o755 if n.endswith('.sh') else 0o644)
        for folder in ['src','worker','assets','licenses','vendor','tools','tests','docs']:
            for path in sorted((R/folder).rglob('*')):
                if path.is_file() and '__pycache__' not in path.parts and path.suffix!='.pyc':
                    add(z,top+path.relative_to(R).as_posix(),path.read_bytes(),0o755 if path.suffix in ['.py','.sh'] else 0o644)
    with ZipFile(source) as z: assert z.testzip() is None
    for path in [installer,source]: print(json.dumps({'path':str(path.resolve()),'bytes':path.stat().st_size,'sha256':digest(path.read_bytes())}))

if __name__=='__main__': main()
