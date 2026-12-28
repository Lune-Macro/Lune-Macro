#!/bin/sh
# Builds build/Lune.exe (Windows, 64-bit). Works on Windows (Git Bash) or cross-compiles from Linux/macOS.
# Needs Go 1.24+. No C compiler and no Wails CLI needed.
set -e
cd "$(dirname "$0")/.."
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags desktop,production -trimpath -ldflags "-s -w -H windowsgui" -o build/Lune.exe .
echo "built build/Lune.exe"
