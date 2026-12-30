# install.ps1: zero-signing Windows orchestrator for Umbra (PowerShell 5.1 & 7+).
# ASCII-only, no BOM: `irm | iex` executes it directly in memory with zero unsigned .exe binaries,
# passing Windows 11 Smart App Control using only Microsoft-signed pwsh, winget, and wsl.exe.
# Never modifies ExecutionPolicy and never calls `exit` (safe for `irm | iex`).
#
# CLI parameters (for local execution: .\install.ps1 -Distro arch -Name umbra-arch -Theme umbra -Prompt eclipse):
#   -Distro <ubuntu|fedora|arch|powershell>     skip interactive picker
#   -Name <distro-name>                         custom WSL distro name (requires WSL 2.4.4+)
#   -Theme <umbra|void|lux>                     theme variant (default: umbra)
#   -Prompt <eclipse|zen|capsule|orbit>         prompt style (default: eclipse)
#   -NoTerminal                                 skip Windows Terminal fragment + Nerd Font
#   -DryRun                                     print planned actions without modifying the machine
#
# Environment overrides (optional, for `irm | iex` unattended / CI / local testing):
#   UMBRA_TARGET=powershell|arch|ubuntu|fedora  skip interactive picker
#   UMBRA_THEME=umbra|void|lux                  theme variant (default: umbra)
#   UMBRA_PROMPT=eclipse|zen|capsule|orbit      prompt style (default: eclipse)
#   UMBRA_DISTRO=<name>                         WSL distro name to reuse or create
#   UMBRA_REPO=owner/name                       GitHub repo (default: robert-rocker/umbra)
#   UMBRA_REPO_DIR=<path>                       existing local Umbra repo for PowerShell bootstrap
#   UMBRA_VERSION=vX.Y.Z                        Linux release tag passed to WSL install.sh
#   UMBRA_RELEASE_URL=<url-or-path>             override Linux release base URL for WSL install.sh
#   UMBRA_NO_TERMINAL=1                         skip Windows Terminal fragment + Nerd Font
#   UMBRA_DRY_RUN=1                             print planned actions without modifying the machine
#   UMBRA_NO_MOTION=1                           disable animations (also respected via NO_COLOR)
param(
    [string]$Distro = "",
    [string]$Name = "",
    [string]$Theme = "",
    [string]$Prompt = "",
    [switch]$NoTerminal,
    [switch]$DryRun
)

$ErrorActionPreference = "Stop"

