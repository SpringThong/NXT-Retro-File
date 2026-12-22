#!/bin/sh
# Test fixtures for levels_native.py: the loop shim and the fake player.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
OUT="$ROOT/build/level-tools"; mkdir -p "$OUT"
: "${SDK_ROOT:?}" "${SDK_USR:?}"
INC="-I$SDK_USR/usr/include/SDL2"
cc -O2 -shared -fPIC $INC "$ROOT/tests/fixtures_c/loop_shim.c" -ldl -o "$OUT/loop-shim.so"
cc -O2 -shared -fPIC $INC "$ROOT/tests/fixtures_c/fake_player.c" -o "$OUT/fake-player.so"
"$SDK_ROOT/bin/aarch64-linux-gnu-gcc" -O2 -shared -fPIC $INC "$ROOT/tests/fixtures_c/loop_shim.c" -ldl -o "$OUT/loop-shim-arm64.so"
