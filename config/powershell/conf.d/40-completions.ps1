# Purpose: CLI tab completions (Carapace) are pre-cached in cache/carapace.ps1 and loaded on the
# first PowerShell.OnIdle tick by 30-tools.ps1 (0 ms startup cost). If 30-tools.ps1 was removed,
# this module falls back to loading cache/carapace.ps1 directly.
# How to remove: Delete this file from config/powershell/conf.d/ and remove cache/carapace.ps1.

if (-not $global:__UmbraDeferredInit) {
    $__carapaceCache = [System.IO.Path]::Combine($script:UmbraCacheDir, 'carapace.ps1')
    if ([System.IO.File]::Exists($__carapaceCache)) {
        . $__carapaceCache
    }
    Remove-Variable -Name __carapaceCache -ErrorAction SilentlyContinue
}
