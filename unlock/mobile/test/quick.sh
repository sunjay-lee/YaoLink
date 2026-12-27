#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
: "${ANDROID_HOME:?Use Android SDK with platform 35 and Build Tools 35.0.0}" "${ZXING:?Path to ZXing core 3.5.3 JAR}"
tools="${BUILD_TOOLS:-$ANDROID_HOME/build-tools/35.0.0}"
platform="${ANDROID_JAR:-$ANDROID_HOME/platforms/android-35/android.jar}"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8 -source 8 -target 8 -Xlint:-options \
  -bootclasspath "$tools/core-lambda-stubs.jar:$platform" -classpath "$ZXING" -d "$out" \
  ../src/*.java ../../../android/src/*.java QuickTapTests.java PairingLayoutTests.java
java -cp "$out" cn.yaolink.unlock.QuickTapTests
java -cp "$out" cn.yaolink.unlock.PairingLayoutTests
