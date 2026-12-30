# Purpose: Idempotent bootstrapper for Umbra PowerShell 7 environment.
# Installs packages from packages.json (winget + PSGallery), verifies/installs Nerd Font,
# configures bat theme, git delta include, Windows Terminal fragment + defaults, links $PROFILE
# (symlink if Developer Mode is ON, else one-line dot-source stub), generates version-tracked
# init caches, checks Windows 11 built-in sudo, and prints a summary. Supports -WhatIf.
# How to remove: Restore backed-up files from %LOCALAPPDATA%\umbra\backups\, remove the $PROFILE
#                stub/symlink, delete %LOCALAPPDATA%\Microsoft\Windows Terminal\Fragments\Umbra\umbra-powershell.json,
#                and uninstall unwanted packages via winget / Uninstall-PSResource.

[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [switch]$ForceCache,
    [switch]$CacheOnly,
    [switch]$SkipTerminalPatch,
    [switch]$SkipGitConfig,
    [ValidateSet('umbra', 'void', 'lux')][string]$Theme = 'umbra',
    [ValidateSet('eclipse', 'zen', 'capsule', 'orbit')][string]$Prompt = 'eclipse',
    [string[]]$Tools = @()
)

$ErrorActionPreference = 'Stop'

if ($PSVersionTable.PSVersion.Major -lt 7) {
    throw 'Umbra PowerShell bootstrap requires PowerShell 7+ (pwsh). Run this script in pwsh, not Windows PowerShell 5.1.'
}

$PsRoot       = $PSScriptRoot
$RepoRoot     = Split-Path -Parent (Split-Path -Parent $PsRoot)
$ManifestPath = Join-Path $PsRoot 'packages.json'
$CacheDir     = Join-Path $PsRoot 'cache'
$VersionsPath = Join-Path $CacheDir '.versions.json'
$LoaderPath   = Join-Path $PsRoot 'Microsoft.PowerShell_profile.ps1'

if (-not (Test-Path -LiteralPath $ManifestPath)) {
    throw "packages.json not found at $ManifestPath"
}
$Manifest = Get-Content -LiteralPath $ManifestPath -Raw | ConvertFrom-Json

# Optional -Tools filter (supports array or comma-separated string from install.ps1 TUI).
$SelectedTools = $null
if ($Tools -and $Tools.Count -gt 0) {
    $SelectedTools = [System.Collections.Generic.HashSet[string]]::new([System.StringComparer]::OrdinalIgnoreCase)
    foreach ($entry in $Tools) {
        foreach ($part in ($entry -split ',')) {
            $t = $part.Trim()
            if ($t) { [void]$SelectedTools.Add($t) }
        }
    }
    if ($SelectedTools.Count -eq 0) { $SelectedTools = $null }
}

$Summary = [System.Collections.Generic.List[pscustomobject]]::new()
function Add-Summary([string]$Area, [string]$Item, [string]$Status, [string]$Detail = '') {
    $Summary.Add([pscustomobject]@{
        Area   = $Area
        Item   = $Item
        Status = $Status
        Detail = $Detail
    })
}

# What a new pwsh window starts with, the strongest scope first. Process is left out: it only holds
# the flag this script was started with.
function Get-NewWindowPolicy {
    $set = @{}
    foreach ($row in (Get-ExecutionPolicy -List)) { $set[[string]$row.Scope] = [string]$row.ExecutionPolicy }
    foreach ($scope in 'MachinePolicy', 'UserPolicy', 'CurrentUser', 'LocalMachine') {
        if ($set[$scope] -and $set[$scope] -ne 'Undefined') {
            return [pscustomobject]@{ Policy = $set[$scope]; Scope = $scope; IsGroupPolicy = $scope -in 'MachinePolicy', 'UserPolicy' }
        }
    }
    return [pscustomobject]@{ Policy = 'Restricted'; Scope = 'default'; IsGroupPolicy = $false }
}

function Refresh-SessionPath {
    $machinePath = [Environment]::GetEnvironmentVariable('Path', 'Machine')
    $userPath    = [Environment]::GetEnvironmentVariable('Path', 'User')
    $parts = @($machinePath, $userPath) | Where-Object { $_ } | ForEach-Object { $_ -split ';' } | Where-Object { $_ }
    $seen = [System.Collections.Generic.HashSet[string]]::new([System.StringComparer]::OrdinalIgnoreCase)
    $dedup = [System.Collections.Generic.List[string]]::new()
    foreach ($p in $parts) {
        if ($seen.Add($p)) { $dedup.Add($p) }
    }
    $env:Path = $dedup -join ';'
}

function Invoke-ProcessWithTimeout {
    param(
        [Parameter(Mandatory)][string]$FilePath,
        [string[]]$ArgumentList = @(),
        [int]$TimeoutSec = 10
    )
    $psi = [System.Diagnostics.ProcessStartInfo]::new()
    $psi.FileName = $FilePath
    $psi.UseShellExecute = $false
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.CreateNoWindow = $true
    $psi.StandardOutputEncoding = [System.Text.Encoding]::UTF8
    $psi.StandardErrorEncoding = [System.Text.Encoding]::UTF8
    foreach ($arg in $ArgumentList) {
        [void]$psi.ArgumentList.Add($arg)
    }

    try {
        $proc = [System.Diagnostics.Process]::Start($psi)
    } catch {
        return [pscustomobject]@{
            TimedOut = $false
            ExitCode = -2
            StdOut   = ''
            StdErr   = $_.Exception.Message
        }
    }
    $outTask = $proc.StandardOutput.ReadToEndAsync()
    $errTask = $proc.StandardError.ReadToEndAsync()
    if (-not $proc.WaitForExit($TimeoutSec * 1000)) {
        try { $proc.Kill($true) } catch {}
        return [pscustomobject]@{
            TimedOut = $true
            ExitCode = -1
            StdOut   = ''
            StdErr   = "Timed out after ${TimeoutSec}s"
        }
    }
    [void]$proc.WaitForExit()
    return [pscustomobject]@{
        TimedOut = $false
        ExitCode = $proc.ExitCode
        StdOut   = $outTask.GetAwaiter().GetResult()
        StdErr   = $errTask.GetAwaiter().GetResult()
    }
}

