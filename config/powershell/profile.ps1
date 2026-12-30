# Purpose: Umbra PowerShell 7 profile entrypoint (preserved for Go config/embed.go, ADR 0050).
# Delegates to Microsoft.PowerShell_profile.ps1 when present beside this file; otherwise
# falls back to cached init files or lightweight tool checks if deployed standalone.
# How to remove: Remove the `# >>> umbra >>>` block from $PROFILE or run `umbra uninstall`.

if ($PSVersionTable.PSVersion.Major -lt 7) {
    return
}

$__umbraLoader = Join-Path $PSScriptRoot 'Microsoft.PowerShell_profile.ps1'
if ($PSScriptRoot -and (Test-Path -LiteralPath $__umbraLoader)) {
    . $__umbraLoader
    Remove-Variable -Name __umbraLoader -ErrorAction SilentlyContinue
    return
}
Remove-Variable -Name __umbraLoader -ErrorAction SilentlyContinue

# Fallback when embedded into $PROFILE via marked block without conf.d/ alongside.
$env:POWERSHELL_TELEMETRY_OPTOUT = '1'
if (Get-Command starship -ErrorAction SilentlyContinue) {
    (& starship init powershell --print-full-init) | Out-String | Invoke-Expression
}
if (Get-Command zoxide -ErrorAction SilentlyContinue) {
    (& zoxide init powershell) | Out-String | Invoke-Expression
}
if ((Get-Command Set-PSReadLineKeyHandler -ErrorAction SilentlyContinue) -and (Get-Command umbra -ErrorAction SilentlyContinue)) {
    $__umbraSpotlightAction = {
        $pick = & umbra cheat --insert
        if ($pick) {
            [Microsoft.PowerShell.PSConsoleReadLine]::Insert(($pick -join ' '))
        }
    }
    $__umbraAltSpaceBound = Get-PSReadLineKeyHandler -Bound -ErrorAction SilentlyContinue | Where-Object { $_.Key -eq 'Alt+Spacebar' }
    if (-not $__umbraAltSpaceBound) {
        Set-PSReadLineKeyHandler -Chord 'Alt+Spacebar' -BriefDescription 'Umbra Spotlight cheatsheet' -ScriptBlock $__umbraSpotlightAction
    }
    foreach ($__umbraKey in @('Alt+/', 'Ctrl+/')) {
        Set-PSReadLineKeyHandler -Chord $__umbraKey -BriefDescription 'Umbra Spotlight cheatsheet' -ScriptBlock $__umbraSpotlightAction
    }
    Remove-Variable -Name __umbraSpotlightAction, __umbraAltSpaceBound, __umbraKey -ErrorAction SilentlyContinue
}
