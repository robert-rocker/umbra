# Purpose: Register lazy CLI tab completions from pre-generated Carapace cache
# (covering git, gh, docker, pnpm, kubectl, winget, and 500+ CLIs via Register-ArgumentCompleter stubs).
# How to remove: Delete this file from config/powershell/conf.d/ and remove cache/carapace.ps1.

$__carapaceCache = Join-Path $script:UmbraCacheDir 'carapace.ps1'
if (Test-Path -LiteralPath $__carapaceCache) {
    . $__carapaceCache
}
Remove-Variable -Name __carapaceCache -ErrorAction SilentlyContinue