function Test-DeveloperMode {
    $val = (Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\AppModelUnlock' -ErrorAction SilentlyContinue).AllowDevelopmentWithoutDevLicense
    return ($val -eq 1)
}

function Backup-HostFile([string]$SourcePath, [string]$BackupDir, [string]$BackupName) {
    if (-not (Test-Path -LiteralPath $SourcePath)) { return }
    if (-not (Test-Path -LiteralPath $BackupDir)) {
        New-Item -ItemType Directory -Path $BackupDir -Force | Out-Null
    }
    $dest = Join-Path $BackupDir $BackupName
    if (-not (Test-Path -LiteralPath $dest)) {
        Copy-Item -LiteralPath $SourcePath -Destination $dest -Force
    }
}

$Timestamp = Get-Date -Format 'yyyyMMdd-HHmmss'
$BackupDir = Join-Path $env:LOCALAPPDATA "umbra\backups\bootstrap-$Timestamp"

# ============================================================================
# 1. Packages (winget + Nerd Font + PSGallery)
# ============================================================================
if (-not $CacheOnly) {
    if (-not (Get-Command winget -ErrorAction SilentlyContinue)) {
        throw 'winget is required but was not found on PATH.'
    }

    # Query installed winget IDs once for fast idempotency checks.
    $installedWingetIds = [System.Collections.Generic.HashSet[string]]::new([System.StringComparer]::OrdinalIgnoreCase)
    $wgList = & winget list --source winget --accept-source-agreements 2>$null
    foreach ($line in $wgList) {
        foreach ($pkg in $Manifest.winget) {
            if ($line -match [regex]::Escape($pkg.id)) {
                [void]$installedWingetIds.Add($pkg.id)
            }
        }
        if ($Manifest.font -and $line -match [regex]::Escape($Manifest.font.id)) {
            [void]$installedWingetIds.Add($Manifest.font.id)
        }
    }

    foreach ($pkg in $Manifest.winget) {
        if ($SelectedTools -and -not $SelectedTools.Contains($pkg.name)) {
            Add-Summary 'winget' $pkg.name 'skipped' 'not selected'
            continue
        }
        $hasId  = $installedWingetIds.Contains($pkg.id)
        $hasCmd = [bool](Get-Command $pkg.command -CommandType Application -ErrorAction SilentlyContinue)
        if ($hasId -or $hasCmd) {
            Add-Summary 'winget' $pkg.name 'ok' "present ($($pkg.id))"
            continue
        }
        if ($PSCmdlet.ShouldProcess($pkg.id, "winget install $($pkg.name)")) {
            Write-Host "Installing $($pkg.name) ($($pkg.id)) via winget..." -ForegroundColor Cyan
            & winget install --id $pkg.id --exact --source winget --silent --accept-package-agreements --accept-source-agreements
            if ($LASTEXITCODE -eq 0 -or $LASTEXITCODE -eq -1978335189) {
                Add-Summary 'winget' $pkg.name 'installed' $pkg.id
            } else {
                Add-Summary 'winget' $pkg.name 'failed' "exit=$LASTEXITCODE ($($pkg.id))"
            }
        } else {
            Add-Summary 'winget' $pkg.name 'whatif' "would install $($pkg.id)"
        }
    }

    # --- Nerd Font ---
    if ($Manifest.font) {
        $fontInstalled = $false
        try {
            Add-Type -AssemblyName System.Drawing -ErrorAction Stop
            $families = (New-Object System.Drawing.Text.InstalledFontCollection).Families.Name
            $fontInstalled = $families -contains $Manifest.font.family
        } catch {
            $fontInstalled = $installedWingetIds.Contains($Manifest.font.id)
        }

        if ($fontInstalled) {
            Add-Summary 'font' $Manifest.font.family 'ok' 'already installed'
        } elseif ($PSCmdlet.ShouldProcess($Manifest.font.id, "winget install $($Manifest.font.name)")) {
            Write-Host "Installing $($Manifest.font.name) ($($Manifest.font.id))..." -ForegroundColor Cyan
            & winget install --id $Manifest.font.id --exact --source winget --silent --accept-package-agreements --accept-source-agreements
            if ($LASTEXITCODE -eq 0 -or $LASTEXITCODE -eq -1978335189) {
                Add-Summary 'font' $Manifest.font.family 'installed' $Manifest.font.id
            } else {
                Add-Summary 'font' $Manifest.font.family 'failed' "exit=$LASTEXITCODE"
            }
        } else {
            Add-Summary 'font' $Manifest.font.family 'whatif' "would install $($Manifest.font.id)"
        }
    }

    # --- PowerShell Gallery modules (PSResourceGet) ---
    foreach ($mod in $Manifest.psgallery) {
        if ($SelectedTools -and -not $SelectedTools.Contains($mod.name)) {
            Add-Summary 'psgallery' $mod.name 'skipped' 'not selected'
            continue
        }
        $existingMod = Get-Module -ListAvailable -Name $mod.name -ErrorAction SilentlyContinue | Select-Object -First 1
        if ($existingMod) {
            Add-Summary 'psgallery' $mod.name 'ok' "v$($existingMod.Version)"
            continue
        }
        if ($PSCmdlet.ShouldProcess($mod.name, 'Install-PSResource -Scope CurrentUser')) {
            Write-Host "Installing PSGallery module $($mod.name)..." -ForegroundColor Cyan
            Install-PSResource -Name $mod.name -Repository PSGallery -Scope CurrentUser -TrustRepository -Quiet
            $installedMod = Get-Module -ListAvailable -Name $mod.name -ErrorAction SilentlyContinue | Select-Object -First 1
            Add-Summary 'psgallery' $mod.name 'installed' "v$($installedMod.Version)"
        } else {
            Add-Summary 'psgallery' $mod.name 'whatif' 'would Install-PSResource'
        }
    }

    Refresh-SessionPath

    # ========================================================================
    # 2. bat Theme (Umbra.tmTheme)
    # ========================================================================
    $batCmd = Get-Command bat -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    $batThemeSrc = Join-Path $RepoRoot 'themes\bat\Umbra.tmTheme'
    if ($batCmd -and (Test-Path -LiteralPath $batThemeSrc)) {
        $batCfgDir = (& $batCmd.Source --config-dir 2>$null | Select-Object -First 1).Trim()
        if ($batCfgDir) {
            $batThemesDir = Join-Path $batCfgDir 'themes'
            $batThemeDst  = Join-Path $batThemesDir 'Umbra.tmTheme'
            $needsCopy = $true
            if (Test-Path -LiteralPath $batThemeDst) {
                $srcHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $batThemeSrc).Hash
                $dstHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $batThemeDst).Hash
                $needsCopy = ($srcHash -ne $dstHash)
            }
            if (-not $needsCopy) {
                Add-Summary 'theme' 'bat/Umbra' 'ok' $batThemeDst
            } elseif ($PSCmdlet.ShouldProcess($batThemeDst, 'Install Umbra.tmTheme and rebuild bat cache')) {
                New-Item -ItemType Directory -Path $batThemesDir -Force | Out-Null
                Copy-Item -LiteralPath $batThemeSrc -Destination $batThemeDst -Force
                & $batCmd.Source cache --build | Out-Null
                Add-Summary 'theme' 'bat/Umbra' 'updated' $batThemeDst
            } else {
                Add-Summary 'theme' 'bat/Umbra' 'whatif' "would copy to $batThemeDst & rebuild cache"
            }
        }
    } else {
        Add-Summary 'theme' 'bat/Umbra' 'skipped' 'bat not yet on PATH'
    }

    # ========================================================================
    # 2b. Starship Prompt Config (~/.config/starship.toml)
    # ========================================================================
    $starshipDst = Join-Path $HOME '.config\starship.toml'
    $writeStarship = $true
    if (Test-Path -LiteralPath $starshipDst) {
        $existingHead = (Get-Content -LiteralPath $starshipDst -TotalCount 5 -ErrorAction SilentlyContinue) -join "`n"
        if ($existingHead -and ($existingHead -notmatch 'Umbra|brand/tokens/umbra\.json')) {
            $writeStarship = $false
            Add-Summary 'prompt' 'starship.toml' 'kept' 'custom config preserved'
        }
    }
    if ($writeStarship) {
        if ($PSCmdlet.ShouldProcess($starshipDst, "Deploy Umbra Starship prompt ($Theme / $Prompt)")) {
            New-Item -ItemType Directory -Path (Split-Path -Parent $starshipDst) -Force | Out-Null
            $starshipBody = switch ($Prompt) {
                'zen' {
@'
format = """
$username$hostname$directory$git_branch$git_state$git_status$cmd_duration
$python$character"""
right_format = ""

[username]
style_user = "ash"
style_root = "error"
show_always = false
format = "[$user]($style) "

[hostname]
ssh_only = true
style = "ash"
format = "[@$hostname]($style) "

[character]
success_symbol = "[❯](bold ultraviolet)"
error_symbol = "[❯](bold error)"
vimcmd_symbol = "[❮](bold ion)"

[directory]
style = "bold starlight"
read_only = " ro"
read_only_style = "error"
truncation_length = 3
truncation_symbol = "…/"
format = "[$path]($style)[$read_only]($read_only_style) "

[git_branch]
style = "ash"
symbol = ""
format = "[$branch]($style) "

[git_state]
style = "corona"
format = '([$state( $progress_current/$progress_total)]($style) )'

# One * for any change: the zero-width values only say that there is one.
[git_status]
style = "ion"
conflicted = "\u200B"
untracked = "\u200B"
modified = "\u200B"
staged = "\u200B"
renamed = "\u200B"
deleted = "\u200B"
stashed = ""
ahead = "⇡"
behind = "⇣"
diverged = "⇕"
format = '([(*$conflicted$untracked$modified$staged$renamed$deleted)$ahead_behind]($style) )'

[cmd_duration]
style = "corona"
min_time = 2000
format = "[$duration]($style) "

[python]
style = "ash"
format = '([\($virtualenv\) ]($style))'
'@
                }
                'capsule' {
@'
format = """
[](dusk)$directory[](dusk) $git_branch$git_status$golang$nodejs$python$rust
$character"""
right_format = """$cmd_duration"""

[character]
success_symbol = "[❯](bold plasma)"
error_symbol = "[❯](bold error)"
vimcmd_symbol = "[❮](bold ion)"

[directory]
style = "bold starlight bg:dusk"
read_only_style = "error bg:dusk"
truncation_length = 2
format = "[󰉋 $path]($style)[$read_only]($read_only_style)"

[git_branch]
style = "bold ultraviolet bg:penumbra"
symbol = " "
format = "[](penumbra)[$symbol$branch]($style)[](penumbra) "

[git_status]
style = "corona bg:penumbra"
format = "([](penumbra)[$all_status$ahead_behind]($style)[](penumbra) )"

[golang]
style = "ion bg:penumbra"
format = "[](penumbra)[$symbol($version)]($style)[](penumbra) "

[nodejs]
style = "ok bg:penumbra"
format = "[](penumbra)[$symbol($version)]($style)[](penumbra) "

[python]
style = "corona bg:penumbra"
format = "[](penumbra)[$symbol($version)]($style)[](penumbra) "

[rust]
style = "error bg:penumbra"
format = "[](penumbra)[$symbol($version)]($style)[](penumbra) "

[cmd_duration]
style = "ash bg:penumbra"
min_time = 2000
format = "[](penumbra)[󱎫 $duration]($style)[](penumbra)"
'@
                }
                'orbit' {
@'
format = """${env_var.UMBRA_MODE}$directory$git_branch$git_status$golang$nodejs$python$rust$character"""
right_format = """$cmd_duration"""

[env_var.UMBRA_MODE]
variable = "UMBRA_MODE"
default = ""
style = "bold corona"
format = "[[\\[$env_value\\]]]($style) "

[character]
success_symbol = "[❯](bold plasma)"
error_symbol = "[✗](bold error)"
vimcmd_symbol = "[❮](bold ion)"

[directory]
style = "bold starlight"
read_only_style = "error"
truncation_length = 2
format = "[$path]($style)[$read_only]($read_only_style) "

[git_branch]
style = "ultraviolet"
format = "[· $symbol$branch]($style) "

[git_status]
style = "corona"
format = "([$all_status$ahead_behind]($style) )"

[golang]
style = "ion"
format = "[· $symbol($version)]($style) "

[nodejs]
style = "ok"
format = "[· $symbol($version)]($style) "

[python]
style = "corona"
format = "[· $symbol($version)]($style) "

[rust]
style = "error"
format = "[· $symbol($version)]($style) "

[cmd_duration]
style = "ash"
min_time = 2000
format = "[$duration]($style)"
'@
                }
                default {
@'
format = """
[┏━ ](bold ultraviolet)$username$hostname$directory$git_branch$git_status$golang$nodejs$python$rust$docker_context$kubernetes
[┗━ ](bold ultraviolet)$character"""
right_format = """$cmd_duration"""

[character]
success_symbol = "[➜](bold plasma)"
error_symbol = "[✗](bold error)"
vimcmd_symbol = "[←](bold ion)"

[username]
style_user = "ion"
style_root = "bold error"
format = "[$user]($style)@"

[hostname]
ssh_only = true
style = "ash"
format = "[$hostname]($style) "

[directory]
style = "bold starlight"
read_only_style = "error"
truncation_length = 3
format = "[$path]($style)[$read_only]($read_only_style) "

[git_branch]
style = "ultraviolet"
format = "[$symbol$branch]($style) "

[git_status]
style = "corona"
format = "([$all_status$ahead_behind]($style) )"

[golang]
style = "ion"
format = "[$symbol($version)]($style) "

[nodejs]
style = "ok"
format = "[$symbol($version)]($style) "

[python]
style = "corona"
format = "[$symbol$pyenv_prefix($version)]($style) "

[rust]
style = "error"
format = "[$symbol($version)]($style) "

[docker_context]
style = "link"
format = "[$symbol$context]($style) "

[kubernetes]
disabled = false
style = "plasma"
format = '[$symbol$context( \($namespace\))]($style) '

[cmd_duration]
style = "ash"
min_time = 2000
format = "[$duration]($style)"
'@
                }
            }
            $starshipPalettes = @'

[palettes.umbra]
void = "#07060D"
umbra = "#0E0B1A"
penumbra = "#171329"
dusk = "#241E3D"
ultraviolet = "#8F73FF"
plasma = "#FF4FAE"
ion = "#2BE4FF"
corona = "#FFC857"
starlight = "#E8E4F7"
ash = "#8A84A8"
ok = "#3DF5A0"
error = "#FF5C7A"
link = "#6C9BFF"

[palettes.void]
void = "#000000"
umbra = "#07060D"
penumbra = "#0E0B1A"
dusk = "#241E3D"
ultraviolet = "#8F73FF"
plasma = "#FF4FAE"
ion = "#2BE4FF"
corona = "#FFC857"
starlight = "#E8E4F7"
ash = "#8A84A8"
ok = "#3DF5A0"
error = "#FF5C7A"
link = "#6C9BFF"

[palettes.lux]
void = "#EAE7F8"
umbra = "#F7F5FE"
penumbra = "#EAE7F8"
dusk = "#D2CDE4"
ultraviolet = "#7050D9"
plasma = "#C90080"
ion = "#027382"
corona = "#886305"
starlight = "#171329"
ash = "#6A6486"
ok = "#067849"
error = "#C7214D"
link = "#3A65C3"
'@
            $starshipContent = @"
# Generated from brand/tokens/umbra.json
# Umbra Starship prompt (style: $Prompt, ADR 0069); colors come from the palettes below.
"`$schema" = 'https://starship.rs/config-schema.json'

palette = "$Theme"
add_newline = true
command_timeout = 500

$starshipBody
$starshipPalettes
"@
            Set-Content -LiteralPath $starshipDst -Value ($starshipContent.TrimEnd() + "`n") -Encoding utf8NoBOM
            Add-Summary 'prompt' 'starship.toml' 'updated' "$Theme / $Prompt"
        } else {
            Add-Summary 'prompt' 'starship.toml' 'whatif' "would write $Theme / $Prompt"
        }
    }

    # ========================================================================
    # 3. Git / delta [include] wiring in ~/.gitconfig
    # ========================================================================
    if (-not $SkipGitConfig) {
        $gitIncludeSrc = (Join-Path $RepoRoot 'config\git\umbra.gitconfig') -replace '\\', '/'
        $gitConfigPath = Join-Path $HOME '.gitconfig'
        if ((Get-Command git -CommandType Application -ErrorAction SilentlyContinue) -and (Test-Path -LiteralPath $gitIncludeSrc)) {
            $existingIncludes = @(& git config --global --get-all include.path 2>$null)
            if ($existingIncludes -contains $gitIncludeSrc) {
                Add-Summary 'git' 'delta include' 'ok' $gitIncludeSrc
            } elseif ($PSCmdlet.ShouldProcess($gitConfigPath, "Add [include] path = $gitIncludeSrc")) {
                Backup-HostFile $gitConfigPath $BackupDir 'gitconfig'
                & git config --global --add include.path $gitIncludeSrc
                Add-Summary 'git' 'delta include' 'updated' $gitIncludeSrc
            } else {
                Add-Summary 'git' 'delta include' 'whatif' "would add include.path=$gitIncludeSrc"
            }
        }
    }

    # ========================================================================
    # 4. Windows Terminal Fragment + Minimal Defaults Patch
    # ========================================================================
    $WindowPolicy = Get-NewWindowPolicy
    $wtFragSrc = Join-Path $RepoRoot 'themes\terminals\windows-terminal\umbra-powershell.fragment.json'
    $wtFragDir = Join-Path $env:LOCALAPPDATA 'Microsoft\Windows Terminal\Fragments\Umbra'
    $wtFragDst = Join-Path $wtFragDir 'umbra-powershell.json'
    if (Test-Path -LiteralPath $wtFragSrc) {
        # Where scripts are off by default, the Umbra profile asks for RemoteSigned itself. A Group
        # Policy would ignore that, and AllSigned is a choice someone made.
        $wtFragText = [System.IO.File]::ReadAllText($wtFragSrc)
        if ($WindowPolicy.Policy -eq 'Restricted' -and -not $WindowPolicy.IsGroupPolicy) {
            $wtFragText = $wtFragText.Replace('"pwsh.exe -NoLogo"', '"pwsh.exe -NoLogo -ExecutionPolicy RemoteSigned"')
        }
        if ((Test-Path -LiteralPath $wtFragDst) -and [System.IO.File]::ReadAllText($wtFragDst) -ceq $wtFragText) {
            Add-Summary 'wt' 'fragment' 'ok' $wtFragDst
        } elseif ($PSCmdlet.ShouldProcess($wtFragDst, 'Deploy Windows Terminal fragment')) {
            New-Item -ItemType Directory -Path $wtFragDir -Force | Out-Null
            Backup-HostFile $wtFragDst $BackupDir 'umbra-powershell.fragment.json'
            Set-Content -LiteralPath $wtFragDst -Value $wtFragText -Encoding utf8NoBOM -NoNewline
            Add-Summary 'wt' 'fragment' 'updated' $wtFragDst
        } else {
            Add-Summary 'wt' 'fragment' 'whatif' "would copy to $wtFragDst"
        }
    }

    if (-not $SkipTerminalPatch) {
        $wtSettingsPath = @(
            (Join-Path $env:LOCALAPPDATA 'Packages\Microsoft.WindowsTerminal_8wekyb3d8bbwe\LocalState\settings.json'),
            (Join-Path $env:LOCALAPPDATA 'Packages\Microsoft.WindowsTerminalPreview_8wekyb3d8bbwe\LocalState\settings.json'),
            (Join-Path $env:LOCALAPPDATA 'Microsoft\Windows Terminal\settings.json')
        ) | Where-Object { Test-Path -LiteralPath $_ } | Select-Object -First 1

        if ($wtSettingsPath) {
            $wtJson = Get-Content -LiteralPath $wtSettingsPath -Raw | ConvertFrom-Json -AsHashtable
            if (-not $wtJson.ContainsKey('profiles')) { $wtJson['profiles'] = @{} }
            if (-not $wtJson['profiles'].ContainsKey('defaults') -or $null -eq $wtJson['profiles']['defaults']) {
                $wtJson['profiles']['defaults'] = @{}
            }
            $defs = $wtJson['profiles']['defaults']
            $desiredFont = $Manifest.font.family
            $desiredScheme = switch ($Theme) { 'void' { 'Umbra Void' } 'lux' { 'Umbra Lux' } default { 'Umbra' } }
            $wtChanged = $false

            if ($defs['colorScheme'] -ne $desiredScheme) { $defs['colorScheme'] = $desiredScheme; $wtChanged = $true }
            if ($defs['useAcrylic'] -ne $false)          { $defs['useAcrylic'] = $false; $wtChanged = $true }
            if ($defs['opacity'] -ne 100)                { $defs['opacity'] = 100; $wtChanged = $true }
            if ($defs['padding'] -ne '0')                { $defs['padding'] = '0'; $wtChanged = $true }
            if (-not $defs.ContainsKey('font') -or $null -eq $defs['font']) { $defs['font'] = @{} }
            if ($defs['font']['face'] -ne $desiredFont)  { $defs['font']['face'] = $desiredFont; $wtChanged = $true }
            if ($defs['font']['size'] -ne 11)            { $defs['font']['size'] = 11; $wtChanged = $true }

            # Forward Alt+Space to shells for Umbra Spotlight when PowerToys Run and existing bindings do not claim it.
            $powerToysRunning = [bool](Get-Process -Name 'PowerToys.PowerLauncher' -ErrorAction SilentlyContinue)
            $hasAltSpace = $false
            foreach ($listKey in @('actions', 'keybindings')) {
                if ($wtJson.ContainsKey($listKey) -and $wtJson[$listKey]) {
                    foreach ($item in $wtJson[$listKey]) {
                        if ($item -is [hashtable] -and $item.ContainsKey('keys') -and ([string]$item['keys']).ToLowerInvariant() -eq 'alt+space') {
                            $hasAltSpace = $true
                        }
                    }
                }
            }
            if (-not $powerToysRunning -and -not $hasAltSpace) {
                $actionsList = [System.Collections.Generic.List[object]]::new()
                if ($wtJson.ContainsKey('actions') -and $wtJson['actions']) {
                    foreach ($a in $wtJson['actions']) { $actionsList.Add($a) }
                }
                $actionsList.Add(@{ command = @{ action = 'sendInput'; input = "$([char]27) " }; keys = 'alt+space' })
                $wtJson['actions'] = $actionsList.ToArray()
                $wtChanged = $true
            }

            if (-not $wtChanged) {
                Add-Summary 'wt' 'profiles.defaults' 'ok' "$desiredScheme + $desiredFont + acrylic=false"
            } elseif ($PSCmdlet.ShouldProcess($wtSettingsPath, "Patch profiles.defaults ($desiredScheme, Nerd Font, acrylic off, alt+space)")) {
                Backup-HostFile $wtSettingsPath $BackupDir 'wt-settings.json'
                $wtJson | ConvertTo-Json -Depth 20 | Set-Content -LiteralPath $wtSettingsPath -Encoding utf8NoBOM
                Add-Summary 'wt' 'profiles.defaults' 'updated' "$desiredScheme + $desiredFont + acrylic=false"
            } else {
                Add-Summary 'wt' 'profiles.defaults' 'whatif' "would patch profiles.defaults in $wtSettingsPath"
            }
        }
    }

    # ========================================================================
    # 5. Link $PROFILE (symlink if Developer Mode ON, else one-line stub)
    # ========================================================================
    $ProfilePath = $PROFILE.CurrentUserCurrentHost
    $ProfileDir  = Split-Path -Parent $ProfilePath
    $DesiredStub = ". '$LoaderPath'"
    $devMode     = Test-DeveloperMode

    $profileOk = $false
    if (Test-Path -LiteralPath $ProfilePath) {
        $item = Get-Item -LiteralPath $ProfilePath -Force
        if ($devMode -and $item.LinkType -eq 'SymbolicLink' -and $item.Target -eq $LoaderPath) {
            $profileOk = $true
        } elseif (-not $item.LinkType) {
            $currentContent = (Get-Content -LiteralPath $ProfilePath -Raw).Trim()
            if ($currentContent -eq $DesiredStub) {
                $profileOk = $true
            }
        }
    }

    $policyBlocks = $WindowPolicy.Policy -in 'Restricted', 'AllSigned'
    if ($policyBlocks -and $WindowPolicy.IsGroupPolicy) {
        # Linked, it would print an error in every new window. One that is there stays.
        Add-Summary 'profile' '$PROFILE' 'blocked' "Group Policy $($WindowPolicy.Scope)=$($WindowPolicy.Policy)"
    } elseif ($profileOk) {
        $modeLabel = if ($devMode) { 'symlink' } else { 'dot-source stub' }
        Add-Summary 'profile' '$PROFILE' 'ok' "$modeLabel -> $LoaderPath"
    } elseif ($PSCmdlet.ShouldProcess($ProfilePath, "Link `$PROFILE to $LoaderPath")) {
        New-Item -ItemType Directory -Path $ProfileDir -Force | Out-Null
        Backup-HostFile $ProfilePath $BackupDir 'Microsoft.PowerShell_profile.ps1'
        if (Test-Path -LiteralPath $ProfilePath) {
            Remove-Item -LiteralPath $ProfilePath -Force
        }
        $linked = $false
        if ($devMode) {
            try {
                New-Item -ItemType SymbolicLink -Path $ProfilePath -Target $LoaderPath -Force | Out-Null
                $linked = $true
                Add-Summary 'profile' '$PROFILE' 'linked' "symlink -> $LoaderPath"
            } catch {
                $linked = $false
            }
        }
        if (-not $linked) {
            Set-Content -LiteralPath $ProfilePath -Value $DesiredStub -Encoding utf8NoBOM
            Add-Summary 'profile' '$PROFILE' 'linked' "stub -> $LoaderPath (DevMode=OFF)"
        }
    } else {
        $modeLabel = if ($devMode) { 'symlink' } else { 'one-line stub' }
        Add-Summary 'profile' '$PROFILE' 'whatif' "would write $modeLabel -> $LoaderPath"
    }
}

