#!/usr/bin/env bash
set -euo pipefail
: "${ZXING:?Set ZXING to the absolute path of core-3.5.3.jar}"
cd "$(dirname "$0")"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
echo "8d8064c1636fdaef7189dd9055c7d59950a8940a12f2293956446ec3c109fd82  $ZXING" | sha256sum -c -
java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8 -cp "$ZXING" -d "$out" ../src/{Peer,PairCode}.java QrRead.java
(cd ../../win && go run -mod=vendor ../mobile/test/qr.go) | java -cp "$out:$ZXING" cn.yaolink.unlock.QrRead
