#!/usr/bin/env bash
# Puts the runnable NextBox together in ui/dist:
#
#   NextBox.exe          NextBox: the core process, which starts the interface
#   core/                the proxy core (NextBoxCore.exe, built from NextBox-core), libcronet, the service program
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
if [ -e "$OUT/config" ]; then echo "dist/config exists: remove it first (it is somebody's data)"; exit 1; fi
rm -rf "$OUT"
mkdir -p "$OUT/runtime" "$OUT/core"
cp "$BIN/nextbox-core.exe" "$OUT/NextBox.exe"
cp build/runtime/NextBoxUi.exe "$OUT/runtime/"
cp "$BIN/core/NextBoxCore.exe" "$BIN/core/libcronet.dll" "$BIN/core/NextBoxService.exe" "$OUT/core/"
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
