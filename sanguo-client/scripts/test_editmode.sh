#!/usr/bin/env sh
set -eu
exec python "$(dirname "$0")/test_editmode.py" "$@"
