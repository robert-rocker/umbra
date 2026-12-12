# install.ps1: zero-signing Windows orchestrator for Umbra (PowerShell 5.1 & 7+).
# ASCII-only, no BOM: `irm | iex` executes it directly in memory with zero unsigned .exe binaries,
# passing Windows 11 Smart App Control using only Microsoft-signed pwsh, winget, and wsl.exe.
# Never modifies ExecutionPolicy and never calls `exit` (safe for `irm | iex`).
#
# Environment overrides (optional, for unattended / CI / local testing):
#   UMBRA_TARGET=powershell|arch|ubuntu|fedora  skip interactive picker
#   UMBRA_THEME=umbra|void|lux                  theme variant (default: umbra)
#   UMBRA_DISTRO=<name>                         WSL distro name to reuse or create
#   UMBRA_REPO=owner/name                       GitHub repo (default: robert-rocker/umbra)
#   UMBRA_REPO_DIR=<path>                       existing local Umbra repo for PowerShell bootstrap
#   UMBRA_VERSION=vX.Y.Z                        Linux release tag passed to WSL install.sh
#   UMBRA_RELEASE_URL=<url-or-path>             override Linux release base URL for WSL install.sh
#   UMBRA_NO_TERMINAL=1                         skip Windows Terminal fragment + Nerd Font
#   UMBRA_DRY_RUN=1                             print planned actions without modifying the machine
$ErrorActionPreference = "Stop"

