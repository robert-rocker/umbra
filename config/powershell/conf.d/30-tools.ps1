# Purpose: Defer non-prompt-critical tool hooks (zoxide, mise, carapace completions, PSFzf lazy
# keybindings, and CompletionPredictor) to the first PowerShell.OnIdle tick right after the first
# prompt renders — keeping $PROFILE startup ~100 ms with zero startup subprocesses or DLL scans.
# Self-hydrating stubs ensure `z`, `zi`, and `mise` still work immediately even before OnIdle fires.
# How to remove: Delete this file from config/powershell/conf.d/.

$global:__UmbraDeferredLoaded = $false
$global:__UmbraDeferredCacheDir = $script:UmbraCacheDir

# Scriptblock created in top-level/global SessionState so `. $global:__UmbraDeferredInit` inside
# Register-EngineEvent -Action defines functions/aliases directly in the live global session.
$global:__UmbraDeferredInit = {
    if ($global:__UmbraDeferredLoaded) { return }
    $global:__UmbraDeferredLoaded = $true

    # Remove temporary stubs before loading real zoxide/mise definitions.
    Remove-Item Function:\global:z, Function:\global:zi, Function:\global:mise -ErrorAction SilentlyContinue

    $cache = $global:__UmbraDeferredCacheDir
    foreach ($file in @('zoxide.ps1', 'mise.ps1', 'carapace.ps1')) {
        $p = [System.IO.Path]::Combine($cache, $file)
        if ([System.IO.File]::Exists($p)) {
            . $p
        }
    }

    if (Get-Module -Name PSReadLine) {
        $cpDir = [System.IO.Path]::Combine($HOME, 'Documents', 'PowerShell', 'Modules', 'CompletionPredictor')
        if ([System.IO.Directory]::Exists($cpDir) -and -not (Get-Module -Name CompletionPredictor)) {
            try {
                Import-Module $cpDir -Global -ErrorAction Stop
                Set-PSReadLineOption -PredictionSource HistoryAndPlugin -ErrorAction SilentlyContinue
            } catch {}
        }
    }
}

# Self-hydrating stubs: work in both non-interactive `-Command` and instant first-keystroke typing.
function global:z    { . $global:__UmbraDeferredInit; z @args }
function global:zi   { . $global:__UmbraDeferredInit; zi @args }
function global:mise { . $global:__UmbraDeferredInit; mise @args }

# --- PSFzf (lazy-loaded on first Ctrl+R / Ctrl+T / Alt+C keypress) ---
if (Get-Module -Name PSReadLine) {
    $script:__UmbraPsFzfLoaded = $false

    function global:Initialize-UmbraPsFzf {
        if ($script:__UmbraPsFzfLoaded) { return }
        if (-not (Get-Module -ListAvailable -Name PSFzf -ErrorAction SilentlyContinue)) {
            Write-Warning 'PSFzf is not installed. Run bootstrap.ps1 to install it.'
            return
        }
        Import-Module PSFzf -Global -ErrorAction Stop
        Set-PsFzfOption `
            -PSReadlineChordProvider 'Ctrl+t' `
            -PSReadlineChordReverseHistory 'Ctrl+r' `
            -PSReadlineChordSetLocation 'Alt+c'
        $script:__UmbraPsFzfLoaded = $true
    }

    Set-PSReadLineKeyHandler -Key 'Ctrl+r' -BriefDescription 'FzfReverseHistory (lazy)' -ScriptBlock {
        param($key, $arg)
        Initialize-UmbraPsFzf
        if (Get-Command Invoke-FzfPsReadlineHandlerHistory -ErrorAction SilentlyContinue) {
            Invoke-FzfPsReadlineHandlerHistory
        }
    }

    Set-PSReadLineKeyHandler -Key 'Ctrl+t' -BriefDescription 'FzfProvider (lazy)' -ScriptBlock {
        param($key, $arg)
        Initialize-UmbraPsFzf
        if (Get-Command Invoke-FzfPsReadlineHandlerProvider -ErrorAction SilentlyContinue) {
            Invoke-FzfPsReadlineHandlerProvider
        }
    }

    Set-PSReadLineKeyHandler -Key 'Alt+c' -BriefDescription 'FzfSetLocation (lazy)' -ScriptBlock {
        param($key, $arg)
        Initialize-UmbraPsFzf
        if (Get-Command Invoke-FzfPsReadlineHandlerSetLocation -ErrorAction SilentlyContinue) {
            Invoke-FzfPsReadlineHandlerSetLocation
        }
    }

    # Schedule deferred load on the very first idle tick right after the first prompt renders.
    $__isInteractive = (-not [Console]::IsInputRedirected) -and (-not [Console]::IsOutputRedirected)
    if ($__isInteractive) {
        foreach ($__a in [Environment]::GetCommandLineArgs()) {
            if ($__a -match '^-([cC](ommand)?|[fF](ile)?|[eE](ncodedCommand)?)$') {
                $__isInteractive = $false
                break
            }
        }
    }
    if ($__isInteractive) {
        $null = Register-EngineEvent -SourceIdentifier PowerShell.OnIdle -MaxTriggerCount 1 -MessageData $global:__UmbraDeferredInit -Action {
            try { . $Event.MessageData } catch {}
        }
    }
    Remove-Variable -Name __isInteractive, __a -ErrorAction SilentlyContinue
}
