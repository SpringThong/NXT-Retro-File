#!/bin/sh
# Rebuild the GPL-3.0 player and its LGPL FFmpeg dependency from supplied sources.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
: "${SDK_ROOT:?Use the official TrimUI GCC 7.5 SDK}"
: "${SDK_USR:?Set SDK_USR to the extracted SDK usr tree parent}"
WORK=${NXT_PLAYER_BUILD_DIR:-"$ROOT/build/player"}
CC="$SDK_ROOT/bin/aarch64-linux-gnu-gcc"
mkdir -p "$WORK/ffmpeg" "$ROOT/vendor/player"
if [ ! -f "$WORK/ffmpeg/configure" ]; then
 if [ -f "$ROOT/vendor/movie/sources/ffmpeg-n6.1.6.tar.xz" ]; then
  tar --no-same-owner -xJf "$ROOT/vendor/movie/sources/ffmpeg-n6.1.6.tar.xz" -C "$WORK/ffmpeg"
 else
  tar --no-same-owner -xzf "$ROOT/vendor/movie/sources/ffmpeg-n6.1.6.tar.gz" -C "$WORK/ffmpeg"
 fi
fi
cd "$WORK/ffmpeg"
./configure --prefix="$WORK/ffmpeg-static" --target-os=linux --arch=aarch64 --cross-prefix="$SDK_ROOT/bin/aarch64-linux-gnu-" --enable-cross-compile --disable-everything --disable-autodetect --disable-programs --disable-doc --disable-debug --disable-shared --enable-static --enable-pic --enable-pthreads --enable-small --enable-swscale --enable-swresample --enable-protocol=file --enable-demuxer=mov,matroska,mpegts,aac,mp3,ogg,flv,flac,wav,avi --enable-decoder=h264,hevc,vp8,vp9,aac,aac_latm,mp3,mp3float,opus,vorbis,mjpeg,flac,alac,pcm_s16le,pcm_s16be,pcm_s24le,pcm_s24be,pcm_s32le,pcm_s32be,pcm_f32le,pcm_f64le,ac3,eac3,mpeg4 --enable-parser=h264,hevc,mpegaudio,aac,aac_latm,opus,vorbis,flac,ac3,mpeg4video,vp8,vp9 --extra-cflags='-O2 -mcpu=cortex-a53 -fPIC'
make -j"${NXT_BUILD_JOBS:-4}"
make install
printf '{ global: nxt_tube_api_v1; local: *; };\n' > "$WORK/player.exports"
"$CC" -shared -fPIC -fvisibility=hidden -O2 -mcpu=cortex-a53 -I"$ROOT/vendor/movie/include" -I"$ROOT/vendor/movie/tube" -I"$WORK/ffmpeg-static/include" -I"$SDK_USR/usr/include/SDL2" "$ROOT/vendor/movie/tube/player.c" "$ROOT/vendor/movie/tube/sonic.c" "$ROOT/vendor/movie/tube/fcntl_compat.c" -Wl,--wrap=fcntl64 -Wl,-Bsymbolic -Wl,--version-script="$WORK/player.exports" -L"$WORK/ffmpeg-static/lib" -lavformat -lavcodec -lswscale -lswresample -lavutil "$SDK_USR/usr/lib/libSDL2.so" -ldl -lm -lpthread -Wl,--allow-shlib-undefined -o "$ROOT/vendor/player/libnxt-file-player.so"
"$SDK_ROOT/bin/aarch64-linux-gnu-strip" --strip-unneeded "$ROOT/vendor/player/libnxt-file-player.so"
