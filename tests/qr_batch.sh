#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
: "${ZXING:?Set an absolute path to ZXing core 3.5.3}"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
go run tests/qr_samples.go "$work"
java -m jdk.compiler/com.sun.tools.javac.Main -d "$work" -cp "$ZXING" android/src/PairCode.java tests/QRBatch.java
java -Xmx256m -cp "$work:$ZXING" cn.yaolink.lan.QRBatch "$work"
