#!/usr/bin/env python3
"""Keep version strings/release notes in sync without touching timing values."""
from pathlib import Path
import argparse,json,re
R=Path(__file__).resolve().parents[1]
def main():
 p=argparse.ArgumentParser();p.add_argument('--repository');a=p.parse_args();v=json.loads((R/'release.json').read_text());version=v['version']
 assert re.fullmatch(r'[0-9]+(?:\.[0-9]+){1,3}',version) and len(version)<=32
 assert v['changes'] and all(isinstance(x,str) and x.strip() for x in v['changes'])
 for name,pattern,replacement in [('src/app.h',r'^#define VERSION "[^"]+"',f'#define VERSION "{version}"'),('worker/main.go',r'^const version = "[^"]+"',f'const version = "{version}"'),('launch.sh',r'^NXT_FILE_VERSION="[^"]+"',f'NXT_FILE_VERSION="{version}"')]:
  p=R/name;s=p.read_text();s,count=re.subn(pattern,lambda _:replacement,s,flags=re.M);assert count==1,(name,count);p.write_text(s)
 p=R/'launch.sh';s=p.read_text();s=re.sub(r'^# NXT Retro File [0-9.]+',f'# NXT Retro File {version}',s,flags=re.M);assert 'sleep 0.3\n' in s and 'sleep '+version+'\n' not in s;p.write_text(s)
 p=R/'worker/web.html';s=p.read_text();s=re.sub(r'v[0-9.]+ · (?:LAN|Wi-Fi / USB)','v'+version+' · Wi-Fi / USB',s,count=1);p.write_text(s)
 p=R/'pak.json';meta=json.loads(p.read_text());meta['version']=version;meta['author']='Nguyễn Xuân Thông';p.write_text(json.dumps(meta,ensure_ascii=False,indent=2)+'\n')
 if a.repository:
  assert re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_.-]*/[A-Za-z0-9][A-Za-z0-9_.-]*',a.repository)
  (R/'ota.json').write_text(json.dumps({'repository':a.repository})+'\n')
 text=f"# NXT Retro File {version}\n\nNgày phát hành: {v['date']}\n\n## Thay đổi trong bản cập nhật\n\n"+'\n'.join('- '+x for x in v['changes'])+'\n'
 if v.get('notes'):text+='\n## Lưu ý\n\n'+'\n'.join('- '+x for x in v['notes'])+'\n'
 assert len(text.encode())<=128*1024 and '\0' not in text
 (R/'RELEASE_NOTES.md').write_text(text);(R/'assets/release-notes.txt').write_text(text)
 print(version)
if __name__=='__main__':main()
