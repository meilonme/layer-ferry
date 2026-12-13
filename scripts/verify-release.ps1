param(
    [Parameter(Mandatory=$true)]
    [ValidatePattern('^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$')]
    [string]$Version
)
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath (Join-Path $PSScriptRoot '..')
$zip = Join-Path (Get-Location) "build/LayerFerry-$Version-windows-amd64.zip"
$checksum = "$zip.sha256"
$hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash.ToLowerInvariant()
$expected = "$hash  $([IO.Path]::GetFileName($zip))"
if ((Get-Content -LiteralPath $checksum -Raw).TrimEnd() -cne $expected) {
    throw 'Release ZIP checksum mismatch'
}
Add-Type -AssemblyName System.IO.Compression.FileSystem
$archive = [IO.Compression.ZipFile]::OpenRead($zip)
try {
    $names = @($archive.Entries | ForEach-Object { $_.FullName.Replace('\','/') })
    $required = @('LayerFerry.exe','README.md','README.zh-CN.md')
    foreach ($locale in @('en','zh-CN')) {
        foreach ($image in @('registry','registry-editor','remote-images','transfer','export','upload','sync','sync-plan','local-gc','registry-light','settings-light')) {
            $required += "docs/screenshots/$locale/$image.png"
        }
    }
    foreach ($name in $required) {
        if ($name -cnotin $names) { throw "Missing release entry: $name" }
    }
    if (@($names | Where-Object { $_ -match '(^|/)(data|\.tools|\.git)(/|$)|\.(db|sqlite|sqlite3|key|pem|pfx|p12)$|(^|/)\.env($|\.)' }).Count) {
        throw 'Unexpected local data or credential file in release'
    }
    $exeEntry = $archive.GetEntry('LayerFerry.exe')
    if ($null -eq $exeEntry -or $exeEntry.Length -eq 0) { throw 'Missing executable' }
    $exe = Join-Path (Get-Location) 'build/LayerFerry.exe'
    $stream = $exeEntry.Open()
    try {
        $embeddedHash = (Get-FileHash -InputStream $stream -Algorithm SHA256).Hash
        if ($embeddedHash -ne (Get-FileHash -LiteralPath $exe -Algorithm SHA256).Hash) {
            throw 'Packaged executable does not match the build'
        }
    } finally {
        $stream.Dispose()
    }
} finally {
    $archive.Dispose()
}
Write-Output "Release package verified: $([IO.Path]::GetFileName($zip))"
