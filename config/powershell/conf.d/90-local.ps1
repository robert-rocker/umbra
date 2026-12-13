# Purpose: Load optional machine-local overrides from profile.local.ps1 (git-ignored).
# Use profile.local.ps1 for work-only proxies, internal aliases, or private paths.
# How to remove: Delete profile.local.ps1 (and optionally remove this file from conf.d/).

$__localProfile = [System.IO.Path]::Combine($script:UmbraPowerShellRoot, 'profile.local.ps1')
if ([System.IO.File]::Exists($__localProfile)) {
    . $__localProfile
}
Remove-Variable -Name __localProfile -ErrorAction SilentlyContinue
