#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8 -d "$out" ../src/{Wire,Peer}.java GuardTests.java
keytool -genkeypair -keystore "$out/fixture.p12" -storetype PKCS12 -storepass loopback-only -alias fixture -keyalg EC -groupname secp256r1 -validity 1 -dname 'CN=Fixture' -ext 'SAN=IP:192.168.10.21' >/dev/null
java -cp "$out" cn.yaolink.unlock.GuardTests "$out/fixture.p12"
