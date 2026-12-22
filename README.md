# NXT Retro File 1.9 — TrimUI Brick Pro / Smart Pro S

**Smart Pro S TG5050 / Stock:** use `NXT_Retro_File_v1.9_SmartProS_Stock.zip`, extract to the card root and open **Apps → NXT Retro File** (`Apps/NXT_Retro_File/launch.sh`). The separately compiled frontend uses a native 1280×720 canvas, sharp target-size text/icons and aspect-correct images, QR, video and document previews. The worker selects `SmartProS_Stock` OTA assets and validates device metadata and update journals. Brick Pro assets keep their existing names and layout. See [Smart Pro S notes](docs/SMART_PRO_S_STOCK.md).

## Version 1.9: the device's own volume and a punctual clock

On the stock ROMs the music/video preview plays at full scale and has no level of its own. `src/level.c` reads the firmware's level (0–20, System V key `0x4E4F4D4B`, attached read-only), and ↑↓ ask for a change through `/tmp/system/set_volume` and show the ROM's volume message, the same way NXT Retro Launcher does. The side volume keys stay with the firmware. ROMs without that table keep the preview volume of 1.8.

The clock follows the wall clock instead of a 30-second timer, and the music screen is drawn again only when something on it changes. `tests/levels_native.py` drives the real main loop with timed keys, a chosen clock and a fixture for the hardware service.

## Version 1.8: hidden files on the Wi-Fi/USB page

The page now opens with the handheld's **Tệp ẩn** setting (served as `show_hidden` in `/api/state`), so hidden files and folders appear in the browser on PC, Android and iOS without a separate switch. The file list and the destination picker both have a **Hiện tệp ẩn** switch that overrides it for that page only. The worker also publishes its ready file atomically.

## Version 1.7: editable system folders

Only this app's own folders are locked now: `/.nxtfile` and the running app. `.system`, `.userdata` and `.tmp_update` can be opened, copied, moved, renamed and deleted on the device and through the PIN-protected page. The device shows a warning on the delete and move screens, and the page adds one to its confirmation.

## Version 1.6: hidden files

Dot files and dot folders can now be listed, opened, copied, moved, renamed and deleted. Toggle them in **Settings → Tệp ẩn** or in Files with **Y → ↑ → A**; the choice persists and defaults to off. While they are off, each pane reports how many entries are concealed. The Wi-Fi/USB page has its own per-browser checkbox. `/api/list` takes `hidden=1` and returns `hidden` (concealed count) plus `locked` per entry. In 1.6 the ROM folders were listed by name only; 1.7 unlocks them. The package layout and OTA metadata are unchanged, so 1.1 and later update over OTA.

## Version 1.5: desktop-style patch copying

Copy/move now merge matching folders and ask **Overwrite / Keep both / Skip** for each duplicate file. **Apply to all** is scoped to the current task or approved transfer batch. Wi-Fi and USB use the same device-side confirmation; the sender waits without retransmitting completed bytes. Unmatched files and user data remain in place. Replacements use completed staging files and an atomic rename; executable modes are preserved. Cancel keeps unfinished destinations unchanged and retains completed files. File/directory type mismatches cannot silently replace a whole directory.

For an app patch, close the destination app, copy the supplied patch folder to its existing parent and choose Overwrite (optionally Apply to all). Include the patch's checksum manifest when supplied, then wait for completion before reopening. Self-update still uses OTA, since the running file manager protects its own files. Generic ZIP/RAR extraction retains its named output folder; extract a partial patch first, then copy its app folder with the new merge/overwrite controls. Full application ZIP installation remains a separate backup/install feature.

NXT Retro File 1.1 added GitHub Releases OTA with complete scrollable release notes and author/donation pages. Author: **Nguyễn Xuân Thông**; email **nxthong1401@gmail.com**; Zalo/MoMo **0339838267**. The supplied bank QR is unchanged in `assets/donate-qr.png`.

