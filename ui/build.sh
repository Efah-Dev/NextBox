#!/usr/bin/env bash
# Configure and build the UI (Release) with the Qt kit in C:\Qt.
set -e
cd "$(dirname "$0")"
export PATH="/c/Qt/Tools/mingw1510_64/bin:/c/Qt/Tools/CMake_64/bin:/c/Qt/Tools/Ninja:/c/Qt/6.12.1/mingw_64/bin:$PATH"
cmake -S . -B build -G Ninja -DCMAKE_BUILD_TYPE=Release -DCMAKE_PREFIX_PATH=C:/Qt/6.12.1/mingw_64 >/dev/null
cmake --build build
