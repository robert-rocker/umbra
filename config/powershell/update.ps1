# Purpose: Idempotent updater for Umbra PowerShell 7 toolchain.
# Upgrades all winget packages & PSGallery modules listed in packages.json, updates
# tealdeer offline pages, refreshes bat theme cache if needed, and regenerates init caches
# only when a tool's version changed. Supports -WhatIf.
# How to remove: Delete this file from config/powershell/.

[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [switch]$ForceCache
)

$ErrorActionPreference = 'Stop'

if ($PSVersionTable.PSVersion.Major -lt 7) {
    throw 'Umbra PowerShell update requires PowerShell 7+ (pwsh).'
}

$PsRoot       = $PSScriptRoot
$ManifestPath = Join-Path $PsRoot 'packages.json'
$Bootstrap    = Join-Path $PsRoot 'bootstrap.ps1'
$Manifest     = Get-Content -LiteralPath $ManifestPath -Raw | ConvertFrom-Json

Write-Host '=== Upgrading winget packages ===' -ForegroundColor Cyan
foreach ($pkg in $Manifest.winget) {
    if ($PSCmdlet.ShouldProcess($pkg.id, "winget upgrade $($pkg.name)")) {
        & winget upgrade --id $pkg.id --exact --source winget --silent --accept-package-agreements --accept-source-agreements
        # Exit code -1978335189 (0x8A15002B) = "No applicable update found" (normal no-op).
        if ($LASTEXITCODE -ne 0 -and $LASTEXITCODE -ne -1978335189 -and $LASTEXITCODE -ne -1978335212) {
            Write-Warning "winget upgrade $($pkg.id) exited with $LASTEXITCODE"
        }
    }
}

Write-Host '=== Upgrading PSGallery modules ===' -ForegroundColor Cyan
foreach ($mod in $Manifest.psgallery) {
    if ($PSCmdlet.ShouldProcess($mod.name, 'Update-PSResource')) {
        try {
            Update-PSResource -Name $mod.name -Repository PSGallery -Scope CurrentUser -TrustRepository -Quiet -ErrorAction Stop
        } catch {
            Write-Warning "Update-PSResource $($mod.name): $($_.Exception.Message)"
        }
    }
}

if (Get-Command tldr -ErrorAction SilentlyContinue) {
    if ($PSCmdlet.ShouldProcess('tealdeer', 'tldr --update')) {
        Write-Host '=== Updating tealdeer offline cache ===' -ForegroundColor Cyan
        & tldr --update
    }
}

Write-Host '=== Checking/regenerating init caches ===' -ForegroundColor Cyan
$bootArgs = @{ CacheOnly = $true }
if ($ForceCache) { $bootArgs['ForceCache'] = $true }
if ($WhatIfPreference) { $bootArgs['WhatIf'] = $true }
& $Bootstrap @bootArgs
