#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
: "${ANDROID_HOME:?Use Android SDK with platform 35 and Build Tools 35.0.0}" "${ZXING:?Path to ZXing core 3.5.3 JAR}"
if [[ $# -eq 0 ]]; then
  : "${KEYSTORE:?Path of the PKCS12 signing key}" "${KS_PASS:?Set signing password}"
elif [[ $# -ne 1 || $1 != --unsigned ]]; then
  echo "Usage: bash android/build.sh [--unsigned]" >&2
  exit 2
fi
tools="${BUILD_TOOLS:-$ANDROID_HOME/build-tools/35.0.0}"
platform="${ANDROID_JAR:-$ANDROID_HOME/platforms/android-35/android.jar}"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
mkdir -p "$out"/{assets,classes,dex}
echo "8d8064c1636fdaef7189dd9055c7d59950a8940a12f2293956446ec3c109fd82  $ZXING" | sha256sum -c -
cp ../LICENSE ZXing-LICENSE.txt "$out/assets/"
cp ../ui/web/{phone.html,phone.js,icons.js,link.js,ui.css,logo.svg} native.js controls.css "$out/assets/"
sed -i 's@</head>@<link rel="stylesheet" href="/controls.css"></head>@;s@</body>@<script src="/native.js"></script></body>@' "$out/assets/phone.html"
"$tools/aapt2" compile --dir res -o "$out/r.zip"
"$tools/aapt2" link -I "$platform" --manifest AndroidManifest.xml -A "$out/assets" -o "$out/unsigned.apk" "$out/r.zip"
java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8 -source 8 -target 8 -Xlint:-options -bootclasspath "$tools/core-lambda-stubs.jar:$platform" -classpath "$ZXING" -d "$out/classes" src/*.java ../unlock/mobile/src/*.java
java -m jdk.jartool/sun.tools.jar.Main cf "$out/classes.jar" -C "$out/classes" .
"$tools/d8" --min-api 29 --lib "$platform" --output "$out/dex" "$out/classes.jar" "$ZXING"
(cd "$out/dex" && zip -q -X -0 ../unsigned.apk classes.dex)
"$tools/zipalign" -f 4 "$out/unsigned.apk" "$out/aligned.apk"
if [[ ${1:-} == --unsigned ]]; then
  "$tools/zipalign" -c 4 "$out/aligned.apk"
  mkdir -p ../dist
  cp "$out/aligned.apk" ../dist/YaoLink-unsigned.apk
  sha256sum ../dist/YaoLink-unsigned.apk
  exit 0
fi
"$tools/apksigner" sign --ks "$KEYSTORE" --ks-pass env:KS_PASS --v4-signing-enabled false --out "${APK_OUT:-YaoLink.apk}" "$out/aligned.apk"
"$tools/zipalign" -c 4 "${APK_OUT:-YaoLink.apk}"
"$tools/apksigner" verify --verbose --print-certs "${APK_OUT:-YaoLink.apk}"
