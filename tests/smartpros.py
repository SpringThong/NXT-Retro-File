#!/usr/bin/env python3
"""Check the staged Smart Pro S package with real ARM64 binaries and native raster output."""
from pathlib import Path
import argparse, hashlib, json, os, subprocess, tempfile, time
from PIL import Image
from rom_launchers import check

R = Path(__file__).resolve().parents[1]


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--qemu', required=True)
    parser.add_argument('--sysroot', required=True)
    parser.add_argument('--sdl', required=True)
    parser.add_argument('--host-ui', type=Path)
    args = parser.parse_args()
    qemu = str(Path(args.qemu).resolve())
    sysroot = str(Path(args.sysroot).resolve())
    sdl = str(Path(args.sdl).resolve())
    frontend = [qemu, '-L', sysroot, '-E', 'LD_LIBRARY_PATH=' + sdl, str(R / 'build/nxt-file-smartpros.elf')]
    worker = [qemu, str(R / 'build/nxt-file-worker-smartpros')]
    slug=os.getenv('NXT_SMART_ROM','Stock')
    rom='NX Redux' if slug=='NXRedux' else 'Stock'
    key='nxredux' if slug=='NXRedux' else 'stock'
    app_path='Tools/NXT Retro File.pak' if slug=='NXRedux' else 'Apps/NXT_Retro_File'
    app = R / ('build/packages/SmartProS'+slug) / app_path
    output = R / 'build/smartpros-previews'
    output.mkdir(parents=True, exist_ok=True)
    env = os.environ | {
        'NXT_FILE_ROM': rom, 'SDL_VIDEODRIVER': 'dummy', 'SDL_AUDIODRIVER': 'dummy',
        'NXT_TEST_WORKER_COMMAND': json.dumps(worker),
        'NXT_TEST_FRONTEND_COMMAND': json.dumps(frontend),
        'NXT_TEST_RESOLUTION': '[1280,720]', 'NXT_TEST_PREVIEWS': 'build/smartpros-previews',
        'NXT_NATIVE_REPORT': 'build/smartpros-native.json',
        'NXT_OTA_REPORT': 'build/smartpros-ota-ui.json',
        'NXT_DOCUMENT_REPORT': 'build/smartpros-documents.json',
        'NXT_CONFLICT_REPORT': 'build/smartpros-conflicts-native.json',
        'NXT_TEST_REPORT': 'smartpros-transfer.json',
    }

    def run(command, name, extra_env=None, timeout=240):
        p = subprocess.run(command, cwd=R, env=env | (extra_env or {}), text=True, capture_output=True, timeout=timeout)
        (R / 'build' / ('smartpros-' + name + '.log')).write_text(p.stdout + p.stderr)
        assert p.returncode == 0, (name, p.stdout[-2000:], p.stderr[-2000:])
        print(name + ': passed', flush=True)
        return p.stdout

    info = json.loads((app / 'build-info.json').read_text())
    assert info['device_key'] == 'smartpros' and info['physical_canvas'] == [1280, 720] and info['rom'] == rom
    conf = json.loads((app / ('config.json' if slug=='Stock' else 'pak.json')).read_text())
    assert conf['launch'] == 'launch.sh' and all((app / conf[k]).is_file() for k in (['icon', 'iconsel', 'icontop'] if slug=='Stock' else ['icon']))
    for row in (app / 'checksums.sha256').read_text().splitlines():
        digest, name = row.split('  ', 1)
        assert hashlib.sha256((app / name).read_bytes()).hexdigest() == digest, name
    display = run(frontend + ['--display-info'], 'display-info')
    assert 'device=smartpros canvas=1280x720' in display
    assert run(worker + ['-device-info'], 'worker-device').strip() == 'smartpros'
    for command in [frontend + ['--version'], worker + ['-version']]:
        assert info['version'] in run(command, 'version-' + ('ui' if '--version' in command else 'worker'))

    # Production Stock shell, delayed worker, cleanup and OTA recovery ordering.
    profile = {'key': key, 'rom': rom, 'device': 'smartpros',
               'app': app_path, 'entry': app_path+'/launch.sh',
               'package_root': str(app.parents[1])}
    assert check(profile) and check(profile, preflight=True)
    assert check(profile, ota_mode='apply') and check(profile, ota_mode='recover')
    print('Stock launcher: passed', flush=True)

    # Real packaged ARM64 worker and frontend handshake, snapshots in every main tab.
    with tempfile.TemporaryDirectory(prefix='nxt-smartpros-') as td:
        card = Path(td)
        for folder in ['Music', 'Movies', 'Books', 'Roms', 'Saves', 'Downloads']:
            (card / folder).mkdir()
        ready = card / 'worker.ready'
        child_env = env | {'NXT_FILE_ROOT': str(card), 'NXT_FILE_READY': str(ready)}
        child = subprocess.Popen(worker + ['-root', str(card), '-data', str(card / 'data'), '-ready', str(ready), '-port', '0'], env=child_env, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
        try:
            for _ in range(300):
                if ready.exists():
                    break
                assert child.poll() is None, child.stderr.read().decode()
                time.sleep(.02)
            assert ready.exists()
            for screen in ['home', 'files', 'share', 'tasks', 'nxt', 'settings']:
                target = output / (screen + '.bmp')
                p = subprocess.run(frontend + ['--snapshot', str(target), '--screen', screen], cwd=app, env=child_env, text=True, capture_output=True, timeout=40)
                assert p.returncode == 0 and 'native_startup=ok' in p.stdout, (screen, p.stdout, p.stderr)
                with Image.open(target) as image:
                    assert image.size == (1280, 720)
                    image.save(target.with_suffix('.png'))
        finally:
            child.terminate()
            child.wait(timeout=8)
    print('ARM64 startup and 6 main screens: passed', flush=True)

    run(['python3', 'tests/native_smoke.py'] + frontend, 'native-controls')
    run(['python3', 'tests/conflicts_native.py'], 'conflict-controls')
    run(['python3', 'tests/documents_native.py'], 'documents', timeout=300)
    ota_frontend = [str(args.host_ui.resolve())] if args.host_ui else frontend
    run(['python3', 'tests/ota_native.py'], 'ota-ui', {'NXT_TEST_FRONTEND_COMMAND': json.dumps(ota_frontend)})
    run(['python3', 'tests/transfer_e2e.py'], 'transfer')
    go = os.getenv('GO', 'go')
    run([go, 'test', '-buildvcs=false', '-run', '^TestOTADeviceIsolation$', '-count=1', '-v', './worker'], 'ota-isolation')
    run([go, 'vet', '-buildvcs=false', './worker'], 'vet')
    native = json.loads((R / 'build/smartpros-native.json').read_text())
    ota = json.loads((R / 'build/smartpros-ota-ui.json').read_text())
    transfer = json.loads((R / 'build/smartpros-transfer.json').read_text())
    assert 'wifi_cancel_paused' in native and 'copy_cancel_paused' in native and 'files_system_delete' in native
    assert ota['maximum_notes_complete'] and ota['long_notes_scrolling'] and ota['about_qr_original_bytes']
    assert transfer['upload_download_64MiB_sha256'] == 'passed' and transfer['worker_restart_resume'] == 'passed'
    for image in output.glob('*.png'):
        with Image.open(image) as im:
            assert im.size == (1280, 720), image
    report = {
        'device': 'TrimUI Smart Pro S TG5050', 'rom': rom, 'version': info['version'],
        'ARM64_startup': True, 'native_1280x720': True, 'stock_launcher': True,
        'native_controls_snapshots': len(native), 'PDF_EPUB_RAR': True,
        'WiFi_transfer_SHA256': True, 'transfer_restart_resume': True,
        'OTA_device_isolation': True, 'desktop_conflict_controls': True, 'complete_scrollable_OTA_notes': True,
        'donate_QR_original_bytes': True, 'screenshots': len(list(output.glob('*.png'))),
        'physical_handheld_tested': False,
        'scope': 'QEMU ARM64 / SDL dummy, host notes UI and loopback transfers; no physical Stock firmware, Wi-Fi or USB speed claim.',
    }
    (R / 'build/smartpros.json').write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n')
    print(json.dumps(report, ensure_ascii=False, indent=2))


if __name__ == '__main__':
    main()
