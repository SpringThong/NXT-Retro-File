#!/bin/sh
# HELP: NXT Retro File - quan ly tep va truyen Wi-Fi
# ICON: nxt_file
# GRID: NXT File
SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd) || exit 1
APP_DIR="$SCRIPT_DIR"
if [ -n "${1:-}" ] && [ -f "$1/launch.sh" ]; then
 APP_DIR="$1"
 shift
fi
if [ -r "${MUOS_VAR_DIR:-/opt/muos/script/var}/func.sh" ]; then
 . "${MUOS_VAR_DIR:-/opt/muos/script/var}/func.sh"
 APP_BIN="nxt-file.elf"
 SETUP_APP "$APP_BIN" ""
 if command -v GET_VAR >/dev/null 2>&1; then
  NXT_MUOS_ROOT=$(GET_VAR "device" "storage/rom/mount" 2>/dev/null)
  if [ -n "$NXT_MUOS_ROOT" ] && [ "$NXT_MUOS_ROOT" != / ] && [ -d "$NXT_MUOS_ROOT" ]; then
   NXT_FILE_ROOT="$NXT_MUOS_ROOT"
   export NXT_FILE_ROOT
  fi
 fi
fi
exec sh "$APP_DIR/launch.sh" "$@"
