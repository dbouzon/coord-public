# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
# Windows smoke test of the delivered P0 archive. Cleanup is forced.
# Test Ctrl+C and console close separately on an interactive Windows host.
param([string]$Dist = "dist-p0")
$ErrorActionPreference = 'Stop'
if (-not [Environment]::Is64BitOperatingSystem -or $env:OS -ne 'Windows_NT') {
    throw 'Windows amd64 required'
}
$distPath = (Resolve-Path $Dist).Path
$archive = Join-Path $distPath 'coord-server-windows-amd64.zip'
$line = Get-Content (Join-Path $distPath 'SHA256SUMS') |
    Where-Object { $_ -match '^[0-9a-fA-F]{64}\s+\*?coord-server-windows-amd64\.zip$' }
if (@($line).Count -ne 1) { throw 'Windows checksum missing or ambiguous' }
$expected = ($line -split '\s+')[0]
if ((Get-FileHash $archive -Algorithm SHA256).Hash -ne $expected) { throw 'Checksum mismatch' }
$root = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString())
$proc = $null
function Start-Pack {
    $listener = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, 0)
    $listener.Start()
    $script:port = $listener.LocalEndpoint.Port
    $listener.Stop()
    $params = @{FilePath=(Join-Path $root 'windows\coord-server.exe'); ArgumentList=@('--port', "$port"); WorkingDirectory=(Join-Path $root 'windows'); PassThru=$true}
    $script:proc = Start-Process @params
    $timer = [Diagnostics.Stopwatch]::StartNew()
    while ($timer.ElapsedMilliseconds -lt 30000) {
        if ($proc.HasExited) { throw 'Server exited before health' }
        try {
            $health = Invoke-RestMethod "http://127.0.0.1:$port/health" -TimeoutSec 1
            if ($health.status -eq 'ok' -and $health.missions -contains 'demo') { return }
        } catch {}
        Start-Sleep -Milliseconds 100
    }
    throw 'Health timeout'
}
function Stop-Pack {
    if ($proc -and -not $proc.HasExited) {
        Stop-Process -Id $proc.Id
        $proc.WaitForExit()
    }
    $script:proc = $null
}
try {
    Expand-Archive -LiteralPath $archive -DestinationPath $root
    $dir = Join-Path $root 'windows'
    $files = @(Get-ChildItem $dir -File | Select-Object -ExpandProperty Name | Sort-Object)
    $expectedFiles = @('coord-server.exe','LICENSE','README-DEMARRAGE.md','README-START.md' | Sort-Object)
    if (@(Compare-Object $files $expectedFiles).Count -ne 0) { throw 'Unexpected archive contents' }
    Start-Pack
    $config = Join-Path $dir 'config.toml'
    if (-not (Test-Path $config) -or -not (Test-Path (Join-Path $dir 'data'))) { throw 'Missing local state' }
    $hash1 = (Get-FileHash $config).Hash
    $demo = Invoke-RestMethod "http://127.0.0.1:$port/missions/demo"
    if (-not $demo.ok) { throw 'Demo failed' }
    Stop-Pack
    Start-Pack
    if ((Get-FileHash $config).Hash -ne $hash1) { throw 'Configuration changed on restart' }
    Stop-Pack
    Remove-Item -Recurse -Force (Join-Path $dir 'data'), $config
    Start-Pack
    if (-not (Test-Path $config)) { throw 'Fresh configuration missing' }
    Stop-Pack
    Write-Host 'Windows P0 smoke PASS. Ctrl+C and console close require separate manual tests.'
} finally {
    Stop-Pack
    if (Test-Path $root) { Remove-Item -Recurse -Force $root }
}
