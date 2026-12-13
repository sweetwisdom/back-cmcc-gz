#!/usr/bin/env bash
# 构建 Windows x64 桌面程序和控制台程序，保留已有 dist/data。
set -euo pipefail
cd "$(dirname "$0")"
VERSION="${VERSION:-1.1.0}"
VERSION="${VERSION#v}"
export CGO_ENABLED=0
export MYGO_LDFLAGS="-s -w -X main.version=${VERSION}"
pnpm --dir frontend install --frozen-lockfile
go tool mygo generate
pnpm --dir frontend build
go vet ./...
go test -p 1 ./...
go tool mygo build -platform windows/amd64 -skip-installer -o build/desktop
OUT="dist/mcloudmount-desktop-windows-amd64"
mkdir -p "$OUT"
cp build/desktop/windows-amd64/mCloudMount.exe "$OUT/mcloudmount.exe"
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o "$OUT/mcloudmount-cli.exe" ./cmd/mcloudmount
cp README.md LICENSE "$OUT/"
(cd "$OUT" && zip -q -FS "../mcloudmount-${VERSION}-desktop-windows-amd64.zip" mcloudmount.exe mcloudmount-cli.exe README.md LICENSE)
(cd dist && sha256sum "mcloudmount-${VERSION}-desktop-windows-amd64.zip" > SHA256SUMS-desktop.txt)
