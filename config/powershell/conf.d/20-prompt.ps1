# Purpose: Load Starship prompt from pre-generated cache (starship init powershell --print-full-init).
# Zero subprocesses at startup; regenerate cache via bootstrap.ps1 or update.ps1.
# How to remove: Delete this file from config/powershell/conf.d/ and remove cache/starship.ps1.

$__starshipCache = Join-Path $script:UmbraCacheDir 'starship.ps1'
if (Test-Path -LiteralPath $__starshipCache) {
    . $__starshipCache
}
Remove-Variable -Name __starshipCache -ErrorAction SilentlyContinue
