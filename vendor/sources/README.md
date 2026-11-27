# Upstream source archives

FreeType and FFmpeg source archives are included. The 68.9 MB MuPDF source archive is restored from the official upstream URL by `python3 tools/fetch_sources.py`, with a pinned SHA-256. `tools/ci_release.sh` runs this before packaging, so every published Source ZIP includes the complete original archive and its license.

- File: `mupdf-1.28.3-source.tar.gz`
- URL: https://casper.mupdf.com/downloads/archive/mupdf-1.28.3-source.tar.gz
- SHA-256: `37c3209dc0e06fa4f3781ed44839ad933a9e6143eb4731f99e069204715bcef2`

The checked archive is unchanged from the source used to build the supplied document library. Build instructions are in `tools/build_documents.sh`.

The Git checkout contains FFmpeg as `vendor/movie/sources/ffmpeg-n6.1.6.tar.xz`. Its uncompressed tar is byte-for-byte identical to the original `.tar.gz`; only compression was changed. The rebuild script accepts either format.
