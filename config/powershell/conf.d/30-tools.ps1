# Purpose: Load zoxide and mise from pre-generated init caches, and register lazy-loaded
# PSFzf keybindings (Ctrl+R history, Ctrl+T files, Alt+C dirs) so PSFzf adds ~0 ms at startup.
# How to remove: Delete this file from config/powershell/conf.d/ and remove cache/zoxide.ps1 & cache/mise.ps1.

# --- zoxide (cached) ---
$__zoxideCache = Join-Path $script:UmbraCacheDir 'zoxide.ps1'
if (Test-Path -LiteralPath $__zoxideCache) {
    . $__zoxideCache
}
Remove-Variable -Name __zoxideCache -ErrorAction SilentlyContinue

# --- mise (cached; strictly runtimes: node, pnpm, rust, uv) ---
$__miseCache = Join-Path $script:UmbraCacheDir 'mise.ps1'
if (Test-Path -LiteralPath $__miseCache) {
    . $__miseCache
}
Remove-Variable -Name __miseCache -ErrorAction SilentlyContinue

# --- PSFzf (lazy-loaded on first Ctrl+R / Ctrl+T / Alt+C keypress) ---
if (Get-Module -Name PSReadLine) {
    $script:__UmbraPsFzfLoaded = $false

    function global:Initialize-UmbraPsFzf {
        if ($script:__UmbraPsFzfLoaded) { return }
        if (-not (Get-Module -ListAvailable -Name PSFzf -ErrorAction SilentlyContinue)) {
            Write-Warning 'PSFzf is not installed. Run bootstrap.ps1 to install it.'
            return
        }
        Import-Module PSFzf -ErrorAction Stop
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
}
