#!/usr/bin/env python3
"""Restore the large, pinned upstream source archive before source packaging."""
from pathlib import Path
import hashlib,os,subprocess
R=Path(__file__).resolve().parents[1]
DEST=R/'vendor/sources/mupdf-1.28.3-source.tar.gz'
SHA256='37c3209dc0e06fa4f3781ed44839ad933a9e6143eb4731f99e069204715bcef2'
URL='https://casper.mupdf.com/downloads/archive/mupdf-1.28.3-source.tar.gz'
def digest(p):
 h=hashlib.sha256()
 with p.open('rb') as f:
  for b in iter(lambda:f.read(1024*1024),b''):h.update(b)
 return h.hexdigest()
def main():
 if DEST.exists():
  if digest(DEST)!=SHA256:raise SystemExit('MuPDF source checksum mismatch: '+str(DEST))
 else:
  DEST.parent.mkdir(parents=True,exist_ok=True);tmp=DEST.with_suffix('.download')
  try:
   subprocess.run(['curl','-fLsS','--retry','3','--connect-timeout','30','--max-time','600','-o',str(tmp),URL],check=True)
   if digest(tmp)!=SHA256:raise SystemExit('Downloaded MuPDF source checksum mismatch')
   os.replace(tmp,DEST)
  finally:tmp.unlink(missing_ok=True)
 print('MuPDF source archive verified: '+SHA256)
if __name__=='__main__':main()
