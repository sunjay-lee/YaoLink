#!/usr/bin/env bash
# Exercise the unmodified Android request code with an in-memory host.
set -euo pipefail
cd "$(dirname "$0")"
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8 -d "$out" \
    ../../android/src/PowerRequest.java timer/*.java
java -cp "$out" cn.yaolink.lan.ScheduleTests
