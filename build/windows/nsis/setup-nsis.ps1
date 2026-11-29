param([Parameter(Mandatory = $true)][string]$Dir)

$ErrorActionPreference = 'Stop'

if (Test-Path (Join-Path $Dir 'makensis.exe')) {
    exit 0
}

New-Item -ItemType Directory -Force -Path $Dir | Out-Null

$pkg = Join-Path $Dir 'nsis.7z'
if (-not (Test-Path $pkg)) {
    Invoke-WebRequest -UseBasicParsing `
        -Uri 'https://github.com/electron-userland/electron-builder-binaries/releases/download/nsis-3.0.4.1/nsis-3.0.4.1.7z' `
        -OutFile $pkg
}

tar -xf $pkg -C $Dir
Remove-Item $pkg -Force

if (-not (Test-Path (Join-Path $Dir 'makensis.exe'))) {
    throw 'Failed to extract NSIS. Install NSIS manually and make sure makensis is in PATH.'
}
