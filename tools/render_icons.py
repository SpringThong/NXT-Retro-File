#!/usr/bin/env python3
"""Regenerate the existing NXT vector icon atlas; build-host dependencies only."""
from pathlib import Path
from PIL import Image
import xml.etree.ElementTree as ET
import io,cairosvg
root=Path(__file__).resolve().parents[1];symbols=list(list(ET.parse(root/'assets/icons.svg').getroot())[0]);sheet=Image.new('RGB',(128*len(symbols),128),'white')
for i,symbol in enumerate(symbols):
 body=''.join(ET.tostring(x,encoding='unicode') for x in symbol)
 svg=f'<svg xmlns="http://www.w3.org/2000/svg" width="512" height="512" viewBox="0 0 24 24"><g fill="none" stroke="black" stroke-width="2.05" stroke-linecap="round" stroke-linejoin="round">{body}</g></svg>'
 img=Image.open(io.BytesIO(cairosvg.svg2png(bytestring=svg.encode(),background_color='white'))).convert('RGB').resize((128,128),Image.Resampling.LANCZOS);sheet.paste(img,(i*128,0))
sheet.save(root/'assets/icons.bmp')