# ============================================================================
# 6. Generate Version-Tracked Init Caches (starship, zoxide, carapace, mise)
# ============================================================================
Refresh-SessionPath
if (-not (Test-Path -LiteralPath $CacheDir)) {
    if ($PSCmdlet.ShouldProcess($CacheDir, 'Create cache directory')) {
        New-Item -ItemType Directory -Path $CacheDir -Force | Out-Null
    }
}

$CachedVersions = @{}
if (Test-Path -LiteralPath $VersionsPath) {
    try {
        $CachedVersions = Get-Content -LiteralPath $VersionsPath -Raw | ConvertFrom-Json -AsHashtable
    } catch {
        $CachedVersions = @{}
    }
}
$VersionsDirty = $false

foreach ($c in $Manifest.caches) {
    $cmd = Get-Command $c.command -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if (-not $cmd -or [string]::IsNullOrWhiteSpace($cmd.Source)) {
        Add-Summary 'cache' $c.name 'skipped' "$($c.command) not found on PATH"
        continue
    }

    $timeoutSec = if ($c.PSObject.Properties['timeout_sec']) { [int]$c.timeout_sec } else { 10 }
    $verRes = Invoke-ProcessWithTimeout -FilePath $cmd.Source -ArgumentList @($c.version_args) -TimeoutSec $timeoutSec
    if ($verRes.TimedOut -or $verRes.ExitCode -ne 0) {
        Add-Summary 'cache' $c.name 'warn' "version check failed ($($verRes.StdErr.Trim())) — skipped to keep startup fast"
        continue
    }
    $curVer = ($verRes.StdOut -split "`r?`n" | Where-Object { $_ } | Select-Object -First 1).Trim()
    $outFile = Join-Path $CacheDir $c.file
    $prevVer = $CachedVersions[$c.name]

    if (-not $ForceCache -and (Test-Path -LiteralPath $outFile) -and $prevVer -eq $curVer) {
        Add-Summary 'cache' $c.name 'ok' "cached ($curVer)"
        continue
    }

    if ($PSCmdlet.ShouldProcess($outFile, "Generate $($c.name) init cache ($curVer)")) {
        $initRes = Invoke-ProcessWithTimeout -FilePath $cmd.Source -ArgumentList @($c.init_args) -TimeoutSec $timeoutSec
        if ($initRes.TimedOut -or $initRes.ExitCode -ne 0 -or [string]::IsNullOrWhiteSpace($initRes.StdOut)) {
            Add-Summary 'cache' $c.name 'failed' "init failed: $($initRes.StdErr.Trim())"
            continue
        }

        $body = $initRes.StdOut

        # Optimize starship cache: inline static continuation prompt so startup spawns 0 subprocesses.
        if ($c.name -eq 'starship') {
            $prevTerm = $env:TERM
            $prevCfg  = $env:STARSHIP_CONFIG
            try {
                if (-not $env:TERM -or $env:TERM -eq 'dumb') { $env:TERM = 'xterm-256color' }
                $__userStarship = Join-Path $HOME '.config\starship.toml'
                $env:STARSHIP_CONFIG = if (Test-Path -LiteralPath $__userStarship) { $__userStarship } else { Join-Path $RepoRoot 'config\starship\starship.toml' }
                $contRes = Invoke-ProcessWithTimeout -FilePath $cmd.Source -ArgumentList @('prompt', '--continuation') -TimeoutSec 5
                $contPrompt = if (-not $contRes.TimedOut -and $contRes.ExitCode -eq 0 -and $contRes.StdOut) { $contRes.StdOut } else { '∙ ' }
            } finally {
                if ($null -eq $prevTerm) { Remove-Item Env:TERM -ErrorAction SilentlyContinue } else { $env:TERM = $prevTerm }
                if ($null -eq $prevCfg)  { Remove-Item Env:STARSHIP_CONFIG -ErrorAction SilentlyContinue } else { $env:STARSHIP_CONFIG = $prevCfg }
            }
            $escapedCont = $contPrompt.Replace("'", "''")
            $body = [regex]::Replace(
                $body,
                "(?s)Set-PSReadLineOption\s+-ContinuationPrompt\s+\(\s*Invoke-Native\s+.*?--continuation.*?\)\s*\)",
                "if (Get-Module -Name PSReadLine) { Set-PSReadLineOption -ContinuationPrompt '$escapedCont' }"
            )
            # Guard starship's PSReadLine inspection so non-interactive `pwsh -Command` does not cold-load PSReadLine.
            $body = $body.Replace(
                '$script:DoesUseLists = (Get-PSReadLineOption).PredictionViewStyle -eq ''ListView''',
                '$script:DoesUseLists = if (Get-Module -Name PSReadLine) { (Get-PSReadLineOption).PredictionViewStyle -eq ''ListView'' } else { $false }'
            )
            $body = $body.Replace(
                'if((Get-PSReadLineOption).ViModeChangeHandler){',
                'if((Get-Module -Name PSReadLine) -and (Get-PSReadLineOption).ViModeChangeHandler){'
            )
            $body = $body.Replace(
                '        } else {' + "`n" + '            Set-PSReadLineOption -ViModeIndicator script -ViModeChangeHandler {',
                '        } elseif (Get-Module -Name PSReadLine) {' + "`n" + '            Set-PSReadLineOption -ViModeIndicator script -ViModeChangeHandler {'
            )
            $body = $body.Replace(
                "        } else {`r`n            Set-PSReadLineOption -ViModeIndicator script -ViModeChangeHandler {",
                "        } elseif (Get-Module -Name PSReadLine) {`r`n            Set-PSReadLineOption -ViModeIndicator script -ViModeChangeHandler {"
            )
            # Replace slow Get-Random pipeline for session key with fast .NET Guid (~0.05 ms vs ~15 ms).
            $body = $body.Replace(
                '$ENV:STARSHIP_SESSION_KEY = -join ((48..57) + (65..90) + (97..122) | Get-Random -Count 16 | ForEach-Object { [char]$_ })',
                '$ENV:STARSHIP_SESSION_KEY = [guid]::NewGuid().ToString("N").Substring(0, 16)'
            )
        }

        # Optimize carapace cache: filter 700+ completers down to installed dev CLIs (excluding Windows\System32 bloat) in 1 call.
        if ($c.name -eq 'carapace') {
            $winDir = $env:SystemRoot
            $installedExes = [System.Collections.Generic.HashSet[string]]::new([System.StringComparer]::OrdinalIgnoreCase)
            foreach ($dir in ($env:PATH -split ';')) {
                if (-not $dir -or -not [System.IO.Directory]::Exists($dir)) { continue }
                if ($winDir -and $dir.StartsWith($winDir, [System.StringComparison]::OrdinalIgnoreCase)) { continue }
                foreach ($f in [System.IO.Directory]::EnumerateFiles($dir)) {
                    $ext = [System.IO.Path]::GetExtension($f)
                    if ($ext -in @('.exe', '.cmd', '.bat')) {
                        [void]$installedExes.Add([System.IO.Path]::GetFileNameWithoutExtension($f))
                    }
                }
            }
            $alwaysKeep = [System.Collections.Generic.HashSet[string]]::new([string[]]@(
                'git','gh','docker','kubectl','helm','pnpm','npm','npx','node','winget','wsl',
                'code','mise','eza','bat','fd','rg','fzf','zoxide','starship','delta','lazygit',
                'jq','btop','dust','tldr','carapace','go','cargo','rustc','uv','python','pwsh',
                'ssh','scp','curl','tar','just','nvim','dotnet','wt'
            ), [System.StringComparer]::OrdinalIgnoreCase)

            $prefixLines = [System.Collections.Generic.List[string]]::new()
            $keptNames   = [System.Collections.Generic.List[string]]::new()
            $seenNames   = [System.Collections.Generic.HashSet[string]]::new([System.StringComparer]::OrdinalIgnoreCase)
            foreach ($line in ($body -split "`r?`n")) {
                if ($line -match '^Register-ArgumentCompleter\s+-Native\s+-ScriptBlock\s+\$_carapace_completer\s+-CommandName\s+(.+)$') {
                    $tokens = $Matches[1] -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ }
                    $base = ($tokens[0] -replace '\.exe$', '')
                    if ($installedExes.Contains($base) -or $alwaysKeep.Contains($base)) {
                        foreach ($tok in $tokens) {
                            if ($seenNames.Add($tok)) { $keptNames.Add("'$tok'") }
                        }
                    }
                } else {
                    $prefixLines.Add($line)
                }
            }
            if ($keptNames.Count -gt 0) {
                $prefixLines.Add("Register-ArgumentCompleter -Native -ScriptBlock `$_carapace_completer -CommandName @($($keptNames -join ','))")
                $body = ($prefixLines -join "`n") + "`n"
            }
        }

        # Optimize mise cache:
        # 1) Never overwrite live $env:PATH with a stale bootstrap-time snapshot; dynamically prepend shims (<0.1 ms).
        # 2) Remove the eager startup `_mise_hook` call so `$PROFILE` spawns 0 mise.exe subprocesses (avoids ~120 ms warm
        #    and multi-second cold Defender/Smart App Control stalls). Shims work immediately and `_mise_hook` still fires on cd.
        if ($c.name -eq 'mise') {
            $body = [regex]::Replace($body, "(?m)^\$\{Env:__MISE_ORIG_PATH\}=.*\r?\n", '')
            $body = [regex]::Replace($body, "(?m)^\$\{Env:PATH\}=.*\r?\n", '')
            $body = [regex]::Replace($body, "(?m)^_mise_hook\s*\r?\n", "# _mise_hook deferred to first directory change (shims already on PATH)`n")
            $shimsInit = @'
$__miseShims = [System.IO.Path]::Combine($env:LOCALAPPDATA, 'mise', 'shims')
if ([System.IO.Directory]::Exists($__miseShims) -and -not ($env:PATH -split ';' -contains $__miseShims)) {
    $env:PATH = "$__miseShims;$env:PATH"
}
Remove-Variable -Name __miseShims -ErrorAction SilentlyContinue
'@ + "`n"
            $body = $shimsInit + $body
        }

        $header = "# Auto-generated by Umbra bootstrap.ps1 — do not edit by hand.`n# Tool: $($c.name) | Version: $curVer`n"
        Set-Content -LiteralPath $outFile -Value ($header + $body) -Encoding utf8NoBOM
        $CachedVersions[$c.name] = $curVer
        $VersionsDirty = $true
        Add-Summary 'cache' $c.name 'generated' $curVer
    } else {
        Add-Summary 'cache' $c.name 'whatif' "would regenerate ($curVer)"
    }
}

