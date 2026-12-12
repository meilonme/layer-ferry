param([ValidatePattern('^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$')][string]$Version = '0.9.0-dev')
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath (Join-Path $PSScriptRoot '..')
$local = Join-Path (Get-Location) '.tools\go\bin\go.exe'
if (Test-Path $local) { $go = $local } else { $go = (Get-Command go.exe -ErrorAction Stop).Source }
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
& $go test ./...
if ($LASTEXITCODE -ne 0) { throw 'go test failed' }
New-Item -ItemType Directory -Force -Path build | Out-Null
& (Join-Path $PSScriptRoot 'build-windows.ps1') -Go $go -Version $Version -Build (Join-Path (Get-Location) 'build')
Write-Host 'Build output: build/LayerFerry.exe'
