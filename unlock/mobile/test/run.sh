#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8 -d "$out" ../src/{Wire,Peer}.java ProtocolClient.java
java -cp "$out" cn.yaolink.unlock.ProtocolClient
