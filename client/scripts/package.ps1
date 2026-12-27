param([string]$Output = "dist")
$ErrorActionPreference = "Stop"
Push-Location (Join-Path $PSScriptRoot "..")
$PreviousCGO = $env:CGO_ENABLED
$Staging = Join-Path ([System.IO.Path]::GetTempPath()) ("PlainDrop-" + [guid]::NewGuid())
try {
    $env:CGO_ENABLED = "0"
    $Version = (Get-Content VERSION -Raw).Trim()
    $TargetOS = go env GOOS
    if ($LASTEXITCODE -ne 0 -or $TargetOS -ne "windows") { throw "The package target must be Windows." }
    $Architecture = go env GOARCH
    if ($LASTEXITCODE -ne 0) { throw "Cannot determine the target architecture." }
    New-Item -ItemType Directory -Path $Output, $Staging -Force | Out-Null
    go build -trimpath -ldflags "-H windowsgui" -o (Join-Path $Staging "PlainDrop.exe") .
    if ($LASTEXITCODE -ne 0) { throw "PlainDrop build failed." }
    Copy-Item README.md $Staging
    Compress-Archive -Path (Join-Path $Staging "*") -DestinationPath (Join-Path $Output "PlainDrop-$Version-windows-$Architecture.zip") -Force
} finally {
    $env:CGO_ENABLED = $PreviousCGO
    if (Test-Path $Staging) { Remove-Item -LiteralPath $Staging -Recurse -Force }
    Pop-Location
}
