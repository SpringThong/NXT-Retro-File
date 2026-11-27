#!/usr/bin/env python3
"""Current release entry point: NXT Retro File 1.1 multi-ROM packaging."""
from pathlib import Path
import runpy
runpy.run_path(str(Path(__file__).with_name('package_v11.py')),run_name='__main__')
