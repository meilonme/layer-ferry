param(
    [ValidatePattern('^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$')]
    [string]$Version = '0.9.0-beta.18'
)
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath (Join-Path $PSScriptRoot '..')
$local = Join-Path (Get-Location) '.tools\go\bin\go.exe'
if (Test-Path $local) { $go = $local } else { $go = (Get-Command go.exe -ErrorAction Stop).Source }
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
& $go test -count=1 ./...
if ($LASTEXITCODE -ne 0) { throw 'go test failed' }
& $go vet ./...
if ($LASTEXITCODE -ne 0) { throw 'go vet failed' }
$build = Join-Path (Get-Location) 'build'
New-Item -ItemType Directory -Force -Path $build | Out-Null
$exe = Join-Path $build 'LayerFerry.exe'
& (Join-Path $PSScriptRoot 'build-windows.ps1') -Go $go -Version $Version -Build $build
$stage = Join-Path $build ("release-" + [guid]::NewGuid().ToString('N'))
$zip = Join-Path $build "LayerFerry-$Version-windows-amd64.zip"
try {
    New-Item -ItemType Directory -Path $stage | Out-Null
    Copy-Item -LiteralPath $exe -Destination $stage
    Copy-Item -LiteralPath 'README.md','README.zh-CN.md' -Destination $stage
    Copy-Item -LiteralPath 'docs' -Destination $stage -Recurse
    Compress-Archive -Path (Join-Path $stage '*') -DestinationPath $zip -Force
    $hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash.ToLowerInvariant()
    "$hash  $([IO.Path]::GetFileName($zip))" | Set-Content -LiteralPath "$zip.sha256" -Encoding ascii
    Get-Item $exe,$zip,"$zip.sha256" | Select-Object FullName,Length,LastWriteTime
    Write-Output "SHA256: $hash"
} finally {
    if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force }
}
