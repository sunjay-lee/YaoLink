#!/usr/bin/env bash
# JDK 21, Android SDK platform 35, Build Tools 35.0.0, zip.
# Run in the directory containing AndroidManifest.xml, or specify project & output.
set -euo pipefail
: "${ANDROID_HOME:?Set ANDROID_HOME}" "${KEYSTORE:?Set KEYSTORE to a PKCS12 file}" "${KS_PASS:?Set KS_PASS via the environment}"
project="$(cd "${1:-$(dirname "$0")}" && pwd)"
apk="${2:-$project/YaoLinkUnlock.apk}"
mkdir -p "$(dirname "$apk")"
tools="${BUILD_TOOLS:-$ANDROID_HOME/build-tools/35.0.0}"
platform="${ANDROID_JAR:-$ANDROID_HOME/platforms/android-35/android.jar}"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
mkdir -p "$out"/{assets,classes,dex,gen}
link=()
classpath=()
extra=()
if [[ -d "$project/assets" ]]; then cp -R "$project/assets/." "$out/assets/"; fi
if [[ -f "$project/LICENSE" ]]; then cp "$project/LICENSE" "$out/assets/"; fi
if [[ -n "${ZXING:-}" ]]; then
  # ZXing core 3.5.3 from Maven Central.
  echo "8d8064c1636fdaef7189dd9055c7d59950a8940a12f2293956446ec3c109fd82  $ZXING" | sha256sum -c -
  if [[ -f "$project/ZXing-LICENSE.txt" ]]; then cp "$project/ZXing-LICENSE.txt" "$out/assets/"; fi
  test -f "$out/assets/ZXing-LICENSE.txt" || { echo "Missing ZXing-LICENSE.txt"; exit 1; }
  classpath=(-classpath "$ZXING")
  extra=("$ZXING")
fi
if [[ -d "$project/res" ]]; then
  "$tools/aapt2" compile --dir "$project/res" -o "$out/resources.zip"
  link+=("$out/resources.zip")
fi
"$tools/aapt2" link -I "$platform" --manifest "$project/AndroidManifest.xml" --java "$out/gen" -A "$out/assets" -o "$out/unsigned.apk" "${link[@]}"
min_sdk=$("$tools/aapt" dump badging "$out/unsigned.apk" | sed -n "s/^sdkVersion:'\([0-9]*\)'.*/\1/p")
: "${min_sdk:?Declare android:minSdkVersion in AndroidManifest.xml}"
mapfile -d '' sources < <(find "$project/src" "$out/gen" -type f -name '*.java' -print0 | sort -z)
java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8 -source 8 -target 8 -Xlint:-options -bootclasspath "$tools/core-lambda-stubs.jar:$platform" "${classpath[@]}" -d "$out/classes" "${sources[@]}"
java -m jdk.jartool/sun.tools.jar.Main cf "$out/classes.jar" -C "$out/classes" .
"$tools/d8" --min-api "$min_sdk" --lib "$platform" --output "$out/dex" "$out/classes.jar" "${extra[@]}"
(cd "$out/dex" && zip -q -X -0 ../unsigned.apk classes*.dex)
"$tools/zipalign" -f 4 "$out/unsigned.apk" "$out/aligned.apk"
"$tools/apksigner" sign --ks "$KEYSTORE" --ks-pass env:KS_PASS --v4-signing-enabled false --out "$out/signed.apk" "$out/aligned.apk"
"$tools/zipalign" -c 4 "$out/signed.apk"
"$tools/apksigner" verify --verbose --print-certs "$out/signed.apk"
"$tools/aapt" dump badging "$out/signed.apk" | grep -E '^(package|sdkVersion|targetSdkVersion|application-label|launchable-activity|uses-permission):'
cp "$out/signed.apk" "$apk"
sha256sum "$apk"
