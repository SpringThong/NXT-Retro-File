# NXT Retro File — Smart Pro S / Stock

Target: TrimUI Smart Pro S TG5050, ARM64 Linux, Stock. This is a separate frontend/worker build, not a renamed Brick Pro ZIP.

Extract `NXT_Retro_File_v1.5_SmartProS_Stock.zip` to the SD card root. The entry is `Apps/NXT_Retro_File/launch.sh`, selected by the accompanying `config.json`. Open **Apps → NXT Retro File**. Preserve `Apps/NXT_Retro_File/data` when updating.

The UI renders into a 1280×720 canvas and opens an SDL window at exactly that resolution. Horizontal layout positions use the wider screen while FreeType text and icons remain proportionate and render at their final pixel sizes. QR modules remain square; donation QR and other images retain their aspect ratios. PDF/EPUB renders use a 1216×519 content area within this canvas. No SDK loader, libc or test SDL is shipped.

The worker is linked with `-X main.deviceModel=SmartProS`. OTA requires an exact `NXT_Retro_File_vVERSION_SmartProS_Stock.zip` release asset, correct SHA-256, Stock metadata, `device_key: smartpros` and `physical_canvas: [1280,720]`. Installation journals also bind to the device. Missing Smart Pro S assets fail explicitly instead of falling back to Brick Pro. Original Brick Pro releases without `device_key` retain legacy compatibility on Brick Pro only.

All 1.2 file/transfer features remain. Windows USB uses existing ROM ADB and the separate USB Windows companion; it does not expose the live SD card as mass storage. Actual ADB availability, controls, display and audio need a physical Stock handheld check.

Build with `SDK_ROOT`, `SDK_USR`, `GO` set:

```sh
sh tools/build_smartpros.sh
python3 tools/package_smartpros.py --stage
python3 tests/smartpros.py --qemu /path/qemu-aarch64 --sysroot /path/arm64/libc --sdl /path/test-only-sdl/lib --host-ui build/nxt-file-smartpros-host
python3 tools/package_smartpros.py --out release
NXT_TEST_SMARTPROS_PACKAGE="$PWD/release/NXT_Retro_File_v1.5_SmartProS_Stock.zip" "$GO" test -buildvcs=false -run '^TestOTABuiltSmartProSPackage$' -count=1 -v ./worker
```

`tools/ci_smartpros.sh` runs the complete build/check/package sequence and is also part of future regular releases. The one-time Smart Pro S workflow can add a missing device asset to an existing release without overwriting other assets. All reported checks are software/QEMU/loopback checks; no physical device test or Wi-Fi/USB throughput claim is made.

Primary hardware reference: https://github.com/trimui/firmware_smartpro_s (TG5050; SDL resolution 1280×720). Build ABI uses the official ARM64 TrimUI GCC 7.5 SDK with a baseline ARMv8-A ISA compatible with Cortex-A55.

Version 1.5 adds the same native conflict dialog and per-file atomic replacement on this target. `tests/smartpros.py` runs `tests/conflicts_native.py` against the compiled ARM64 Smart Pro S frontend and worker.
