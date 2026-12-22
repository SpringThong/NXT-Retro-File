#!/bin/bash
set -euo pipefail
ROOT=$(cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT"
. tools/ci_report.sh
python3 tools/release_version.py --repository "${GITHUB_REPOSITORY:-SpringThong/NXT-Retro-File}"
SDK_CACHE="${RUNNER_TEMP:-$ROOT/build}/nxt-file-sdk"
mkdir -p "$SDK_CACHE"
fetch() {
 local name="$1" url="$2" checksum="$3"
 [ -f "$SDK_CACHE/$name" ] || curl -fLsS --retry 3 -o "$SDK_CACHE/$name" "$url"
 printf '%s  %s\n' "$checksum" "$SDK_CACHE/$name" | sha256sum -c -
}
fetch aarch64-linux-gnu-7.5.0-linaro.tgz https://github.com/trimui/toolchain_sdk_smartpro/releases/download/20231018/aarch64-linux-gnu-7.5.0-linaro.tgz 604d97c1f5fadc88d6ebff577ea648d0fbc650411af98a3bd8783dbe4e3ed154
fetch SDK_usr_tg5040_a133p.tgz https://github.com/trimui/toolchain_sdk_smartpro/releases/download/20231018/SDK_usr_tg5040_a133p.tgz b6b615d03204e9d9bb1a91c31de0c3402434f6b8fc780743fa88a5f1da6f3c79
fetch SDL2-2.26.1.tar.gz https://github.com/libsdl-org/SDL/releases/download/release-2.26.1/SDL2-2.26.1.tar.gz 02537cc7ebd74071631038b237ec4bfbb3f4830ba019e569434da33f42373e04
[ -d "$SDK_CACHE/aarch64-linux-gnu-7.5.0-linaro" ] || tar -xf "$SDK_CACHE/aarch64-linux-gnu-7.5.0-linaro.tgz" -C "$SDK_CACHE"
[ -d "$SDK_CACHE/usr" ] || tar -xf "$SDK_CACHE/SDK_usr_tg5040_a133p.tgz" -C "$SDK_CACHE"
export SDK_ROOT="$SDK_CACHE/aarch64-linux-gnu-7.5.0-linaro" SDK_USR="$SDK_CACHE"
GO="${GO:-go}"; export GO
sh tools/build_smartpros.sh
"$GO" test -buildvcs=false -race ./worker > build/smartpros-tests-race.log 2>&1
cc -O2 -std=gnu11 -DNXT_SMART_PRO_S -I"$SDK_USR/usr/include/SDL2" -I"$SDK_USR/usr/include/freetype2" \
 src/main.c src/client.c src/ui.c src/qrcodegen.c src/features.c src/book.c src/level.c \
 $(pkg-config --libs sdl2 freetype2) -lm -ldl -pthread -o build/nxt-file-smartpros-host
if [ ! -f "$SDK_CACHE/sdl-dummy/lib/libSDL2.so" ]; then
 tar -xf "$SDK_CACHE/SDL2-2.26.1.tar.gz" -C "$SDK_CACHE"
 mkdir -p "$SDK_CACHE/sdl-dummy-build"
 (
  cd "$SDK_CACHE/sdl-dummy-build"
  CC="$SDK_ROOT/bin/aarch64-linux-gnu-gcc" ../SDL2-2.26.1/configure --host=aarch64-linux-gnu --prefix="$SDK_CACHE/sdl-dummy" --disable-static --disable-render --disable-joystick --disable-haptic --disable-sensor --disable-power --disable-x11 --disable-wayland --disable-video-kmsdrm --disable-video-opengl --disable-video-opengles --disable-video-vulkan --disable-alsa --disable-pulseaudio --disable-jack --disable-sndio --disable-libudev --disable-dbus --disable-ibus
  make -j2
  make install
 )
fi
python3 tools/package_smartpros.py --stage
python3 tests/smartpros.py --qemu "$(command -v qemu-aarch64)" --sysroot "$SDK_ROOT/aarch64-linux-gnu/libc" --sdl "$SDK_CACHE/sdl-dummy/lib" --host-ui build/nxt-file-smartpros-host
[ -x build/nxt-file-worker-host ] || "$GO" build -buildvcs=false -o build/nxt-file-worker-host ./worker
if [ ! -f "$SDK_CACHE/sdl-loop/lib/libSDL2.so" ]; then
 [ -d "$SDK_CACHE/SDL2-2.26.1" ] || tar -xf "$SDK_CACHE/SDL2-2.26.1.tar.gz" -C "$SDK_CACHE"
 mkdir -p "$SDK_CACHE/sdl-loop-build"
 (
  cd "$SDK_CACHE/sdl-loop-build"
  CC="$SDK_ROOT/bin/aarch64-linux-gnu-gcc" ../SDL2-2.26.1/configure --host=aarch64-linux-gnu --prefix="$SDK_CACHE/sdl-loop" --disable-static --disable-haptic --disable-sensor --disable-power --disable-x11 --disable-wayland --disable-video-kmsdrm --disable-video-opengl --disable-video-opengles --disable-video-vulkan --disable-alsa --disable-pulseaudio --disable-jack --disable-sndio --disable-libudev --disable-dbus --disable-ibus
  make -j2
  make install
 )
fi
sh tests/build_level_tools.sh
python3 tests/levels_native.py --ui build/nxt-file-smartpros-host --report build/levels-smartpros.json
python3 tests/levels_native.py --qemu "$(command -v qemu-aarch64)" --sysroot "$SDK_ROOT/aarch64-linux-gnu/libc" --sdl "$SDK_CACHE/sdl-loop/lib" --ui build/nxt-file-smartpros.elf --report build/levels-smartpros-arm64.json
python3 tools/package_smartpros.py --out "$ROOT/release"
VERSION=$(python3 -c 'import json; print(json.load(open("release.json"))["version"])')
NXT_TEST_SMARTPROS_ROM="${NXT_SMART_ROM:-Stock}" NXT_TEST_SMARTPROS_PACKAGE="$ROOT/release/NXT_Retro_File_v${VERSION}_SmartProS_${NXT_SMART_ROM:-Stock}.zip" \
 "$GO" test -buildvcs=false -run '^TestOTABuiltSmartProSPackage$' -count=1 -v ./worker > build/smartpros-final-ota.log 2>&1
# Also include the Smart Pro S asset when the regular multi-ROM job publishes a new release.
python3 - <<'PY'
from pathlib import Path
import hashlib
r=Path('release')
(r/'SHA256SUMS').write_text(''.join(hashlib.sha256(p.read_bytes()).hexdigest()+'  '+p.name+'\n' for p in sorted(r.glob('*.zip'))))
PY
