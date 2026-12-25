#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
: "${ANDROID_HOME:?Use Android SDK with platform 35 and Build Tools 35.0.0}" "${KEYSTORE:?Path of the PKCS12 signing key}" "${KS_PASS:?Set signing password}" "${ZXING:?Path to ZXing core 3.5.3 JAR}"
tools="${BUILD_TOOLS:-$ANDROID_HOME/build-tools/35.0.0}"
platform="${ANDROID_JAR:-$ANDROID_HOME/platforms/android-35/android.jar}"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
mkdir -p "$out"/{assets,classes,dex}
cp ../LICENSE ZXing-LICENSE.txt "$out/assets/"
cp ../ui/web/{phone.html,phone.js,icons.js,link.js,ui.css,logo.svg} native.js "$out/assets/"
sed -i 's@</body>@<script src="/native.js"></script></body>@' "$out/assets/phone.html"
"$tools/aapt2" compile --dir res -o "$out/r.zip"
"$tools/aapt2" link -I "$platform" --manifest AndroidManifest.xml -A "$out/assets" -o "$out/unsigned.apk" "$out/r.zip"
java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8 -source 8 -target 8 -Xlint:-options -bootclasspath "$tools/core-lambda-stubs.jar:$platform" -classpath "$ZXING" -d "$out/classes" src/*.java
java -m jdk.jartool/sun.tools.jar.Main cf "$out/classes.jar" -C "$out/classes" .
"$tools/d8" --min-api 29 --lib "$platform" --output "$out/dex" "$out/classes.jar" "$ZXING"
(cd "$out/dex" && zip -q -X -0 ../unsigned.apk classes.dex)
"$tools/zipalign" -f 4 "$out/unsigned.apk" "$out/aligned.apk"
"$tools/apksigner" sign --ks "$KEYSTORE" --ks-pass env:KS_PASS --v4-signing-enabled false --out "${APK_OUT:-YaoLink.apk}" "$out/aligned.apk"
"$tools/apksigner" verify --verbose --print-certs "${APK_OUT:-YaoLink.apk}"
