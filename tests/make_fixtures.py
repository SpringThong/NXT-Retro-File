#!/usr/bin/env python3
"""Small generated PDF/EPUB/RAR4 fixtures and independent RAR reference hashes."""
from pathlib import Path
import zipfile,struct,zlib,hashlib,json,binascii,ctypes,io,sys
R=Path(__file__).resolve().parents[1];D=R/'tests/fixtures';D.mkdir(exist_ok=True)
def block(kind,flags,payload):
 data=struct.pack('<BHH',kind,flags,7+len(payload))+payload
 return struct.pack('<H',zlib.crc32(data)&65535)+data
def rar4(files):
 out=b'Rar!\x1a\x07\x00'+block(0x73,0,b'\0'*6)
 for name,data in files.items():
  name=name.encode();header=struct.pack('<IIBIIBBHI',len(data),len(data),3,zlib.crc32(data),0,20,0x30,len(name),0o100644)+name
  out+=block(0x74,0x8000,header)+data
 return out+block(0x7b,0,b'')
files={'Album/Disc 1/readme.txt':'NXT Retro File · RAR4 thử nghiệm'.encode(),'Album/data.bin':bytes(range(256))*4}
(D/'nested-rar4.rar').write_bytes(rar4(files));(D/'unsafe-rar4.rar').write_bytes(rar4({'../outside.txt':b'do not extract'}))
# Synthetic two-page PDF, including Vietnamese text and a scan-like second page.
from reportlab.pdfgen import canvas
from reportlab.pdfbase import pdfmetrics
from reportlab.pdfbase.ttfonts import TTFont
from reportlab.lib.utils import ImageReader
from PIL import Image,ImageDraw,ImageFont
pdfmetrics.registerFont(TTFont('NXT',str(R/'assets/sans.ttf')));f=canvas.Canvas(str(D/'sample.pdf'));f.setTitle('NXT Retro File — PDF demo');f.setFont('NXT',28);f.drawString(46,780,'NXT Retro File');f.setFont('NXT',18);f.drawString(46,742,'Đọc PDF ngay trong ứng dụng');f.setFont('NXT',14)
for i,t in enumerate(['Trang 1 / 2 · Chữ tiếng Việt','L1 / R1: chuyển trang','X: phóng lớn, D-pad: di chuyển','Trang tiếp theo là trang ảnh thử nghiệm.']):f.drawString(46,690-i*32,t)
f.showPage();im=Image.new('RGB',(900,1250),'#f5f3e8');draw=ImageDraw.Draw(im);font=ImageFont.truetype(str(R/'assets/sans-bold.ttf'),48);draw.text((70,80),'Trang ảnh PDF',font=font,fill='#293520');draw.rounded_rectangle((70,200,830,1120),36,fill='#d8ed98');draw.ellipse((245,380,655,790),fill='#718651');f.drawImage(ImageReader(im),30,30,width=535,height=745,preserveAspectRatio=True);f.save()
with zipfile.ZipFile(D/'sample.epub','w') as z:
 z.writestr('mimetype','application/epub+zip',compress_type=zipfile.ZIP_STORED)
 z.writestr('META-INF/container.xml','<?xml version="1.0"?><container xmlns="urn:oasis:names:tc:opendocument:xmlns:container" version="1.0"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>')
 z.writestr('OEBPS/content.opf','''<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="id"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Không gian đọc sách</dc:title><dc:language>vi</dc:language><dc:identifier id="id">nxt-test</dc:identifier></metadata><manifest><item id="c1" href="chapter.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="c1"/></spine></package>''')
 paragraphs=''.join('<p>Đọc sách tiếng Việt trực tiếp trong NXT Retro File. Chữ được dàn lại theo màn hình Brick Pro, không phải thu nhỏ cả trang. Người dùng có thể đổi cỡ chữ và chuyển trang bằng phím vai.</p>' for _ in range(32))
 z.writestr('OEBPS/chapter.xhtml','<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Không gian đọc sách</title></head><body><h1>Không gian đọc sách</h1><p>EPUB · NXT Retro File</p>'+paragraphs+'</body></html>')
(D/'alias.pub').write_bytes((D/'sample.epub').read_bytes())
# Public libarchive test archives, kept byte-for-byte with origin recorded.
sdk=R.parents[1]/'v03-sdk'
for p in sdk.glob('test_read_format_rar*.uu'):
 lines=p.read_bytes().splitlines();start=next(i for i,l in enumerate(lines) if l.startswith(b'begin '));data=b''.join(binascii.a2b_uu(l) for l in lines[start+1:] if l and l not in [b'end',b'`',b' ']);(D/p.name.removesuffix('.uu')).write_bytes(data)
# Use system libarchive as an independent decoder to produce reference hashes.
lib=ctypes.CDLL('libarchive.so.13');P=ctypes.c_void_p;lib.archive_read_new.restype=P
for name in ['archive_read_support_filter_all','archive_read_support_format_all','archive_read_free']:getattr(lib,name).argtypes=[P]
lib.archive_read_open_filename.argtypes=[P,ctypes.c_char_p,ctypes.c_size_t];lib.archive_read_next_header.argtypes=[P,ctypes.POINTER(P)];lib.archive_entry_pathname.argtypes=[P];lib.archive_entry_pathname.restype=ctypes.c_char_p;lib.archive_entry_filetype.argtypes=[P];lib.archive_entry_filetype.restype=ctypes.c_uint;lib.archive_read_data.argtypes=[P,P,ctypes.c_size_t];lib.archive_read_data.restype=ctypes.c_ssize_t
expected={}
for p in D.glob('*.rar'):
 if any(k in p.name for k in ['encrypted','unsafe','test_read_format_rar.rar']):continue
 a=lib.archive_read_new();lib.archive_read_support_filter_all(a);lib.archive_read_support_format_all(a);assert lib.archive_read_open_filename(a,str(p).encode(),65536)==0;rows={};entry=P();buf=ctypes.create_string_buffer(65536)
 while lib.archive_read_next_header(a,ctypes.byref(entry))==0:
  name=lib.archive_entry_pathname(entry).decode();kind=lib.archive_entry_filetype(entry)
  if kind==0o040000:continue
  content=bytearray()
  while True:
   n=lib.archive_read_data(a,buf,len(buf));assert n>=0,(p,name,n)
   if not n:break
   content+=buf.raw[:n]
  rows[name]={'size':len(content),'sha256':hashlib.sha256(content).hexdigest()}
 lib.archive_read_free(a);expected[p.name]=rows
(D/'rar-reference.json').write_text(json.dumps(expected,ensure_ascii=False,indent=2));print(json.dumps(expected,ensure_ascii=False,indent=2))
(D/'README.md').write_text('Generated sample.pdf, sample.epub, alias.pub and nested/unsafe RAR4 are synthetic NXT test fixtures. The alias.pub is EPUB data with a renamed extension, not Microsoft Publisher.\n\nThe test_read_format_rar* fixtures originate from https://github.com/libarchive/libarchive/tree/master/libarchive/test (BSD license). RAR reference SHA-256 values were produced independently using host libarchive and compared with the application decoder.\n')
