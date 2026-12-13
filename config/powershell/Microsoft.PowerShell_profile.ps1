# Purpose: Thin ordered PowerShell 7+ ($PROFILE) loader for Umbra.
# Sources numbered modules from conf.d/*.ps1 in lexical order without running
# any package installs or subprocesses directly.
# How to remove: Delete or restore your $PROFILE stub at
#                "$HOME\Documents\PowerShell\Microsoft.PowerShell_profile.ps1"
#                from %LOCALAPPDATA%\umbra\backups\.

# Guard: PowerShell 7+ (Core) only. Never interfere with Windows PowerShell 5.1.
if ($PSVersionTable.PSVersion.Major -lt 7) {
    return
}

$script:UmbraPowerShellRoot = $PSScriptRoot
$script:UmbraRepoRoot = [System.IO.Path]::GetDirectoryName([System.IO.Path]::GetDirectoryName($PSScriptRoot))
$script:UmbraCacheDir = [System.IO.Path]::Combine($PSScriptRoot, 'cache')

$__umbraBench = $env:UMBRA_PROFILE_BENCH -eq '1'
if (-not $__umbraBench) {
    $__bundle = [System.IO.Path]::Combine($script:UmbraCacheDir, 'profile.bundle.ps1')
    if ([System.IO.File]::Exists($__bundle)) {
        . $__bundle
        Remove-Variable -Name __umbraBench, __bundle -ErrorAction SilentlyContinue
        return
    }
    Remove-Variable -Name __bundle -ErrorAction SilentlyContinue
}
if ($__umbraBench) {
    $global:__UmbraProfileTimings = [System.Collections.Generic.List[pscustomobject]]::new()
    $__umbraTotalSw = [System.Diagnostics.Stopwatch]::StartNew()
}

$__confDir = [System.IO.Path]::Combine($PSScriptRoot, 'conf.d')
if ([System.IO.Directory]::Exists($__confDir)) {
    $__mods = [System.IO.Directory]::GetFiles($__confDir, '*.ps1')
    [Array]::Sort($__mods, [System.StringComparer]::Ordinal)
    foreach ($__mod in $__mods) {
        if ($__umbraBench) {
            $__sw = [System.Diagnostics.Stopwatch]::StartNew()
            . $__mod
            $__sw.Stop()
            $global:__UmbraProfileTimings.Add([pscustomobject]@{
                Module = [System.IO.Path]::GetFileName($__mod)
                Ms     = [math]::Round($__sw.Elapsed.TotalMilliseconds, 2)
            })
        } else {
            . $__mod
        }
    }
}

if ($__umbraBench) {
    $__umbraTotalSw.Stop()
    $global:__UmbraProfileTotalMs = [math]::Round($__umbraTotalSw.Elapsed.TotalMilliseconds, 2)
}
