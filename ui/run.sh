#!/usr/bin/env bash
# Run the built UI with Qt on the PATH; arguments go to NextBoxUi.exe (see app/main.cpp).
cd "$(dirname "$0")"
export PATH="/c/Qt/6.12.1/mingw_64/bin:/c/Qt/Tools/mingw1510_64/bin:$PATH"
export QT_FORCE_STDERR_LOGGING=1
exec ./build/runtime/NextBoxUi.exe "$@"
