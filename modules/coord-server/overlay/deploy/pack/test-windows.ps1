# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
# Run only on a disposable Windows CI runner.
$ErrorActionPreference = 'Stop'
$root = Join-Path $env:ProgramData 'COORD'
if ((Test-Path $root) -or (Get-Service COORD-Server -ErrorAction SilentlyContinue)) {
    throw 'Environment non vierge : recette annulée.'
}
$stage = Join-Path $env:RUNNER_TEMP 'coord-pack-windows'
New-Item -ItemType Directory -Force -Path "$stage/bin","$stage/config","$stage/docs","$stage/licenses" | Out-Null
try {
    Push-Location go
    try {
        & go build -o "$stage/bin/coord-manager.exe" ./cmd/coord-manager
        if ($LASTEXITCODE -ne 0) { throw 'Build Manager' }
        & go build -o "$stage/bin/coord-service.exe" ./cmd/coord-service-windows
        if ($LASTEXITCODE -ne 0) { throw 'Build service' }
    } finally { Pop-Location }
    Copy-Item deploy/pack/install.ps1 $stage
    Copy-Item deploy/pack/config.init.json,docs/catalogue/api.json "$stage/config"
    Copy-Item deploy/pack/README-pack.md "$stage/docs"
    Copy-Item LICENSE "$stage/licenses/LICENSE-AGPL-3.0"
    Copy-Item LICENSE-COMMERCIALE.md "$stage/licenses"
    try {
        & "$stage/install.ps1" -AssertionPublicKey ('00' * 32)
    } catch {
        Write-Host '=== DIAGNOSTIC ECHEC INSTALL/START ==='
        foreach ($f in @('service-host.log','manager.log')) {
            $p = Join-Path $root $f
            if (Test-Path $p) { Write-Host "--- $f ---"; Get-Content $p -ErrorAction SilentlyContinue | Select-Object -Last 40 | Write-Host }
        }
        Write-Host '--- sc qc COORD-Server ---'
        & sc.exe qc COORD-Server 2>&1 | Write-Host
        Write-Host '--- sc qfailure COORD-Server ---'
        & sc.exe qfailure COORD-Server 2>&1 | Write-Host
        Write-Host '--- evenements Systeme recents (COORD / Service Control Manager) ---'
        Get-WinEvent -FilterHashTable @{LogName='System'; StartTime=(Get-Date).AddMinutes(-10)} -MaxEvents 30 -ErrorAction SilentlyContinue |
            Where-Object { $_.Message -match 'COORD|Service Control Manager' } |
            ForEach-Object { Write-Host ("{0} [{1}] {2}" -f $_.TimeCreated, $_.Id, ($_.Message -replace '\s+',' ').Substring(0, [Math]::Min(300, ($_.Message -replace '\s+',' ').Length))) }
        throw
    }
    function Assert-Manager {
        for ($i = 0; $i -lt 30; $i++) {
            try {
                $r = Invoke-WebRequest -UseBasicParsing -Uri 'http://127.0.0.1:8790/' -TimeoutSec 2
                if ($r.StatusCode -eq 200 -and $r.Content -match '<html|<!doctype') { return }
            } catch {}
            Start-Sleep -Seconds 1
        }
        throw 'Interface Manager indisponible'
    }
    Assert-Manager
    Stop-Service COORD-Server
    try {
        Start-Service COORD-Server
    } catch {
        if (Test-Path (Join-Path $root 'service-host.log')) {
            Write-Host '--- service-host.log (redemarrage) ---'
            Get-Content (Join-Path $root 'service-host.log') | Select-Object -Last 20 | Write-Host
        }
        throw
    }
    Assert-Manager
    if (-not (Test-Path "$root/data/registre-firefox.sqlite")) { throw 'Registre absent' }
    Write-Host 'WINDOWS_SERVICE_OK'
} finally {
    $svc = Get-Service COORD-Server -ErrorAction SilentlyContinue
    if ($svc) {
        Stop-Service COORD-Server -ErrorAction SilentlyContinue
        & sc.exe delete COORD-Server | Out-Null
    }
    # The root was absent at the start of this disposable runner test.
    if (Test-Path $root) { Remove-Item -Recurse -Force $root }
}
