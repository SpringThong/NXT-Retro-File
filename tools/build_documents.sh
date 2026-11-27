#!/bin/sh
# The bundled MuPDF source includes all third-party libraries and font resources.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
: "${SDK_ROOT:?Set the official TrimUI GCC 7.5 SDK compiler root}"
WORK=${NXT_DOC_BUILD_DIR:-"$ROOT/build/documents"}
mkdir -p "$WORK/mupdf" "$ROOT/vendor/doc"
if [ ! -f "$WORK/mupdf/Makefile" ]; then tar --no-same-owner -xzf "$ROOT/vendor/sources/mupdf-1.28.3-source.tar.gz" -C "$WORK/mupdf" --strip-components=1; fi
CC="$SDK_ROOT/bin/aarch64-linux-gnu-gcc"
CXX="$SDK_ROOT/bin/aarch64-linux-gnu-g++"
AR="$SDK_ROOT/bin/aarch64-linux-gnu-ar"
RANLIB="$SDK_ROOT/bin/aarch64-linux-gnu-ranlib"
cd "$WORK/mupdf"
make -j"${NXT_BUILD_JOBS:-4}" libs build=release OUT=build/brick CC="$CC" CXX="$CXX" AR="$AR" RANLIB="$RANLIB" HAVE_OBJCOPY=no HAVE_X11=no HAVE_GLUT=no HAVE_CURL=no HAVE_LIBCRYPTO=no HAVE_LIBARCHIVE=no USE_SYSTEM_LIBS=no mujs=no tesseract=no barcode=no extract=no xps=no XCFLAGS='-O2 -mcpu=cortex-a53 -fPIC -DTOFU_NOTO -DTOFU_CJK_EXT -DFZ_ENABLE_HYPHEN=0'
# Compile the Gumbo parser as an isolated C translation unit with this SDK.
# Explicit validation and --no-undefined prevent incomplete archive members
# from becoming a library that only fails when the user opens a document.
"$CC" -O2 -mcpu=cortex-a53 -fPIC -Ithirdparty/gumbo-parser/src -c thirdparty/gumbo-parser/src/parser.c -o build/brick/thirdparty/gumbo-parser/src/parser.o
[ -s build/brick/thirdparty/gumbo-parser/src/parser.o ]
"$AR" r build/brick/libmupdf-third.a build/brick/thirdparty/gumbo-parser/src/parser.o
"$RANLIB" build/brick/libmupdf-third.a
"$CC" -c -O2 -mcpu=cortex-a53 -fPIC -fvisibility=hidden -Iinclude "$ROOT/src/doc/engine.c" -o "$WORK/engine.o"
"$CXX" -shared -static-libstdc++ -static-libgcc -Wl,-Bsymbolic -Wl,--exclude-libs,ALL -Wl,--gc-sections -Wl,--no-undefined "$WORK/engine.o" build/brick/libmupdf.a build/brick/libmupdf-third.a -lm -lpthread -o "$ROOT/vendor/doc/libnxt-file-doc.so"
"$SDK_ROOT/bin/aarch64-linux-gnu-strip" --strip-unneeded "$ROOT/vendor/doc/libnxt-file-doc.so"
