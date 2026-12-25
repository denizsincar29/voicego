param([Parameter(Mandatory=$true)][string]$Directory)
$ErrorActionPreference = 'Stop'
$Directory = (Resolve-Path $Directory).Path
$env:VOICEGO_PREVIEW_ROOT = $Directory
$log = Join-Path $Directory 'daemon.stderr.log'
$daemon = Start-Process -FilePath "$Directory/voicegod.exe" -ArgumentList "-config `"$Directory/voicego.toml`"" -PassThru -RedirectStandardError $log -RedirectStandardOutput "$Directory/daemon.stdout.log"
try {
    $deadline = [DateTime]::UtcNow.AddSeconds(25)
    $ready = $false
    do {
        $daemon.Refresh()
        if ($daemon.HasExited) { throw "Daemon exited: $($daemon.ExitCode)" }
        $tcp = [Net.Sockets.TcpClient]::new()
        try {
            $tcp.Connect('127.0.0.1', 6560)
            $ready = $true
        } catch { Start-Sleep -Milliseconds 250 }
        finally { $tcp.Dispose() }
    } until ($ready -or [DateTime]::UtcNow -gt $deadline)
    if (-not $ready) { throw 'TCP listener did not become ready' }
    & "$Directory/voicego-say.exe" --timeout 15s 'native Windows SSIP gRPC smoke'
    if ($LASTEXITCODE -ne 0) { throw 'SSIP synthesis did not complete' }
} finally {
    if (-not $daemon.HasExited) { Stop-Process -Id $daemon.Id -Force; $daemon.WaitForExit() }
    if (Test-Path $log) { Get-Content $log }
}
