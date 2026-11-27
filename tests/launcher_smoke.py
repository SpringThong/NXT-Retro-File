#!/usr/bin/env python3
"""Run the shipped shell entry point with controlled worker/UI processes.

This exercises startup waiting, integrity checks and cleanup on the host.
ARM executables are replaced by fixtures; this is not a handheld test.
"""
from pathlib import Path
from zipfile import ZipFile
import argparse, hashlib, json, os, subprocess, sys, tempfile, time

PREFIX = 'Tools/NXT Retro File.pak/'

def fixture_program(body):
    return ('#!' + sys.executable + '\n' + body).encode()

WORKER = fixture_program('''import os, pathlib, sys, time
if '-version' in sys.argv:
    print('NXT Retro File worker fixture'); sys.exit(0)
data = pathlib.Path(sys.argv[sys.argv.index('-data') + 1])
(data/'fixture-worker.pid').write_text(str(os.getpid()))
if os.environ.get('FIXTURE_WORKER_FAIL') == '1': sys.exit(7)
time.sleep(float(os.environ.get('FIXTURE_WORKER_DELAY', '1.2')))
pathlib.Path(sys.argv[sys.argv.index('-ready') + 1]).write_text('12345 fixture 8080\\n')
while True: time.sleep(1)
''')

UI = fixture_program('''import os, pathlib, sys, time
if '--version' in sys.argv or '--runtime-info' in sys.argv:
    print('NXT Retro File UI fixture'); sys.exit(0)
ready = pathlib.Path(os.environ['NXT_FILE_READY'])
if not ready.exists() or not ready.read_text(): sys.exit(9)
pathlib.Path('data/fixture-ui-opened').write_text('opened')
time.sleep(.03)
sys.exit(int(os.environ.get('FIXTURE_UI_EXIT', '0')))
''')

def run_entry(archive, launcher=None, *, preflight=False, fail=False, corrupt=False, ui_exit=0):
    with tempfile.TemporaryDirectory(prefix='nxt-launch-') as td:
        card = Path(td)/'card'; card.mkdir()
        with ZipFile(archive) as z:
            for item in z.infolist():
                if item.filename.startswith(PREFIX):
                    target = card/item.filename
                    assert target.resolve().is_relative_to(card.resolve())
                    target.parent.mkdir(parents=True, exist_ok=True)
                    target.write_bytes(z.read(item))
                    target.chmod((item.external_attr >> 16) & 0o777 or 0o644)
        app = card/PREFIX
        if launcher is not None: (app/'launch.sh').write_bytes(launcher)
        for name, data in [('nxt-file-worker', WORKER), ('nxt-file.elf', UI)]:
            (app/name).write_bytes(data); (app/name).chmod(0o755)
        data = app/'data'; data.mkdir(exist_ok=True)
        prefs = data/'preferences.json'; prefs.write_text('{"keep":"existing user data"}\n')
        expected_prefs = prefs.read_bytes()
        # The production checker validates the actual extracted file tree.
        # Update hashes only for binaries replaced by these test fixtures.
        rows=[]
        for row in (app/'checksums.sha256').read_text().splitlines():
            _,name=row.split('  ',1)
            rows.append(hashlib.sha256((app/name).read_bytes()).hexdigest()+'  '+name+'\n')
        (app/'checksums.sha256').write_text(''.join(rows))
        if corrupt: (app/'icon.png').write_bytes(b'corrupted fixture')
        binpath=Path(td)/'bin'; binpath.mkdir()
        (binpath/'uname').write_text('#!/bin/sh\nprintf "aarch64\\n"\n'); (binpath/'uname').chmod(0o755)
        env=os.environ|{'PATH':str(binpath)+os.pathsep+os.environ['PATH'],
                        'DEVICE':'brickpro','SDCARD_PATH':str(card),
                        'FIXTURE_WORKER_DELAY':'1.2','FIXTURE_WORKER_FAIL':'1' if fail else '0',
                        'FIXTURE_UI_EXIT':str(ui_exit)}
        start=time.monotonic()
        command=['sh',str(app/'launch.sh')]
        if preflight: command.append('--check-startup')
        proc=subprocess.run(command,cwd=app,env=env,capture_output=True,text=True,timeout=10)
        elapsed=time.monotonic()-start
        log=(data/'launch.log').read_text()
        opened=(data/'fixture-ui-opened').exists()
        worker_reaped=True
        pidfile=data/'fixture-worker.pid'
        if pidfile.exists():
            try: os.kill(int(pidfile.read_text()),0); worker_reaped=False
            except ProcessLookupError: pass
        result={'exit_code':proc.returncode,'ui_opened':opened,
                'elapsed_seconds':round(elapsed,3),
                'invalid_sleep': 'sleep:' in log and '0.3.1' in log,
                'worker_reaped':worker_reaped,
                'ready_file_removed':not list(data.glob('.worker-*.ready')),
                'user_data_preserved':prefs.read_bytes()==expected_prefs,
                'integrity_failed':'Package incomplete or changed' in log}
        assert result['worker_reaped'] and result['ready_file_removed'] and result['user_data_preserved'], result
        return result

def main():
    p=argparse.ArgumentParser()
    p.add_argument('--baseline',required=True,type=Path)
    p.add_argument('--broken',required=True,type=Path)
    p.add_argument('--fixed-launch',required=True,type=Path)
    p.add_argument('--report',required=True,type=Path)
    args=p.parse_args()
    fixed=args.fixed_launch.read_bytes()
    report={'scope':'Production launch.sh with delayed host worker/UI fixtures; no ARM or physical-device execution.'}
    report['baseline_0_3_cold_start']=run_entry(args.baseline)
    assert report['baseline_0_3_cold_start']['exit_code']==0 and report['baseline_0_3_cold_start']['ui_opened']
    report['broken_0_3_1_reproduced']=run_entry(args.broken)
    assert report['broken_0_3_1_reproduced']['exit_code']==1 and not report['broken_0_3_1_reproduced']['ui_opened'] and report['broken_0_3_1_reproduced']['invalid_sleep']
    report['fix1_cold_start']=run_entry(args.broken,fixed)
    assert report['fix1_cold_start']['exit_code']==0 and report['fix1_cold_start']['ui_opened'] and not report['fix1_cold_start']['invalid_sleep']
    report['fix1_preflight']=run_entry(args.broken,fixed,preflight=True)
    assert report['fix1_preflight']['exit_code']==0 and not report['fix1_preflight']['ui_opened']
    report['fix1_failed_worker']=run_entry(args.broken,fixed,fail=True)
    assert report['fix1_failed_worker']['exit_code']==1 and not report['fix1_failed_worker']['ui_opened']
    report['fix1_integrity_failure']=run_entry(args.broken,fixed,corrupt=True)
    assert report['fix1_integrity_failure']['exit_code']==125 and report['fix1_integrity_failure']['integrity_failed']
    report['fix1_ui_exit_propagation']=run_entry(args.broken,fixed,ui_exit=17)
    assert report['fix1_ui_exit_propagation']['exit_code']==17 and report['fix1_ui_exit_propagation']['ui_opened']
    args.report.parent.mkdir(parents=True,exist_ok=True)
    args.report.write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n')
    print(json.dumps(report,ensure_ascii=False,indent=2))

if __name__=='__main__': main()
