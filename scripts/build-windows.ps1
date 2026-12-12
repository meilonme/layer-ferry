param(
    [Parameter(Mandatory=$true)][string]$Go,
    [Parameter(Mandatory=$true)][string]$Version,
    [Parameter(Mandatory=$true)][string]$Build
)
$ErrorActionPreference = 'Stop'
New-Item -ItemType Directory -Force -Path $Build | Out-Null
$work = Join-Path $Build ('.link-' + [guid]::NewGuid().ToString('N'))
try {
    New-Item -ItemType Directory -Path $work | Out-Null
    $exe = Join-Path $work 'LayerFerry.exe'
    $ico = Join-Path $work 'LayerFerry.ico'
    & $Go build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=$Version" -o $exe ./cmd/layerferry
    if ($LASTEXITCODE -ne 0) { throw 'go build failed' }
    & $Go run ./cmd/winresources -exe $exe -version $Version -icon $ico
    if ($LASTEXITCODE -ne 0) { throw 'Windows resource generation failed' }
    $info = (Get-Item -LiteralPath $exe).VersionInfo
    if ($info.ProductName -ne 'LayerFerry' -or $info.ProductVersion -ne $Version -or $info.FileVersion -ne $Version) { throw 'Windows version resource mismatch' }
    $target = Join-Path $Build 'LayerFerry.exe'
    if ([IO.File]::Exists($target)) {
        [IO.File]::Replace($exe,$target,(Join-Path $work 'previous.exe'))
    } else {
        [IO.File]::Move($exe,$target)
    }
    Copy-Item -LiteralPath $ico -Destination (Join-Path $Build 'LayerFerry.ico') -Force
} finally {
    if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }
}
