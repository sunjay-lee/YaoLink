#!/usr/bin/env bash
# Linux/WSL x64. Package the optional service INSIDE the asInvoker main binary.
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ $# -gt 1 || ( $# -gt 0 && $1 != --windows-only ) ]]; then
  echo 'Usage: bash scripts/build-full.sh [--windows-only]' >&2
  exit 2
fi
export GOFLAGS="-buildvcs=false -mod=vendor" GOPROXY=off
export YAOLINK_JVM="$PWD/unlock/mobile/test/run.sh"
mkdir -p dist
bash unlock/win/build.sh
export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
go vet -tags yaolink_bundle ./...
go build -tags yaolink_bundle -trimpath -ldflags="-s -w -H windowsgui" -o dist/YaoLink.exe ./cmd/yaolink
if [[ $# == 0 ]]; then
  export APK_OUT="$PWD/dist/YaoLink.apk"
  bash android/build.sh
fi
