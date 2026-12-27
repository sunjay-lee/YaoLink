#!/usr/bin/env bash
set -eu
cd "$(dirname "$0")"
CXXWIN="${CXXWIN:-x86_64-w64-mingw32-g++}"
OUT="${OUT:-build}"
mkdir -p "$OUT"
c++ -std=c++17 -Wall -Wextra -Werror wire_test.cpp -o "$OUT/wire_test"
"$OUT/wire_test"
"$CXXWIN" -std=c++17 -Os -Wall -Wextra -Werror -fno-exceptions -fno-rtti -fstack-protector-strong \
  -D_UNICODE -DUNICODE -D_WIN32_WINNT=0x0A00 -DNTDDI_VERSION=0x0A000000 -shared -static -s \
  -Wl,--dynamicbase,--high-entropy-va,--nxcompat,--no-insert-timestamp \
  provider.cpp -o "$OUT/YaoLinkProvider.dll" -lole32 -luuid -lgdi32 -lsecur32 -ladvapi32 -luser32
"$CXXWIN" -std=c++17 -Os -Wall -Wextra -Werror -fno-exceptions -fno-rtti -fstack-protector-strong \
  -D_UNICODE -DUNICODE -D_WIN32_WINNT=0x0A00 -DNTDDI_VERSION=0x0A000000 -static -s \
  -Wl,--dynamicbase,--high-entropy-va,--nxcompat,--no-insert-timestamp \
  smoke.cpp -o "$OUT/ProviderSmoke.exe" -lole32 -luuid
python3 verify.py "$OUT/YaoLinkProvider.dll"