The default public OTA source is **SpringThong/NXT-Retro-File**. See **OTA_GITHUB.md** for initial repository/Release setup and automatic builds. Install 1.1 manually once; later stable Releases supply ROM-specific ZIPs and the release description shown on-device. No GitHub credentials are shipped.

The user-confirmed 0.3.1 Fix1 startup fix, 1.0 ROM profiles, file operations, media/document previews and separate pause/resume/cancel controls are retained. See **HUONG_DAN_VI.md** and `packaging/profiles.json` for exact paths. KNULLI extracts to SHARE; other ROMs to the card root.

## Version 1.2: transfer performance and Windows USB

Version 1.2 removes SD metadata flushes at progress-only HTTP boundaries, coalesces short network reads into a reusable 256 KiB buffer, negotiates 1–32 MiB transfer windows and pauses optional card scans during active transfers/copies. Resume still reconciles staging size; approval/control/finish remain durable and final file synchronization is retained.

Native status omits large folder identities and serializes snapshots after releasing the transfer mutex. Pause/resume/cancel use the background I/O thread, so stalled control requests do not block input/rendering. Idle redraws are reduced and native task rows show received MB/s and ETA.

At **Transfer → X**, Windows USB mode uses the ROM's existing ADB through TCP forwarding. Get the USB Windows ZIP in Releases, install official Android Platform Tools, and run `Start_USB_Windows.bat` on the PC. See `companion/HUONG_DAN_USB.md`. This is a browser transfer over USB, not a mounted USB disk. No gadget/kernel/mount/ROM configuration is changed. ADB support and Windows recognition are required; unsupported ROMs are reported clearly.

USB mode accepts only loopback peers on the shared endpoint, retains PIN/session and on-device approval, and leaves native APIs private. Tests exercise a real browser/worker through a TCP-forwarding fixture plus network-peer refusal; they do not claim physical USB or Wi-Fi measurements.

## Build and release

`release.json` is the version and changelog source. `tools/release_version.py` updates only explicit version fields, preserving `sleep 0.3` in the launcher. The included `.github/workflows/release.yml` runs `tools/ci_release.sh` for main branch changes; it creates a stable Release after all builds/checks pass and never overwrites an existing version.

For a git checkout, run `python3 tools/fetch_sources.py` to restore the pinned upstream MuPDF archive. Release Source ZIPs already contain it.

Local build uses official TrimUI GCC 7.5, SDK_usr_tg5040_a133p and Go 1.23.12. Set SDK_ROOT, SDK_USR and GO, then:

```sh
python3 tools/release_version.py
sh tools/build.sh
# Build the host worker/UI as in tools/ci_release.sh.
"$GO" test -buildvcs=false -race ./worker > build/tests-race.log
"$GO" vet -buildvcs=false ./worker > build/vet.log
python3 tools/package.py --stage
python3 tests/rom_launchers.py
python3 tests/native_smoke.py
cp build/native-smoke.json build/native-smoke-host.json
python3 tests/ota_native.py
# Run tests/arm64_programs.py with QEMU, ARM sysroot and test-only SDL.
python3 tools/package.py --out /path/release
```

The builder checks ARM64/GLIBC ABI and every checksum. It also runs production OTA preparation against the actual five final ZIPs. Source includes tests and evidence in `docs`. No SDK loader/libc/SDL or mutable user data is shipped.

## OTA transaction

Only explicit on-device checks contact GitHub. Stable versions are compared numerically. Exact repository/tag/ROM filenames, HTTPS, SHA-256, archive confinement, metadata and ARM64 binaries are checked before confirmation. Notes up to 128 KiB are preserved; larger notes or missing notes are refused explicitly.

Download/preparation runs in the worker and can be canceled. Installation requires no active local jobs or Wi-Fi requests. The UI exits; the launcher stops/reaps its worker before a private copy of the working worker replaces owned files. Data stays in place. A durable journal and backups allow rollback before normal integrity checks after interruption. Real new binaries are version-checked before installation; the next launch validates the installed checksum manifest.

