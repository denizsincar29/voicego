param([string]$Destination = (Join-Path $PWD 'build/windows-preview'))
$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$Destination = [IO.Path]::GetFullPath($Destination)
New-Item -ItemType Directory -Force -Path "$Destination/plugins" | Out-Null
$env:CGO_ENABLED = '0'
Push-Location $root
try {
    foreach ($pair in @(
        @('voicegod.exe','./cmd/voicegod'),
        @('voicego-say.exe','./cmd/voicego-say'),
        @('plugins/voicego-engine-stub.exe','./cmd/voicego-engine-stub')
    )) {
        & go build -trimpath -o (Join-Path $Destination $pair[0]) $pair[1]
        if ($LASTEXITCODE -ne 0) { throw "go build failed: $($pair[1])" }
    }
    Copy-Item configs/windows-preview/* $Destination
    Copy-Item LICENSE $Destination
    Copy-Item docs/WINDOWS_PREVIEW.md $Destination/README.md
} finally { Pop-Location }
