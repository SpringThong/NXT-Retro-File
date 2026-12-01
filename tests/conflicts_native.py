#!/usr/bin/env python3
"""Real native conflict dialog controls against the production worker."""
from pathlib import Path
import json, os, subprocess, tempfile, time, urllib.request
from PIL import Image

R = Path(__file__).resolve().parents[1]
command = json.loads(os.getenv('NXT_TEST_FRONTEND_COMMAND', 'null')) or [str(R / 'build/nxt-file-host')]
worker = json.loads(os.getenv('NXT_TEST_WORKER_COMMAND', 'null')) or [str(R / 'build/nxt-file-worker-host')]
out = R / os.getenv('NXT_TEST_PREVIEWS', 'build/previews')
out.mkdir(parents=True, exist_ok=True)
report = {}
with tempfile.TemporaryDirectory(prefix='nxt-conflict-ui-') as td:
    base = Path(td)
    card, app = base / 'card', base / 'app'
    card.mkdir(); app.mkdir(); (app / 'data').mkdir()
    (app / 'assets').symlink_to(R / 'assets')
    (app / 'vendor').symlink_to(R / 'vendor')
    (app / 'lib').mkdir()
    for lib, folder in [('libnxt-file-player.so','player'), ('libnxt-file-doc.so','doc')]:
        (app / 'lib' / lib).symlink_to(R / 'vendor' / folder / lib)
    for d in ['A/Patch', 'B/Patch/data', 'Downloads']:
        (card / d).mkdir(parents=True, exist_ok=True)
    ready = app / 'data/ready'
    child = subprocess.Popen(worker + ['-root', str(card), '-data', str(app / 'data'), '-ready', str(ready), '-port', '0'], stderr=subprocess.PIPE)
    try:
        for _ in range(300):
            if ready.exists(): break
            assert child.poll() is None, child.stderr.read().decode()
            time.sleep(.02)
        port, token, _ = ready.read_text().split()
        env = os.environ | {'NXT_FILE_READY': str(ready), 'SDL_VIDEODRIVER': 'dummy', 'SDL_AUDIODRIVER': 'dummy'}
        def api(route, body=None):
            req = urllib.request.Request('http://127.0.0.1:'+port+route, data=json.dumps(body).encode() if body is not None else None,
                                         headers={'X-NXT-Token':token,'Content-Type':'application/json'})
            return json.load(urllib.request.urlopen(req,timeout=15))
        def conflict():
            for _ in range(300):
                c=api('/native/state').get('conflict')
                if c:return c
                time.sleep(.02)
            raise AssertionError('No conflict')
        def run(name, actions='noop', expected=None):
            target=out/(name+'.bmp')
            p=subprocess.run(command+['--snapshot',str(target),'--actions',actions],cwd=app,env=env,text=True,capture_output=True,timeout=45)
            assert p.returncode==0,(name,p.stdout,p.stderr)
            if expected:assert expected in p.stdout,(name,p.stdout)
            with Image.open(target) as image:
                assert image.size==tuple(json.loads(os.getenv('NXT_TEST_RESOLUTION','[1024,768]')))
                image.save(target.with_suffix('.png'))
            report[name]=p.stdout.strip()
        def wait_job(id):
            for _ in range(300):
                job=next(t for t in api('/native/state')['tasks'] if t['id']==id)
                if job['state'] in ['done','canceled','error']:return job
                time.sleep(.02)
            raise AssertionError('Job did not finish')
        for n in ['launch.sh','app.elf']:
            (card/'A/Patch'/n).write_bytes(b'new patch')
            (card/'B/Patch'/n).write_bytes(b'working old')
            (card/'B/Patch'/n).chmod(0o755)
        (card/'B/Patch/data/preferences.json').write_text('keep my settings')
        job=api('/api/copy',{'paths':['/A/Patch'],'dest':'/B'})['id']
        conflict()
        run('conflict_copy_prompt',expected='modal=25')
        run('conflict_apply_all','x',expected='modal=25')
        run('conflict_overwrite_all','x,a',expected='modal=0')
        assert wait_job(job)['state']=='done'
        for n in ['launch.sh','app.elf']:
            assert (card/'B/Patch'/n).read_bytes()==b'new patch'
            assert (card/'B/Patch'/n).stat().st_mode&0o111
        assert (card/'B/Patch/data/preferences.json').read_text()=='keep my settings'
        report['folder_patch_preserves_other_data']=True
        report['native_overwrite_and_apply_all']=True
        job=api('/api/copy',{'paths':['/A/Patch/launch.sh'],'dest':'/B/Patch'})['id']
        conflict();run('conflict_keep_both','down,a',expected='modal=0')
        assert wait_job(job)['state']=='done' and (card/'B/Patch/launch (2).sh').exists()
        job=api('/api/copy',{'paths':['/A/Patch/launch.sh'],'dest':'/B/Patch'})['id']
        conflict();run('conflict_skip','down,down,a',expected='modal=0')
        assert wait_job(job)['skipped']==1
        job=api('/api/copy',{'paths':['/A/Patch/launch.sh'],'dest':'/B/Patch'})['id']
        conflict();run('conflict_cancel','b',expected='modal=0')
        for _ in range(100):
            if not api('/native/state').get('conflict'):break
            time.sleep(.02)
        assert not api('/native/state').get('conflict')
        report['native_keep_skip_cancel']=True
    finally:
        child.terminate(); child.wait(timeout=8)
(R/os.getenv('NXT_CONFLICT_REPORT','build/conflicts-native.json')).write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n')
print(json.dumps(report,ensure_ascii=False,indent=2))
