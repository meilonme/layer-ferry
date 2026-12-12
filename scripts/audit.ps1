param(
    [string]$BinaryPath = '',
    [string]$Database = 'https://vuln.go.dev'
)
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath (Join-Path $PSScriptRoot '..')
$root = (Get-Location).Path
$localGo = Join-Path $root '.tools\go\bin\go.exe'
$go = if (Test-Path -LiteralPath $localGo) { $localGo } else { (Get-Command go.exe -ErrorAction Stop).Source }
$env:PATH = (Split-Path -Parent $go) + ';' + $env:PATH
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
$env:GOBIN = Join-Path $root '.tools\bin'
New-Item -ItemType Directory -Force -Path $env:GOBIN,(Join-Path $root 'build') | Out-Null
& $go install golang.org/x/vuln/cmd/govulncheck@v1.10.0
if ($LASTEXITCODE -ne 0) { throw 'govulncheck installation failed' }
$scanner = Join-Path $env:GOBIN 'govulncheck.exe'
& $go mod verify
if ($LASTEXITCODE -ne 0) { throw 'go mod verify failed' }
$reports = Join-Path $root 'build'
& $scanner -db $Database -version 2>&1 | Tee-Object -FilePath (Join-Path $reports 'govulncheck-version.txt')
if ($LASTEXITCODE -ne 0) { throw 'vulnerability database unavailable' }
function Invoke-Scan([string]$Report, [string[]]$ScanArgs) {
    & $scanner -db $Database @ScanArgs 2>&1 | Tee-Object -FilePath (Join-Path $reports $Report)
    if ($LASTEXITCODE -ne 0) { throw "Vulnerability scan failed or found vulnerabilities: $Report (exit $LASTEXITCODE)" }
}
Invoke-Scan 'govulncheck-final.txt' @('-show','verbose','./cmd/layerferry')
Invoke-Scan 'govulncheck-all.txt' @('-show','verbose','-test','./...')
Invoke-Scan 'govulncheck-modules.txt' @('-C','cmd/layerferry','-scan','module','-show','verbose')
if ($BinaryPath -ne '') {
    $binary = (Resolve-Path -LiteralPath $BinaryPath).Path
    Invoke-Scan 'govulncheck-binary.txt' @('-mode','binary','-show','verbose',$binary)
}
Write-Output 'All requested scans passed.'
