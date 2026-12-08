#!/bin/sh
# NXT Retro File 1.5 — TrimUI, per-device and per-ROM package.
set -u
DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)" || exit 1
cd "$DIR" || exit 1
[ ! -r "$DIR/rom.conf" ] || . "$DIR/rom.conf"
[ ! -r "$DIR/device.conf" ] || . "$DIR/device.conf"
NXT_FILE_VERSION="1.5"
NXT_FILE_ROM="${NXT_FILE_ROM:-NX Redux}"
NXT_ROM_KEY="${NXT_ROM_KEY:-nxredux}"
export NXT_FILE_ROM
mkdir -p data || exit 1
for LOG in data/launch.log data/worker.log; do
 if [ -f "$LOG" ] && [ "$(wc -c < "$LOG")" -gt 524288 ]; then mv -f "$LOG" "$LOG.previous"; fi
done
exec >>data/launch.log 2>&1
printf '\nNXT Retro File %s (%s) start\n' "$NXT_FILE_VERSION" "$NXT_FILE_ROM"
case "$(uname -m)" in aarch64|arm64) ;; *) echo 'Requires AArch64 Linux.'; exit 126;; esac
# Device aliases vary between ROMs; the compiled programs select their device profile.
if [ -z "${NXT_FILE_ROOT:-}" ]; then
 if [ -n "${SDCARD_PATH:-}" ] && [ -d "$SDCARD_PATH" ]; then
  NXT_FILE_ROOT="$SDCARD_PATH"
 else
  case "$NXT_ROM_KEY" in
   nxredux|stock) NXT_FILE_ROOT=$(CDPATH= cd -- "$DIR/../.." && pwd -P) ;;
   nextui|knulli) NXT_FILE_ROOT=$(CDPATH= cd -- "$DIR/../../.." && pwd -P) ;;
   muos)
    case "$DIR" in
     */MUOS/application/*) NXT_FILE_ROOT=$(CDPATH= cd -- "$DIR/../../.." && pwd -P) ;;
     *) echo 'Use mux_launch.sh so muOS supplies the active storage mount.'; exit 1 ;;
    esac ;;
   *) echo 'Unknown ROM profile.'; exit 1 ;;
  esac
 fi
fi
[ "$NXT_FILE_ROOT" != / ] || { echo 'Refusing to use the operating-system root as the SD card.'; exit 1; }
export NXT_FILE_ROOT
[ -d "$NXT_FILE_ROOT" ] || { echo 'SD card path unavailable.'; exit 1; }
NXT_PLATFORM="${NXT_FILE_PLATFORM:-${PLATFORM:-tg5040}}"
case "$NXT_PLATFORM" in tg4040|tg5040|tg5050) ;; *) NXT_PLATFORM=tg5040 ;; esac
NXT_LIBS="$DIR/lib"
case "$NXT_ROM_KEY" in
 nxredux|nextui) NXT_LIBS="$NXT_LIBS:${SYSTEM_PATH:-$NXT_FILE_ROOT/.system}/lib:$NXT_FILE_ROOT/.system/lib:$NXT_FILE_ROOT/.system/$NXT_PLATFORM/lib" ;;
esac
NXT_LIBS="$NXT_LIBS:/usr/trimui/lib:/opt/muos/lib"
export LD_LIBRARY_PATH="$NXT_LIBS:${LD_LIBRARY_PATH:-}:/usr/lib:/lib"
export GOMAXPROCS=2 GOMEMLIMIT=64MiB
for EXE in nxt-file.elf nxt-file-worker; do [ -x "$EXE" ] || chmod u+x "$EXE" 2>/dev/null || :; done
{
 printf 'app=NXT Retro File\nversion=%s\nrom=%s\ndevice=%s\narchitecture=%s\n' "$NXT_FILE_VERSION" "$NXT_FILE_ROM" "${NXT_FILE_DEVICE:-${DEVICE:-brickpro}}" "$(uname -m)"
 printf 'SDL_VIDEODRIVER=%s\nSDCARD_PATH=%s\n' "${SDL_VIDEODRIVER:-automatic}" "$NXT_FILE_ROOT"
} >data/startup-report.txt
# Recover an interrupted file transaction before integrity checks or UI startup.
# The private helper is a saved copy of the previously working worker.
if [ -f "$DIR/data/ota/journal.json" ] && [ -x "$DIR/data/ota/helper" ]; then
 "$DIR/data/ota/helper" -ota-recover "$DIR" >>"$DIR/data/ota/install.log" 2>&1 || { echo 'OTA recovery failed; see data/ota/install.log.'; exit 1; }
fi
if command -v sha256sum >/dev/null 2>&1 && [ -r checksums.sha256 ]; then
 if ! sha256sum -c checksums.sha256 >data/integrity.log 2>&1; then echo 'Package incomplete or changed; see data/integrity.log. Copy the full package again.'; exit 125; fi
fi
./nxt-file.elf --version >>data/startup-report.txt || exit $?
./nxt-file.elf --runtime-info >>data/startup-report.txt || { echo 'Frontend/assets check failed.'; exit 1; }
./nxt-file-worker -version >>data/startup-report.txt || { echo 'Worker load failed.'; exit 1; }
if [ "${1:-}" = --check-startup ]; then echo 'startup_preflight=ok' >>data/startup-report.txt; exit 0; fi
NXT_FILE_READY="$DIR/data/.worker-$$.ready"
export NXT_FILE_READY
NXT_WORKER_PID="" NXT_UI_PID=""
cleanup() {
 [ -z "$NXT_UI_PID" ] || kill "$NXT_UI_PID" 2>/dev/null || :
 [ -z "$NXT_WORKER_PID" ] || kill "$NXT_WORKER_PID" 2>/dev/null || :
 [ -z "$NXT_UI_PID" ] || wait "$NXT_UI_PID" 2>/dev/null || :
 [ -z "$NXT_WORKER_PID" ] || wait "$NXT_WORKER_PID" 2>/dev/null || :
 rm -f "$NXT_FILE_READY"
}
trap cleanup 0
trap 'exit 130' INT
trap 'exit 143' TERM
./nxt-file-worker -root "$NXT_FILE_ROOT" -data "$DIR/data" -ready "$NXT_FILE_READY" -port 8080 -parent "$$" >>data/worker.log 2>&1 &
NXT_WORKER_PID=$!
NXT_WAIT=0
while [ ! -s "$NXT_FILE_READY" ] && [ "$NXT_WAIT" -lt 80 ]; do
 kill -0 "$NXT_WORKER_PID" 2>/dev/null || break
 sleep 0.3
 NXT_WAIT=$((NXT_WAIT+1))
done
[ -s "$NXT_FILE_READY" ] || { echo 'Worker not ready; see data/worker.log.'; exit 1; }
./nxt-file.elf >>data/launch.log 2>&1 &
NXT_UI_PID=$!
wait "$NXT_UI_PID"
NXT_STATUS=$?
NXT_UI_PID=""
printf 'frontend_exit=%s\n' "$NXT_STATUS"
if [ -f "$DIR/data/ota/apply.request" ] && [ -x "$DIR/data/ota/helper" ]; then
 cleanup
 "$DIR/data/ota/helper" -ota-apply "$DIR" >>"$DIR/data/ota/install.log" 2>&1
 NXT_OTA_STATUS=$?
 printf 'ota_apply_exit=%s\n' "$NXT_OTA_STATUS"
 exec sh "$DIR/launch.sh"
fi
exit "$NXT_STATUS"
