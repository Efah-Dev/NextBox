#!/usr/bin/env bash
# Builds the core process into build/bin/nextbox-core.exe.
#
# -H windowsgui: the core is a Windows program without a console. Built as a
# console program (Go's default) it opened a black console window whenever
# Windows itself started it: at sign-in (the autostart entry runs
# "nextbox-core.exe --minimized") and after an update. What it prints still
# reaches a pipe or a file it was given (--describe, the tests).
set -e
cd "$(dirname "$0")/.."
go build -trimpath -ldflags "-s -w -H windowsgui" -tags nextbox_core -o build/bin/nextbox-core.exe ./cmd/nextbox-core
echo "core: $(ls -la build/bin/nextbox-core.exe | awk '{print $5}') bytes"
