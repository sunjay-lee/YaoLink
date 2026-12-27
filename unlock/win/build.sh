#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
export GOWORK=off GOFLAGS="-buildvcs=false -mod=vendor" GOPROXY=off
export CXXWIN="${CXXWIN:-x86_64-w64-mingw32-g++-posix}"
CCWIN="${CCWIN:-x86_64-w64-mingw32-gcc-posix}"
WINDRES="${WINDRES:-x86_64-w64-mingw32-windres}"
mkdir -p manager/assets ../out
bash ../provider/build.sh
cp ../provider/build/{YaoLinkProvider.dll,ProviderSmoke.exe} manager/assets/
(cd resources && "$WINDRES" --preprocessor="$CCWIN" --preprocessor-arg=-E --preprocessor-arg=-x --preprocessor-arg=c -O coff -i setup.rc -o ../cmd/setup/resources_windows_amd64.syso)
go test -count=1 -race ./internal/bridge ./internal/envelope ./internal/lan ./manager
export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
go build -trimpath -ldflags="-s -w -H windowsgui" -o manager/assets/YaoLinkService.exe ./cmd/service
go vet -tags yaolink_bundle ./...
go build -tags yaolink_bundle -trimpath -ldflags="-s -w -H windowsgui" -o ../out/YaoLinkUnlockManager.exe ./cmd/setup
