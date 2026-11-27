#!/bin/sh
DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)" || exit 1
exec sh "$DIR/launch.sh" --check-startup
