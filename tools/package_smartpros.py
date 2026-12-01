#!/usr/bin/env python3
"""Independent Stock package: Smart Pro S TG5050, native 1280x720 canvas."""
from pathlib import Path
from zipfile import ZipFile, ZipInfo, ZIP_DEFLATED
import argparse, hashlib, json, re, shutil, subprocess

R = Path(__file__).resolve().parents[1]
VERSION = json.loads((R / 'release.json').read_text())['version']
ROOT = R / 'build/packages/SmartProSStock'
APP = ROOT / 'Apps/NXT_Retro_File'


def sha(data):
    return hashlib.sha256(data).hexdigest()


def jsonfile(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + '\n')


def stage(report=None):
    if ROOT.exists():
        shutil.rmtree(ROOT)
    APP.mkdir(parents=True)
    for name in ['launch.sh', 'check-startup.sh', 'icon.png', 'LICENSE', 'ota.json']:
        shutil.copyfile(R / name, APP / name)
    for target, source in {
        'nxt-file.elf': 'build/nxt-file-smartpros.elf',
        'nxt-file-worker': 'build/nxt-file-worker-smartpros',
        'lib/libnxt-file-player.so': 'vendor/player/libnxt-file-player.so',
        'lib/libnxt-file-doc.so': 'vendor/doc/libnxt-file-doc.so',
    }.items():
        p = APP / target
        p.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(R / source, p)
        data = p.read_bytes()
        assert data[:5] == b'\x7fELF\x02' and int.from_bytes(data[18:20], 'little') == 183
        if not target.endswith('worker'):
            versions = re.findall(r'GLIBC_([0-9.]+)', subprocess.check_output(['readelf', '-V', str(p)], text=True))
            assert versions and max(tuple(map(int, v.split('.'))) for v in versions) <= (2, 17)
    (APP / 'assets').mkdir()
    for name in ['sans.ttf', 'sans-bold.ttf', 'symbols.ttf', 'icons.bmp', 'cacert.pem', 'donate-qr.png']:
        shutil.copyfile(R / 'assets' / name, APP / 'assets' / name)
    shutil.copytree(R / 'licenses', APP / 'licenses')
    (APP / 'rom.conf').write_text("NXT_FILE_ROM='Stock'\nNXT_ROM_KEY='stock'\n")
    (APP / 'device.conf').write_text("NXT_FILE_DEVICE='smartpros'\n")
    jsonfile(APP / 'pak.json', {
        'name': 'NXT Retro File', 'version': VERSION, 'rom': 'Stock',
        'platform': 'tg5050', 'device': 'TrimUI Smart Pro S',
        'author': 'Nguyễn Xuân Thông', 'launch': 'launch.sh', 'icon': 'icon.png',
        'description': 'File manager and Wi-Fi / USB transfers for TrimUI Smart Pro S',
    })
    jsonfile(APP / 'config.json', {
        'label': 'NXT Retro File', 'icon': 'icon.png', 'iconsel': 'icon.png',
        'icontop': 'icon.png', 'launch': 'launch.sh',
        'description': 'Quan ly tep - Smart Pro S',
    })
    jsonfile(APP / 'build-info.json', {
        'app': 'NXT Retro File', 'version': VERSION, 'rom': 'Stock',
        'device': 'TrimUI Smart Pro S TG5050', 'device_key': 'smartpros',
        'architecture': 'aarch64', 'physical_canvas': [1280, 720],
        'app_path': 'Apps/NXT_Retro_File', 'entry_path': 'Apps/NXT_Retro_File/launch.sh',
        'frontend_sha256': sha((APP / 'nxt-file.elf').read_bytes()),
        'worker_sha256': sha((APP / 'nxt-file-worker').read_bytes()),
        'glibc_max': '2.17', 'worker_static': True, 'actual_handheld_tested': False,
    })
    jsonfile(APP / 'validation.json', {
        'status': 'validated' if report else 'candidate',
        'device': 'Smart Pro S', 'rom': 'Stock', 'version': VERSION,
        'reports': report or {}, 'physical_handheld_tested': False,
        'scope': 'ARM64 software/QEMU checks; physical Stock display/input/audio still require handheld testing.',
    })
    notes = f'''NXT Retro File {VERSION} — Smart Pro S / Stock

• Thêm bản riêng cho TrimUI Smart Pro S TG5050, giao diện 1280×720 toàn màn hình.
• Vẽ chữ, biểu tượng trực tiếp ở độ phân giải đích; giữ đúng tỉ lệ ảnh, video, PDF và mã QR.
• Khung đọc PDF/EPUB được chỉnh theo màn hình Smart Pro S.
• OTA chọn gói SmartProS_Stock và từ chối gói Brick Pro dù cùng ROM Stock.
• Thêm Ghi đè / Giữ cả hai / Bỏ qua và Áp dụng cho tất cả cho copy/move, Wi-Fi/USB.
• Gộp thư mục bản vá, giữ tệp không có trong bản vá; giữ quyền chạy của launch.sh và chương trình.
• Giữ các tính năng 1.2: quản lý tệp, Wi-Fi, tạm dừng/tiếp tục/hủy, tốc độ MB/s và thời gian còn lại.
• USB với Windows sử dụng ADB của ROM và gói USB Windows trên GitHub; cần cáp dữ liệu, ADB hoạt động và Android Platform Tools.
• Giữ thông tin Nguyễn Xuân Thông, liên hệ và QR donate nguyên bản.

Đã kiểm tra phần mềm/giả lập ARM64; chưa thử trực tiếp trên Smart Pro S chạy Stock.
'''
    (APP / 'assets/release-notes.txt').write_text((R / 'RELEASE_NOTES.md').read_text() + '\n' + notes)
    instructions = f'''NXT Retro File {VERSION} — TrimUI Smart Pro S TG5050 / Stock

1. Thoát ứng dụng trước khi cài hoặc cập nhật.
2. Giải nén toàn bộ ZIP vào GỐC THẺ NHỚ. Không tạo thêm thư mục bọc ngoài.
3. Đúng đường dẫn: Apps/NXT_Retro_File/launch.sh và Apps/NXT_Retro_File/config.json
4. Gắn thẻ vào máy, mở Apps → NXT Retro File.
5. Giữ nguyên Apps/NXT_Retro_File/data khi cập nhật.

Giao diện riêng 1280×720 cho Smart Pro S, ARM64. Không dùng gói này cho Brick Pro.
Chép đầy đủ các tệp; checksums.sha256 được kiểm tra khi mở ứng dụng.

Truyền Wi-Fi: chọn mục Truyền file, bật chia sẻ; PC/điện thoại cùng mạng mở địa chỉ trên máy.
Nhập PIN rồi xác nhận thư mục nhận trên máy. Nhấn A tại tác vụ để tạm dừng, tiếp tục hoặc hủy.
USB Windows: trong Truyền file bấm X để xem trạng thái/hướng dẫn; cần ROM có ADB hoạt động.
OTA: Cài đặt → Cập nhật OTA. Bản này chỉ chọn gói SmartProS_Stock của GitHub Release.

Nếu mở ứng dụng rồi thoát ra menu, giữ lại data/launch.log và data/startup-report.txt.
Đã kiểm tra phần mềm/giả lập, chưa thử trực tiếp trên Smart Pro S chạy Stock.
'''
    (ROOT / 'CAI_DAT.txt').write_text(instructions)
    (APP / 'HUONG_DAN_VI.md').write_text(instructions + '\n' + (R / 'AUTHORS.md').read_text())
    (APP / 'data').mkdir()
    (APP / 'data/README.txt').write_text('Giữ nguyên dữ liệu của bạn khi cập nhật.\n')
    for p in APP.rglob('*'):
        if p.is_file():
            p.chmod(0o755 if p.name in ['nxt-file.elf', 'nxt-file-worker'] or p.suffix == '.sh' else 0o644)
    for p in APP.glob('*.sh'):
        subprocess.run(['sh', '-n', str(p)], check=True)
    assert 'sleep 0.3\n' in (APP / 'launch.sh').read_text()
    (APP / 'checksums.sha256').write_text(''.join(
        sha(p.read_bytes()) + '  ' + p.relative_to(APP).as_posix() + '\n'
        for p in sorted(APP.rglob('*')) if p.is_file() and 'data' not in p.relative_to(APP).parts
    ))


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--stage', action='store_true')
    parser.add_argument('--out', type=Path, default=R / 'release')
    args = parser.parse_args()
    report = None
    if not args.stage:
        report = json.loads((R / 'build/smartpros.json').read_text())
        assert report['ARM64_startup'] and report['native_1280x720'] and report['stock_launcher']
        assert report['WiFi_transfer_SHA256'] and report['OTA_device_isolation'] and report['desktop_conflict_controls']
        assert report['donate_QR_original_bytes']
    stage(report)
    if args.stage:
        print(str(APP))
        return
    args.out.mkdir(parents=True, exist_ok=True)
    output = args.out / f'NXT_Retro_File_v{VERSION}_SmartProS_Stock.zip'
    with ZipFile(output, 'w', compression=ZIP_DEFLATED, compresslevel=6) as archive:
        for p in sorted(ROOT.rglob('*')):
            if p.is_file():
                info = ZipInfo(p.relative_to(ROOT).as_posix(), date_time=(2026, 11, 29, 0, 0, 0))
                info.create_system = 3
                info.external_attr = (0o100000 | (p.stat().st_mode & 0o777)) << 16
                info.compress_type = ZIP_DEFLATED
                archive.writestr(info, p.read_bytes())
    with ZipFile(output) as archive:
        assert archive.testzip() is None
        for row in archive.read('Apps/NXT_Retro_File/checksums.sha256').decode().splitlines():
            digest, name = row.split('  ', 1)
            assert sha(archive.read('Apps/NXT_Retro_File/' + name)) == digest
    (args.out / 'SHA256SUMS_SmartProS').write_text(sha(output.read_bytes()) + '  ' + output.name + '\n')
    print(json.dumps({'path': str(output), 'bytes': output.stat().st_size, 'sha256': sha(output.read_bytes())}))


if __name__ == '__main__':
    main()
