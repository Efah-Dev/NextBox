#!/usr/bin/env bash
# Puts the runnable NextBox together in ui/dist:
#
#   NextBox.exe          NextBox: the core process, which starts the interface
#   core/                the proxy core (NextBoxCore.exe, built from NextBox-core), libcronet, wintun, the service program
#                        (built here, and checked to be this version's)
#   runtime/             the interface (NextBoxUi.exe) with Qt's files
#   licenses/, LICENSE, THIRD_PARTY_NOTICES.md
#
# Build the interface first (bash ui/build.sh); the core is built here
# (ui/build-core.sh). Never packs a config folder.
set -e
cd "$(dirname "$0")"
export PATH="/c/Qt/6.12.1/mingw_64/bin:/c/Qt/Tools/mingw1510_64/bin:$PATH"
BIN=../build/bin
OUT=dist
# the core, always built here: with the flags that make it a program without a console
bash ./build-core.sh
# the service program, always built here too: a copy left from an earlier
# version is "outdated" to this NextBox for ever, however often it is installed
powershell -NoProfile -ExecutionPolicy Bypass -File ../scripts/build-service.ps1
WANT=$("$BIN/nextbox-core.exe" --describe-service | tr -d '\r')
HAVE=$("$BIN/core/NextBoxService.exe" --describe | tr -d '\r')
if [ -z "$WANT" ] || [ "$WANT" != "$HAVE" ]; then
  echo "the service program does not belong to this NextBox: it is $HAVE, NextBox works with $WANT"; exit 1
fi
echo "service: $HAVE"
# the proxy core is built by scripts/build-core.ps1 from ../NextBox-core: the
# one in the package must be that source as it is committed now
if [ -d ../../NextBox-core/.git ] || [ -f ../../NextBox-core/.git ]; then
  SRC=$(git -C ../../NextBox-core rev-parse HEAD)
  if [ -n "$(git -C ../../NextBox-core status --porcelain)" ]; then echo "NextBox-core has changes that are not committed: the package would hold a core nobody can name"; exit 1; fi
  if ! "$BIN/core/NextBoxCore.exe" version | tr -d '\r' | grep -q "^Revision: $SRC$"; then
    echo "core/NextBoxCore.exe was not built from NextBox-core as it is now ($SRC): run scripts/build-core.ps1"; exit 1
  fi
fi
"$BIN/core/NextBoxCore.exe" version | head -1
if [ -e "$OUT/config" ]; then echo "dist/config exists: remove it first (it is somebody's data)"; exit 1; fi
rm -rf "$OUT"
mkdir -p "$OUT/runtime" "$OUT/core"
cp "$BIN/nextbox-core.exe" "$OUT/NextBox.exe"
cp build/runtime/NextBoxUi.exe "$OUT/runtime/"
cp "$BIN/core/NextBoxCore.exe" "$BIN/core/libcronet.dll" "$BIN/core/NextBoxService.exe" "$OUT/core/"
# wintun.dll: a core on sing-box 1.15.0-beta.7 or later loads it from its own folder (TUN mode does
# not start without it); scripts/build-core.ps1 puts it beside the core it builds
if grep -aq "place wintun.dll next to" "$BIN/core/NextBoxCore.exe"; then
  if [ ! -f "$BIN/core/wintun.dll" ]; then echo "core/wintun.dll is missing: run scripts/build-core.ps1"; exit 1; fi
  if [ ! -f licenses/wintun-LICENSE.txt ]; then echo "licenses/wintun-LICENSE.txt is missing: run scripts/build-core.ps1"; exit 1; fi
  # the core refuses a wintun.dll whose digest is not the one it was built with
  DLLSUM=$(sha256sum "$BIN/core/wintun.dll" | cut -d' ' -f1)
  if ! grep -aq "$DLLSUM" "$BIN/core/NextBoxCore.exe"; then echo "core/wintun.dll is not the one this core expects: run scripts/build-core.ps1"; exit 1; fi
  cp "$BIN/core/wintun.dll" "$OUT/core/"
elif ! "$BIN/core/NextBoxCore.exe" version | grep -q "sing-box 1\.1[0-4]\.\|sing-box 1\.15\.0-beta\.[1-6])"; then
  # (a newer core that words it differently must not go out without the file unnoticed)
  echo "cannot tell whether this core needs wintun.dll beside it: look at how sing-tun loads it, and at this check"; exit 1
fi
windeployqt --release --qmldir qml --no-translations --no-system-d3d-compiler --no-opengl-sw \
  --skip-plugin-types qmltooling,generic,networkinformation,tls "$OUT/runtime/NextBoxUi.exe" >/dev/null
# only the Basic style of Qt Quick Controls is used
for s in Fusion Imagine Material Universal Windows FluentWinUI3; do
  rm -f "$OUT/runtime/Qt6QuickControls2$s.dll" "$OUT/runtime/Qt6QuickControls2${s}StyleImpl.dll"
  rm -rf "$OUT/runtime/qml/QtQuick/Controls/$s"
done
rm -rf "$OUT/runtime/qml/QtQuick/Controls/Native"
# descriptions of the QML types for editors and linters: nothing reads them at run time
find "$OUT/runtime/qml" -name "*.qmltypes" -delete
# picture formats nobody can choose (a background is PNG, JPG, WebP, GIF or BMP)
for f in qtiff qicns qtga qwbmp; do rm -f "$OUT/runtime/imageformats/$f.dll"; done
# libraries nothing left in the package asks for (checked against the import tables)
for lib in Qt6QuickNativeStyle; do
  if ! grep -l -a "$lib.dll" "$OUT"/runtime/*.exe "$OUT"/runtime/*.dll "$OUT"/runtime/qml -r 2>/dev/null | grep -v "/$lib.dll" | grep -q .; then rm -f "$OUT/runtime/$lib.dll"; fi
done
# the interface's font, for computers that do not have it (Windows 10); taken from this one, which does
FONT=/c/Windows/Fonts/NotoSansSC-VF.ttf
if [ ! -f "$FONT" ]; then echo "missing $FONT: the package would have no font of its own"; exit 1; fi
mkdir -p "$OUT/runtime/fonts"
cp "$FONT" "$OUT/runtime/fonts/"
# the licence texts of what is in the package, and the notices that list them
mkdir -p "$OUT/licenses"
cp licenses/* "$OUT/licenses/"
cp ../LICENSE ../THIRD_PARTY_NOTICES.md "$OUT/"
echo "dist: $(du -sh "$OUT" | cut -f1)"; ls "$OUT"
