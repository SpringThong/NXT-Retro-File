#!/bin/bash
set -euo pipefail
ROOT=$(cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT"
. tools/ci_report.sh
python3 tools/fetch_sources.py
python3 tools/release_version.py --repository "${GITHUB_REPOSITORY:-SpringThong/NXT-Retro-File}"
SDK_CACHE="${RUNNER_TEMP:-$ROOT/build}/nxt-file-sdk"
mkdir -p "$SDK_CACHE"
fetch() { local name="$1" url="$2" checksum="$3"; [ -f "$SDK_CACHE/$name" ] || curl -fLsS --retry 3 -o "$SDK_CACHE/$name" "$url"; printf '%s  %s\n' "$checksum" "$SDK_CACHE/$name" | sha256sum -c -; }
fetch aarch64-linux-gnu-7.5.0-linaro.tgz https://github.com/trimui/toolchain_sdk_smartpro/releases/download/20231018/aarch64-linux-gnu-7.5.0-linaro.tgz 604d97c1f5fadc88d6ebff577ea648d0fbc650411af98a3bd8783dbe4e3ed154
fetch SDK_usr_tg5040_a133p.tgz https://github.com/trimui/toolchain_sdk_smartpro/releases/download/20231018/SDK_usr_tg5040_a133p.tgz b6b615d03204e9d9bb1a91c31de0c3402434f6b8fc780743fa88a5f1da6f3c79
fetch SDL2-2.26.1.tar.gz https://github.com/libsdl-org/SDL/releases/download/release-2.26.1/SDL2-2.26.1.tar.gz 02537cc7ebd74071631038b237ec4bfbb3f4830ba019e569434da33f42373e04
[ -d "$SDK_CACHE/aarch64-linux-gnu-7.5.0-linaro" ] || tar -xf "$SDK_CACHE/aarch64-linux-gnu-7.5.0-linaro.tgz" -C "$SDK_CACHE"
[ -d "$SDK_CACHE/usr" ] || tar -xf "$SDK_CACHE/SDK_usr_tg5040_a133p.tgz" -C "$SDK_CACHE"
export SDK_ROOT="$SDK_CACHE/aarch64-linux-gnu-7.5.0-linaro" SDK_USR="$SDK_CACHE"
GO="${GO:-go}";export GO
sh tools/build.sh
"$GO" build -buildvcs=false -o build/nxt-file-worker-host ./worker
"$GO" test -buildvcs=false -race ./worker > build/tests-race.log
"$GO" vet -buildvcs=false ./worker > build/vet.log
cc -O2 -std=gnu11 -I"$SDK_USR/usr/include/SDL2" -I"$SDK_USR/usr/include/freetype2" src/main.c src/client.c src/ui.c src/qrcodegen.c src/features.c src/book.c src/level.c $(pkg-config --libs sdl2 freetype2) -lm -ldl -pthread -o build/nxt-file-host
python3 tools/package.py --stage
python3 tests/rom_launchers.py
python3 tests/native_smoke.py
cp build/native-smoke.json build/native-smoke-host.json
python3 tests/ota_native.py
python3 tests/conflicts_native.py
NXT_WEB_TOOLS="${RUNNER_TEMP:-$ROOT/build}/nxt-file-web-tests"
npm install --prefix "$NXT_WEB_TOOLS" --no-package-lock --ignore-scripts playwright@1.62.1
export NODE_PATH="$NXT_WEB_TOOLS/node_modules"
"$NXT_WEB_TOOLS/node_modules/.bin/playwright" install-deps chromium
curl -fLsS --retry 3 -o "$NXT_WEB_TOOLS/chrome.zip" https://storage.googleapis.com/chrome-for-testing-public/151.0.7922.34/linux64/chrome-headless-shell-linux64.zip
printf '%s  %s\n' 3cfc2bd00d1bafcf8a68dc74c9c92bb7150ddc8d26ade948a776316e1cec4f14 "$NXT_WEB_TOOLS/chrome.zip" | sha256sum -c -
export NXT_WEB_TOOLS
python3 - <<'PYCHROME'
from pathlib import Path
from zipfile import ZipFile
import os
root=Path(os.environ['NXT_WEB_TOOLS'])
with ZipFile(root/'chrome.zip') as z:
 z.extractall(root)
 for info in z.infolist():
  path=root/info.filename
  if path.is_file() and (info.external_attr>>16)&0o111:path.chmod((info.external_attr>>16)&0o777)
PYCHROME
export NXT_TEST_CHROME="$NXT_WEB_TOOLS/chrome-headless-shell-linux64/chrome-headless-shell"
node tests/web_e2e.cjs > build/web-e2e.json
node tests/task_controls_web.cjs > build/transfer-controls-web.json
node tests/usb_web_e2e.cjs > build/usb-web.json
node tests/conflicts_web.cjs > build/conflicts-web.json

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
python3 tests/arm64_programs.py --qemu "$(command -v qemu-aarch64)" --sysroot "$SDK_ROOT/aarch64-linux-gnu/libc" --sdl "$SDK_CACHE/sdl-dummy/lib"
python3 tests/performance_native.py --qemu "$(command -v qemu-aarch64)" --sysroot "$SDK_ROOT/aarch64-linux-gnu/libc" --sdl "$SDK_CACHE/sdl-dummy/lib"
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
python3 tests/levels_native.py
python3 tests/levels_native.py --qemu "$(command -v qemu-aarch64)" --sysroot "$SDK_ROOT/aarch64-linux-gnu/libc" --sdl "$SDK_CACHE/sdl-loop/lib" --ui build/nxt-file.elf --report build/levels-arm64.json
python3 tools/package.py --out "$ROOT/release"
