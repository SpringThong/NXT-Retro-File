#!/bin/sh
PORTS_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd) || exit 1
exec sh "$PORTS_DIR/NXT_Retro_File/launch.sh" "$@"
