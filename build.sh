#!/bin/sh
# Сборка на Linux: go, binutils-mingw-w64-x86-64, nsis
set -e
cd "$(dirname "$0")"
mkdir -p dist
(cd build && x86_64-w64-mingw32-windres --preprocessor=cpp --preprocessor-arg=-P --preprocessor-arg=-DRC_INVOKED -O coff -o ../rsrc_windows_amd64.syso app.rc)
go test .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/WindowsAppUpdater.exe .
makensis -V2 -INPUTCHARSET UTF8 installer/setup.nsi
VERSION=$(sed -n 's/^!define VERSION "\(.*\)"$/\1/p' installer/setup.nsi)
(cd dist && sha256sum "Windows-APP-Updater-$VERSION-Setup-x64.exe" > SHA256SUMS.txt)
