# Windows x64 桌面与 CLI 构建。可用 -Version 校验预期版本。
param([string]$Version = "")
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
$Version = node tools/version.mjs $Version
if ($LASTEXITCODE) { exit $LASTEXITCODE }
$env:CGO_ENABLED = "0"
$env:MYGO_LDFLAGS = "-s -w -X main.version=$Version"

pnpm --dir frontend install --frozen-lockfile
if ($LASTEXITCODE) { exit $LASTEXITCODE }
go tool mygo generate
if ($LASTEXITCODE) { exit $LASTEXITCODE }
pnpm --dir frontend build
if ($LASTEXITCODE) { exit $LASTEXITCODE }
go vet ./...
if ($LASTEXITCODE) { exit $LASTEXITCODE }
go test -p 1 ./...
if ($LASTEXITCODE) { exit $LASTEXITCODE }
go tool mygo build -platform windows/amd64 -skip-installer -o build/staging
if ($LASTEXITCODE) { exit $LASTEXITCODE }
$out = "dist/mcloudmount-desktop-windows-amd64"
New-Item -ItemType Directory -Force $out | Out-Null
Copy-Item -LiteralPath build/staging/windows-amd64/mCloudMount.exe -Destination "$out/mcloudmount.exe"
go tool go-winres make --in winres/winres.json --out cmd/mcloudmount/rsrc --arch amd64 --file-version $Version --product-version $Version
if ($LASTEXITCODE) { exit $LASTEXITCODE }
go build -trimpath -ldflags "-s -w" -o "$out/mcloudmount-cli.exe" ./cmd/mcloudmount
if ($LASTEXITCODE) { exit $LASTEXITCODE }
Copy-Item -LiteralPath README.md,LICENSE,CHANGELOG.md -Destination $out
$zip = "dist/mcloudmount-$Version-desktop-windows-amd64.zip"
Compress-Archive -Force -LiteralPath "$out/mcloudmount.exe","$out/mcloudmount-cli.exe","$out/README.md","$out/LICENSE","$out/CHANGELOG.md" -DestinationPath $zip
(Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash.ToLower() + "  " + (Split-Path $zip -Leaf) | Set-Content -LiteralPath "dist/SHA256SUMS-desktop.txt" -Encoding ascii
Remove-Item Env:MYGO_LDFLAGS
Get-Item -LiteralPath $out, "$out/mcloudmount.exe", $zip | Select-Object -ExpandProperty FullName
