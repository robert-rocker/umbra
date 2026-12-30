# Purpose: Environment variables, telemetry opt-outs, UTF-8 encoding, and Umbra tool palettes.
# Loaded first (00-env.ps1) so downstream modules inherit consistent theme and privacy defaults.
# How to remove: Delete this file from config/powershell/conf.d/.

# --- Privacy & Telemetry Opt-Outs ---
$env:POWERSHELL_TELEMETRY_OPTOUT      = '1'
$env:DO_NOT_TRACK                     = '1'
$env:MISE_TELEMETRY                   = 'false'
$env:DOTNET_CLI_TELEMETRY_OPTOUT      = '1'
$env:NG_CLI_ANALYTICS                 = 'false'
$env:NEXT_TELEMETRY_DISABLED          = '1'
$env:GH_NO_UPDATE_NOTIFIER            = '1'
$env:PNPM_DISABLE_SELF_UPDATE_CHECK   = 'true'

# --- UTF-8 Everywhere ---
$__utf8NoBom = [System.Text.UTF8Encoding]::new($false)
$OutputEncoding = $__utf8NoBom
try {
    [Console]::InputEncoding  = $__utf8NoBom
    [Console]::OutputEncoding = $__utf8NoBom
} catch {
    # Non-console host (e.g. redirected stream); safe to ignore.
}

# --- Cross-OS XDG Alignment ---
if (-not $env:XDG_CONFIG_HOME) { $env:XDG_CONFIG_HOME = [System.IO.Path]::Combine($HOME, '.config') }
if (-not $env:XDG_CACHE_HOME)  { $env:XDG_CACHE_HOME  = [System.IO.Path]::Combine($HOME, '.cache') }

# --- Starship (prefer user-deployed ~/.config/starship.toml, else repo default) ---
if (-not $env:STARSHIP_CONFIG) {
    $__userStarshipCfg = [System.IO.Path]::Combine($env:XDG_CONFIG_HOME, 'starship.toml')
    if ([System.IO.File]::Exists($__userStarshipCfg)) {
        $env:STARSHIP_CONFIG = $__userStarshipCfg
    } elseif ($script:UmbraRepoRoot) {
        $__starshipCfg = [System.IO.Path]::Combine($script:UmbraRepoRoot, 'config', 'starship', 'starship.toml')
        if ([System.IO.File]::Exists($__starshipCfg)) {
            $env:STARSHIP_CONFIG = $__starshipCfg
        }
    }
    Remove-Variable -Name __userStarshipCfg, __starshipCfg -ErrorAction SilentlyContinue
}

# --- Umbra Palette for CLI Tools (brand/tokens/umbra.json) ---
$env:BAT_THEME = 'Umbra'
$env:FZF_DEFAULT_COMMAND = 'fd --type f --strip-cwd-prefix --hidden --follow --exclude .git'
$env:FZF_CTRL_T_COMMAND  = $env:FZF_DEFAULT_COMMAND
$env:FZF_ALT_C_COMMAND   = 'fd --type d --strip-cwd-prefix --hidden --follow --exclude .git'
$env:FZF_DEFAULT_OPTS    = '--height=45% --layout=reverse --border=rounded --prompt="➜ " --pointer="▶" --marker="✓" --color=bg+:#241E3D,bg:-1,fg:#E8E4F7,fg+:#E8E4F7,hl:#8F73FF,hl+:#FF4FAE,info:#2BE4FF,prompt:#FF4FAE,pointer:#8F73FF,marker:#3DF5A0,spinner:#FFC857,header:#8A84A8,border:#241E3D'

# eza 24-bit Umbra roles: link=#6C9BFF, ok=#3DF5A0, ion=#2BE4FF, ash=#8A84A8, corona=#FFC857, error=#FF5C7A, ultraviolet=#8F73FF
$env:EZA_COLORS = 'di=38;2;108;155;255:ex=38;2;61;245;160:ln=38;2;43;228;255:da=38;2;138;132;168:ga=38;2;61;245;160:gm=38;2;255;200;87:gd=38;2;255;92;122:uu=38;2;143;115;255:sn=38;2;43;228;255:sb=38;2;138;132;168'

# --- Carapace Completion Bridges ---
$env:CARAPACE_BRIDGES = 'zsh,fish,bash,inshellisense'

# --- mise shims on PATH immediately (<0.1 ms, zero subprocesses) ---
$__miseShims = [System.IO.Path]::Combine($env:LOCALAPPDATA, 'mise', 'shims')
if ([System.IO.Directory]::Exists($__miseShims) -and -not ($env:PATH -split ';' -contains $__miseShims)) {
    $env:PATH = "$__miseShims;$env:PATH"
}
Remove-Variable -Name __miseShims -ErrorAction SilentlyContinue

# --- Editor Defaults (fast direct path probe, <1 ms; prefer nvim, else code --wait) ---
if (-not $env:EDITOR) {
    $__vsCode = [System.IO.Path]::Combine($env:LOCALAPPDATA, 'Programs', 'Microsoft VS Code', 'bin', 'code.cmd')
    if ([System.IO.File]::Exists([System.IO.Path]::Combine($env:LOCALAPPDATA, 'Microsoft', 'WinGet', 'Links', 'nvim.exe'))) {
        $env:EDITOR = 'nvim'
    } elseif ([System.IO.File]::Exists($__vsCode)) {
        $env:EDITOR = 'code --wait'
    } else {
        $env:EDITOR = 'notepad'
    }
}
if (-not $env:VISUAL) {
    $env:VISUAL = $env:EDITOR
}
if (-not $env:GIT_EDITOR -or $env:GIT_EDITOR -eq 'false') {
    $env:GIT_EDITOR = $env:EDITOR
}