if ($VersionsDirty -and $PSCmdlet.ShouldProcess($VersionsPath, 'Write cache .versions.json')) {
    $CachedVersions | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $VersionsPath -Encoding utf8NoBOM
}

# Build single-file startup bundle (cache/profile.bundle.ps1) to collapse ~10 separate dot-sources
# and Windows Defender AMSI scans down to 1 file load while keeping conf.d/ as the source of truth.
$BundlePath = Join-Path $CacheDir 'profile.bundle.ps1'
if ($PSCmdlet.ShouldProcess($BundlePath, 'Compile single-file startup bundle')) {
    $confDir = Join-Path $PsRoot 'conf.d'
    $sb = [System.Text.StringBuilder]::new()
    [void]$sb.AppendLine('# Auto-generated by Umbra bootstrap.ps1 — single-file startup bundle (source of truth: conf.d/).')
    $confFiles = [System.IO.Directory]::GetFiles($confDir, '*.ps1')
    [Array]::Sort($confFiles, [System.StringComparer]::Ordinal)
    foreach ($cf in $confFiles) {
        $cname = [System.IO.Path]::GetFileName($cf)
        if ($cname -eq '20-prompt.ps1') {
            $sp = Join-Path $CacheDir 'starship.ps1'
            if ([System.IO.File]::Exists($sp)) {
                [void]$sb.AppendLine((Get-Content -LiteralPath $sp -Raw))
                continue
            }
        }
        if ($cname -eq '40-completions.ps1') { continue } # Loaded by 30-tools.ps1 on PowerShell.OnIdle
        $ctext = Get-Content -LiteralPath $cf -Raw
        if ($cname -eq '10-psreadline.ps1') {
            $ctext = [regex]::Replace($ctext, "(?s)if \(-not \(Get-Module -Name PSReadLine\)\) \{\s*return\s*\}", '')
            [void]$sb.AppendLine("if (Get-Module -Name PSReadLine) {`n$ctext`n}")
            continue
        }
        [void]$sb.AppendLine($ctext)
    }
    $bundleRaw = $sb.ToString()
    $usings = [regex]::Matches($bundleRaw, '(?m)^using namespace .+$') | ForEach-Object { $_.Value } | Select-Object -Unique
    $bundleRaw = [regex]::Replace($bundleRaw, '(?m)^using namespace .+\r?\n?', '')
    $bundleFinal = if ($usings) { ($usings -join "`n") + "`n" + $bundleRaw } else { $bundleRaw }
    Set-Content -LiteralPath $BundlePath -Value $bundleFinal -Encoding utf8NoBOM
    Add-Summary 'cache' 'profile.bundle' 'generated' 'single-file fast loader'
}