Tests cover all ROMs, complete notes, cancellation, wrong SHA/ROM/architecture, transaction rollback, modes, user-data preservation, new-file cleanup and production launch/recovery order. Native renders show OTA scrolling and original QR. QEMU probes validate real ARM programs with a test-only dummy SDL; physical controls, firmware graphics/audio and Wi-Fi performance still need handheld validation.

## Path references

- NextUI: https://nextui.loveretro.games/paks/troubleshooting/
- muOS: https://community.muos.dev/t/application-runner/1282 and MustardOS/vtree mux_launch.sh
- Stock: https://github.com/Pappet/trimui-web-transfer/blob/master/config.json
- KNULLI: https://knulli.org/play/quick-start/

## Architecture

The private loopback API uses a random per-launch token. LAN starts disabled and requires the on-device PIN/session and same-origin request header. Native acceptance, file leases and installation routes are inaccessible through LAN. Paths are resolved component by component with openat/O_NOFOLLOW; system/private/current-app paths are protected. This coordinates app-owned changes, not unrelated external processes with write access to the same card.

Uploads stream at most 8 MiB per request using small buffers into same-volume staging. Finalization verifies length, fsyncs and renames without replacing an existing file. SHA-256 is optional and server-computed. Restart resume reconciles persisted offset with the staged inode. Downloads use ServeContent/ranges and the Go runtime's file transfer facilities.

A folder upload submits a bounded manifest, receives one local approval and a unique root directory, and then creates only approved children. Folder paths and total space are validated. The phone/PC can choose any normal user directory, and the handheld can override it. Immutable folder manifests are saved once; individual child progress is persisted separately, avoiding copying the whole manifest for every chunk. Empty folders are preserved when supplied by the browser's drag/drop entry API; standard webkitdirectory selection can omit empty directories. Folder upload background: https://developer.mozilla.org/en-US/docs/Web/API/HTMLInputElement/webkitdirectory

Installer inspection requires a supported .pak structure, checks ROM metadata, paths/case collisions/size and optional SHA manifests. Each application is staged and CRC/hash/architecture checked before any live app move. Old apps are retained, common data directories merged, and a persisted journal plus atomic backup index marks the commit. A failed precommit is restored; restart recovery replays incomplete transactions. Rollback stages a copy of the backup, preserving executable permissions, and retains a backup of the current app. Generic packages still require confirmation for the current ROM; package metadata is not a signature or guarantee of compatibility.

Native previews open a token-protected file lease to an already-open inode rather than buffering/downloading the whole media file. The frontend opens `/proc/<worker>/fd/<fd>` until preview close. Text and image size limits bound memory; ZIP listing is paginated. FFmpeg software playback is a quick local viewer, not the feature set or hardware decode performance of NXT Retro Movie/Music. PDF and EPUB are rendered through MuPDF on a dedicated background thread. PDF defaults to fit width with pan/zoom; EPUB reflows at a readable size using the included Be Vietnam Pro font. Only one page result is displayed and one can be pending; output is limited to 5 megapixels and the MuPDF store target is 32 MiB. Closing/changing a page cancels or discards stale render work. MOBI, real Microsoft Publisher .pub files, password-protected documents and silent video are not supported. An EPUB renamed .pub is recognized through the EPUB handler.

## Validation

```sh
"$GO" test -buildvcs=false -race ./worker
"$GO" vet -buildvcs=false ./worker
"$GO" build -buildvcs=false -o build/nxt-file-worker-host ./worker
python3 tests/transfer_e2e.py
# Host native frontend: link src/*.c with host SDL2, FreeType, libm and libdl.
python3 tests/native_smoke.py
# Optional command arguments select QEMU + ARM64 frontend.
python3 tests/native_smoke.py /path/qemu-aarch64 -L /path/sysroot \
  -E LD_LIBRARY_PATH=/path/test-sdl/lib /path/build/nxt-file.elf
# Browser test requires Playwright and a local Chromium installation.
NXT_TEST_CHROME=/path/chrome-headless-shell node tests/web_e2e.cjs
NXT_TEST_CHROME=/path/chrome-headless-shell node tests/task_controls_web.cjs
```

