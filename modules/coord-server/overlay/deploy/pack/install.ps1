# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
# Première installation uniquement. Conserver les données existantes.
param(
    [Parameter(Mandatory=$true)]
    [ValidatePattern('^[0-9a-fA-F]{64}$')]
    [string]$AssertionPublicKey
)
$ErrorActionPreference = 'Stop'
$identity = [Security.Principal.WindowsIdentity]::GetCurrent()
$principal = New-Object Security.Principal.WindowsPrincipal($identity)
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw 'PowerShell administrateur requis.'
}
$Root = Join-Path $env:ProgramData 'COORD'
if ((Get-Service -Name 'COORD-Server' -ErrorAction SilentlyContinue) -or (Test-Path $Root)) {
    throw 'Service ou répertoire COORD existant. Sauvegarder et migrer explicitement avant réinstallation.'
}
New-Item -ItemType Directory -Path $Root | Out-Null
& icacls.exe $Root /inheritance:r /grant:r '*S-1-5-18:(OI)(CI)F' '*S-1-5-32-544:(OI)(CI)F' | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'Protection du répertoire impossible.' }
foreach ($d in @('bin','config','docs','licenses','data')) {
    New-Item -ItemType Directory -Path (Join-Path $Root $d) | Out-Null
}
foreach ($name in @('coord-manager.exe','coord-service.exe')) {
    Copy-Item (Join-Path $PSScriptRoot "bin\$name") (Join-Path $Root "bin\$name")
}
foreach ($name in @('api.json','config.init.json')) {
    Copy-Item (Join-Path $PSScriptRoot "config\$name") (Join-Path $Root "config\$name")
}
Copy-Item "$PSScriptRoot\docs\README-pack.md" "$Root\docs\README-pack.md"
Copy-Item "$PSScriptRoot\licenses\*" "$Root\licenses"
$registry = Join-Path $Root 'data\registre-firefox.sqlite'
@{ registry = $registry; public_key = $AssertionPublicKey } | ConvertTo-Json |
    Set-Content -Encoding UTF8 (Join-Path $Root 'config\service.json')
# Windows PowerShell 5 écrit un BOM. Écrire en UTF-8 sans BOM pour le lecteur Go.
$json = @{ registry = $registry; public_key = $AssertionPublicKey } | ConvertTo-Json
[IO.File]::WriteAllText((Join-Path $Root 'config\service.json'), $json, (New-Object Text.UTF8Encoding($false)))
$env:COORD_MISSION_FIREFOX_REGISTRE = $registry
try {
    & "$Root\bin\coord-manager.exe" -initialiser-registre-firefox
    if ($LASTEXITCODE -ne 0) { throw 'Initialisation du registre refusée.' }
} finally {
    Remove-Item Env:\COORD_MISSION_FIREFOX_REGISTRE -ErrorAction SilentlyContinue
}
$serviceExe = '"' + (Join-Path $Root 'bin\coord-service.exe') + '"'
New-Service -Name 'COORD-Server' -BinaryPathName $serviceExe -DisplayName 'COORD Server' -StartupType Automatic | Out-Null
Start-Service -Name 'COORD-Server'
Write-Host "Service COORD-Server installé. Journal : $Root\manager.log"
