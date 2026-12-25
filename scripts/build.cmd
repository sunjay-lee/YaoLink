@echo off
setlocal
cd /d "%~dp0.." || exit /b 1
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0
go test -buildvcs=false ./... || exit /b 1
if not exist dist mkdir dist || exit /b 1
go build -buildvcs=false -trimpath -ldflags="-s -w -H windowsgui" -o dist\YaoLink.exe ./cmd/yaolink || exit /b 1
echo Built dist\YaoLink.exe
