#!/usr/bin/env bash
# Builds NextBox.exe of the Qt version, the core process, into
# build/bin/nextbox-core.exe (ui/package.sh puts it in the package under its
# real name; in build/bin that name belongs to the Wails build).
#
# -H windowsgui: the core is a Windows program without a console. Built as a
# console program (Go's default) it opened a black console window whenever
# Windows itself started it: at sign-in (the autostart entry runs
# "NextBox.exe --minimized") and after an update. What it prints still
# reaches a pipe or a file it was given (--describe, the tests).
set -e
cd "$(dirname "$0")/.."
# its icon and version, as a resource the Go linker takes from the package folder
WINDRES=$(ls /c/Qt/Tools/mingw*/bin/windres.exe 2>/dev/null | tail -1)
VERSION=$(sed -n 's/^const Version = "\(.*\)"/\1/p' internal/app/version.go)
NUMBERS=$(echo "$VERSION" | sed 's/-.*//; s/\./,/g'),0
SYSO=cmd/nextbox-core/rsrc_windows_amd64.syso
if [ -n "$WINDRES" ]; then
  (cd cmd/nextbox-core && PATH="$(dirname "$WINDRES"):$PATH" "$WINDRES" -O coff -D "NEXTBOX_VERSION=\\\"$VERSION\\\"" -D "NEXTBOX_VERSION_NUMBERS=$NUMBERS" -i app.rc -o rsrc_windows_amd64.syso)
else
  echo "no windres: NextBox.exe is built without its icon"; rm -f "$SYSO"
fi
go build -trimpath -ldflags "-s -w -H windowsgui" -tags nextbox_core -o build/bin/nextbox-core.exe ./cmd/nextbox-core
echo "core: $(ls -la build/bin/nextbox-core.exe | awk '{print $5}') bytes"
