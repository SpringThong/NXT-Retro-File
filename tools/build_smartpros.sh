#!/bin/sh
# ARMv8-A baseline is compatible with the Smart Pro S Cortex-A55 CPU.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
: "${SDK_ROOT:?Set SDK_ROOT to the official TrimUI GCC compiler}"
: "${SDK_USR:?Set SDK_USR to the extracted SDK usr tree parent}"
GO=${GO:-go}
mkdir -p "$ROOT/build"
"$SDK_ROOT/bin/aarch64-linux-gnu-gcc" -O2 -std=gnu11 -mcpu=cortex-a53 -DNXT_SMART_PRO_S \
 -I"$SDK_USR/usr/include/SDL2" -I"$SDK_USR/usr/include/freetype2" \
 "$ROOT/src/main.c" "$ROOT/src/client.c" "$ROOT/src/ui.c" "$ROOT/src/qrcodegen.c" "$ROOT/src/features.c" "$ROOT/src/book.c" "$ROOT/src/level.c" \
 "$ROOT/vendor/text/libfreetype.a" "$SDK_USR/usr/lib/libSDL2.so" \
 -lm -ldl -Wl,--as-needed -Wl,--allow-shlib-undefined -o "$ROOT/build/nxt-file-smartpros.elf"
"$SDK_ROOT/bin/aarch64-linux-gnu-strip" --strip-unneeded "$ROOT/build/nxt-file-smartpros.elf"
cd "$ROOT"
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 "$GO" build -buildvcs=false -trimpath \
 -ldflags='-s -w -buildid= -X main.deviceModel=SmartProS' -o build/nxt-file-worker-smartpros ./worker