# ============================================================================
# 7. Built-in Windows 11 sudo status check (read-only guidance)
# ============================================================================
$sudoCmd = Get-Command sudo -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
if ($sudoCmd) {
    $sudoOut = (& $sudoCmd.Source config 2>&1) -join ' '
    if ($sudoOut -match 'deshabilitado|disabled') {
        Add-Summary 'elevation' 'Windows sudo' 'disabled' 'Enable in Settings -> System -> For developers -> Enable sudo (Inline)'
    } else {
        Add-Summary 'elevation' 'Windows sudo' 'ok' 'enabled'
    }
} else {
    Add-Summary 'elevation' 'Windows sudo' 'absent' 'Requires Windows 11 24H2+'
}

# ============================================================================
# 8. Summary
# ============================================================================
Write-Host "`n=== Umbra PowerShell 7 Bootstrap Summary ===" -ForegroundColor Cyan
$Summary | Format-Table Area, Item, Status, Detail -AutoSize | Out-String | Write-Host

if (Test-Path -LiteralPath $BackupDir) {
    Write-Host "Backups saved to: $BackupDir" -ForegroundColor DarkGray
}
$sudoRow = $Summary | Where-Object { $_.Area -eq 'elevation' -and $_.Status -eq 'disabled' }
if ($sudoRow) {
    Write-Host "Tip: Built-in Windows 11 sudo lets you run elevated commands inline without switching windows." -ForegroundColor Yellow
    Write-Host "     Enable it once via: Settings -> System -> For developers -> Enable sudo -> Inline" -ForegroundColor Yellow
}
$policyRow = $Summary | Where-Object { $_.Area -eq 'profile' -and $_.Status -eq 'blocked' }
if ($policyRow) {
    Write-Host "Notice: $($policyRow.Detail) stops unsigned scripts, so PowerShell 7 can't load Umbra's profile." -ForegroundColor Yellow
    Write-Host "        Ask your IT team to allow RemoteSigned for PowerShell 7, or use Umbra in WSL, which is not affected." -ForegroundColor Yellow
    if ($profileOk) { Write-Host "        Until then, delete $ProfilePath to stop the error in new windows." -ForegroundColor Yellow }
} elseif ($policyBlocks) {
    Write-Host "Notice: the execution policy here is $($WindowPolicy.Policy) ($($WindowPolicy.Scope)), so a plain pwsh window can't load Umbra's profile." -ForegroundColor Yellow
    if ($WindowPolicy.Policy -eq 'Restricted') {
        Write-Host "        Use the 'Umbra' PowerShell 7 profile in Windows Terminal, or start: pwsh -ExecutionPolicy RemoteSigned" -ForegroundColor Yellow
    } else {
        Write-Host "        Sign the profile, or start: pwsh -ExecutionPolicy RemoteSigned" -ForegroundColor Yellow
    }
}
