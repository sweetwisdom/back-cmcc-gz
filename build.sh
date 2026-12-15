#!/usr/bin/env bash
# 构建 Windows x64 桌面程序和控制台程序，保留已有 dist/data。
set -euo pipefail
cd "$(dirname "$0")"
VERSION="$(node tools/version.mjs "${VERSION:-}")"
export CGO_ENABLED=0
export MYGO_LDFLAGS="-s -w -X main.version=${VERSION}"
pnpm --dir frontend install --frozen-lockfile
go tool mygo generate
pnpm --dir frontend build
go vet ./...
go test -p 1 ./...
go tool mygo build -platform windows/amd64 -skip-installer -o build/staging
OUT="dist/mcloudmount-desktop-windows-amd64"
mkdir -p "$OUT"
cp build/staging/windows-amd64/mCloudMount.exe "$OUT/mcloudmount.exe"
go tool go-winres make --in winres/winres.json --out cmd/mcloudmount/rsrc --arch amd64 --file-version "$VERSION" --product-version "$VERSION"
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o "$OUT/mcloudmount-cli.exe" ./cmd/mcloudmount
cp README.md LICENSE CHANGELOG.md "$OUT/"
(cd "$OUT" && zip -q -FS "../mcloudmount-${VERSION}-desktop-windows-amd64.zip" mcloudmount.exe mcloudmount-cli.exe README.md LICENSE CHANGELOG.md)
(cd dist && sha256sum "mcloudmount-${VERSION}-desktop-windows-amd64.zip" > SHA256SUMS-desktop.txt)
printf '%s\n' "$OUT/" "$OUT/mcloudmount.exe" "dist/mcloudmount-${VERSION}-desktop-windows-amd64.zip"
