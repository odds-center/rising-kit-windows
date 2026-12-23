#!/bin/bash
# 맥이나 리눅스에서 윈도우용 RisingKit.exe 를 만든다 (Go 만 있으면 됨).
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p dist
# exe 아이콘 리소스
go run github.com/akavel/rsrc@latest -arch amd64 -ico assets/icon.ico -o rsrc_windows_amd64.syso
go run github.com/akavel/rsrc@latest -arch arm64 -ico assets/icon.ico -o rsrc_windows_arm64.syso
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui -s -w" -o dist/RisingKit.exe .
GOOS=windows GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui -s -w" -o dist/RisingKit-arm64.exe .
ls -la dist