function Invoke-UmbraWindowsInstaller {
    param(
        [string]$ParamDistro = "",
        [string]$ParamName = "",
        [string]$ParamTheme = "",
        [string]$ParamPrompt = "",
        [bool]$ParamNoTerminal = $false,
        [bool]$ParamDryRun = $false
    )

    $Repo = if ($env:UMBRA_REPO) { $env:UMBRA_REPO } else { "robert-rocker/umbra" }
    $VersionTag = if ($env:UMBRA_VERSION) { $env:UMBRA_VERSION } else { "latest" }
    $DryRunMode = $ParamDryRun -or ($env:UMBRA_DRY_RUN -eq "1")
    $NoTerminalMode = $ParamNoTerminal -or ($env:UMBRA_NO_TERMINAL -eq "1")
    $NoMotion = ($env:UMBRA_NO_MOTION -eq "1") -or [bool]$env:NO_COLOR
    $NoColor = [bool]$env:NO_COLOR
    $ESC = [char]27
    $BEL = [char]7

    # Box-drawing, rail, status & block glyphs via ASCII codepoints (keeps file 100% 7-bit ASCII, zero BOM).
    $H_TL = [char]0x250F; $H_TR = [char]0x2513; $H_BL = [char]0x2517; $H_BR = [char]0x251B
    $H_HZ = [char]0x2501; $H_VT = [char]0x2503
    $L_TL = [char]0x250C; $L_TR = [char]0x2510; $L_BL = [char]0x2514; $L_BR = [char]0x2518
    $L_HZ = [char]0x2500; $L_VT = [char]0x2502
    $R_TL = [char]0x256D; $R_TR = [char]0x256E; $R_BL = [char]0x2570; $R_BR = [char]0x256F
    $G_WM1 = [char]0x25E2; $G_WM2 = [char]0x25E4
    $G_DONE = [char]0x25A0; $G_CUR = [char]0x25C6; $G_NEXT = [char]0x25C7
    $G_OK = [char]0x2713; $G_ERR = [char]0x2715; $G_SKIP = [char]0x2013; $G_RUN = [char]0x25D0; $G_PEND = [char]0x25CB
    $G_RAD = [char]0x25CF; $G_ARR = [char]0x203A; $G_DN = [char]0x25BC; $G_DOT = [char]0x00B7; $G_BLK = [char]0x2588
    $G_TRK = [char]0x2591; $G_OPEN = [char]0x25BE; $G_FOLD = [char]0x25B8; $G_TEE = [char]0x251C; $G_ELB = [char]0x2514
    $G_MIN = [char]0x2212
    $B_F = [string][char]0x2588; $B_D = [string][char]0x2584; $B_U = [string][char]0x2580
    $S_V = [string][char]0x2551; $S_H = [string][char]0x2550; $S_TR = [string][char]0x2557
    $S_TL = [string][char]0x2554; $S_BL = [string][char]0x255A; $S_BR = [string][char]0x255D
    $SPIN = @([char]0x280B,[char]0x2819,[char]0x2839,[char]0x2838,[char]0x283C,[char]0x2834,[char]0x2826,[char]0x2827,[char]0x2807,[char]0x280F)

    # Umbra design tokens (brand/tokens/umbra.json)
    $Palettes = @{
        umbra = @{
            Name = "Umbra"; Bg = "#0E0B1A"; Surf = "#171329"; Border = "#241E3D"
            BgRGB = "14;11;26"; SurfRGB = "23;19;41"; SelRGB = "36;30;61"; BrdRGB = "36;30;61"
            FgRGB = "232;228;247"; MutedRGB = "138;132;168"
            AccRGB = "143;115;255"; Acc2RGB = "255;79;174"; InfoRGB = "43;228;255"
            WarnRGB = "255;200;87"; OkRGB = "61;245;160"; ErrRGB = "255;92;122"; LinkRGB = "108;155;255"
            C0 = @(143, 115, 255); C1 = @(255, 79, 174); C2 = @(255, 200, 87)
            T0 = @(43, 228, 255); T1 = @(108, 155, 255); T2 = @(143, 115, 255); BrdArr = @(36, 30, 61)
        }
        void = @{
            Name = "Umbra Void"; Bg = "#07060D"; Surf = "#0E0B1A"; Border = "#241E3D"
            BgRGB = "7;6;13"; SurfRGB = "14;11;26"; SelRGB = "36;30;61"; BrdRGB = "36;30;61"
            FgRGB = "232;228;247"; MutedRGB = "138;132;168"
            AccRGB = "143;115;255"; Acc2RGB = "255;79;174"; InfoRGB = "43;228;255"
            WarnRGB = "255;200;87"; OkRGB = "61;245;160"; ErrRGB = "255;92;122"; LinkRGB = "108;155;255"
            C0 = @(143, 115, 255); C1 = @(255, 79, 174); C2 = @(255, 200, 87)
            T0 = @(43, 228, 255); T1 = @(108, 155, 255); T2 = @(143, 115, 255); BrdArr = @(36, 30, 61)
        }
        lux = @{
            Name = "Umbra Lux"; Bg = "#F7F5FE"; Surf = "#EAE7F8"; Border = "#D2CDE4"
            BgRGB = "247;245;254"; SurfRGB = "234;231;248"; SelRGB = "210;205;228"; BrdRGB = "210;205;228"
            FgRGB = "23;19;41"; MutedRGB = "106;100;134"
            AccRGB = "112;80;217"; Acc2RGB = "201;0;128"; InfoRGB = "2;115;130"
            WarnRGB = "136;99;5"; OkRGB = "6;120;73"; ErrRGB = "199;33;77"; LinkRGB = "58;101;195"
            C0 = @(112, 80, 217); C1 = @(201, 0, 128); C2 = @(136, 99, 5)
            T0 = @(2, 115, 130); T1 = @(58, 101, 195); T2 = @(112, 80, 217); BrdArr = @(210, 205, 228)
        }
    }

    # Per-run non-secret log file (%LOCALAPPDATA%\umbra\setup-<UTC>.log).
    $script:RunLogPath = ""
    function Initialize-RunLog {
        if ($DryRunMode) { return }
        if (-not $env:LOCALAPPDATA) { return }
        $dir = Join-Path $env:LOCALAPPDATA "umbra"
        if (-not (Test-Path -LiteralPath $dir)) {
            New-Item -ItemType Directory -Path $dir -Force | Out-Null
        }
        $ts = [DateTime]::UtcNow.ToString("yyyyMMddTHHmmZ")
        $script:RunLogPath = Join-Path $dir ("setup-" + $ts + ".log")
    }

    function Write-RunLog([string]$Phase, [string]$Status, [string]$Message) {
        if (-not $script:RunLogPath) { return }
        $ts = [DateTime]::UtcNow.ToString("HH:mm:ss")
        $line = "$ts [$Phase] $Status $Message`n"
        try {
            [System.IO.File]::AppendAllText($script:RunLogPath, $line, [System.Text.UTF8Encoding]::new($false))
        } catch {}
    }

    function Write-Utf8NoBom([string]$Path, [string]$Text) {
        $dir = Split-Path -Parent $Path
        if ($dir -and -not (Test-Path -LiteralPath $dir)) {
            New-Item -ItemType Directory -Path $dir -Force | Out-Null
        }
        [System.IO.File]::WriteAllText($Path, $Text, [System.Text.UTF8Encoding]::new($false))
    }

    function Refresh-SessionPath {
        $mPath = [Environment]::GetEnvironmentVariable("Path", "Machine")
        $uPath = [Environment]::GetEnvironmentVariable("Path", "User")
        $parts = @($mPath, $uPath) | Where-Object { $_ } | ForEach-Object { $_ -split ';' } | Where-Object { $_ }
        $seen = [System.Collections.Generic.HashSet[string]]::new([System.StringComparer]::OrdinalIgnoreCase)
        $out = [System.Collections.Generic.List[string]]::new()
        foreach ($p in $parts) { if ($seen.Add($p)) { $out.Add($p) } }
        $env:Path = $out -join ';'
    }

    function Get-InstalledWslDistros {
        $wslCmd = Get-Command wsl.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if (-not $wslCmd) { return @() }
        try {
            $prevEnc = [Console]::OutputEncoding
            [Console]::OutputEncoding = [System.Text.Encoding]::Unicode
            $raw = & $wslCmd.Source --list --quiet 2>$null
            [Console]::OutputEncoding = $prevEnc
            $list = @()
            foreach ($line in $raw) {
                $clean = ($line -replace "`0", "").Trim()
                if ($clean -and $clean -notmatch '^docker-desktop') { $list += $clean }
            }
            return $list
        } catch {
            return @()
        }
    }

    function Test-WslEnabled {
        $wslCmd = Get-Command wsl.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if (-not $wslCmd) { return $false }
        try {
            & $wslCmd.Source --status 2>$null | Out-Null
            return ($LASTEXITCODE -eq 0)
        } catch {
            return $false
        }
    }

    function Get-WslCapabilities {
        $caps = @{ Version = ""; SupportsName = $false }
        $wslCmd = Get-Command wsl.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if (-not $wslCmd) { return $caps }
        try {
            $prevEnc = [Console]::OutputEncoding
            [Console]::OutputEncoding = [System.Text.Encoding]::Unicode
            $vRaw = & $wslCmd.Source --version 2>$null
            $hRaw = & $wslCmd.Source --help 2>$null
            [Console]::OutputEncoding = $prevEnc
            foreach ($line in $vRaw) {
                $clean = ($line -replace "`0", "").Trim()
                if ($clean -match 'WSL[^:]*:\s*([0-9]+\.[0-9]+(?:\.[0-9]+)*)') {
                    $caps.Version = $Matches[1]
                    break
                }
            }
            foreach ($line in $hRaw) {
                $clean = ($line -replace "`0", "")
                if ($clean -match '--name\b') {
                    $caps.SupportsName = $true
                    break
                }
            }
        } catch {}
        return $caps
    }

    function Resolve-OnlineWslDistro([string]$Family) {
        $fallback = @{ arch = "archlinux"; ubuntu = "Ubuntu-24.04"; fedora = "FedoraLinux-45" }
        $wslCmd = Get-Command wsl.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if (-not $wslCmd) { return $fallback[$Family] }
        try {
            $prevEnc = [Console]::OutputEncoding
            [Console]::OutputEncoding = [System.Text.Encoding]::Unicode
            $raw = & $wslCmd.Source --list --online 2>$null
            [Console]::OutputEncoding = $prevEnc
            $names = [System.Collections.Generic.List[string]]::new()
            $inTable = $false
            foreach ($line in $raw) {
                $clean = ($line -replace "`0", "").Trim()
                if (-not $clean) { continue }
                if ($clean -match '^NAME\s+') { $inTable = $true; continue }
                if ($inTable -and $clean -match '^([A-Za-z0-9._-]+)\s+') {
                    $names.Add($Matches[1])
                }
            }
            if ($Family -eq "arch") {
                $m = $names | Where-Object { $_ -ieq "archlinux" -or $_ -imatch '^arch' } | Select-Object -First 1
                if ($m) { return $m }
            } elseif ($Family -eq "fedora") {
                $m = $names | Where-Object { $_ -imatch '^FedoraLinux-\d+' } |
                    Sort-Object { [int]($_ -replace '^FedoraLinux-', '') } -Descending |
                    Select-Object -First 1
                if ($m) { return $m }
                $m2 = $names | Where-Object { $_ -imatch 'fedora' } | Select-Object -First 1
                if ($m2) { return $m2 }
            } elseif ($Family -eq "ubuntu") {
                $m = $names | Where-Object { $_ -imatch '^Ubuntu-\d+\.\d+$' } |
                    Sort-Object { [version]($_ -replace '^Ubuntu-', '') } -Descending |
                    Select-Object -First 1
                if ($m) { return $m }
                $m2 = $names | Where-Object { $_ -ieq "Ubuntu" } | Select-Object -First 1
                if ($m2) { return $m2 }
            }
        } catch {}
        return $fallback[$Family]
    }

    function Find-ExistingDistros([string]$Family, [string[]]$Installed) {
        $found = @()
        foreach ($d in $Installed) {
            if ($Family -eq "arch" -and $d -imatch 'arch') { $found += $d }
            elseif ($Family -eq "ubuntu" -and $d -imatch 'ubuntu') { $found += $d }
            elseif ($Family -eq "fedora" -and $d -imatch 'fedora') { $found += $d }
        }
        return ,$found
    }

    function Get-UmbraPowerShellStatus {
        $installed = $false
        $verLabel = "pwsh 7"
        $pwshCmd = Get-Command pwsh.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if ($pwshCmd) {
            try {
                $pv = (Get-Item -LiteralPath $pwshCmd.Source -ErrorAction SilentlyContinue).VersionInfo.ProductVersion
                if ($pv -match '^(\d+\.\d+)') { $verLabel = "pwsh " + $Matches[1] }
            } catch {}
        }
        $docsDirs = @()
        try { $docsDirs += [Environment]::GetFolderPath("MyDocuments") } catch {}
        if ($env:USERPROFILE) { $docsDirs += (Join-Path $env:USERPROFILE "Documents") }
        foreach ($dd in ($docsDirs | Where-Object { $_ } | Select-Object -Unique)) {
            $prof = Join-Path $dd "PowerShell\Microsoft.PowerShell_profile.ps1"
            if (Test-Path -LiteralPath $prof) {
                try {
                    $it = Get-Item -LiteralPath $prof -Force -ErrorAction SilentlyContinue
                    if ($it.LinkType -and ($it.Target -join " ") -imatch 'umbra|config\\powershell') {
                        $installed = $true; break
                    }
                    $raw = Get-Content -LiteralPath $prof -Raw -ErrorAction SilentlyContinue
                    if ($raw -and $raw -imatch 'umbra|config\\powershell\\Microsoft\.PowerShell_profile\.ps1') {
                        $installed = $true; break
                    }
                } catch {}
            }
        }
        if (-not $installed -and $env:LOCALAPPDATA) {
            $frag = Join-Path $env:LOCALAPPDATA "Microsoft\Windows Terminal\Fragments\Umbra\umbra-powershell.json"
            if (Test-Path -LiteralPath $frag) { $installed = $true }
        }
        return @{ Installed = $installed; Label = $verLabel }
    }

    function Get-PowerShellToolCatalog {
        $items = @(
            @{ Id = "starship";            Cat = "prompt-shell"; Cmd = "starship"; Src = "winget";    Default = $true;  Desc = "Cross-shell Rust prompt; replaces Oh My Posh + posh-git" }
            @{ Id = "zoxide";              Cat = "prompt-shell"; Cmd = "zoxide";   Src = "winget";    Default = $true;  Desc = "Cross-shell frecency directory jumper" }
            @{ Id = "fzf";                 Cat = "prompt-shell"; Cmd = "fzf";      Src = "winget";    Default = $true;  Desc = "Cross-shell fuzzy finder (Ctrl+R / Ctrl+T / Alt+C)" }
            @{ Id = "eza";                 Cat = "prompt-shell"; Cmd = "eza";      Src = "winget";    Default = $true;  Desc = "Modern ls with --icons and --git" }
            @{ Id = "bat";                 Cat = "prompt-shell"; Cmd = "bat";      Src = "winget";    Default = $true;  Desc = "Syntax-highlighted file viewer with Umbra.tmTheme" }
            @{ Id = "ripgrep";             Cat = "prompt-shell"; Cmd = "rg";       Src = "winget";    Default = $true;  Desc = "Fast recursive text search" }
            @{ Id = "fd";                  Cat = "prompt-shell"; Cmd = "fd";       Src = "winget";    Default = $true;  Desc = "Fast file/dir finder; fzf backend" }
            @{ Id = "carapace";            Cat = "prompt-shell"; Cmd = "carapace"; Src = "winget";    Default = $true;  Desc = "Single Go binary providing completions for 500+ CLIs" }
            @{ Id = "CompletionPredictor"; Cat = "prompt-shell"; Cmd = "";         Src = "PSGallery"; Default = $true;  Desc = "PSReadLine plugin predictor for ListView" }
            @{ Id = "PSFzf";               Cat = "prompt-shell"; Cmd = "";         Src = "PSGallery"; Default = $true;  Desc = "PSReadLine fzf integration (lazy-loaded)" }
            @{ Id = "git";                 Cat = "dev";          Cmd = "git";      Src = "winget";    Default = $true;  Desc = "Version control (core)" }
            @{ Id = "delta";               Cat = "dev";          Cmd = "delta";    Src = "winget";    Default = $true;  Desc = "Syntax-highlighted Git diff pager" }
            @{ Id = "gh";                  Cat = "dev";          Cmd = "gh";       Src = "winget";    Default = $true;  Desc = "GitHub CLI" }
            @{ Id = "lazygit";             Cat = "dev";          Cmd = "lazygit";  Src = "winget";    Default = $true;  Desc = "Terminal UI for Git" }
            @{ Id = "mise";                Cat = "dev";          Cmd = "mise";     Src = "winget";    Default = $true;  Desc = "Cross-OS runtime version manager (node, pnpm, rust, uv)" }
            @{ Id = "jq";                  Cat = "utilities";    Cmd = "jq";       Src = "winget";    Default = $true;  Desc = "JSON CLI processor" }
            @{ Id = "tealdeer";            Cat = "utilities";    Cmd = "tldr";     Src = "winget";    Default = $true;  Desc = "Fast offline tldr cheat sheets" }
            @{ Id = "btop";                Cat = "utilities";    Cmd = "btop4win"; Src = "winget";    Default = $true;  Desc = "Terminal resource monitor" }
            @{ Id = "dust";                Cat = "utilities";    Cmd = "dust";     Src = "winget";    Default = $true;  Desc = "Visual disk usage analyzer" }
        )
        foreach ($it in $items) {
            $pres = $false
            if ($it.Cmd) {
                $pres = [bool](Get-Command $it.Cmd -CommandType Application -ErrorAction SilentlyContinue)
            } else {
                $pres = [bool](Get-Module -ListAvailable -Name $it.Id -ErrorAction SilentlyContinue | Select-Object -First 1)
            }
            $it.Present = $pres
        }
        return ,$items
    }

    function Build-PsTreeRows([array]$Catalog, [hashtable]$Ticks, [hashtable]$OpenCats, [string]$Filter) {
        $cats = @("prompt-shell", "dev", "utilities")
        $needle = $Filter.Trim().ToLowerInvariant()
        $rows = [System.Collections.Generic.List[hashtable]]::new()
        foreach ($c in $cats) {
            $all = @($Catalog | Where-Object { $_.Cat -eq $c })
            $onCnt = @($all | Where-Object { $Ticks[$_.Id] }).Count
            $matched = @($all | Where-Object {
                (-not $needle) -or
                ($_.Id.ToLowerInvariant().Contains($needle)) -or
                ($_.Desc.ToLowerInvariant().Contains($needle)) -or
                ($_.Cat.ToLowerInvariant().Contains($needle))
            })
            if ($matched.Count -eq 0) { continue }
            $isOpen = [bool]$needle -or [bool]$OpenCats[$c]
            $rows.Add(@{ IsCat = $true; Cat = $c; Open = $isOpen; OnCnt = $onCnt; Total = $all.Count })
            if (-not $isOpen) { continue }
            for ($i = 0; $i -lt $matched.Count; $i++) {
                $rows.Add(@{ IsCat = $false; Cat = $c; Tool = $matched[$i]; Last = ($i -eq ($matched.Count - 1)) })
            }
        }
        return ,$rows.ToArray()
    }

    function Test-DistroNameRules([string]$Candidate, [string[]]$Installed) {
        $trim = $Candidate.Trim()
        $charsOk = ($trim.Length -gt 0 -and $trim.Length -le 64 -and ($trim -match '^[A-Za-z0-9._-]+$'))
        $startOk = ($trim.Length -gt 0 -and ($trim -match '^[A-Za-z0-9]'))
        $taken = $false
        foreach ($ex in $Installed) {
            if ($ex -ieq $trim) { $taken = $true; break }
        }
        $uniqueOk = ($trim.Length -gt 0 -and -not $taken)
        return @{
            Valid    = ($charsOk -and $startOk -and $uniqueOk)
            CharsOk  = $charsOk
            StartOk  = $startOk
            UniqueOk = $uniqueOk
            Taken    = $taken
        }
    }

    function Get-SuggestedDistroName([string]$Family, [string[]]$Installed) {
        $base = "umbra-" + $Family.ToLowerInvariant()
        $r = Test-DistroNameRules $base $Installed
        if (-not $r.Taken) { return $base }
        for ($i = 2; $i -le 99; $i++) {
            $cand = "$base-$i"
            if (-not (Test-DistroNameRules $cand $Installed).Taken) { return $cand }
        }
        return "$base-new"
    }

    function ConvertTo-WslReleaseUrl([string]$Val) {
        $s = $Val.Trim()
        if ($s -match '^file:///([A-Za-z]):(.*)$') {
            $drv = $Matches[1].ToLowerInvariant()
            $rest = ($Matches[2] -replace '\\', '/') -replace ' ', '%20'
            return "file:///mnt/$drv$rest"
        }
        if ($s -match '^([A-Za-z]):([\\/].*)$') {
            $drv = $Matches[1].ToLowerInvariant()
            $rest = ($Matches[2] -replace '\\', '/') -replace ' ', '%20'
            return "file:///mnt/$drv$rest"
        }
        return $s
    }

    function Get-CyclicRgb([array]$S0, [array]$S1, [array]$S2, [double]$T) {
        $u = $T - [Math]::Floor($T)
        if ($u -lt 0) { $u += 1.0 }
        $seg = $u * 3.0
        $idx = [int][Math]::Floor($seg) % 3
        $f = $seg - [Math]::Floor($seg)
        $stops = @($S0, $S1, $S2)
        $a = $stops[$idx]
        $b = $stops[($idx + 1) % 3]
        $r = [int][Math]::Round($a[0] + ($b[0] - $a[0]) * $f)
        $g = [int][Math]::Round($a[1] + ($b[1] - $a[1]) * $f)
        $bl = [int][Math]::Round($a[2] + ($b[2] - $a[2]) * $f)
        return @($r, $g, $bl)
    }

    function Get-CoronaRgb([hashtable]$Pal, [double]$T) {
        $c = Get-CyclicRgb $Pal.C0 $Pal.C1 $Pal.C2 $T
        return "$($c[0]);$($c[1]);$($c[2])"
    }

    function Get-TideRgb([hashtable]$Pal, [double]$T) {
        $c = Get-CyclicRgb $Pal.T0 $Pal.T1 $Pal.T2 $T
        $b = $Pal.BrdArr
        $r = [int][Math]::Round($c[0] + ($b[0] - $c[0]) * 0.4)
        $g = [int][Math]::Round($c[1] + ($b[1] - $c[1]) * 0.4)
        $bl = [int][Math]::Round($c[2] + ($b[2] - $c[2]) * 0.4)
        return "$r;$g;$bl"
    }

    function Get-PlainLen([string]$S) {
        return ([regex]::Replace($S, "$ESC\[[0-9;?]*[A-Za-z]", "")).Length
    }

    function Wrap-Text([string]$Text, [int]$MaxW) {
        if ($MaxW -lt 12) { $MaxW = 12 }
        $words = $Text -split '\s+'
        $lines = [System.Collections.Generic.List[string]]::new()
        $cur = ""
        foreach ($w in $words) {
            if (-not $w) { continue }
            if (-not $cur) {
                $cur = $w
            } elseif (($cur.Length + 1 + $w.Length) -le $MaxW) {
                $cur = "$cur $w"
            } else {
                $lines.Add($cur)
                $cur = $w
            }
        }
        if ($cur) { $lines.Add($cur) }
        return ,$lines.ToArray()
    }

    # Exact canonical breakpoint splits: {80: 46/31, 100: 54/43, 120: 68/49}.
    # Single breathing header: Row 1 is always clean bg under Windows Terminal tabs.
    function Get-Layout([int]$W, [int]$H) {
        $cls = "compact"; $lw = 46; $rw = 31
        if ($W -ge 120) {
            $cls = "wide"; $lw = 68; $rw = 49
            if ($W -gt 120) {
                $extra = $W - 120
                $addL = [int][Math]::Floor($extra * 58 / 100)
                $lw += $addL
                $rw += ($extra - $addL)
            }
        } elseif ($W -ge 100) {
            $cls = "standard"; $lw = 54; $rw = 43
        } elseif ($W -lt 80) {
            $usable = [Math]::Max(24, $W - 3)
            $lw = [int][Math]::Floor($usable * 58 / 100)
            $rw = $usable - $lw
        }
        $tallHeader = ($H -ge 28)
        $panelY = if ($tallHeader) { 6 } else { 4 } # 1-based ANSI row
        $panelH = [Math]::Max(8, $H - ($panelY - 1) - 3)
        return @{
            Size = $cls; W = $W; H = $H
            TallHeader = $tallHeader; PanelY = $panelY
            LW = $lw; RW = $rw; PanelH = $panelH
            SlotY = [Math]::Max(5, $H - 2)
            FooterY = $H
        }
    }

    function Format-Chip([hashtable]$Pal, [string]$Level) {
        $map = @{
            ok    = @{ G = $G_OK;   W = "DONE";   RGB = $Pal.OkRGB }
            info  = @{ G = "i";     W = "NOTE";   RGB = $Pal.InfoRGB }
            warn  = @{ G = "!";     W = "CHECK";  RGB = $Pal.WarnRGB }
            error = @{ G = $G_ERR;  W = "FAILED"; RGB = $Pal.ErrRGB }
        }
        $m = $map[$Level]
        if ($NoColor) { return "[$($m.G) $($m.W)]" }
        return "$ESC[1;38;2;$($Pal.BgRGB);48;2;$($m.RGB)m $($m.G) $($m.W) $ESC[0m"
    }

    function Scale-LogoLines2x([string[]]$Lines) {
        $out = [System.Collections.Generic.List[string]]::new($Lines.Count * 2)
        foreach ($l in $Lines) {
            $sb = [System.Text.StringBuilder]::new($l.Length * 2)
            foreach ($ch in $l.ToCharArray()) {
                [void]$sb.Append($ch)
                [void]$sb.Append($ch)
            }
            $d = $sb.ToString()
            $out.Add($d)
            $out.Add($d)
        }
        return ,$out.ToArray()
    }

    function Center-Vertical([string[]]$Lines, [int]$InnerH) {
        $topPad = [Math]::Max(0, [Math]::Floor(($InnerH - $Lines.Count) / 2))
        if ($topPad -le 0) { return ,$Lines }
        $out = [System.Collections.Generic.List[string]]::new($topPad + $Lines.Count)
        for ($i = 0; $i -lt $topPad; $i++) { $out.Add("") }
        foreach ($l in $Lines) { $out.Add($l) }
        return ,$out.ToArray()
    }

    function Get-ResponsiveTargetLogo([string]$TargetId, [int]$InnerW, [int]$InnerH) {
        $full = Get-TargetLogo $TargetId $false
        $maxW = 0
        foreach ($ll in $full) { if ($ll.Length -gt $maxW) { $maxW = $ll.Length } }
        # Fullscreen tier: 2x aspect-preserving scale when panel has generous room.
        if ($InnerW -ge ($maxW * 2 + 4) -and $InnerH -ge ($full.Count * 2 + 2)) {
            return ,(Scale-LogoLines2x $full)
        }
        # 1/2 screen (horizontal or vertical) tier: full fastfetch logo.
        if ($InnerW -ge ($maxW + 2) -and $InnerH -ge ($full.Count + 1)) {
            return ,$full
        }
        # 1/4 screen / compact tier: small fastfetch logo.
        return ,(Get-TargetLogo $TargetId $true)
    }

    function Get-UmbraWordmarkLines([int]$Tier) {
        $word = @(
            "$B_F$B_F$S_TR   $B_F$B_F$S_TR$B_F$B_F$B_F$S_TR   $B_F$B_F$B_F$S_TR$B_F$B_F$B_F$B_F$B_F$B_F$S_TR $B_F$B_F$B_F$B_F$B_F$B_F$S_TR  $B_F$B_F$B_F$B_F$B_F$S_TR "
            "$B_F$B_F$S_V   $B_F$B_F$S_V$B_F$B_F$B_F$B_F$S_TR $B_F$B_F$B_F$B_F$S_V$B_F$B_F$S_TL$S_H$S_H$B_F$B_F$S_TR$B_F$B_F$S_TL$S_H$S_H$B_F$B_F$S_TR$B_F$B_F$S_TL$S_H$S_H$B_F$B_F$S_TR"
            "$B_F$B_F$S_V   $B_F$B_F$S_V$B_F$B_F$S_TL$B_F$B_F$B_F$B_F$S_TL$B_F$B_F$S_V$B_F$B_F$B_F$B_F$B_F$B_F$S_TL$S_BR$B_F$B_F$B_F$B_F$B_F$B_F$S_TL$S_BR$B_F$B_F$B_F$B_F$B_F$B_F$B_F$S_V"
            "$B_F$B_F$S_V   $B_F$B_F$S_V$B_F$B_F$S_V$S_BL$B_F$B_F$S_TL$S_BR$B_F$B_F$S_V$B_F$B_F$S_TL$S_H$S_H$B_F$B_F$S_TR$B_F$B_F$S_TL$S_H$S_H$B_F$B_F$S_TR$B_F$B_F$S_TL$S_H$S_H$B_F$B_F$S_V"
            "$S_BL$B_F$B_F$B_F$B_F$B_F$B_F$S_TL$S_BR$B_F$B_F$S_V $S_BL$S_H$S_BR $B_F$B_F$S_V$B_F$B_F$B_F$B_F$B_F$B_F$S_TL$S_BR$B_F$B_F$S_V  $B_F$B_F$S_V$B_F$B_F$S_V  $B_F$B_F$S_V"
            " $S_BL$S_H$S_H$S_H$S_H$S_H$S_BR $S_BL$S_H$S_BR     $S_BL$S_H$S_BR$S_BL$S_H$S_H$S_H$S_H$S_H$S_BR $S_BL$S_H$S_BR  $S_BL$S_H$S_BR$S_BL$S_H$S_BR  $S_BL$S_H$S_BR"
        )
        if ($Tier -le 0) { return ,$word }
        $ecl = @(
            "             $B_D$B_D$($B_F * 10)$B_D$B_D             "
            "          $B_D$($B_F * 4)$($B_U * 10)$($B_F * 4)$B_D          "
            "        $B_D$($B_F * 3)$B_U    $($B_D * 6)    $B_U$($B_F * 3)$B_D        "
            "       $($B_F * 3)$B_U    $B_D$($B_F * 8)$B_D    $B_U$($B_F * 3)       "
            "      $($B_F * 3)     $($B_F * 12)     $($B_F * 3)      "
            "      $($B_F * 3)     $($B_F * 12)     $($B_F * 3)      "
            "       $($B_F * 3)$B_D    $B_U$($B_F * 8)$B_U    $B_D$($B_F * 3)       "
            "        $B_U$($B_F * 3)$B_D    $($B_U * 6)    $B_D$($B_F * 3)$B_U        "
            "          $B_U$($B_F * 4)$($B_D * 10)$($B_F * 4)$B_U          "
            "             $B_U$B_U$($B_F * 10)$B_U$B_U             "
        )
        if ($Tier -ge 2) {
            $bigEcl = Scale-LogoLines2x $ecl
            return ,@($bigEcl + @("") + $word)
        }
        return ,@($ecl + @("") + $word)
    }

    function Get-TargetLogo([string]$TargetId, [bool]$Compact) {
        if ($Compact) {
            switch ($TargetId) {
                "arch" {
                    return @('      /\', '     /  \', '    /\   \', '   /      \', '  /   ,,   \', ' /   |  |  -\', "/_-''    ''-_\")
                }
                "ubuntu" {
                    return @('         _', '     ---(_)', ' _/  ---  \', '(_) |   |', '  \  --- _/', '     ---(_)')
                }
                "fedora" {
                    return @("        ,'''''.", "       |   ,.  |", "       |  |  '_'", "  ,....|  |..", ".'  ,_;   ..'", "|  |   |  |", "|  ',_,'  |", " '.     ,'", "   '''''")
                }
                default {
                    return @('////////  ////////', '////////  ////////', '////////  ////////', '', '////////  ////////', '////////  ////////', '////////  ////////')
                }
            }
        }
        switch ($TargetId) {
            "powershell" {
                return @(
                    "/////////////////  /////////////////"
                    "/////////////////  /////////////////"
                    "/////////////////  /////////////////"
                    "/////////////////  /////////////////"
                    "/////////////////  /////////////////"
                    "/////////////////  /////////////////"
                    ""
                    "/////////////////  /////////////////"
                    "/////////////////  /////////////////"
                    "/////////////////  /////////////////"
                    "/////////////////  /////////////////"
                    "/////////////////  /////////////////"
                    "/////////////////  /////////////////"
                )
            }
            "arch" {
                return @(
                    '                  -`'
                    '                 .o+`'
                    '                `ooo/'
                    '               `+oooo:'
                    '              `+oooooo:'
                    '              -+oooooo+:'
                    '            `/:-:++oooo+:'
                    '           `/++++/+++++++:'
                    '          `/++++++++++++++:'
                    '         `/+++ooooooooooooo/`'
                    '        ./ooosssso++osssssso+`'
                    '       .oossssso-````/ossssss+`'
                    '      -osssssso.      :ssssssso.'
                    '     :osssssss/        osssso+++.'
                    '    /ossssssss/        +ssssooo/-'
                    '  `/ossssso+/:-        -:/+osssso+-'
                    ' `+sso+:-`                 `.-/+oso:'
                    '`++:.                           `-/+/'
                    '.`                                 `/'
                )
            }
            "ubuntu" {
                return @(
                    '                             ....'
                    "              .',:clooo:  .:looooo:."
                    "           .;looooooooc  .oooooooooo'"
                    "        .;looooool:,''.  :ooooooooooc"
                    "       ;looool;.         'oooooooooo,"
                    "      ;clool'             .cooooooc.  ,,"
                    '         ...                ......  .:oo,'
                    "  .;clol:,.                        .loooo'"
                    " :ooooooooo,                        'ooool"
                    "'ooooooooooo.                        loooo."
                    "'ooooooooool                         coooo."
                    ' ,loooooooc.                        .loooo.'
                    "   .,;;;'.                          ;ooooc"
                    '       ...                         ,ooool.'
                    "    .cooooc.              ..',,'.  .cooo."
                    '      ;ooooo:.           ;oooooooc.  :l.'
                    '       .coooooc,..      coooooooooo.'
                    "         .:ooooooolc:. .ooooooooooo'"
                    "           .':loooooo;  ,oooooooooc"
                    "               ..';::c'  .;loooo:'"
                )
            }
            default {
                return @(
                    "             .',;::::;,'.             "
                    "         .';:cccccccccccc:;,.         "
                    '      .;cccccccccccccccccccccc;.      '
                    '    .:cccccccccccccccccccccccccc:.    '
                    '  .;ccccccccccccc;.:dddl:.;ccccccc;.  '
                    ' .:ccccccccccccc;OWMKOOXMWd;ccccccc:. '
                    '.:ccccccccccccc;KMMc;cc;xMMc;ccccccc:.'
                    ',cccccccccccccc;MMM.;cc;;WW:;cccccccc,'
                    ':cccccccccccccc;MMM.;cccccccccccccccc:'
                    ':ccccccc;oxOOOo;MMM000k.;cccccccccccc:'
                    'cccccc;0MMKxdd:;MMMkddc.;cccccccccccc;'
                    "ccccc;XMO';cccc;MMM.;cccccccccccccccc'"
                    'ccccc;MMo;ccccc;MMW.;ccccccccccccccc; '
                    'ccccc;0MNc.ccc.xMMd;ccccccccccccccc;  '
                    'cccccc;dNMWXXXWM0:;cccccccccccccc:,   '
                    'cccccccc;.:odl:.;cccccccccccccc:,.    '
                    "ccccccccccccccccccccccccccccc:'.      "
                    ':ccccccccccccccccccccccc:;,..         '
                    " ':cccccccccccccccc::;,.              "
                )
            }
        }
    }

    # Cuts a line to $MaxW columns, its colors kept: "..." marks a cut when there is room for it.
    function Limit-Line([string]$S, [int]$MaxW) {
        if ((Get-PlainLen $S) -le $MaxW) { return $S }
        $tail = if ($MaxW -ge 12) { "..." } else { "" }
        $left = [Math]::Max(0, $MaxW - $tail.Length)
        $sb = [System.Text.StringBuilder]::new()
        foreach ($m in [regex]::Matches($S, "$ESC\[[0-9;?]*[A-Za-z]|[^$ESC]+")) {
            if ($m.Value[0] -eq $ESC) { [void]$sb.Append($m.Value); continue }
            $n = [Math]::Min($left, $m.Length)
            [void]$sb.Append($m.Value.Substring(0, $n))
            $left -= $n
            if ($left -le 0) { break }
        }
        return $sb.ToString() + $tail
    }

    # Wraps a line at spaces to $MaxW columns. The next rows keep its colors and hang under its
    # text: past the indent, a marker, a radio button and a "label   " column.
    function Split-Line([string]$S, [int]$MaxW) {
        if ((Get-PlainLen $S) -le $MaxW) { return ,@($S) }
        $plain = [regex]::Replace($S, "$ESC\[[0-9;?]*[A-Za-z]", "")
        $hang = [regex]::Match($plain, '^\s*(?:[^\sA-Za-z0-9(]\s+)?(?:\(.\)\s+)?(?:[A-Za-z]+(?: [a-z]+)?\s{2,})?').Length
        if ($hang -gt ($MaxW / 2)) { $hang = [Math]::Min(2, $plain.Length - $plain.TrimStart().Length) }
        $rows = [System.Collections.Generic.List[string]]::new()
        $cur = [System.Text.StringBuilder]::new()
        $curW = 0; $sgr = ""; $fresh = $true
        foreach ($m in [regex]::Matches($S, "$ESC\[[0-9;?]*[A-Za-z]|\s+|[^\s$ESC]+")) {
            $v = $m.Value
            if ($v[0] -eq $ESC) {
                if ($v -eq "$ESC[0m") { $sgr = $v } else { $sgr += $v }
                [void]$cur.Append($v)
                continue
            }
            if (-not $v.Trim() -and -not $fresh -and $curW -le $hang -and $rows.Count -gt 0) { continue }
            while ($v) {
                if (($curW + $v.Length) -le $MaxW) {
                    [void]$cur.Append($v); $curW += $v.Length; $fresh = $false; $v = ""
                    continue
                }
                if ($v.Trim() -and $curW -le $hang) { # a word wider than the row
                    $n = [Math]::Max(1, $MaxW - $curW)
                    [void]$cur.Append($v.Substring(0, $n)); $v = $v.Substring($n)
                } elseif (-not $v.Trim()) { $v = "" }
                $rows.Add($cur.ToString())
                $cur = [System.Text.StringBuilder]::new((" " * $hang) + $sgr)
                $curW = $hang
            }
        }
        if ($curW -gt $hang) { $rows.Add($cur.ToString()) }
        return ,$rows.ToArray()
    }

    # Fits a panel's lines into $InnerW x $InnerH: long ones wrap; when they are too many the blank
    # ones go, then the rows far from the chosen one (its arrow marks it, or the pressed button).
    function Fit-PanelLines([string[]]$Lines, [int]$InnerW, [int]$InnerH) {
        $rows = [System.Collections.Generic.List[string]]::new()
        foreach ($l in $Lines) {
            foreach ($part in (([string]$l) -replace "`r", "" -replace "`t", "    ") -split "`n") {
                foreach ($r in (Split-Line $part $InnerW)) { $rows.Add($r) }
            }
        }
        while ($rows.Count -gt $InnerH) { # from the end: the top keeps its air longest
            $b = $rows.Count - 1
            while ($b -ge 0 -and [regex]::Replace($rows[$b], "$ESC\[[0-9;?]*[A-Za-z]", "").Trim()) { $b-- }
            if ($b -lt 0) { break }
            $rows.RemoveAt($b)
        }
        if ($rows.Count -le $InnerH) { return ,$rows.ToArray() }
        $at = 0
        for ($i = 0; $i -lt $rows.Count; $i++) { if ($rows[$i].Contains("$G_ARR ")) { $at = $i } }
        $lo = [Math]::Max(0, [Math]::Min($rows.Count - $InnerH, $at + 3 - $InnerH))
        return ,$rows.GetRange($lo, $InnerH).ToArray()
    }

    # Renders a canonical panel: kind = "main" (heavy Corona), "side" (light counter-flowing Tide), "error" (heavy red).
    function Build-Panel([hashtable]$Pal, [string]$Title, [string[]]$Lines, [int]$W, [int]$H, [string]$Kind, [int]$Frame) {
        if ($W -lt 12) { $W = 12 }
        if ($H -lt 4) { $H = 4 }
        $innerW = $W - 2
        $innerH = $H - 2
        $bg = if ($NoColor) { "" } else { "$ESC[48;2;$($Pal.BgRGB)m" }
        $surf = if ($NoColor) { "" } else { "$ESC[48;2;$($Pal.SurfRGB)m" }
        $fgTitle = if ($NoColor) { "" } elseif ($Kind -eq "side") { "$ESC[38;2;$($Pal.MutedRGB)m" } else { "$ESC[1;38;2;$($Pal.FgRGB)m" }
        $rst = if ($NoColor) { "" } else { "$ESC[0m" }
        $heavy = ($Kind -ne "side")

        $tl = if ($heavy) { $H_TL } else { $L_TL }
        $tr = if ($heavy) { $H_TR } else { $L_TR }
        $bl = if ($heavy) { $H_BL } else { $L_BL }
        $br = if ($heavy) { $H_BR } else { $L_BR }
        $hz = if ($heavy) { $H_HZ } else { $L_HZ }
        $vt = if ($heavy) { $H_VT } else { $L_VT }

        $off = 0.0
        if (-not $NoMotion) {
            if ($Kind -eq "side") { $off = -$Frame * 0.007 } else { $off = $Frame * 0.012 }
        }
        $per = [double][Math]::Max(1, 2 * ($W + $H - 2))

        function Get-BorderColor([double]$Idx) {
            if ($NoColor) { return "" }
            if ($Kind -eq "error") { return "$ESC[38;2;$($Pal.ErrRGB)m" }
            $f = ($Idx / $per) + $off
            $rgb = if ($Kind -eq "side") { Get-TideRgb $Pal $f } else { Get-CoronaRgb $Pal $f }
            return "$ESC[38;2;${rgb}m"
        }

        $rows = [System.Collections.Generic.List[string]]::new($H)
        $titleTxt = if ($Title) { " $Title " } else { "" }
        if ($titleTxt.Length -gt ($innerW - 2)) { $titleTxt = $titleTxt.Substring(0, [Math]::Max(0, $innerW - 2)) }

        # Top border
        $top = [System.Text.StringBuilder]::new()
        [void]$top.Append("$bg$(Get-BorderColor 0)$tl")
        $x = 1
        if ($titleTxt -and $innerW -ge 4) {
            [void]$top.Append("$(Get-BorderColor 1)$hz$bg$fgTitle$titleTxt")
            $x += 1 + $titleTxt.Length
        }
        $rem = $innerW - $x + 1
        if ($rem -gt 0) {
            $seg = [Math]::Max(1, [Math]::Floor($rem / 8))
            for ($i = 0; $i -lt $rem; $i++) {
                if ($i % $seg -eq 0) { [void]$top.Append("$bg$(Get-BorderColor ($x + $i))") }
                [void]$top.Append($hz)
            }
        }
        [void]$top.Append("$bg$(Get-BorderColor ($W - 1))$tr$rst")
        $rows.Add($top.ToString())

        # Body rows
        $body = Fit-PanelLines $Lines $innerW $innerH
        for ($r = 0; $r -lt $innerH; $r++) {
            $content = if ($r -lt $body.Count) { $body[$r] } else { "" }
            # A reset inside the text must not drop the panel's background for the rest of the row.
            if (-not $NoColor) { $content = $content.Replace("$ESC[0m", "$ESC[0m$surf") }
            $vis = Get-PlainLen $content
            $pad = if ($vis -lt $innerW) { "$surf" + (" " * ($innerW - $vis)) } else { "" }
            $rIdx = $W + $r
            $lIdx = (2 * ($W + $H - 2)) - 1 - $r
            $rows.Add("$bg$(Get-BorderColor $lIdx)$vt$surf$content$pad$bg$(Get-BorderColor $rIdx)$vt$rst")
        }

        # Bottom border
        $bot = [System.Text.StringBuilder]::new()
        $botStart = $W + $innerH
        [void]$bot.Append("$bg$(Get-BorderColor ($botStart + $W - 1))$bl")
        $seg = [Math]::Max(1, [Math]::Floor($innerW / 8))
        for ($i = 0; $i -lt $innerW; $i++) {
            if ($i % $seg -eq 0) { [void]$bot.Append("$bg$(Get-BorderColor ($botStart + ($W - 2 - $i)))") }
            [void]$bot.Append($hz)
        }
        [void]$bot.Append("$bg$(Get-BorderColor $botStart)$br$rst")
        $rows.Add($bot.ToString())
        return ,$rows.ToArray()
    }

    function Build-ChromeFrame(
        [hashtable]$Pal, [hashtable]$Lay, [string]$Context, [string]$StepLabel, [int]$StepIdx, [int]$StepTotal,
        [string]$LeftTitle, [string[]]$LeftLines, [string]$LeftKind,
        [string]$RightTitle, [string[]]$RightLines,
        [hashtable]$Banner, [array]$FooterKeys, [string]$FooterRight, [int]$Frame,
        [string[]]$RailSteps = $null, [bool]$ShowLinuxGroup = $true
    ) {
        $W = $Lay.W; $H = $Lay.H
        $bg = if ($NoColor) { "" } else { "$ESC[48;2;$($Pal.BgRGB)m" }
        $surf = if ($NoColor) { "" } else { "$ESC[48;2;$($Pal.SurfRGB)m" }
        $fg = if ($NoColor) { "" } else { "$ESC[38;2;$($Pal.FgRGB)m" }
        $fgB = if ($NoColor) { "" } else { "$ESC[1;38;2;$($Pal.FgRGB)m" }
        $mut = if ($NoColor) { "" } else { "$ESC[38;2;$($Pal.MutedRGB)m" }
        $acc = if ($NoColor) { "" } else { "$ESC[1;38;2;$($Pal.AccRGB)m" }
        $acc2 = if ($NoColor) { "" } else { "$ESC[1;38;2;$($Pal.Acc2RGB)m" }
        $inf = if ($NoColor) { "" } else { "$ESC[38;2;$($Pal.InfoRGB)m" }
        $rst = if ($NoColor) { "" } else { "$ESC[0m" }

        $sb = [System.Text.StringBuilder]::new()
        if (-not $NoColor) { [void]$sb.Append("$ESC]11;$($Pal.Bg)$BEL") }

        # Row 1: Clean bg top breathing room (separates header cleanly from Windows Terminal tabs)
        [void]$sb.Append("$ESC[1;1H$bg" + (" " * $W) + "$rst")

        # Single unified header content line: Wordmark (left) + Rail (centered) + Context/Step/Version (right)
        $hL = "  $acc2$G_WM1$G_WM2$rst$surf $fgB" + "UMBRA$acc2//$fgB" + "SETUP$rst$surf"
        $steps = if ($RailSteps) { $RailSteps } else { @("WSL", "Distro", "Theme", "Terminal", "Review") }
        $linux = if ($ShowLinuxGroup) { "  $mut" + "LINUX $G_NEXT$rst$surf" } else { "" }
        $full = "$fgB" + "WINDOWS$rst$surf"
        for ($i = 0; $i -lt $steps.Count; $i++) {
            if ($i -lt $StepIdx) { $full += " $acc$G_DONE$rst$surf" }
            elseif ($i -eq $StepIdx) { $full += " $acc$G_CUR$rst$surf $fgB$($steps[$i])$rst$surf" }
            else { $full += " $mut$G_NEXT$rst$surf" }
        }
        $short = "$fgB" + "WINDOWS$rst$surf"
        if ($StepIdx -lt $steps.Count) { $short += " $acc$G_CUR$rst$surf $fgB$($steps[$StepIdx])$rst$surf" }
        $right = {
            param([string[]]$Parts)
            "$mut" + (@($Parts | Where-Object { $_ }) -join " $G_DOT ") + "  $rst$surf"
        }
        $wide = if ($W -ge 100) { & $right @($Context, $StepLabel, $VersionTag) } elseif ($W -ge 92) { & $right @($StepLabel, $VersionTag) } else { & $right @($StepLabel) }

        # The first pair that leaves two columns on each side of the rail; the wordmark and the step
        # count always stay.
        $lw = Get-PlainLen $hL
        $hdrLine = ""
        foreach ($rMid in @("$full$linux", $full, $short)) {
            foreach ($hR in @($wide, (& $right @($StepLabel)))) {
                $mw = Get-PlainLen $rMid; $rw = Get-PlainLen $hR
                if ($hdrLine -or ($lw + $mw + $rw + 4) -gt $W) { continue }
                $avail = $W - $lw - $rw
                $padL = [int][Math]::Max(2, [Math]::Floor(($avail - $mw) / 2))
                $hdrLine = "$surf$hL" + (" " * $padL) + "$rMid" + (" " * ($avail - $mw - $padL)) + "$hR$rst"
            }
        }
        if (-not $hdrLine) {
            $hR = Limit-Line (& $right @($StepLabel)) ([Math]::Max(0, $W - $lw - 1))
            $hdrLine = "$surf$hL" + (" " * [Math]::Max(0, $W - $lw - (Get-PlainLen $hR))) + "$hR$rst"
        }

        if ($Lay.TallHeader) {
            [void]$sb.Append("$ESC[2;1H$surf" + (" " * $W) + "$rst")
            [void]$sb.Append("$ESC[3;1H$hdrLine")
            [void]$sb.Append("$ESC[4;1H$surf" + (" " * $W) + "$rst")
            [void]$sb.Append("$ESC[5;1H$bg" + (" " * $W) + "$rst")
        } else {
            [void]$sb.Append("$ESC[2;1H$hdrLine")
            [void]$sb.Append("$ESC[3;1H$bg" + (" " * $W) + "$rst")
        }

        # Panels start at $Lay.PanelY (6 for tall header, 4 for compact)
        $lRows = Build-Panel $Pal $LeftTitle $LeftLines $Lay.LW $Lay.PanelH $LeftKind $Frame
        $rRows = Build-Panel $Pal $RightTitle $RightLines $Lay.RW $Lay.PanelH "side" $Frame
        $trailPad = " " * [Math]::Max(0, $W - (2 + $Lay.LW + $Lay.RW))
        for ($r = 0; $r -lt $Lay.PanelH; $r++) {
            [void]$sb.Append("$ESC[$($r + $Lay.PanelY);1H$bg $($lRows[$r])$bg $($rRows[$r])$bg$trailPad$rst")
        }

        # Rows H-2..H-1: 2-line status banner slot
        $slot1 = ""
        $slot2 = ""
        if ($Banner) {
            $chip = Format-Chip $Pal $Banner["Level"]
            $chipW = Get-PlainLen $chip
            $room = [Math]::Max(1, $W - 3 - $chipW - 2)
            $line1 = [string[]](Split-Line ([string]$Banner['Line1']) $room)
            $slot1 = "  $chip$bg $fg$($line1[0])"
            $line2 = if ($Banner.ContainsKey("Line2")) { $Banner["Line2"] } else { "" }
            $line2Info = if ($Banner.ContainsKey("Line2Info")) { $Banner["Line2Info"] } else { "" }
            if ($line2 -or $line2Info) {
                $slot2 = (" " * (3 + $chipW)) + (Limit-Line "$mut$line2$inf$line2Info" $room)
            } elseif ($line1.Count -gt 1) {
                $slot2 = (" " * (3 + $chipW)) + $fg + (Limit-Line ($line1[1..($line1.Count - 1)] -join " ") $room)
            }
        }
        $s1Pad = " " * [Math]::Max(0, $W - (Get-PlainLen $slot1))
        $s2Pad = " " * [Math]::Max(0, $W - (Get-PlainLen $slot2))
        [void]$sb.Append("$ESC[$($H - 2);1H$bg$slot1$s1Pad$rst")
        [void]$sb.Append("$ESC[$($H - 1);1H$bg$slot2$s2Pad$rst")

        # Row H: Footer on surface
        # A row too long would wrap and scroll the whole frame: the keys before the last (the way
        # out) go first, then the text on the right.
        $keys = [System.Collections.Generic.List[object]]::new()
        foreach ($fk in $FooterKeys) { $keys.Add($fk) }
        $ftR = if ($FooterRight) { "$mut$FooterRight $rst$surf" } else { "" }
        while ($true) {
            $ftL = " " + ((@(foreach ($fk in $keys) { "$acc$($fk[0])$rst$surf $mut$($fk[1])$rst$surf" })) -join "  ")
            $over = (Get-PlainLen $ftL) + 1 + (Get-PlainLen $ftR) - $W
            if ($over -le 0) { break }
            if ($keys.Count -gt 3) { $keys.RemoveAt($keys.Count - 2) }
            elseif ($ftR) { $ftR = "" }
            else { $ftL = Limit-Line $ftL ($W - 1); break }
        }
        $fGap = [Math]::Max(0, $W - (Get-PlainLen $ftL) - (Get-PlainLen $ftR))
        [void]$sb.Append("$ESC[$H;1H$surf$ftL" + (" " * $fGap) + "$ftR$rst")
        return $sb.ToString()
    }

    function Render-HeroScreen([hashtable]$Pal, [string]$ThemeKey, [int]$W, [int]$H, [int]$Frame) {
        $bg = if ($NoColor) { "" } else { "$ESC[48;2;$($Pal.BgRGB)m" }
        $surf = if ($NoColor) { "" } else { "$ESC[48;2;$($Pal.SurfRGB)m" }
        $sel = if ($NoColor) { "" } else { "$ESC[48;2;$($Pal.SelRGB)m" }
        $fgB = if ($NoColor) { "" } else { "$ESC[1;38;2;$($Pal.FgRGB)m" }
        $mut = if ($NoColor) { "" } else { "$ESC[38;2;$($Pal.MutedRGB)m" }
        $acc = if ($NoColor) { "" } else { "$ESC[1;38;2;$($Pal.AccRGB)m" }
        $acc2 = if ($NoColor) { "" } else { "$ESC[1;38;2;$($Pal.Acc2RGB)m" }
        $inf = if ($NoColor) { "" } else { "$ESC[38;2;$($Pal.InfoRGB)m" }
        $wrn = if ($NoColor) { "" } else { "$ESC[38;2;$($Pal.WarnRGB)m" }
        $ok = if ($NoColor) { "" } else { "$ESC[1;38;2;$($Pal.OkRGB)m" }
        $rst = if ($NoColor) { "" } else { "$ESC[0m" }

        $innerW = [Math]::Max(20, $W - 2)
        $innerH = [Math]::Max(10, $H - 3)
        $logoTier = 0
        if ($H -ge 42 -and $W -ge 96) { $logoTier = 2 }
        elseif ($H -ge 30 -and $W -ge 54) { $logoTier = 1 }
        $logo = Get-UmbraWordmarkLines $logoTier
        $phase = if ($NoMotion) { 0.0 } else { ($Frame % 60) / 60.0 }

        $centerLines = [System.Collections.Generic.List[string]]::new()
        for ($i = 0; $i -lt $logo.Count; $i++) {
            if ($NoColor) {
                $centerLines.Add($logo[$i])
            } else {
                $rgb = Get-CoronaRgb $Pal ($phase + ($i / [double][Math]::Max(1, $logo.Count)) * 0.65)
                $centerLines.Add("$ESC[1;38;2;${rgb}m$($logo[$i])$rst$surf")
            }
        }
        $centerLines.Add("")
        $centerLines.Add("$fgB Dark by default. Sharp by design.$rst$surf")
        $centerLines.Add("")
        foreach ($dl in (Wrap-Text "Cross-OS developer environment engine for Windows PowerShell 7 and WSL2." ([Math]::Min(74, $innerW - 6)))) {
            $centerLines.Add("$mut$dl$rst$surf")
        }
        foreach ($dl in (Wrap-Text "Zero unsigned binaries  $G_DOT  Fast <160 ms shell  $G_DOT  One palette everywhere." ([Math]::Min(74, $innerW - 6)))) {
            $centerLines.Add("$inf$dl$rst$surf")
        }
        $centerLines.Add("")
        $centerLines.Add("$acc$G_BLK$G_BLK $acc2$G_BLK$G_BLK $inf$G_BLK$G_BLK $wrn$G_BLK$G_BLK $ok$G_BLK$G_BLK$rst$surf  $mut[$ThemeKey]$rst$surf")
        $centerLines.Add("")
        $centerLines.Add("$sel$acc2  [ Enter ] Start Setup  $rst$surf")

        $panelLines = [System.Collections.Generic.List[string]]::new()
        $topPad = [Math]::Max(0, [Math]::Floor(($innerH - $centerLines.Count) / 2))
        for ($i = 0; $i -lt $topPad; $i++) { $panelLines.Add("") }
        foreach ($cl in $centerLines) {
            $lp = [Math]::Max(0, [Math]::Floor(($innerW - (Get-PlainLen $cl)) / 2))
            $panelLines.Add((" " * $lp) + $cl)
        }
        $panelRows = Build-Panel $Pal "UMBRA // SETUP" $panelLines.ToArray() $W ($H - 1) "main" $Frame

        $sb = [System.Text.StringBuilder]::new()
        if (-not $NoColor) { [void]$sb.Append("$ESC]11;$($Pal.Bg)$BEL") }
        for ($r = 0; $r -lt $panelRows.Count; $r++) {
            [void]$sb.Append("$ESC[$($r + 1);1H$($panelRows[$r])")
        }
        $footer = " enter start   t theme ($ThemeKey)   q quit"
        $fPad = " " * [Math]::Max(0, $W - $footer.Length)
        [void]$sb.Append("$ESC[$H;1H$surf$mut$footer$fPad$rst")
        return $sb.ToString()
    }

    function Add-RadioItem([System.Collections.Generic.List[string]]$List, [bool]$Selected, [string]$Title, [string]$Desc, [string]$Badge, [hashtable]$Ansi) {
        $lead = if ($Selected) { "$($Ansi.Acc)$G_ARR " } else { "  " }
        $rad = if ($Selected) { "$($Ansi.Acc)($G_RAD)" } else { "$($Ansi.Mut)( )" }
        $lbl = if ($Selected) { "$($Ansi.FgB)$Title" } else { "$($Ansi.Fg)$Title" }
        $List.Add("  $lead$rad $lbl$Badge$($Ansi.Rst)$($Ansi.Surf)")
        if ($Desc) { $List.Add("        $($Ansi.Mut)$Desc$($Ansi.Rst)$($Ansi.Surf)") }
        $List.Add("")
    }

    function Build-TargetPreviewSide([hashtable]$Pal, [hashtable]$Target, [string]$MainCap, [string]$SubCap, [bool]$SubIsOk, [int]$InnerW, [int]$InnerH, [hashtable]$Ansi) {
        $rLines = [System.Collections.Generic.List[string]]::new()
        $logo = Get-ResponsiveTargetLogo $Target.Id $InnerW ($InnerH - 4)
        $logoRgb = switch ($Target.Id) { "ubuntu" { "233;84;32" } "fedora" { "81;162;218" } "arch" { "23;147;209" } default { $Pal.InfoRGB } }
        $logoCol = if ($NoColor) { "" } else { "$ESC[1;38;2;${logoRgb}m" }
        $maxLW = 0; foreach ($ll in $logo) { if ($ll.Length -gt $maxLW) { $maxLW = $ll.Length } }
        $bPad = " " * [Math]::Max(1, [Math]::Floor(($InnerW - $maxLW) / 2))
        foreach ($ll in $logo) { $rLines.Add("$bPad$logoCol$ll$($Ansi.Rst)$($Ansi.Surf)") }
        $rLines.Add("")
        $cPad = " " * [Math]::Max(1, [Math]::Floor(($InnerW - $MainCap.Length) / 2))
        $rLines.Add("$cPad$($Ansi.FgB)$MainCap$($Ansi.Rst)$($Ansi.Surf)")
        if ($SubCap) {
            $sCol = if ($SubIsOk) { $Ansi.Ok } else { $Ansi.Mut }
            $sPad = " " * [Math]::Max(1, [Math]::Floor(($InnerW - $SubCap.Length) / 2))
            $rLines.Add("$sPad$sCol$SubCap$($Ansi.Rst)$($Ansi.Surf)")
        }
        return ,(Center-Vertical $rLines.ToArray() $InnerH)
    }

    function Build-PromptPreviewSide([hashtable]$Pal, [string]$StyleId, [string]$ThemeKey, [int]$InnerH, [hashtable]$Ansi) {
        $chOk = if ($StyleId -eq "eclipse") { [string][char]0x279C } else { [string][char]0x276F }
        $chErr = if ($StyleId -eq "zen") { [string][char]0x276F } else { [string][char]0x2717 }
        # Half circles stand in for the Nerd Font pill caps: this runs before the font is installed, and
        # those have no agreed width.
        $plL = [string][char]0x25D6; $plR = [string][char]0x25D7; $aUp = [string][char]0x21E1
        $pill = if ($NoColor) { "" } else { "$ESC[1;38;2;$($Pal.FgRGB);48;2;$($Pal.BrdRGB)m" }
        $pillE = if ($NoColor) { "" } else { "$ESC[38;2;$($Pal.BrdRGB);48;2;$($Pal.SurfRGB)m" }
        $uv = $Ansi.Acc; $pl = if ($NoColor) { "" } else { "$ESC[1;38;2;$($Pal.Acc2RGB)m" }
        $in = $Ansi.Inf; $wr = $Ansi.Wrn; $er = $Ansi.Err; $fgB = $Ansi.FgB; $mu = $Ansi.Mut
        $rs = "$($Ansi.Rst)$($Ansi.Surf)"

        $mkMock = {
            param([bool]$Dirty, [bool]$Failed, [string]$Cmd)
            $sym = if ($Failed) { "$er$chErr" } else { "$pl$chOk" }
            switch ($StyleId) {
                "zen" {
                    $l1 = "  $fgB~/dev/umbra$mu main" + $(if ($Dirty) { "$in *$aUp$wr 2s" } else { "" }) + $rs
                    $l2 = "  " + $(if ($Failed) { "$er$chErr" } else { "$uv$chOk" }) + "$rs $mu$Cmd$rs"
                    return @($l1, $l2)
                }
                "capsule" {
                    $l1 = "  $pillE$plL$pill ~/dev/umbra $pillE$plR$rs $uv main" + $(if ($Dirty) { "$wr !1 +2$in go1.27$mu 2.4s" } else { "" }) + $rs
                    return @($l1, "  $sym$rs $mu$Cmd$rs")
                }
                "orbit" {
                    $l1 = "  $wr[personal] $fgB~/dev/umbra$uv $G_DOT main" + $(if ($Dirty) { "$wr !1$in $G_DOT go1.27$mu 2.4s" } else { "" }) + " $sym$rs $mu$Cmd$rs"
                    return @($l1)
                }
                default {
                    $l1 = "  $uv$H_TL$H_HZ $fgB~/dev/umbra$uv main" + $(if ($Dirty) { "$wr !1 +2$in go1.27$mu  2.4s" } else { "" }) + $rs
                    return @($l1, "  $uv$H_BL$H_HZ $sym$rs $mu$Cmd$rs")
                }
            }
        }

        $lines = [System.Collections.Generic.List[string]]::new()
        $lines.Add("  $fgB" + "PROMPT // $($StyleId.ToUpperInvariant())$rs")
        $lines.Add("  $mu" + "Theme: $ThemeKey  $G_DOT  press t to switch$rs")
        $lines.Add("")
        $lines.Add("  $mu" + "Clean repo$rs")
        foreach ($l in (& $mkMock $false $false "git status")) { $lines.Add($l) }
        $lines.Add("")
        $lines.Add("  $mu" + "Dirty repo $G_DOT runtimes $G_DOT duration$rs")
        foreach ($l in (& $mkMock $true $false "go test ./...")) { $lines.Add($l) }
        $lines.Add("")
        $lines.Add("  $mu" + "Non-zero exit$rs")
        foreach ($l in (& $mkMock $false $true "umbra doctor")) { $lines.Add($l) }
        if ($StyleId -eq "capsule") {
            $lines.Add("")
            $lines.Add("  $mu" + "Uses Nerd Font glyphs (installed by Umbra).$rs")
        }
        return ,(Center-Vertical $lines.ToArray() $InnerH)
    }

    function Show-UmbraWizard([string[]]$InstalledDistros, [hashtable]$WslCaps, [hashtable]$PsStatus, [string]$InitialTheme, [string]$InitialPrompt = "eclipse") {
        $targets = @(
            @{ Id = "ubuntu";     Label = "Ubuntu LTS";   Line = "the most common" }
            @{ Id = "fedora";     Label = "Fedora";       Line = "recent, close to upstream" }
            @{ Id = "arch";       Label = "Arch";         Line = "rolling, minimal" }
            @{ Id = "powershell"; Label = "PowerShell 7"; Line = "native Windows, <200 ms" }
        )
        $themes = @("umbra", "void", "lux")
        $themeIdx = [Math]::Max(0, [array]::IndexOf($themes, $InitialTheme))
        $prompts = @(
            @{ Id = "eclipse"; Label = "eclipse";             Desc = "2-line heavy cockpit frame, runtimes and right duration" }
            @{ Id = "zen";     Label = "zen";                 Desc = "minimal, like Pure: path, git and duration, then the symbol" }
            @{ Id = "capsule"; Label = "capsule (Nerd Font)"; Desc = "rounded powerline pills on penumbra and dusk" }
            @{ Id = "orbit";   Label = "orbit";               Desc = "compact single-line prompt with [mode] badge" }
        )
        $promptIds = @("eclipse", "zen", "capsule", "orbit")
        $promptIdx = [Math]::Max(0, [array]::IndexOf($promptIds, $InitialPrompt))
        $screen = "hero" # hero -> distro -> target/name/pstools -> prompt -> review
        $cur = 2
        $targetInto = $true
        $customName = ""
        $nameErr = ""
        $reviewBtn = 0 # 0=Install, 1=Dry run, 2=Back
        $wslVer = if ($WslCaps.Version) { "WSL $($WslCaps.Version)" } else { "WSL 2" }

        # PowerShell 7 Tools Tree state
        $psCatalog = Get-PowerShellToolCatalog
        $psTicks = @{}
        foreach ($it in $psCatalog) { $psTicks[$it.Id] = [bool]$it.Default }
        $psOpen = @{ "prompt-shell" = $true; "dev" = $true; "utilities" = $true }
        $psCur = 0
        $psFilter = ""
        $psFiltering = $false

        $enterAlt = "$ESC[?1049h$ESC[?25l$ESC[2J"
        $leaveAlt = "$ESC]111$BEL$ESC[0m$ESC[?25h$ESC[?1049l"
        [Console]::Write($enterAlt)
        try {
            $lastW = -1; $lastH = -1; $frame = 0; $dirty = $true
            $lastAnim = [System.Diagnostics.Stopwatch]::StartNew()
            $transFrames = 0

            while ($true) {
                $W = [Math]::Max(60, [Console]::WindowWidth)
                $H = [Math]::Max(20, [Console]::WindowHeight)
                if ($W -ne $lastW -or $H -ne $lastH) {
                    $lastW = $W; $lastH = $H
                    [Console]::Write("$ESC[2J$ESC[H")
                    $dirty = $true
                }

                if ($dirty) {
                    $tk = $themes[$themeIdx]
                    $pal = $Palettes[$tk]
                    $lay = Get-Layout $W $H
                    $compact = ($lay.Size -eq "compact")
                    $surf = if ($NoColor) { "" } else { "$ESC[48;2;$($pal.SurfRGB)m" }
                    $fg = if ($NoColor) { "" } else { "$ESC[38;2;$($pal.FgRGB)m" }
                    $fgB = if ($NoColor) { "" } else { "$ESC[1;38;2;$($pal.FgRGB)m" }
                    $mut = if ($NoColor) { "" } else { "$ESC[38;2;$($pal.MutedRGB)m" }
                    $acc = if ($NoColor) { "" } else { "$ESC[1;38;2;$($pal.AccRGB)m" }
                    $ok = if ($NoColor) { "" } else { "$ESC[1;38;2;$($pal.OkRGB)m" }
                    $wrn = if ($NoColor) { "" } else { "$ESC[1;38;2;$($pal.WarnRGB)m" }
                    $errC = if ($NoColor) { "" } else { "$ESC[1;38;2;$($pal.ErrRGB)m" }
                    $inf = if ($NoColor) { "" } else { "$ESC[38;2;$($pal.InfoRGB)m" }
                    $rst = if ($NoColor) { "" } else { "$ESC[0m" }
                    $ansi = @{ Surf = $surf; Fg = $fg; FgB = $fgB; Mut = $mut; Acc = $acc; Ok = $ok; Wrn = $wrn; Err = $errC; Inf = $inf; Rst = $rst }

                    $selT = $targets[$cur]
                    $selP = $prompts[$promptIdx]
                    $exList = @(if ($selT.Id -eq "powershell") {
                        if ($PsStatus.Installed) { $PsStatus.Label }
                    } else {
                        Find-ExistingDistros $selT.Id $InstalledDistros
                    })
                    $firstEx = if ($exList.Count -gt 0) { [string]$exList[0] } else { "" }

                    if ($screen -eq "hero") {
                        [Console]::Write((Render-HeroScreen $pal $tk $W $H $frame))
                    } elseif ($screen -eq "distro") {
                        $lLines = [System.Collections.Generic.List[string]]::new()
                        $lLines.Add("")
                        $lLines.Add("  $fgB" + "Where should Umbra set up?$rst$surf")
                        $lLines.Add("  $mut" + "A WSL Linux distro, or PowerShell 7.$rst$surf")
                        $lLines.Add("")
                        $instCnt = 0
                        for ($i = 0; $i -lt $targets.Count; $i++) {
                            $t = $targets[$i]
                            $ex = @(if ($t.Id -eq "powershell") {
                                if ($PsStatus.Installed) { $PsStatus.Label }
                            } else {
                                Find-ExistingDistros $t.Id $InstalledDistros
                            })
                            if ($ex.Count -gt 0) { $instCnt++ }
                            $badge = ""
                            if ($ex.Count -gt 0) {
                                $bTxt = if ($compact) { "$G_OK installed" } else { "$G_OK installed $G_DOT $([string]$ex[0])" }
                                $badge = "  $ok$bTxt"
                            }
                            Add-RadioItem $lLines ($i -eq $cur) $t.Label $t.Line $badge $ansi
                        }
                        $lLines.Add("  $mut$($targets.Count) targets $G_DOT $instCnt installed$rst$surf")

                        $subCap = if ($firstEx) { "$G_OK installed $G_DOT $firstEx" } else { "" }
                        $rCentered = Build-TargetPreviewSide $pal $selT "$($selT.Label) $G_DOT $($selT.Line)" $subCap ([bool]$firstEx) ($lay.RW - 2) ($lay.PanelH - 2) $ansi

                        $bn = $null
                        if ($selT.Id -eq "powershell" -and $firstEx) {
                            $bn = @{ Level = "info"; Line1 = "PowerShell 7 already has Umbra installed ($firstEx). Next: pick tools to install or update." }
                        } elseif ($firstEx) {
                            $bn = @{ Level = "info"; Line1 = "$($selT.Label) is installed as $firstEx. Next: install into it, or create a new one." }
                        }
                        $out = Build-ChromeFrame $pal $lay "PowerShell 7" "2/5" 1 5 "DISTRO" $lLines.ToArray() "main" "TARGET" $rCentered $bn @(@("up/dn","move"),@("enter","choose"),@("t","theme ($tk)"),@("esc","cover"),@("q","quit")) $wslVer $frame
                        [Console]::Write($out)
                    } elseif ($screen -eq "pstools") {
                        $tRows = Build-PsTreeRows $psCatalog $psTicks $psOpen $psFilter
                        if ($psCur -ge $tRows.Count -and $tRows.Count -gt 0) { $psCur = $tRows.Count - 1 }
                        $selCnt = @($psCatalog | Where-Object { $psTicks[$_.Id] }).Count
                        $addCnt = @($psCatalog | Where-Object { $psTicks[$_.Id] -and -not $_.Default }).Count
                        $rmCnt  = @($psCatalog | Where-Object { (-not $psTicks[$_.Id]) -and $_.Default }).Count

                        $lLines = [System.Collections.Generic.List[string]]::new()
                        $lLines.Add("")
                        if ($psFiltering -or $psFilter) {
                            $mCnt = @($tRows | Where-Object { -not $_.IsCat }).Count
                            $lLines.Add("  $acc/$rst$surf $fg$psFilter$acc" + "_$rst$surf  $mut$mCnt matches$rst$surf")
                            $lLines.Add("  $mut" + (([string]$L_HZ) * [Math]::Min(40, [Math]::Max(16, $lay.LW - 8))) + "$rst$surf")
                        } else {
                            $lLines.Add("  $fgB" + "Pick your PowerShell 7 tools$rst$surf")
                            $lLines.Add("  $mut$selCnt of $($psCatalog.Count) $G_DOT +$addCnt $G_MIN$rmCnt vs default$rst$surf")
                        }
                        $lLines.Add("")

                        $maxVis = [Math]::Max(6, $lay.PanelH - 7)
                        $lo = 0
                        if ($tRows.Count -gt $maxVis) {
                            $lo = [Math]::Min([Math]::Max(0, $psCur - [Math]::Floor($maxVis / 2)), $tRows.Count - $maxVis)
                        }
                        $hi = [Math]::Min($tRows.Count, $lo + $maxVis)
                        for ($i = $lo; $i -lt $hi; $i++) {
                            $row = $tRows[$i]
                            $foc = ($i -eq $psCur)
                            $lead = if ($foc) { "$acc$G_ARR " } else { "  " }
                            if ($row.IsCat) {
                                $caret = if ($row.Open) { $G_OPEN } else { $G_FOLD }
                                $mk = if ($row.OnCnt -eq $row.Total) { "[$G_DONE]" } elseif ($row.OnCnt -eq 0) { "[ ]" } else { "[-]" }
                                $mkCol = if ($row.OnCnt -gt 0) { $acc } else { $mut }
                                $lLines.Add("  $lead$mut$caret $mkCol$mk $fgB$($row.Cat)$rst$surf  $mut$($row.OnCnt) of $($row.Total)$rst$surf")
                            } else {
                                $tool = $row.Tool
                                $br = if ($row.Last) { $G_ELB } else { $G_TEE }
                                $on = [bool]$psTicks[$tool.Id]
                                $box = if ($on) { "$acc[$G_DONE]" } else { "$mut[ ]" }
                                $nmCol = if ($foc) { $fgB } else { $fg }
                                $tag = ""
                                if ($on -ne [bool]$tool.Default) {
                                    $tag = if ($on) { "  $ok+ added" } else { "  $wrn$G_MIN removed" }
                                } elseif ($tool.Present) {
                                    $tag = "  $mut$G_OK installed"
                                }
                                $lLines.Add("  $lead$mut  $br $box $nmCol$($tool.Id)$tag$rst$surf")
                            }
                        }

                        $rLines = [System.Collections.Generic.List[string]]::new()
                        $rLines.Add("")
                        if ($psCur -ge 0 -and $psCur -lt $tRows.Count) {
                            $cr = $tRows[$psCur]
                            if ($cr.IsCat) {
                                $rLines.Add("  $fgB$($cr.Cat)$rst$surf")
                                $rLines.Add("  $mut$($cr.OnCnt) of $($cr.Total) selected$rst$surf")
                                $rLines.Add("")
                                $rLines.Add("  $mut" + "space toggles the whole group.$rst$surf")
                                $rLines.Add("  $mut" + "left/right folds or unfolds.$rst$surf")
                            } else {
                                $ct = $cr.Tool
                                $rLines.Add("  $fgB$($ct.Id)$rst$surf")
                                $rLines.Add("  $mut$($ct.Cat) $G_DOT $($ct.Src)$rst$surf")
                                $rLines.Add("")
                                foreach ($dl in (Wrap-Text $ct.Desc ([Math]::Max(18, $lay.RW - 8)))) {
                                    $rLines.Add("  $fg$dl$rst$surf")
                                }
                                $rLines.Add("")
                                $stTxt = if ($ct.Present) { "$ok$G_OK already installed" } else { "$mut$G_PEND will install" }
                                $rLines.Add("  $mut" + "source   $fg$($ct.Src)$rst$surf")
                                $rLines.Add("  $mut" + "status   $stTxt$rst$surf")
                            }
                        }
                        $rLines.Add("")
                        $rLines.Add("  $fgB" + "Legend$rst$surf")
                        $rLines.Add("  $acc[$G_DONE]$mut all  $acc[-]$mut some  [ ] none$rst$surf")
                        $rLines.Add("  $ok+ added  $wrn$G_MIN removed vs default$rst$surf")

                        $fKeys = if ($psFiltering) {
                            @(@("up/dn","move"),@("space","tick"),@("esc","clear"),@("enter","done filter"))
                        } else {
                            @(@("up/dn","move"),@("lt/rt","fold"),@("space","tick"),@("/","filter"),@("a n r","all none reset"),@("enter","next"))
                        }
                        $bn = @{ Level = "info"; Line1 = "Deselected tools are skipped by bootstrap.ps1; existing binaries are never uninstalled." }
                        $out = Build-ChromeFrame $pal $lay "PowerShell 7" "2/4" 1 4 "TOOLS" $lLines.ToArray() "main" "DETAIL" $rLines.ToArray() $bn $fKeys "$selCnt of $($psCatalog.Count)" $frame @("Target","Tools","Prompt","Review") $false
                        [Console]::Write($out)
                    } elseif ($screen -eq "target") {
                        $lLines = [System.Collections.Generic.List[string]]::new()
                        $lLines.Add("")
                        $lLines.Add("  $fgB$($selT.Label) is already installed as $firstEx$rst$surf")
                        $lLines.Add("  $mut" + "Choose where Umbra sets up $($selT.Label).$rst$surf")
                        $lLines.Add("")
                        Add-RadioItem $lLines $targetInto "Install into $firstEx" "Use the distro you have. Umbra changes it in place." "" $ansi
                        Add-RadioItem $lLines (-not $targetInto) "Create a new $($selT.Label) distro" "A clean $($selT.Label) next to $firstEx. You name it next." "" $ansi

                        $rLines = @(
                            ""
                            "  $fgB" + "What Umbra changes$rst$surf"
                            ""
                            "  $ok+$rst$surf $fg" + "packages    $mut" + "system + mise$rst$surf"
                            "  $ok+$rst$surf $fg" + "shell       $mut" + "fish/zsh, Umbra config$rst$surf"
                            "  $wrn~$rst$surf $fg" + "dotfiles    $mut" + "backed up first$rst$surf"
                            "  $mut=$rst$surf $fg" + "your files  $mut" + "not touched$rst$surf"
                            ""
                            "  $fgB" + "Detected$rst$surf"
                            ""
                            "  $mut" + "distro    $fg$firstEx$rst$surf"
                            "  $mut" + "version   $fg" + "WSL 2$rst$surf"
                        )
                        $bn = if ($targetInto) { @{ Level = "warn"; Line1 = "Umbra can't undo changes inside $firstEx."; Line2 = "Back up first: "; Line2Info = "wsl --export $firstEx $firstEx.tar" } } else { $null }
                        $out = Build-ChromeFrame $pal $lay "PowerShell 7" "2/5" 1 5 ("DISTRO " + $G_DOT + " " + $selT.Label.ToUpperInvariant()) $lLines.ToArray() "main" ("IN " + $firstEx) $rLines $bn @(@("up/dn","move"),@("enter","choose"),@("esc","back"),@("q","quit")) $wslVer $frame
                        [Console]::Write($out)
                    } elseif ($screen -eq "name") {
                        $rules = Test-DistroNameRules $customName $InstalledDistros
                        $sugg = Get-SuggestedDistroName $selT.Id $InstalledDistros
                        $invalid = ($nameErr -ne "") -or $rules.Taken -or ($customName -ne "" -and -not $rules.Valid)
                        $bCol = if ($invalid) { $errC } else { $acc }
                        $boxW = [Math]::Min(38, [Math]::Max(20, $lay.LW - 8))
                        $shown = $customName
                        if ($shown.Length -gt ($boxW - 4)) { $shown = $shown.Substring($shown.Length - ($boxW - 4)) }
                        $boxPad = " " * [Math]::Max(0, $boxW - 4 - $shown.Length)

                        $lLines = [System.Collections.Generic.List[string]]::new()
                        $lLines.Add("")
                        $lLines.Add("  $fgB" + "Name the new $($selT.Label) distro$rst$surf")
                        $lLines.Add("  $mut" + "You use this name with wsl -d. It is set once and kept.$rst$surf")
                        $lLines.Add("")
                        $lLines.Add("  $fg" + "Distro name$rst$surf")
                        $lLines.Add("  $bCol$R_TL" + (([string]$L_HZ) * ($boxW - 2)) + "$R_TR$rst$surf")
                        $lLines.Add("  $bCol$L_VT$rst$surf $fg$shown$acc" + "_$surf$boxPad$bCol$L_VT$rst$surf")
                        $lLines.Add("  $bCol$R_BL" + (([string]$L_HZ) * ($boxW - 2)) + "$R_BR$rst$surf")
                        if ($nameErr) {
                            $lLines.Add("  $errC$G_ERR $nameErr$rst$surf")
                        } elseif ($rules.Taken) {
                            $lLines.Add("  $errC$G_ERR $customName already exists. Pick another, or esc.$rst$surf")
                        } else {
                            $lLines.Add("")
                        }
                        $lLines.Add("")
                        $lLines.Add("  $mut" + "Suggested $inf$sugg  $acc" + "tab $mut" + "to use it$rst$surf")

                        $rLines = [System.Collections.Generic.List[string]]::new()
                        $rLines.Add("")
                        $rLines.Add("  $mut" + "Checked as you type$rst$surf")
                        $rLines.Add("")
                        $c1 = if ($rules.CharsOk) { "$ok$G_OK $mut" } else { "$errC$G_ERR $fg" }
                        $c2 = if ($rules.StartOk) { "$ok$G_OK $mut" } else { "$errC$G_ERR $fg" }
                        $c3 = if ($rules.UniqueOk) { "$ok$G_OK $mut" } else { "$errC$G_ERR $fg" }
                        $rLines.Add("  ${c1}letters, digits, . - _ only$rst$surf")
                        $rLines.Add("  ${c2}starts with a letter or digit$rst$surf")
                        $rLines.Add("  ${c3}not an existing distro$rst$surf")
                        $rLines.Add("")
                        $rLines.Add("  $fgB" + "Existing distros$rst$surf")
                        $rLines.Add("")
                        foreach ($ex in $InstalledDistros) {
                            $exCol = if ($ex -ieq $customName.Trim()) { $errC } else { $fg }
                            $rLines.Add("  $mut$G_DOT $exCol$ex$rst$surf")
                        }
                        $out = Build-ChromeFrame $pal $lay "PowerShell 7" "2/5" 1 5 ("DISTRO " + $G_DOT + " NEW " + $selT.Label.ToUpperInvariant()) $lLines.ToArray() "main" "RULES" $rLines.ToArray() $null @(@("tab","use suggestion"),@("enter","continue"),@("esc","back"),@("q","quit")) $wslVer $frame
                        [Console]::Write($out)
                    } elseif ($screen -eq "prompt") {
                        $lLines = [System.Collections.Generic.List[string]]::new()
                        $lLines.Add("")
                        $lLines.Add("  $fgB" + "Choose a Starship prompt style$rst$surf")
                        $lLines.Add("  $mut" + "Press t anytime to preview across umbra, void, and lux.$rst$surf")
                        $lLines.Add("")
                        for ($i = 0; $i -lt $prompts.Count; $i++) {
                            Add-RadioItem $lLines ($i -eq $promptIdx) $prompts[$i].Label $prompts[$i].Desc "" $ansi
                        }
                        $rPreview = Build-PromptPreviewSide $pal $selP.Id $tk ($lay.PanelH - 2) $ansi
                        $pRail = if ($selT.Id -eq "powershell") { @("Target","Tools","Prompt","Review") } else { @("Distro","Prompt","Review") }
                        $pIdx = if ($selT.Id -eq "powershell") { 2 } else { 1 }
                        $pLbl = if ($selT.Id -eq "powershell") { "3/4" } else { "2/3" }
                        $out = Build-ChromeFrame $pal $lay ("PowerShell 7 -> " + $selT.Label) $pLbl $pIdx $pRail.Count "PROMPT" $lLines.ToArray() "main" "LIVE PREVIEW" $rPreview $null @(@("up/dn","move"),@("enter","choose"),@("t","theme ($tk)"),@("esc","back"),@("q","quit")) $wslVer $frame $pRail ($selT.Id -ne "powershell")
                        [Console]::Write($out)
                    } elseif ($screen -eq "review") {
                        $finalName = if ($selT.Id -eq "powershell") { "PowerShell 7" } elseif ($firstEx -and $targetInto) { $firstEx } elseif ($customName.Trim()) { $customName.Trim() } else { Resolve-OnlineWslDistro $selT.Id }
                        $distroAction = if ($selT.Id -eq "powershell") { "Native PowerShell 7" } elseif ($firstEx -and $targetInto) { "Install into $finalName" } else { "Create $finalName" }
                        $nextCmd = "install.ps1 -Distro $($selT.Id)"
                        if ($selT.Id -ne "powershell" -and -not ($firstEx -and $targetInto)) { $nextCmd += " -Name $finalName" }
                        $nextCmd += " -Theme $tk -Prompt $($selP.Id)"

                        $lLines = [System.Collections.Generic.List[string]]::new()
                        $lLines.Add("")
                        $lLines.Add("  $fgB" + "Review your answers$rst$surf")
                        $lLines.Add("")
                        $lLines.Add("  $acc" + "WINDOWS$rst$surf")
                        $lLines.Add("  $mut" + "Distro    $fgB$distroAction$rst$surf")
                        if ($selT.Id -eq "powershell") {
                            $psSelCnt = @($psCatalog | Where-Object { $psTicks[$_.Id] }).Count
                            $lLines.Add("  $mut" + "Tools     $fg$psSelCnt of $($psCatalog.Count) selected$rst$surf")
                        }
                        $lLines.Add("  $mut" + "Theme     $fg$tk$rst$surf")
                        $lLines.Add("  $mut" + "Prompt    $fg$($selP.Id)$rst$surf")
                        $lLines.Add("  $mut" + "Terminal  $fg" + $(if ($NoTerminalMode) { "skipped" } else { "Nerd Font + Umbra profile" }) + "$rst$surf")
                        $lLines.Add("")
                        if ($selT.Id -ne "powershell") {
                            $lLines.Add("  $acc" + "HANDOFF$rst$surf")
                            $lLines.Add("  $ok$G_OK $fg" + "same window, same theme$rst$surf")
                            $lLines.Add("  $mut$G_SKIP no passwords or tokens are carried$rst$surf")
                            $lLines.Add("")
                        }
                        $lLines.Add("  $mut" + "Next time$rst$surf")
                        $lLines.Add("  $inf$nextCmd$rst$surf")
                        $lLines.Add("")
                        $btns = @("Install", "Dry run", "Back")
                        $bParts = for ($bi = 0; $bi -lt 3; $bi++) {
                            if ($reviewBtn -eq $bi) { "$acc$G_ARR $ESC[1;38;2;$($pal.BgRGB);48;2;$($pal.AccRGB)m [ $($btns[$bi]) ] $rst$surf" } else { "  $mut[ $($btns[$bi]) ]$rst$surf" }
                        }
                        $lLines.Add("  " + ($bParts -join "  "))

                        $sub = if ($selT.Id -eq "powershell") { "native Windows shell" } elseif ($firstEx -and $targetInto) { "in-place update" } else { "new WSL 2 distro" }
                        $rCentered = Build-TargetPreviewSide $pal $selT "$($selT.Label) $G_DOT $finalName" $sub $false ($lay.RW - 2) ($lay.PanelH - 2) $ansi

                        $bn = @{ Level = "info"; Line1 = "Nothing has changed on this machine yet." }
                        $revRail = if ($selT.Id -eq "powershell") { @("Target","Tools","Prompt","Review") } else { @("Distro","Prompt","Review") }
                        $revIdx  = $revRail.Count - 1
                        $revLbl  = "$($revRail.Count)/$($revRail.Count)"
                        $out = Build-ChromeFrame $pal $lay ("PowerShell 7 -> " + $selT.Label) $revLbl $revIdx $revRail.Count "REVIEW" $lLines.ToArray() "main" "TARGET" $rCentered $bn @(@("left/rt","button"),@("enter","start"),@("t","theme ($tk)"),@("esc","back"),@("q","quit")) $wslVer $frame $revRail ($selT.Id -ne "powershell")
                        [Console]::Write($out)
                    }
                    $dirty = $false
                }

                # On-demand 120 ms tick: runs during Hero cover or brief screen transition, never wastes CPU at rest.
                if (-not [Console]::KeyAvailable) {
                    Start-Sleep -Milliseconds 35
                    if (-not $NoMotion -and ($screen -eq "hero" -or $transFrames -gt 0) -and $lastAnim.ElapsedMilliseconds -ge 120) {
                        $frame++
                        if ($transFrames -gt 0) { $transFrames-- }
                        $lastAnim.Restart()
                        $dirty = $true
                    }
                    continue
                }

                $k = [Console]::ReadKey($true)
                $transFrames = 0
                $dirty = $true
                $selT = $targets[$cur]
                $exList = @(if ($selT.Id -eq "powershell") {
                    if ($PsStatus.Installed) { $PsStatus.Label }
                } else {
                    Find-ExistingDistros $selT.Id $InstalledDistros
                })
                $firstEx = if ($exList.Count -gt 0) { [string]$exList[0] } else { "" }

                if ($screen -eq "hero") {
                    switch ($k.Key) {
                        "Enter"    { $screen = "distro"; $transFrames = 3; [Console]::Write("$ESC[2J") }
                        "Spacebar" { $screen = "distro"; $transFrames = 3; [Console]::Write("$ESC[2J") }
                        "Escape"   { return $null }
                        default {
                            if ($k.KeyChar -eq 't' -or $k.KeyChar -eq 'T') { $themeIdx = ($themeIdx + 1) % $themes.Count }
                            elseif ($k.KeyChar -eq 'q' -or $k.KeyChar -eq 'Q') { return $null }
                        }
                    }
                } elseif ($screen -eq "distro") {
                    switch ($k.Key) {
                        "UpArrow"   { $cur = [Math]::Max(0, $cur - 1) }
                        "DownArrow" { $cur = [Math]::Min($targets.Count - 1, $cur + 1) }
                        "Escape"    { $screen = "hero"; [Console]::Write("$ESC[2J") }
                        "Enter" {
                            $targetInto = $true
                            $customName = Get-SuggestedDistroName $selT.Id $InstalledDistros
                            $nameErr = ""
                            if ($selT.Id -eq "powershell") {
                                $screen = "pstools"
                            } elseif ($firstEx -and $WslCaps.SupportsName) {
                                $screen = "target"
                            } elseif (-not $firstEx -and $WslCaps.SupportsName) {
                                $screen = "name"
                            } else {
                                $screen = "prompt"
                            }
                            $transFrames = 3
                            [Console]::Write("$ESC[2J")
                        }
                        default {
                            switch ($k.KeyChar) {
                                'k' { $cur = [Math]::Max(0, $cur - 1) }
                                'j' { $cur = [Math]::Min($targets.Count - 1, $cur + 1) }
                                '1' { $cur = 0 }
                                '2' { $cur = 1 }
                                '3' { $cur = 2 }
                                '4' { $cur = 3 }
                                't' { $themeIdx = ($themeIdx + 1) % $themes.Count }
                                'T' { $themeIdx = ($themeIdx + 1) % $themes.Count }
                                'q' { return $null }
                                'Q' { return $null }
                            }
                        }
                    }
                } elseif ($screen -eq "pstools") {
                    $tRows = Build-PsTreeRows $psCatalog $psTicks $psOpen $psFilter
                    if ($psFiltering) {
                        switch ($k.Key) {
                            "Escape"    { $psFiltering = $false; $psFilter = ""; $psCur = 0 }
                            "Enter"     { $psFiltering = $false }
                            "Backspace" { if ($psFilter.Length -gt 0) { $psFilter = $psFilter.Substring(0, $psFilter.Length - 1); $psCur = 0 } }
                            "UpArrow"   { $psCur = [Math]::Max(0, $psCur - 1) }
                            "DownArrow" { $psCur = [Math]::Min([Math]::Max(0, $tRows.Count - 1), $psCur + 1) }
                            "Spacebar"  {
                                if ($psCur -ge 0 -and $psCur -lt $tRows.Count -and -not $tRows[$psCur].IsCat) {
                                    $tid = $tRows[$psCur].Tool.Id
                                    $psTicks[$tid] = -not [bool]$psTicks[$tid]
                                }
                            }
                            default {
                                if ($k.KeyChar -ge ' ' -and $k.KeyChar -le '~') { $psFilter += $k.KeyChar; $psCur = 0 }
                            }
                        }
                    } else {
                        switch ($k.Key) {
                            "UpArrow"    { $psCur = [Math]::Max(0, $psCur - 1) }
                            "DownArrow"  { $psCur = [Math]::Min([Math]::Max(0, $tRows.Count - 1), $psCur + 1) }
                            "LeftArrow"  {
                                if ($psCur -ge 0 -and $psCur -lt $tRows.Count) {
                                    $cr = $tRows[$psCur]
                                    if ($cr.IsCat) { $psOpen[$cr.Cat] = $false }
                                    else {
                                        for ($j = $psCur - 1; $j -ge 0; $j--) {
                                            if ($tRows[$j].IsCat -and $tRows[$j].Cat -eq $cr.Cat) { $psCur = $j; break }
                                        }
                                    }
                                }
                            }
                            "RightArrow" {
                                if ($psCur -ge 0 -and $psCur -lt $tRows.Count -and $tRows[$psCur].IsCat) {
                                    $psOpen[$tRows[$psCur].Cat] = $true
                                }
                            }
                            "Spacebar"   {
                                if ($psCur -ge 0 -and $psCur -lt $tRows.Count) {
                                    $cr = $tRows[$psCur]
                                    if ($cr.IsCat) {
                                        $allOn = ($cr.OnCnt -eq $cr.Total)
                                        foreach ($it in $psCatalog) { if ($it.Cat -eq $cr.Cat) { $psTicks[$it.Id] = -not $allOn } }
                                    } else {
                                        $psTicks[$cr.Tool.Id] = -not [bool]$psTicks[$cr.Tool.Id]
                                    }
                                }
                            }
                            "Escape"     { $screen = "distro"; $transFrames = 3; [Console]::Write("$ESC[2J") }
                            "Enter"      { $screen = "prompt"; $transFrames = 3; [Console]::Write("$ESC[2J") }
                            default {
                                switch ($k.KeyChar) {
                                    'k' { $psCur = [Math]::Max(0, $psCur - 1) }
                                    'j' { $psCur = [Math]::Min([Math]::Max(0, $tRows.Count - 1), $psCur + 1) }
                                    'h' { if ($psCur -lt $tRows.Count -and $tRows[$psCur].IsCat) { $psOpen[$tRows[$psCur].Cat] = $false } }
                                    'l' { if ($psCur -lt $tRows.Count -and $tRows[$psCur].IsCat) { $psOpen[$tRows[$psCur].Cat] = $true } }
                                    '/' { $psFiltering = $true; $psCur = 0 }
                                    'a' { foreach ($it in $psCatalog) { $psTicks[$it.Id] = $true } }
                                    'n' { foreach ($it in $psCatalog) { $psTicks[$it.Id] = ($it.Id -eq "git") } }
                                    'r' { foreach ($it in $psCatalog) { $psTicks[$it.Id] = [bool]$it.Default } }
                                    't' { $themeIdx = ($themeIdx + 1) % $themes.Count }
                                    'T' { $themeIdx = ($themeIdx + 1) % $themes.Count }
                                    'q' { return $null }
                                    'Q' { return $null }
                                }
                            }
                        }
                    }
                } elseif ($screen -eq "target") {
                    switch ($k.Key) {
                        "UpArrow"   { $targetInto = -not $targetInto }
                        "DownArrow" { $targetInto = -not $targetInto }
                        "Escape"    { $screen = "distro"; $transFrames = 3; [Console]::Write("$ESC[2J") }
                        "Enter" {
                            if ($targetInto) { $screen = "prompt" } else { $screen = "name" }
                            $transFrames = 3
                            [Console]::Write("$ESC[2J")
                        }
                        default {
                            if ($k.KeyChar -eq 'j' -or $k.KeyChar -eq 'k') { $targetInto = -not $targetInto }
                            elseif ($k.KeyChar -eq 't' -or $k.KeyChar -eq 'T') { $themeIdx = ($themeIdx + 1) % $themes.Count }
                            elseif ($k.KeyChar -eq 'q' -or $k.KeyChar -eq 'Q') { return $null }
                        }
                    }
                } elseif ($screen -eq "name") {
                    switch ($k.Key) {
                        "Escape" {
                            $screen = if ($firstEx) { "target" } else { "distro" }
                            $transFrames = 3
                            [Console]::Write("$ESC[2J")
                        }
                        "Tab" {
                            $customName = Get-SuggestedDistroName $selT.Id $InstalledDistros
                            $nameErr = ""
                        }
                        "Backspace" {
                            if ($customName.Length -gt 0) { $customName = $customName.Substring(0, $customName.Length - 1) }
                            $nameErr = ""
                        }
                        "Enter" {
                            $r = Test-DistroNameRules $customName $InstalledDistros
                            if (-not $r.Valid) {
                                $nameErr = if ($r.Taken) { "$customName already exists. Pick another name, or esc." } else { "Use letters, digits, . - _ starting with a letter or digit." }
                            } else {
                                $nameErr = ""
                                $screen = "prompt"
                                $transFrames = 3
                                [Console]::Write("$ESC[2J")
                            }
                        }
                        default {
                            if ($k.KeyChar -ge ' ' -and $k.KeyChar -le '~') {
                                $customName += $k.KeyChar
                                $nameErr = ""
                            }
                        }
                    }
                } elseif ($screen -eq "prompt") {
                    switch ($k.Key) {
                        "UpArrow"   { $promptIdx = [Math]::Max(0, $promptIdx - 1) }
                        "DownArrow" { $promptIdx = [Math]::Min($prompts.Count - 1, $promptIdx + 1) }
                        "Escape" {
                            $screen = if ($selT.Id -eq "powershell") { "pstools" } elseif ($firstEx -and $targetInto) { "target" } elseif ($WslCaps.SupportsName) { "name" } else { "distro" }
                            $transFrames = 3
                            [Console]::Write("$ESC[2J")
                        }
                        "Enter" {
                            $screen = "review"
                            $transFrames = 3
                            [Console]::Write("$ESC[2J")
                        }
                        default {
                            switch ($k.KeyChar) {
                                'k' { $promptIdx = [Math]::Max(0, $promptIdx - 1) }
                                'j' { $promptIdx = [Math]::Min($prompts.Count - 1, $promptIdx + 1) }
                                '1' { $promptIdx = 0 }
                                '2' { $promptIdx = 1 }
                                '3' { $promptIdx = 2 }
                                '4' { $promptIdx = 3 }
                                't' { $themeIdx = ($themeIdx + 1) % $themes.Count }
                                'T' { $themeIdx = ($themeIdx + 1) % $themes.Count }
                                'q' { return $null }
                                'Q' { return $null }
                            }
                        }
                    }
                } elseif ($screen -eq "review") {
                    switch ($k.Key) {
                        "LeftArrow"  { $reviewBtn = [Math]::Max(0, $reviewBtn - 1) }
                        "RightArrow" { $reviewBtn = [Math]::Min(2, $reviewBtn + 1) }
                        "Escape" {
                            $screen = "prompt"
                            $transFrames = 3
                            [Console]::Write("$ESC[2J")
                        }
                        "Enter" {
                            if ($reviewBtn -eq 2) {
                                $screen = "prompt"
                                $transFrames = 3; [Console]::Write("$ESC[2J")
                            } else {
                                $chosenName = if ($selT.Id -eq "powershell") { "" } elseif ($firstEx -and $targetInto) { $firstEx } elseif ($customName.Trim()) { $customName.Trim() } else { "" }
                                $chosenMode = if ($firstEx -and $targetInto) { "into" } else { "new" }
                                $chosenPsTools = @()
                                if ($selT.Id -eq "powershell") {
                                    $chosenPsTools = @($psCatalog | Where-Object { $psTicks[$_.Id] } | ForEach-Object { $_.Id })
                                }
                                return @{
                                    Target  = $selT.Id
                                    Theme   = $themes[$themeIdx]
                                    Prompt  = $promptIds[$promptIdx]
                                    Name    = $chosenName
                                    Mode    = $chosenMode
                                    DryRun  = ($reviewBtn -eq 1)
                                    PsTools = $chosenPsTools
                                }
                            }
                        }
                        default {
                            if ($k.KeyChar -eq 'h') { $reviewBtn = [Math]::Max(0, $reviewBtn - 1) }
                            elseif ($k.KeyChar -eq 'l') { $reviewBtn = [Math]::Min(2, $reviewBtn + 1) }
                            elseif ($k.KeyChar -eq 't' -or $k.KeyChar -eq 'T') { $themeIdx = ($themeIdx + 1) % $themes.Count }
                            elseif ($k.KeyChar -eq 'q' -or $k.KeyChar -eq 'Q') { return $null }
                        }
                    }
                }
            }
        } finally {
            [Console]::Write($leaveAlt)
        }
    }

    # Paints a calm bg-colored handoff curtain to the main buffer right before wsl.exe launches,
    # eliminating PowerShell scrollback flash between Windows and Linux TUI frames.
    function Write-HandoffCurtain([string]$ThemeKey, [string]$DistroName) {
        if ($NoColor -or -not [Environment]::UserInteractive -or [Console]::IsOutputRedirected) { return }
        $pal = $Palettes[$ThemeKey]
        $W = [Math]::Max(60, [Console]::WindowWidth)
        $H = [Math]::Max(20, [Console]::WindowHeight)
        $lay = Get-Layout $W $H
        $surf = "$ESC[48;2;$($pal.SurfRGB)m"
        $fgB = "$ESC[1;38;2;$($pal.FgRGB)m"
        $mut = "$ESC[38;2;$($pal.MutedRGB)m"
        $ok = "$ESC[1;38;2;$($pal.OkRGB)m"
        $inf = "$ESC[38;2;$($pal.InfoRGB)m"
        $acc = "$ESC[1;38;2;$($pal.AccRGB)m"
        $rst = "$ESC[0m"

        $lLines = @(
            ""
            "  $fgB" + "Handing off to Linux$rst$surf"
            "  $mut" + "Windows is ready. Umbra continues inside $DistroName, in this same window.$rst$surf"
            ""
            "  $ok$G_OK  $fgB" + "Windows phases$rst$surf"
            "     $mut" + "WSL on $G_DOT distro $G_DOT terminal$rst$surf"
            "  $ok$G_OK  $fgB" + "Prepare $DistroName$rst$surf"
            "     $inf" + "wsl.exe -d $DistroName$rst$surf"
            "  $inf$G_RUN  $fgB" + "Relaunch in $DistroName$rst$surf"
            "     $mut" + "same window, same theme$rst$surf"
            "  $mut$G_PEND  $mut" + "Restart $DistroName$rst$surf"
            "     $mut" + "so your user and shell take effect$rst$surf"
        )
        $rLines = @(
            ""
            "  $fgB" + "PowerShell 7$rst$surf"
            "      $acc$H_VT$rst$surf"
            "      $acc$G_DN$rst$surf"
            "  $inf$DistroName$rst$surf"
            ""
            "  $ok$G_OK $mut" + "distro, theme, prompt$rst$surf"
            "  $ok$G_OK $mut" + "terminal, colours$rst$surf"
            "  $mut$G_SKIP passwords and tokens: never carried$rst$surf"
        )
        $frameStr = Build-ChromeFrame $pal $lay ("PowerShell 7 -> " + $DistroName) "handoff" 5 5 "HANDOFF" $lLines "main" "CARRIED OVER" $rLines $null @(@("ctrl+c","stop after this step")) "about a minute" 0
        # The cursor waits on the last row: a status line replaces the footer there, and anything longer
        # scrolls the frame up instead of writing over it.
        [Console]::Write("$ESC[2J$ESC[H$frameStr$ESC[$H;1H")
    }

    function Test-UmbraUserName([string]$Name) {
        if (-not $Name -or $Name -eq "root" -or $Name.EndsWith("-")) { return $false }
        return ($Name -cmatch '^[a-z_][a-z0-9_-]{0,31}$')
    }

    function Get-WslDefaultUser([string]$DistroName) {
        $conf = & wsl.exe -d $DistroName -u root --exec cat /etc/wsl.conf 2>$null
        if ($LASTEXITCODE -ne 0 -or -not $conf) { return "" }
        $section = ""
        $user = ""
        foreach ($raw in $conf) {
            $line = ([string]$raw).Trim()
            if (-not $line -or $line.StartsWith("#") -or $line.StartsWith(";")) { continue }
            if ($line.StartsWith("[") -and $line.EndsWith("]")) {
                $section = $line.Substring(1, $line.Length - 2).Trim().ToLowerInvariant()
                continue
            }
            if ($section -eq "user" -and $line -match '^\s*default\s*=\s*(.+?)\s*$') {
                $user = $Matches[1].Trim()
            }
        }
        if (-not (Test-UmbraUserName $user)) { return "" }
        $found = & wsl.exe -d $DistroName --exec id -un $user 2>$null
        if ($LASTEXITCODE -ne 0) { return "" }
        $trimmed = ([string]$found).Trim()
        if ($trimmed -and $trimmed -ne $user) { return "" }
        return $user
    }

    function Get-UmbraTerminalSchemes {
        return @(
            [ordered]@{
                name = "Umbra"; background = "#0E0B1A"; foreground = "#E8E4F7"
                cursorColor = "#2BE4FF"; selectionBackground = "#241E3D"
                black = "#171329"; red = "#FF5C7A"; green = "#3DF5A0"; yellow = "#FFC857"
                blue = "#6C9BFF"; purple = "#FF4FAE"; cyan = "#2BE4FF"; white = "#C9C4E0"
                brightBlack = "#6B6390"; brightRed = "#FF8097"; brightGreen = "#7DFFC0"; brightYellow = "#FFD98A"
                brightBlue = "#98B7FF"; brightPurple = "#FF7FC4"; brightCyan = "#7DEEFF"; brightWhite = "#E8E4F7"
            },
            [ordered]@{
                name = "Umbra Void"; background = "#07060D"; foreground = "#E8E4F7"
                cursorColor = "#2BE4FF"; selectionBackground = "#241E3D"
                black = "#171329"; red = "#FF5C7A"; green = "#3DF5A0"; yellow = "#FFC857"
                blue = "#6C9BFF"; purple = "#FF4FAE"; cyan = "#2BE4FF"; white = "#C9C4E0"
                brightBlack = "#6B6390"; brightRed = "#FF8097"; brightGreen = "#7DFFC0"; brightYellow = "#FFD98A"
                brightBlue = "#98B7FF"; brightPurple = "#FF7FC4"; brightCyan = "#7DEEFF"; brightWhite = "#E8E4F7"
            },
            [ordered]@{
                name = "Umbra Lux"; background = "#F7F5FE"; foreground = "#171329"
                cursorColor = "#027382"; selectionBackground = "#D2CDE4"
                black = "#171329"; red = "#C7214D"; green = "#067849"; yellow = "#886305"
                blue = "#3A65C3"; purple = "#C90080"; cyan = "#027382"; white = "#6A6486"
                brightBlack = "#8A84A8"; brightRed = "#F65373"; brightGreen = "#07A365"; brightYellow = "#B68607"
                brightBlue = "#5D8BEE"; brightPurple = "#F646A6"; brightCyan = "#009CB0"; brightWhite = "#4A4165"
            }
        )
    }

    function Normalize-TerminalGuid([string]$Value) {
        if (-not $Value) { return "" }
        $g = $Value.Trim().ToLowerInvariant()
        if (-not $g) { return "" }
        if (-not $g.StartsWith("{")) { $g = "{" + $g }
        if (-not $g.EndsWith("}")) { $g = $g + "}" }
        return $g
    }

    function New-TerminalUuidV5([Guid]$Namespace, [string]$Name) {
        $nsBytes = $Namespace.ToByteArray()
        # Convert mixed-endian .NET GUID fields to RFC 4122 big-endian network byte order before hashing.
        [array]::Reverse($nsBytes, 0, 4)
        [array]::Reverse($nsBytes, 4, 2)
        [array]::Reverse($nsBytes, 6, 2)
        $nameBytes = [System.Text.Encoding]::Unicode.GetBytes($Name)
        $buf = New-Object byte[] ($nsBytes.Length + $nameBytes.Length)
        [Buffer]::BlockCopy($nsBytes, 0, $buf, 0, $nsBytes.Length)
        [Buffer]::BlockCopy($nameBytes, 0, $buf, $nsBytes.Length, $nameBytes.Length)
        $sha1 = [System.Security.Cryptography.SHA1]::Create()
        try {
            $hash = $sha1.ComputeHash($buf)
        } finally {
            $sha1.Dispose()
        }
        $hash[6] = ($hash[6] -band 0x0F) -bor 0x50
        $hash[8] = ($hash[8] -band 0x3F) -bor 0x80
        $hex = ([BitConverter]::ToString($hash, 0, 16)).Replace("-", "").ToLowerInvariant()
        return ("{" + $hex.Substring(0,8) + "-" + $hex.Substring(8,4) + "-" + $hex.Substring(12,4) + "-" + $hex.Substring(16,4) + "-" + $hex.Substring(20,12) + "}")
    }

    function Remove-JsonComments([string]$Text) {
        if (-not $Text) { return "" }
        $pattern = '("(?:\\.|[^"\\])*")|//[^\r\n]*|/\*[\s\S]*?\*/'
        return [regex]::Replace($Text, $pattern, { param($m) if ($m.Groups[1].Success) { $m.Groups[1].Value } else { "" } })
    }

    function Get-WslTerminalProfileGuids([string]$DistroName) {
        $wslDynNs = [Guid]"2bde4a90-d05f-401c-9492-e40884ead1d8"
        $fragRootNs = [Guid]"f65ddb7e-706b-4499-8a50-40313caf510a"
        $msWslAppNs = [Guid](New-TerminalUuidV5 $fragRootNs "Microsoft.WSL")
        $out = [System.Collections.Generic.List[string]]::new()
        $addGuid = {
            param([string]$Candidate)
            $ng = Normalize-TerminalGuid $Candidate
            if ($ng -and -not $out.Contains($ng)) { $out.Add($ng) }
        }

        try {
            $lxssKeys = Get-ChildItem -Path "HKCU:\Software\Microsoft\Windows\CurrentVersion\Lxss" -ErrorAction SilentlyContinue
            foreach ($k in $lxssKeys) {
                $props = Get-ItemProperty -Path $k.PSPath -ErrorAction SilentlyContinue
                if ($props -and $props.DistributionName -and ([string]$props.DistributionName -ieq $DistroName)) {
                    & $addGuid $k.PSChildName
                }
            }
        } catch {}

        $foundFrag = $false
        foreach ($base in @($env:LOCALAPPDATA, $env:ProgramData)) {
            if (-not $base) { continue }
            $msDir = Join-Path $base "Microsoft\Windows Terminal\Fragments\Microsoft.WSL"
            if (-not (Test-Path -LiteralPath $msDir)) { continue }
            foreach ($f in (Get-ChildItem -LiteralPath $msDir -Filter "*.json" -File -ErrorAction SilentlyContinue)) {
                try {
                    $raw = Get-Content -LiteralPath $f.FullName -Raw -ErrorAction Stop
                    $doc = (Remove-JsonComments $raw) | ConvertFrom-Json -ErrorAction Stop
                    foreach ($p in @($doc.profiles)) {
                        if ($p -and $p.name -and ([string]$p.name -ieq $DistroName)) {
                            $foundFrag = $true
                            if ($p.guid) { & $addGuid ([string]$p.guid) }
                            else { & $addGuid (New-TerminalUuidV5 $msWslAppNs ([string]$p.name)) }
                        }
                    }
                } catch {}
            }
        }

        if ($env:LOCALAPPDATA) {
            $settingsPaths = @(
                (Join-Path $env:LOCALAPPDATA "Packages\Microsoft.WindowsTerminal_8wekyb3d8bbwe\LocalState\settings.json"),
                (Join-Path $env:LOCALAPPDATA "Packages\Microsoft.WindowsTerminalPreview_8wekyb3d8bbwe\LocalState\settings.json"),
                (Join-Path $env:LOCALAPPDATA "Microsoft\Windows Terminal\settings.json")
            )
            foreach ($sp in $settingsPaths) {
                if (-not (Test-Path -LiteralPath $sp)) { continue }
                try {
                    $raw = Get-Content -LiteralPath $sp -Raw -ErrorAction Stop
                    $doc = (Remove-JsonComments $raw) | ConvertFrom-Json -ErrorAction Stop
                    if ($doc.profiles -and $doc.profiles.list) {
                        foreach ($p in @($doc.profiles.list)) {
                            if ($p -and $p.name -and $p.guid -and ([string]$p.name -ieq $DistroName) -and -not ([string]$p.name).StartsWith("Umbra ")) {
                                & $addGuid ([string]$p.guid)
                            }
                        }
                    }
                } catch {}
            }
        }

        & $addGuid (New-TerminalUuidV5 $wslDynNs $DistroName)
        if (-not $foundFrag) {
            & $addGuid (New-TerminalUuidV5 $msWslAppNs $DistroName)
        }
        return $out.ToArray()
    }

    function Remove-LegacyDuplicateFragment([string]$FragDir, [string]$DistroName) {
        $legacyPath = Join-Path $FragDir "umbra.json"
        if (-not (Test-Path -LiteralPath $legacyPath)) { return }
        try {
            $raw = Get-Content -LiteralPath $legacyPath -Raw -ErrorAction Stop
            $doc = $raw | ConvertFrom-Json -ErrorAction Stop
            if (-not $doc -or $null -eq $doc.profiles) { return }
            $prefix = "wsl.exe -d " + $DistroName + " "
            $dotName = "Umbra " + [char]0x00B7 + " " + $DistroName
            $dashName = "Umbra - " + $DistroName
            $kept = [System.Collections.Generic.List[object]]::new()
            $removed = $false
            foreach ($p in @($doc.profiles)) {
                $pName = if ($p.name) { [string]$p.name } else { "" }
                $pUpd  = if ($p.updates) { [string]$p.updates } else { "" }
                $pCmd  = if ($p.commandline) { [string]$p.commandline } else { "" }
                $isDup = (-not $pUpd) -and (($pName -eq $dashName) -or ($pName -eq $dotName) -or ($pName -and $pCmd.StartsWith($prefix)))
                if ($isDup) {
                    $removed = $true
                    continue
                }
                $kept.Add($p)
            }
            if (-not $removed) { return }
            if ($kept.Count -eq 0) {
                Remove-Item -LiteralPath $legacyPath -Force -ErrorAction SilentlyContinue
                Write-RunLog "terminal" "ok" "removed empty legacy fragment: $legacyPath"
            } else {
                $doc.profiles = @($kept.ToArray())
                $json = $doc | ConvertTo-Json -Depth 10
                Write-Utf8NoBom $legacyPath ($json + "`n")
                Write-RunLog "terminal" "ok" "pruned duplicate '$DistroName' from legacy fragment: $legacyPath"
            }
        } catch {}
    }

    function Deploy-WslTerminalFragment([string]$DistroName, [string]$Commandline, [string]$ThemeKey) {
        $p = $Palettes[$ThemeKey]
        $schemeName = $p.Name
        $fragDir = Join-Path $env:LOCALAPPDATA "Microsoft\Windows Terminal\Fragments\Umbra"
        $safe = ([regex]::Replace($DistroName.ToLowerInvariant(), '[^a-z0-9._-]+', '-')).Trim('-')
        if (-not $safe) { $safe = "wsl" }
        $fragPath = Join-Path $fragDir ("umbra-" + $safe + ".json")
        $guids = Get-WslTerminalProfileGuids $DistroName
        $profiles = foreach ($g in $guids) {
            [ordered]@{
                updates     = $g
                commandline = $Commandline
                colorScheme = $schemeName
                font        = [ordered]@{ face = "JetBrainsMono Nerd Font" }
            }
        }
        $doc = [ordered]@{
            profiles = @($profiles)
            schemes  = (Get-UmbraTerminalSchemes)
        }
        $json = $doc | ConvertTo-Json -Depth 10
        if ($DryRunMode) {
            Write-Host "  [dry-run] would write Windows Terminal fragment: $fragPath (updates $($guids.Count) GUID(s) for $DistroName, $schemeName)"
            return
        }
        Write-Utf8NoBom $fragPath ($json + "`n")
        Remove-LegacyDuplicateFragment $fragDir $DistroName
        Write-RunLog "terminal" "ok" "fragment written: $fragPath (updates=$($guids -join ','))"
        Write-Host "  [ok] Windows Terminal fragment written: $fragPath" -ForegroundColor Green
    }

    function Ensure-WingetPackage([string]$Id, [string]$Label) {
        $wg = Get-Command winget.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if (-not $wg) {
            throw "umbra: winget is required to install $Label ($Id) but was not found on PATH."
        }
        if ($DryRunMode) {
            Write-Host "  [dry-run] winget install --id $Id --exact --source winget --silent"
            return
        }
        Write-Host "  Installing $Label ($Id) via winget..." -ForegroundColor Cyan
        Write-RunLog "winget" "start" "installing $Id"
        & $wg.Source install --id $Id --exact --source winget --silent --accept-package-agreements --accept-source-agreements
        if ($LASTEXITCODE -ne 0 -and $LASTEXITCODE -ne -1978335189) {
            Write-RunLog "winget" "fail" "$Id exited $LASTEXITCODE"
            throw "umbra: winget install $Id exited with code $LASTEXITCODE"
        }
        Write-RunLog "winget" "ok" "$Id installed"
        Refresh-SessionPath
    }

    function Run-PowerShell7Target([string]$ThemeKey, [string]$PromptKey = "eclipse", [string[]]$SelectedTools = @()) {
        Initialize-RunLog
        Write-RunLog "powershell" "start" "theme=$ThemeKey prompt=$PromptKey tools=$($SelectedTools.Count)"
        Write-Host "`n=== Umbra PowerShell 7 Setup (Native Windows) ===" -ForegroundColor Cyan
        $pwshCmd = Get-Command pwsh.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if (-not $pwshCmd) {
            Ensure-WingetPackage "Microsoft.PowerShell" "PowerShell 7"
            $pwshCmd = Get-Command pwsh.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        }
        $gitCmd = Get-Command git.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if (-not $gitCmd) {
            Ensure-WingetPackage "Git.Git" "Git"
            $gitCmd = Get-Command git.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        }

        $repoDir = $null
        if ($env:UMBRA_REPO_DIR -and (Test-Path -LiteralPath (Join-Path $env:UMBRA_REPO_DIR "config\powershell\bootstrap.ps1"))) {
            $repoDir = $env:UMBRA_REPO_DIR
        } elseif ($PSScriptRoot -and (Test-Path -LiteralPath (Join-Path $PSScriptRoot "config\powershell\bootstrap.ps1"))) {
            $repoDir = $PSScriptRoot
        } else {
            $repoDir = Join-Path $env:LOCALAPPDATA "umbra\repo"
            if ($DryRunMode) {
                Write-Host "  [dry-run] would clone/update https://github.com/$Repo.git -> $repoDir"
            } elseif (Test-Path -LiteralPath (Join-Path $repoDir ".git")) {
                Write-Host "  Updating local Umbra repo at $repoDir..." -ForegroundColor Cyan
                & $gitCmd.Source -C $repoDir pull --ff-only 2>$null
            } else {
                Write-Host "  Cloning https://github.com/$Repo.git -> $repoDir..." -ForegroundColor Cyan
                New-Item -ItemType Directory -Path (Split-Path -Parent $repoDir) -Force | Out-Null
                & $gitCmd.Source clone --depth 1 "https://github.com/$Repo.git" $repoDir
                if ($LASTEXITCODE -ne 0) { throw "umbra: git clone failed with exit code $LASTEXITCODE" }
            }
        }

        $bootstrap = Join-Path $repoDir "config\powershell\bootstrap.ps1"
        if ($DryRunMode) {
            $tInfo = if ($SelectedTools -and $SelectedTools.Count -gt 0) { " tools=$($SelectedTools -join ',')" } else { "" }
            Write-Host "  [dry-run] would run: pwsh -NoProfile -ExecutionPolicy Bypass -File `"$bootstrap`" -Theme $ThemeKey -Prompt $PromptKey$tInfo"
            return
        }
        if (-not $pwshCmd) {
            throw "umbra: pwsh.exe was not found after installation; open a new terminal and re-run."
        }
        # A Group Policy wins over -ExecutionPolicy: say so here instead of letting the bootstrap die
        # with a stack trace. Reading the policy runs no script, so no policy stops it.
        $gpo = @(& $pwshCmd.Source -NoLogo -NoProfile -NonInteractive -Command "'MachinePolicy','UserPolicy' | ForEach-Object { [string](Get-ExecutionPolicy -Scope `$_) }") |
            Where-Object { $_ -and $_ -ne "Undefined" } | Select-Object -First 1
        if ($gpo -eq "Restricted" -or $gpo -eq "AllSigned") {
            Write-RunLog "powershell" "fail" "Group Policy sets the execution policy to $gpo"
            Write-Host "`n  Your organization's Group Policy ($gpo) stops unsigned scripts, so PowerShell 7 can't load Umbra." -ForegroundColor Yellow
            Write-Host "  Nothing was changed. Ask your IT team to allow RemoteSigned for PowerShell 7, or run" -ForegroundColor Yellow
            Write-Host "  this installer again and choose a Linux distro: WSL is not affected." -ForegroundColor Yellow
            return
        }
        $bootArgs = @("-NoProfile", "-ExecutionPolicy", "Bypass", "-File", $bootstrap, "-Theme", $ThemeKey, "-Prompt", $PromptKey)
        if ($NoTerminalMode) { $bootArgs += "-SkipTerminalPatch" }
        if ($SelectedTools -and $SelectedTools.Count -gt 0) {
            $bootArgs += "-Tools"
            $bootArgs += ($SelectedTools -join ",")
        }
        & $pwshCmd.Source @bootArgs
        if ($LASTEXITCODE -ne 0) {
            Write-RunLog "powershell" "fail" "bootstrap exited $LASTEXITCODE"
            throw "umbra: PowerShell bootstrap exited with code $LASTEXITCODE"
        }
        Write-RunLog "powershell" "ok" "PowerShell 7 setup complete"
        Write-Host "`nUmbra PowerShell 7 is ready! Open a new PowerShell 7 tab in Windows Terminal." -ForegroundColor Green
        if ($script:RunLogPath) { Write-Host "  Log: $($script:RunLogPath)" -ForegroundColor DarkGray }
    }

    function Run-WslTarget([string]$Family, [string]$ThemeKey, [string]$PromptKey, [string]$RequestedName, [string]$RequestedMode, [string[]]$InstalledDistros) {
        Initialize-RunLog
        Write-RunLog "windows" "start" "family=$Family theme=$ThemeKey prompt=$PromptKey name=$RequestedName mode=$RequestedMode"
        Write-Host "`n=== Umbra WSL2 Setup ($Family / $ThemeKey / $PromptKey) ===" -ForegroundColor Cyan
        if (-not (Test-WslEnabled)) {
            if ($DryRunMode) {
                Write-Host "  [dry-run] WSL is off: would run elevated wsl.exe --install --no-distribution and request restart"
                return
            }
            Write-Host "  WSL is currently disabled. Launching elevated WSL installer..." -ForegroundColor Yellow
            $proc = Start-Process -FilePath "wsl.exe" -ArgumentList "--install", "--no-distribution" -Verb RunAs -Wait -PassThru
            if ($proc.ExitCode -ne 0) {
                Write-RunLog "wsl_enable" "fail" "exit $($proc.ExitCode)"
                throw "umbra: wsl.exe --install --no-distribution exited with code $($proc.ExitCode)"
            }
            Write-RunLog "wsl_enable" "ok" "restart required"
            Write-Host "`nRestart Windows; after signing back in, re-run the Umbra one-liner to finish WSL setup." -ForegroundColor Yellow
            return
        }

        $onlineId = Resolve-OnlineWslDistro $Family
        $exList = Find-ExistingDistros $Family $InstalledDistros
        $existing = if ($exList.Count -gt 0) { $exList[0] } else { $null }
        $distroName = if ($RequestedName) { $RequestedName } elseif ($env:UMBRA_DISTRO) { $env:UMBRA_DISTRO } elseif ($existing -and $RequestedMode -ne "new") { $existing } else { $onlineId }

        $needInstall = -not ($InstalledDistros -contains $distroName)
        if ($needInstall) {
            if ($DryRunMode) {
                Write-Host "  [dry-run] would install WSL distro: wsl.exe --install $onlineId --name $distroName --no-launch"
            } else {
                Write-Host "  Installing WSL2 distro '$distroName' ($onlineId)..." -ForegroundColor Cyan
                Write-RunLog "distro_install" "start" "$onlineId -> $distroName"
                & wsl.exe --install $onlineId --name $distroName --no-launch
                if ($LASTEXITCODE -ne 0) {
                    & wsl.exe --install -d $onlineId --no-launch
                    if ($LASTEXITCODE -ne 0) {
                        Write-RunLog "distro_install" "fail" "$onlineId exited $LASTEXITCODE"
                        throw "umbra: wsl.exe --install $onlineId exited with code $LASTEXITCODE"
                    }
                    $distroName = $onlineId
                }
                Write-RunLog "distro_install" "ok" "$distroName installed"
            }
        } else {
            Write-RunLog "distro_install" "skipped" "reusing $distroName"
            Write-Host "  [ok] Reusing existing WSL2 distro: $distroName" -ForegroundColor Green
        }

        if (-not $NoTerminalMode) {
            Deploy-WslTerminalFragment $distroName ("wsl.exe -d " + $distroName + " --cd ~") $ThemeKey
        }

        $installShUrl = "https://raw.githubusercontent.com/$Repo/main/install.sh"
        $envPrefix = "UMBRA_FROM_WINDOWS='1' UMBRA_DISTRO_NAME='$distroName' UMBRA_PROMPT='$PromptKey' "
        if ($env:UMBRA_REPO) { $envPrefix += "UMBRA_REPO='$($env:UMBRA_REPO)' " }
        if ($env:UMBRA_VERSION) { $envPrefix += "UMBRA_VERSION='$($env:UMBRA_VERSION)' " }
        if ($env:UMBRA_RELEASE_URL) {
            $wslRel = ConvertTo-WslReleaseUrl $env:UMBRA_RELEASE_URL
            $envPrefix += "UMBRA_RELEASE_URL='$wslRel' "
        }

        # The same text as bootstrapSh in cmd/umbra/setup_windows_flow.go, which explains it. It must
        # hold no double quote: Windows PowerShell 5.1 drops them on the way to wsl.exe (ADR 0042).
        $BootstrapSh = @'
set -e;
log=$(mktemp /tmp/umbra-bootstrap.XXXXXX); f=$(mktemp /tmp/umbra-install.XXXXXX);
trap 'rm -f $f' EXIT;
say() { if [ -t 1 ]; then printf '\r\033[K  '; printf '%s ' $*; fi; };
fail() { rc=$?; if [ -t 1 ]; then printf '\r\033[K'; fi;
printf '%s\n' 'umbra: this distro could not be prepared. The end of the log:' >&2; tail -n 20 $log >&2;
printf 'The whole log is %s, in the distro.\n' $log >&2; exit $rc; };
quiet() { $* </dev/null >>$log 2>&1 || fail; };
lacks() { for c in curl sudo awk tar gzip bash; do command -v $c >/dev/null 2>&1 || return 0; done; return 1; };
pkgs='curl gawk tar gzip bash ca-certificates sudo';
if lacks; then say Installing what setup needs ...;
if command -v pacman >/dev/null 2>&1; then quiet pacman-key --init; quiet pacman-key --populate archlinux; quiet pacman -Sy --noconfirm --needed $pkgs;
elif command -v dnf >/dev/null 2>&1; then quiet dnf install -y $pkgs;
elif command -v apt-get >/dev/null 2>&1; then export DEBIAN_FRONTEND=noninteractive; quiet apt-get update; quiet apt-get install -y $pkgs; unset DEBIAN_FRONTEND; fi; fi;
say Fetching the Umbra installer ...;
'@
        $handoff = ($BootstrapSh -replace '\r?\n', ' ') + " quiet curl -fsSL $installShUrl -o `$f; rm -f `$log; ${envPrefix}bash `$f setup --theme '$ThemeKey' --prompt '$PromptKey'"

        if ($DryRunMode) {
            Write-Host "  [dry-run] would launch Linux Corona TUI inside WSL '$distroName':"
            Write-Host "  [dry-run] wsl.exe -d $distroName -u root --exec /bin/sh -c `"$handoff`""
            return
        }

        Write-RunLog "handoff" "start" "launching inside $distroName"
        Write-HandoffCurtain $ThemeKey $distroName
        try {
            & wsl.exe -d $distroName -u root --exec /bin/sh -c $handoff
            $wslCode = $LASTEXITCODE
        } finally {
            if (-not $NoColor -and [Environment]::UserInteractive -and -not [Console]::IsOutputRedirected) {
                [Console]::Write("$ESC]111$BEL$ESC[0m")
            }
        }
        if ($wslCode -eq 130) {
            Write-RunLog "handoff" "skipped" "user exited (130)"
            if (-not $NoColor -and [Environment]::UserInteractive -and -not [Console]::IsOutputRedirected) {
                [Console]::Write("$ESC[2J$ESC[H")
            }
            Write-Host "Exiting Umbra without changes." -ForegroundColor DarkGray
            return
        }
        if ($wslCode -ne 0) {
            Write-RunLog "handoff" "fail" "exit $wslCode"
            Write-Host ""
            throw "umbra: WSL setup inside '$distroName' exited with code $wslCode"
        }
        Write-RunLog "handoff" "ok" "completed inside $distroName"
        if (-not $NoTerminalMode) {
            $chosenUser = Get-WslDefaultUser $distroName
            if ($chosenUser) {
                Deploy-WslTerminalFragment $distroName ("wsl.exe -d " + $distroName + " -u " + $chosenUser + " --cd ~") $ThemeKey
            }
        }
        Write-RunLog "distro_restart" "start" "Restart $distroName so your user and shell take effect"
        & wsl.exe --terminate $distroName
        if ($LASTEXITCODE -ne 0) {
            Write-RunLog "distro_restart" "fail" "exit $LASTEXITCODE"
            Write-Host "  [warn] Could not restart '$distroName' (exit $LASTEXITCODE). Run: wsl --terminate $distroName" -ForegroundColor Yellow
        } else {
            Write-RunLog "distro_restart" "ok" "Restart $distroName so your user and shell take effect"
            Write-Host "  [ok] Restart $distroName so your user and shell take effect" -ForegroundColor Green
        }
    }

    $installedDistros = Get-InstalledWslDistros
    $wslCaps = Get-WslCapabilities
    $psStatus = Get-UmbraPowerShellStatus
    $chosenTarget = if ($ParamDistro) { $ParamDistro.ToLowerInvariant() } elseif ($env:UMBRA_TARGET) { $env:UMBRA_TARGET.ToLowerInvariant() } else { "" }
    $chosenName = if ($ParamName) { $ParamName.Trim() } elseif ($env:UMBRA_DISTRO) { $env:UMBRA_DISTRO.Trim() } else { "" }
    $chosenMode = if ($chosenName) { "new" } else { "auto" }
    $chosenTheme = if ($ParamTheme) { $ParamTheme.ToLowerInvariant() } elseif ($env:UMBRA_THEME) { $env:UMBRA_THEME.ToLowerInvariant() } else { "umbra" }
    $chosenPrompt = if ($ParamPrompt) { $ParamPrompt.ToLowerInvariant() } elseif ($env:UMBRA_PROMPT) { $env:UMBRA_PROMPT.ToLowerInvariant() } else { "eclipse" }
    $chosenPsTools = @()
    if (-not $Palettes.ContainsKey($chosenTheme)) { $chosenTheme = "umbra" }
    if (@("eclipse", "zen", "capsule", "orbit") -notcontains $chosenPrompt) { $chosenPrompt = "eclipse" }

    if (-not $chosenTarget) {
        if (-not [Environment]::UserInteractive -or [Console]::IsInputRedirected) {
            throw "umbra: non-interactive session; pass -Distro or set `$env:UMBRA_TARGET = 'powershell'|'arch'|'ubuntu'|'fedora'."
        }
        $pick = Show-UmbraWizard $installedDistros $wslCaps $psStatus $chosenTheme $chosenPrompt
        if ($null -eq $pick) {
            Write-Host "Umbra setup cancelled." -ForegroundColor DarkGray
            return
        }
        $chosenTarget = $pick.Target
        $chosenTheme = $pick.Theme
        if ($pick.Prompt) { $chosenPrompt = $pick.Prompt }
        if ($pick.Name) { $chosenName = $pick.Name }
        if ($pick.Mode) { $chosenMode = $pick.Mode }
        if ($pick.DryRun) { $DryRunMode = $true }
        if ($pick.PsTools) { $chosenPsTools = $pick.PsTools }
    }

    switch ($chosenTarget) {
        "powershell" { Run-PowerShell7Target $chosenTheme $chosenPrompt $chosenPsTools }
        "arch"       { Run-WslTarget "arch"   $chosenTheme $chosenPrompt $chosenName $chosenMode $installedDistros }
        "ubuntu"     { Run-WslTarget "ubuntu" $chosenTheme $chosenPrompt $chosenName $chosenMode $installedDistros }
        "fedora"     { Run-WslTarget "fedora" $chosenTheme $chosenPrompt $chosenName $chosenMode $installedDistros }
        default      { throw "umbra: unknown target '$chosenTarget' (expected powershell, arch, ubuntu, or fedora)" }
    }
}

Invoke-UmbraWindowsInstaller -ParamDistro $Distro -ParamName $Name -ParamTheme $Theme -ParamPrompt $Prompt -ParamNoTerminal ([bool]$NoTerminal) -ParamDryRun ([bool]$DryRun)
