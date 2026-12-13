# Windows x64 桌面与 CLI 构建。用法：.\build.ps1 -Version 1.1.0
param([string]$Version = "1.1.0")
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
$Version = $Version.TrimStart("v")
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
go tool mygo build -platform windows/amd64 -skip-installer -o build/desktop
if ($LASTEXITCODE) { exit $LASTEXITCODE }
$desktopExe = @(Get-ChildItem -LiteralPath build/desktop -Recurse -Filter mCloudMount.exe)
if ($desktopExe.Count -ne 1) { throw "未找到唯一的桌面可执行程序" }
$out = "dist/mcloudmount-desktop-windows-amd64"
New-Item -ItemType Directory -Force $out | Out-Null
Copy-Item -LiteralPath $desktopExe[0].FullName -Destination "$out/mcloudmount.exe"
go build -trimpath -ldflags "-s -w -X main.version=$Version" -o "$out/mcloudmount-cli.exe" ./cmd/mcloudmount
if ($LASTEXITCODE) { exit $LASTEXITCODE }
Copy-Item -LiteralPath README.md,LICENSE -Destination $out
$zip = "dist/mcloudmount-$Version-desktop-windows-amd64.zip"
Compress-Archive -Force -LiteralPath "$out/mcloudmount.exe","$out/mcloudmount-cli.exe","$out/README.md","$out/LICENSE" -DestinationPath $zip
(Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash.ToLower() + "  " + (Split-Path $zip -Leaf) | Set-Content -LiteralPath "dist/SHA256SUMS-desktop.txt" -Encoding ascii
Remove-Item Env:MYGO_LDFLAGS
Get-Item -LiteralPath $zip