function Invoke-UmbraWindowsInstaller {
    param([string[]]$ForwardArgs = @())

    $Repo = if ($env:UMBRA_REPO) { $env:UMBRA_REPO } else { "robert-rocker/umbra" }
    $DryRun = ($env:UMBRA_DRY_RUN -eq "1")
    $NoTerminal = ($env:UMBRA_NO_TERMINAL -eq "1")
    $ESC = [char]27
    $BEL = [char]7

    # Box-drawing and block glyphs generated from ASCII codepoints (keeps file 100% 7-bit ASCII).
    $CH_TL = [char]0x250F; $CH_TR = [char]0x2513; $CH_BL = [char]0x2517; $CH_BR = [char]0x251B
    $CH_HZ = [char]0x2501; $CH_VT = [char]0x2503; $CH_DIA = [char]0x25C6; $CH_BLK = [char]0x2588

    # Umbra design tokens (brand/tokens/umbra.json)
    $Palettes = @{
        umbra = @{
            Name = "Umbra"; Bg = "#0E0B1A"; Surf = "#171329"; Border = "#241E3D"
            Fg = "#E8E4F7"; Muted = "#8A84A8"; Accent = "#8F73FF"; Accent2 = "#FF4FAE"
            Info = "#2BE4FF"; Warn = "#FFC857"; Ok = "#3DF5A0"; Err = "#FF5C7A"
            BgRGB = "14;11;26"; SurfRGB = "23;19;41"; FgRGB = "232;228;247"; MutedRGB = "138;132;168"
            AccRGB = "143;115;255"; Acc2RGB = "255;79;174"; InfoRGB = "43;228;255"; WarnRGB = "255;200;87"; OkRGB = "61;245;160"
        }
        void = @{
            Name = "Umbra Void"; Bg = "#07060D"; Surf = "#0E0B1A"; Border = "#241E3D"
            Fg = "#E8E4F7"; Muted = "#8A84A8"; Accent = "#8F73FF"; Accent2 = "#FF4FAE"
            Info = "#2BE4FF"; Warn = "#FFC857"; Ok = "#3DF5A0"; Err = "#FF5C7A"
            BgRGB = "7;6;13"; SurfRGB = "14;11;26"; FgRGB = "232;228;247"; MutedRGB = "138;132;168"
            AccRGB = "143;115;255"; Acc2RGB = "255;79;174"; InfoRGB = "43;228;255"; WarnRGB = "255;200;87"; OkRGB = "61;245;160"
        }
        lux = @{
            Name = "Umbra Lux"; Bg = "#F7F5FE"; Surf = "#EAE7F8"; Border = "#D2CDE4"
            Fg = "#171329"; Muted = "#6A6486"; Accent = "#7050D9"; Accent2 = "#C90080"
            Info = "#027382"; Warn = "#886305"; Ok = "#067849"; Err = "#C7214D"
            BgRGB = "247;245;254"; SurfRGB = "234;231;248"; FgRGB = "23;19;41"; MutedRGB = "106;100;134"
            AccRGB = "112;80;217"; Acc2RGB = "201;0;128"; InfoRGB = "2;115;130"; WarnRGB = "136;99;5"; OkRGB = "6;120;73"
        }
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
                if ($clean -and $clean -notmatch '^docker-desktop') {
                    $list += $clean
                }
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

    function Find-ExistingDistro([string]$Family, [string[]]$Installed) {
        foreach ($d in $Installed) {
            if ($Family -eq "arch" -and $d -match 'arch') { return $d }
            if ($Family -eq "ubuntu" -and $d -match 'ubuntu') { return $d }
            if ($Family -eq "fedora" -and $d -match 'fedora') { return $d }
        }
        return $null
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

    function Get-TargetLogo([string]$TargetId) {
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
                    "                 -`                 "
                    "                .o+`                "
                    "               `ooo/                "
                    "              `+oooo:               "
                    "             `+oooooo:              "
                    "             -+oooooo+:             "
                    "           `/:-:++oooo+:            "
                    "          `/++++/+++++++:           "
                    "         `/++++++++++++++:          "
                    "        `/+++ooooooooooooo/`        "
                    "       ./ooosssso++osssssso+`       "
                    "      .oossssso-````/ossssss+`      "
                    "     -osssssso.      :ssssssso.     "
                    "    :osssssss/        osssso+++.    "
                    "   /ossssssss/        +ssssooo/-    "
                    " `/ossssso+/:-        -:/+osssso+-  "
                )
            }
            "ubuntu" {
                return @(
                    "                           ....     "
                    "            .',:clooo:  .:looooo:.  "
                    "         .;looooooooc  .oooooooooo' "
                    "      .;looooool:,''.  :ooooooooooc "
                    "     ;looool;.         'oooooooooo, "
                    "    ;clool'             .cooooooc.  "
                    "  .;clol:,.                        ."
                    " :ooooooooo,                       '"
                    "'ooooooooooo.                      l"
                    "'ooooooooool                       c"
                    " ,loooooooc.                       ."
                    "   .,;;;'.                         ;"
                    "    .cooooc.              ..',,'.  ."
                    "      ;ooooo:.           ;oooooooc. "
                    "       .coooooc,..      coooooooooo."
                    "         .:ooooooolc:. .ooooooooooo'"
                )
            }
            default {
                return @(
                    "            .',;::::;,'.            "
                    "        .';:cccccccccccc:;,.        "
                    "     .;cccccccccccccccccccccc;.     "
                    "   .:cccccccccccccccccccccccccc:.   "
                    "  ;cccccccccccccccccc:::ccccccccc;  "
                    " :cccccccccccccccc:'     .:ccccccc: "
                    ":cccccccccccccccc;   ;cc:  cccccccc:"
                    "cccccccccccccccc;   :ccccccccccccc: "
                    "cccccccc::cccccc'   ccccccccc:cccc: "
                    "cccccc:.    .:cc   .ccccccccc:cccc: "
                    "ccccc;  :cc:  'c   .cccccccccccccc: "
                    ":cccc:  cccc;  ;   .cccccccccccccc: "
                    " :cccc:  ':::     .cccccccccccccc:  "
                    "  ;cccccc:,....,:ccccccccccccccc;   "
                    "   .:cccccccccccccccccccccccccc:.   "
                    "     .';cccccccccccccccccccc;'.     "
                )
            }
        }
    }

    function Deploy-WindowsTerminalFragment([string]$ProfileName, [string]$Commandline, [string]$ThemeKey) {
        $p = $Palettes[$ThemeKey]
        $schemeName = $p.Name
        $fragDir = Join-Path $env:LOCALAPPDATA "Microsoft\Windows Terminal\Fragments\Umbra"
        $fragPath = Join-Path $fragDir "umbra.json"
        $doc = [ordered]@{
            profiles = @(
                [ordered]@{
                    name        = $ProfileName
                    commandline = $Commandline
                    colorScheme = $schemeName
                    useAcrylic  = $false
                    padding     = "0"
                    font        = [ordered]@{ face = "JetBrainsMono NF"; size = 11 }
                }
            )
            schemes = @(
                [ordered]@{
                    name = "Umbra"; background = "#0E0B1A"; foreground = "#E8E4F7"
                    cursorColor = "#2BE4FF"; selectionBackground = "#241E3D"
                    black = "#07060D"; red = "#FF5C7A"; green = "#3DF5A0"; yellow = "#FFC857"
                    blue = "#6C9BFF"; purple = "#8F73FF"; cyan = "#2BE4FF"; white = "#E8E4F7"
                    brightBlack = "#8A84A8"; brightRed = "#FF5C7A"; brightGreen = "#3DF5A0"; brightYellow = "#FFC857"
                    brightBlue = "#6C9BFF"; brightPurple = "#FF4FAE"; brightCyan = "#2BE4FF"; brightWhite = "#FFFFFF"
                },
                [ordered]@{
                    name = "Umbra Void"; background = "#07060D"; foreground = "#E8E4F7"
                    cursorColor = "#2BE4FF"; selectionBackground = "#241E3D"
                    black = "#07060D"; red = "#FF5C7A"; green = "#3DF5A0"; yellow = "#FFC857"
                    blue = "#6C9BFF"; purple = "#8F73FF"; cyan = "#2BE4FF"; white = "#E8E4F7"
                    brightBlack = "#8A84A8"; brightRed = "#FF5C7A"; brightGreen = "#3DF5A0"; brightYellow = "#FFC857"
                    brightBlue = "#6C9BFF"; brightPurple = "#FF4FAE"; brightCyan = "#2BE4FF"; brightWhite = "#FFFFFF"
                },
                [ordered]@{
                    name = "Umbra Lux"; background = "#F7F5FE"; foreground = "#171329"
                    cursorColor = "#027382"; selectionBackground = "#D2CDE4"
                    black = "#171329"; red = "#C7214D"; green = "#067849"; yellow = "#886305"
                    blue = "#3A65C3"; purple = "#7050D9"; cyan = "#027382"; white = "#6A6486"
                    brightBlack = "#6A6486"; brightRed = "#C7214D"; brightGreen = "#067849"; brightYellow = "#B68607"
                    brightBlue = "#3A65C3"; brightPurple = "#F646A6"; brightCyan = "#009CB0"; brightWhite = "#4A4165"
                }
            )
        }
        $json = $doc | ConvertTo-Json -Depth 10
        if ($DryRun) {
            Write-Host "  [dry-run] would write Windows Terminal fragment: $fragPath ($ProfileName, $schemeName)"
            return
        }
        Write-Utf8NoBom $fragPath ($json + "`n")
        Write-Host "  [ok] Windows Terminal fragment written: $fragPath" -ForegroundColor Green
    }

    function Ensure-WingetPackage([string]$Id, [string]$Label) {
        $wg = Get-Command winget.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if (-not $wg) {
            throw "umbra: winget is required to install $Label ($Id) but was not found on PATH."
        }
        if ($DryRun) {
            Write-Host "  [dry-run] winget install --id $Id --exact --source winget --silent"
            return
        }
        Write-Host "  Installing $Label ($Id) via winget..." -ForegroundColor Cyan
        & $wg.Source install --id $Id --exact --source winget --silent --accept-package-agreements --accept-source-agreements
        if ($LASTEXITCODE -ne 0 -and $LASTEXITCODE -ne -1978335189) {
            throw "umbra: winget install $Id exited with code $LASTEXITCODE"
        }
        Refresh-SessionPath
    }

    function Show-UmbraPicker([string[]]$InstalledDistros) {
        $targets = @(
            @{ Id = "powershell"; Label = "Umbra PowerShell 7 (Native Windows)"; Desc = "Fast modular pwsh 7 (<200 ms), Starship, zoxide, eza, bat, fzf/PSFzf, carapace, delta, WT theme." },
            @{ Id = "arch";       Label = "WSL2 - Arch Linux";   Desc = "Rolling, minimal Arch Linux inside WSL2 + full Bubble Tea Corona TUI setup." },
            @{ Id = "ubuntu";     Label = "WSL2 - Ubuntu LTS";   Desc = "Ubuntu 24.04 LTS inside WSL2 + full Bubble Tea Corona TUI setup." },
            @{ Id = "fedora";     Label = "WSL2 - Fedora";       Desc = "Recent upstream Fedora inside WSL2 + full Bubble Tea Corona TUI setup." }
        )
        $themes = @("umbra", "void", "lux")
        $cur = 0
        $themeIdx = 0
        if ($env:UMBRA_THEME -and $themes -contains $env:UMBRA_THEME.ToLowerInvariant()) {
            $themeIdx = [array]::IndexOf($themes, $env:UMBRA_THEME.ToLowerInvariant())
        }

        $enterAlt = "$ESC[?1049h$ESC[?25l"
        $leaveAlt = "$ESC]111$BEL$ESC[0m$ESC[?25h$ESC[?1049l"
        [Console]::Write($enterAlt)
        try {
            while ($true) {
                $tk = $themes[$themeIdx]
                $p = $Palettes[$tk]
                $W = [Math]::Max(80, [Console]::WindowWidth)
                $H = [Math]::Max(24, [Console]::WindowHeight)

                $bg = "$ESC[48;2;$($p.BgRGB)m"
                $surf = "$ESC[48;2;$($p.SurfRGB)m"
                $fg = "$ESC[38;2;$($p.FgRGB)m"
                $mut = "$ESC[38;2;$($p.MutedRGB)m"
                $acc = "$ESC[1;38;2;$($p.AccRGB)m"
                $acc2 = "$ESC[1;38;2;$($p.Acc2RGB)m"
                $inf = "$ESC[38;2;$($p.InfoRGB)m"
                $ok = "$ESC[1;38;2;$($p.OkRGB)m"
                $wrn = "$ESC[38;2;$($p.WarnRGB)m"
                $rst = "$ESC[0m"

                $sb = [System.Text.StringBuilder]::new()
                [void]$sb.Append("$ESC]11;$($p.Bg)$BEL$ESC[H$bg$fg")

                # Header row
                $hdrLeft = " $acc$CH_DIA UMBRA$rst$bg$mut // WINDOWS SETUP (ZERO-SIGNING)$rst$bg"
                $hdrRight = "$mut[$tk] $rst$bg"
                $padLen = [Math]::Max(1, $W - 39 - ($tk.Length + 3))
                [void]$sb.Append("$hdrLeft" + (" " * $padLen) + "$hdrRight`n")

                $rule = ([string]$CH_HZ) * ($W - 2)
                [void]$sb.Append("$acc$CH_TL$rule$CH_TR$rst`n")

                $selTarget = $targets[$cur]
                $logoLines = Get-TargetLogo $selTarget.Id
                $leftW = [Math]::Floor(($W - 4) * 0.56)
                $rightW = ($W - 4) - $leftW - 1
                $bodyH = [Math]::Max(16, $H - 4)

                $leftLines = [System.Collections.Generic.List[string]]::new()
                $leftLines.Add("$acc Choose your Umbra target$rst$surf")
                $leftLines.Add("$mut Zero unsigned .exe binaries - works with Smart App Control ON.$rst$surf")
                $leftLines.Add("")
                for ($i = 0; $i -lt $targets.Count; $i++) {
                    $t = $targets[$i]
                    $tag = ""
                    if ($t.Id -ne "powershell") {
                        $ex = Find-ExistingDistro $t.Id $InstalledDistros
                        if ($ex) { $tag = " [installed: $ex]" } else { $tag = " [new install]" }
                    }
                    $num = $i + 1
                    if ($i -eq $cur) {
                        $leftLines.Add("$acc2 > $num. $($t.Label)$ok$tag$rst$surf")
                        $leftLines.Add("$fg    $($t.Desc)$rst$surf")
                    } else {
                        $leftLines.Add("$fg   $num. $($t.Label)$mut$tag$rst$surf")
                        $leftLines.Add("$mut    $($t.Desc)$rst$surf")
                    }
                    $leftLines.Add("")
                }
                $leftLines.Add("$mut Theme: $acc$tk$rst$surf  $mut(press 't' to cycle umbra / void / lux)$rst$surf")
                $sw = "$acc$CH_BLK$CH_BLK $acc2$CH_BLK$CH_BLK $inf$CH_BLK$CH_BLK $wrn$CH_BLK$CH_BLK $ok$CH_BLK$CH_BLK$rst$surf"
                $leftLines.Add(" $sw")

                $rightLines = [System.Collections.Generic.List[string]]::new()
                $rightLines.Add("$inf LIVE PREVIEW // $($selTarget.Id.ToUpperInvariant())$rst$surf")
                $rightLines.Add("")
                $logoCol = switch ($selTarget.Id) {
                    "powershell" { $inf }
                    "arch"       { $inf }
                    "ubuntu"     { $acc2 }
                    default      { $acc }
                }
                foreach ($ll in $logoLines) {
                    $rightLines.Add(" $logoCol$ll$rst$surf")
                }

                for ($r = 0; $r -lt $bodyH; $r++) {
                    $lRaw = if ($r -lt $leftLines.Count) { $leftLines[$r] } else { "" }
                    $rRaw = if ($r -lt $rightLines.Count) { $rightLines[$r] } else { "" }
                    $lPlain = [regex]::Replace($lRaw, "$ESC\[[0-9;]*[A-Za-z]", "")
                    $rPlain = [regex]::Replace($rRaw, "$ESC\[[0-9;]*[A-Za-z]", "")
                    if ($lPlain.Length -gt $leftW) { $lRaw = $lPlain.Substring(0, $leftW); $lPlain = $lRaw }
                    if ($rPlain.Length -gt $rightW) { $rRaw = $rPlain.Substring(0, $rightW); $rPlain = $rRaw }
                    $lPad = " " * [Math]::Max(0, $leftW - $lPlain.Length)
                    $rPad = " " * [Math]::Max(0, $rightW - $rPlain.Length)
                    [void]$sb.Append("$acc$CH_VT$surf $lRaw$surf$lPad$mut|$surf$rRaw$surf$rPad $acc$CH_VT$rst`n")
                }

                [void]$sb.Append("$acc$CH_BL$rule$CH_BR$rst`n")
                $footer = " Up/Down or 1-4: select   Enter: install   t: theme ($tk)   q: quit"
                $fPad = " " * [Math]::Max(0, $W - $footer.Length)
                [void]$sb.Append("$bg$mut$footer$fPad$rst")

                [Console]::Write($sb.ToString())
                $k = [Console]::ReadKey($true)
                switch ($k.Key) {
                    "UpArrow"   { $cur = [Math]::Max(0, $cur - 1) }
                    "DownArrow" { $cur = [Math]::Min($targets.Count - 1, $cur + 1) }
                    "Enter"     { return @{ Target = $targets[$cur].Id; Theme = $tk } }
                    "Escape"    { return $null }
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
            }
        } finally {
            [Console]::Write($leaveAlt)
        }
    }

    function Run-PowerShell7Target([string]$ThemeKey) {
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
            if ($DryRun) {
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
        if ($DryRun) {
            Write-Host "  [dry-run] would run: pwsh -NoProfile -File `"$bootstrap`" (theme=$ThemeKey)"
            return
        }
        if (-not $pwshCmd) {
            throw "umbra: pwsh.exe was not found after installation; open a new terminal and re-run."
        }
        $bootArgs = @("-NoProfile", "-File", $bootstrap)
        if ($NoTerminal) { $bootArgs += "-SkipTerminalPatch" }
        & $pwshCmd.Source @bootArgs
        if ($LASTEXITCODE -ne 0) {
            throw "umbra: PowerShell bootstrap exited with code $LASTEXITCODE"
        }
        Write-Host "`nUmbra PowerShell 7 is ready! Open a new PowerShell 7 tab in Windows Terminal." -ForegroundColor Green
    }

    function Run-WslTarget([string]$Family, [string]$ThemeKey, [string[]]$InstalledDistros) {
        Write-Host "`n=== Umbra WSL2 Setup ($Family / $ThemeKey) ===" -ForegroundColor Cyan
        if (-not (Test-WslEnabled)) {
            if ($DryRun) {
                Write-Host "  [dry-run] WSL is off: would run elevated wsl.exe --install --no-distribution and request restart"
                return
            }
            Write-Host "  WSL is currently disabled. Launching elevated WSL installer..." -ForegroundColor Yellow
            $proc = Start-Process -FilePath "wsl.exe" -ArgumentList "--install", "--no-distribution" -Verb RunAs -Wait -PassThru
            if ($proc.ExitCode -ne 0) {
                throw "umbra: wsl.exe --install --no-distribution exited with code $($proc.ExitCode)"
            }
            Write-Host "`nRestart Windows; after signing back in, re-run the Umbra one-liner to finish WSL setup." -ForegroundColor Yellow
            return
        }

        $onlineMap = @{ arch = "archlinux"; ubuntu = "Ubuntu-24.04"; fedora = "FedoraLinux-42" }
        $onlineId = $onlineMap[$Family]
        $existing = Find-ExistingDistro $Family $InstalledDistros
        $distroName = if ($env:UMBRA_DISTRO) { $env:UMBRA_DISTRO } elseif ($existing) { $existing } else { $onlineId }

        $needInstall = -not ($InstalledDistros -contains $distroName)
        if ($needInstall) {
            if ($DryRun) {
                Write-Host "  [dry-run] would install WSL distro: wsl.exe --install $onlineId --name $distroName --no-launch"
            } else {
                Write-Host "  Installing WSL2 distro '$distroName' ($onlineId)..." -ForegroundColor Cyan
                & wsl.exe --install $onlineId --name $distroName --no-launch
                if ($LASTEXITCODE -ne 0) {
                    & wsl.exe --install -d $onlineId --no-launch
                    if ($LASTEXITCODE -ne 0) {
                        throw "umbra: wsl.exe --install $onlineId exited with code $LASTEXITCODE"
                    }
                    $distroName = $onlineId
                }
            }
        } else {
            Write-Host "  [ok] Reusing existing WSL2 distro: $distroName" -ForegroundColor Green
        }

        if (-not $NoTerminal) {
            Deploy-WindowsTerminalFragment ("Umbra - " + $distroName) ("wsl.exe -d " + $distroName + " --cd ~") $ThemeKey
        }

        $installShUrl = "https://raw.githubusercontent.com/$Repo/main/install.sh"
        $envPrefix = ""
        if ($env:UMBRA_REPO) { $envPrefix += "UMBRA_REPO='$($env:UMBRA_REPO)' " }
        if ($env:UMBRA_VERSION) { $envPrefix += "UMBRA_VERSION='$($env:UMBRA_VERSION)' " }
        if ($env:UMBRA_RELEASE_URL) {
            $wslRel = ConvertTo-WslReleaseUrl $env:UMBRA_RELEASE_URL
            $envPrefix += "UMBRA_RELEASE_URL='$wslRel' "
        }

        $prep = ""
        if ($Family -eq "arch") {
            $prep = "if ! command -v curl >/dev/null 2>&1 || ! command -v sudo >/dev/null 2>&1; then pacman-key --init && pacman-key --populate archlinux && pacman -Sy --noconfirm --needed curl bash ca-certificates sudo; fi; "
        }
        $handoff = "set -e; ${prep}f=`$(mktemp); curl -fsSL '$installShUrl' -o `$f; ${envPrefix}bash `$f setup --theme '$ThemeKey'"

        if ($DryRun) {
            Write-Host "  [dry-run] would launch Linux Corona TUI inside WSL '$distroName':"
            Write-Host "  [dry-run] wsl.exe -d $distroName -u root -- sh -c `"$handoff`""
            return
        }

        Write-Host "  Handing off to Umbra Linux Corona TUI inside '$distroName'..." -ForegroundColor Cyan
        & wsl.exe -d $distroName -u root -- sh -c $handoff
        if ($LASTEXITCODE -ne 0) {
            throw "umbra: WSL setup inside '$distroName' exited with code $LASTEXITCODE"
        }
    }

    $installedDistros = Get-InstalledWslDistros
    $chosenTarget = if ($env:UMBRA_TARGET) { $env:UMBRA_TARGET.ToLowerInvariant() } else { "" }
    $chosenTheme = if ($env:UMBRA_THEME) { $env:UMBRA_THEME.ToLowerInvariant() } else { "umbra" }
    if (-not $Palettes.ContainsKey($chosenTheme)) { $chosenTheme = "umbra" }

    if (-not $chosenTarget) {
        if (-not [Environment]::UserInteractive -or [Console]::IsInputRedirected) {
            throw "umbra: non-interactive session; set `$env:UMBRA_TARGET = 'powershell'|'arch'|'ubuntu'|'fedora'."
        }
        $pick = Show-UmbraPicker $installedDistros
        if ($null -eq $pick) {
            Write-Host "Umbra setup cancelled." -ForegroundColor DarkGray
            return
        }
        $chosenTarget = $pick.Target
        $chosenTheme = $pick.Theme
    }

    switch ($chosenTarget) {
        "powershell" { Run-PowerShell7Target $chosenTheme }
        "arch"       { Run-WslTarget "arch"   $chosenTheme $installedDistros }
        "ubuntu"     { Run-WslTarget "ubuntu" $chosenTheme $installedDistros }
        "fedora"     { Run-WslTarget "fedora" $chosenTheme $installedDistros }
        default      { throw "umbra: unknown UMBRA_TARGET '$chosenTarget' (expected powershell, arch, ubuntu, or fedora)" }
    }
}

Invoke-UmbraWindowsInstaller -ForwardArgs $args