`NXT_TEST_WORKER_COMMAND` may be a JSON array selecting an emulator and the ARM64 worker. `NXT_TEST_REPORT` names the output JSON for transfer tests. `tests/media_smoke.py` describes the development QEMU/dummy-audio setup and uses short generated WAV/FLAC/MP3/MP4 fixtures. It needs its SDK locations adjusted outside this workspace.

Tests cover confinement, auth/CSRF, approval, paused uploads, resume, collisions, copy/move/trash/restore, ZIP extraction, range downloads, .pak install/update/hash failure/ROM refusal, executable-preserving rollback, interrupted commit recovery, inode-pinned preview, nested folder transfer and restart. Native smoke tests call the real control dispatcher for Settings/sidebar/L1/MENU, font/layout/theme, directory selection/creation and viewers. Browser integration uses the served companion page to select a real folder, create/browse a custom destination, approve once with a handheld destination override, and compare received bytes.

`build-info.json`, `validation.json` and docs/ contain release evidence. Fixture snapshots are native renders, not physical handheld screenshots. Loopback throughput is not a Wi-Fi benchmark. These 1.2 builds have not been tested on every physical firmware.

## Remaining scope

No SMB/WebDAV/cloud/synchronization, search, recursive folder download, batch rename, opening individual ZIP/RAR members before extraction, external app launch, background playlist player or permanent backup purge. Regular file downloads are available. System/ROM patches remain outside the generic ZIP installer. OTA self-update has its own worker-shutdown transaction.

## v0.3 archive and deletion details

The archive browser and extraction commands work for ordinary data, music, film and book archives. App installation is a separate explicit ZIP option. ZIP uses the existing CRC-checked streaming extractor. RAR4/5 uses vendored rardecode and a filesystem adapter that only reopens the pinned inode. Sequential extraction handles solid archives. Multi-volume/password archives and dictionaries over 64 MiB are outside this release. Paths, link entries, declared sizes and collisions are checked, and a whole extracted directory is committed only after success.

Permanent deletion is available through native-only endpoints requiring explicit confirmation. The regular Delete dialog defaults to moving into trash. A second dialog is required before permanent unlink. Trash supports single-item removal and emptying its current contents. Operations are queued; the UI keeps processing input. Protected/system/current-app roots are rejected and symlinks are unlinked without following their targets. Canceling a permanent-delete task can leave part of its explicitly selected contents already deleted. This is unlink/removal, not secure media erasure.

## v0.3 performance changes

Font pixel sizes are reused, measured widths/truncations are cached, text surfaces are reused and rounded-corner coverage masks are calculated once. Status polling and directory loading run on one SDL I/O thread; the UI only copies bounded snapshots. Directory requests carry generations so stale results cannot replace a newer view. Preference writes are coalesced into that thread. The frame loop no longer performs periodic HTTP calls while accepting input. Snapshot/benchmark probes are development-only command-line paths.

`tests/performance_native.py` records same-environment ARM64 QEMU render times and a host-native input probe with an intentionally delayed backend. These are not physical-panel FPS, controller latency or Wi-Fi measurements. `tests/documents_native.py` renders actual PDF text/scan pages, EPUB text-size changes and RAR UI through the compiled ARM64 frontend. Worker tests compare RAR output SHA-256 with independent libarchive reference hashes and cover deletion scope/confirmation/purge.

## Smart Pro S NX Redux

Use `NXT_Retro_File_v1.9_SmartProS_NXRedux.zip`, extract at the SD card root, then open Tools → NXT Retro File. Entry: `Tools/NXT Retro File.pak/launch.sh`. The package uses the native 1280×720 Smart Pro S frontend, `tg5050` library paths and NX Redux metadata. OTA selects `SmartProS_NXRedux` assets and validates both ROM and device. Preserve the pak data folder when updating. Build/test with `NXT_SMART_ROM=NXRedux bash tools/ci_smartpros.sh`. Software/QEMU checks do not establish physical NX Redux compatibility.
