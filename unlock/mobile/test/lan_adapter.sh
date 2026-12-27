#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
# Keep the fake Android API on this isolated JVM classpath only.
java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8 -d "$out" \
  ../src/{LocalLan,LanPolicy,Peer,Wire}.java lanadapter/android/*/*.java lanadapter/LanAdapterTests.java
java -cp "$out" cn.yaolink.unlock.LanAdapterTests
