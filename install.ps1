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

    # Box-drawing & block glyphs via ASCII codepoints (keeps file 100% 7-bit ASCII, zero BOM).
    $H_TL = [char]0x250F; $H_TR = [char]0x2513; $H_BL = [char]0x2517; $H_BR = [char]0x251B
    $H_HZ = [char]0x2501; $H_VT = [char]0x2503
    $L_TL = [char]0x250C; $L_TR = [char]0x2510; $L_BL = [char]0x2514; $L_BR = [char]0x2518
    $L_HZ = [char]0x2500; $L_VT = [char]0x2502
    $C_DIA = [char]0x25C6; $C_DOT = [char]0x00B7; $C_BLK = [char]0x2588
    $B_F = [string][char]0x2588; $B_D = [string][char]0x2584; $B_U = [string][char]0x2580
    $S_V = [string][char]0x2551; $S_H = [string][char]0x2550; $S_TR = [string][char]0x2557
    $S_TL = [string][char]0x2554; $S_BL = [string][char]0x255A; $S_BR = [string][char]0x255D

    # Umbra design tokens (brand/tokens/umbra.json)
    $Palettes = @{
        umbra = @{
            Name = "Umbra"; Bg = "#0E0B1A"; Surf = "#0E0B1A"; Border = "#241E3D"
            BgRGB = "14;11;26"; SurfRGB = "14;11;26"; SelRGB = "36;30;61"; BrdRGB = "143;115;255"
            FgRGB = "232;228;247"; MutedRGB = "138;132;168"
            AccRGB = "143;115;255"; Acc2RGB = "255;79;174"; InfoRGB = "43;228;255"
            WarnRGB = "255;200;87"; OkRGB = "61;245;160"
            C0 = @(143, 115, 255); C1 = @(255, 79, 174); C2 = @(255, 200, 87)
        }
        void = @{
            Name = "Umbra Void"; Bg = "#07060D"; Surf = "#07060D"; Border = "#241E3D"
            BgRGB = "7;6;13"; SurfRGB = "7;6;13"; SelRGB = "36;30;61"; BrdRGB = "143;115;255"
            FgRGB = "232;228;247"; MutedRGB = "138;132;168"
            AccRGB = "143;115;255"; Acc2RGB = "255;79;174"; InfoRGB = "43;228;255"
            WarnRGB = "255;200;87"; OkRGB = "61;245;160"
            C0 = @(143, 115, 255); C1 = @(255, 79, 174); C2 = @(255, 200, 87)
        }
        lux = @{
            Name = "Umbra Lux"; Bg = "#F7F5FE"; Surf = "#F7F5FE"; Border = "#D2CDE4"
            BgRGB = "247;245;254"; SurfRGB = "247;245;254"; SelRGB = "210;205;228"; BrdRGB = "112;80;217"
            FgRGB = "23;19;41"; MutedRGB = "106;100;134"
            AccRGB = "112;80;217"; Acc2RGB = "201;0;128"; InfoRGB = "2;115;130"
            WarnRGB = "136;99;5"; OkRGB = "6;120;73"
            C0 = @(112, 80, 217); C1 = @(201, 0, 128); C2 = @(136, 99, 5)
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

    function Resolve-OnlineWslDistro([string]$Family) {
        $fallback = @{ arch = "archlinux"; ubuntu = "Ubuntu-24.04"; fedora = "FedoraLinux-44" }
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

    function Get-CoronaRgb([hashtable]$Pal, [double]$T) {
        $u = $T - [Math]::Floor($T)
        if ($u -gt 0.5) { $u = (1.0 - $u) * 2.0 } else { $u = $u * 2.0 }
        if ($u -le 0.5) {
            $k = $u * 2.0; $a = $Pal.C0; $b = $Pal.C1
        } else {
            $k = ($u - 0.5) * 2.0; $a = $Pal.C1; $b = $Pal.C2
        }
        $r = [int]($a[0] + ($b[0] - $a[0]) * $k)
        $g = [int]($a[1] + ($b[1] - $a[1]) * $k)
        $bl = [int]($a[2] + ($b[2] - $a[2]) * $k)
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

    function Get-UmbraWordmarkLines([bool]$IncludeEclipse) {
        $word = @(
            "$B_F$B_F$S_TR   $B_F$B_F$S_TR$B_F$B_F$B_F$S_TR   $B_F$B_F$B_F$S_TR$B_F$B_F$B_F$B_F$B_F$B_F$S_TR $B_F$B_F$B_F$B_F$B_F$B_F$S_TR  $B_F$B_F$B_F$B_F$B_F$S_TR "
            "$B_F$B_F$S_V   $B_F$B_F$S_V$B_F$B_F$B_F$B_F$S_TR $B_F$B_F$B_F$B_F$S_V$B_F$B_F$S_TL$S_H$S_H$B_F$B_F$S_TR$B_F$B_F$S_TL$S_H$S_H$B_F$B_F$S_TR$B_F$B_F$S_TL$S_H$S_H$B_F$B_F$S_TR"
            "$B_F$B_F$S_V   $B_F$B_F$S_V$B_F$B_F$S_TL$B_F$B_F$B_F$B_F$S_TL$B_F$B_F$S_V$B_F$B_F$B_F$B_F$B_F$B_F$S_TL$S_BR$B_F$B_F$B_F$B_F$B_F$B_F$S_TL$S_BR$B_F$B_F$B_F$B_F$B_F$B_F$B_F$S_V"
            "$B_F$B_F$S_V   $B_F$B_F$S_V$B_F$B_F$S_V$S_BL$B_F$B_F$S_TL$S_BR$B_F$B_F$S_V$B_F$B_F$S_TL$S_H$S_H$B_F$B_F$S_TR$B_F$B_F$S_TL$S_H$S_H$B_F$B_F$S_TR$B_F$B_F$S_TL$S_H$S_H$B_F$B_F$S_V"
            "$S_BL$B_F$B_F$B_F$B_F$B_F$B_F$S_TL$S_BR$B_F$B_F$S_V $S_BL$S_H$S_BR $B_F$B_F$S_V$B_F$B_F$B_F$B_F$B_F$B_F$S_TL$S_BR$B_F$B_F$S_V  $B_F$B_F$S_V$B_F$B_F$S_V  $B_F$B_F$S_V"
            " $S_BL$S_H$S_H$S_H$S_H$S_H$S_BR $S_BL$S_H$S_BR     $S_BL$S_H$S_BR$S_BL$S_H$S_H$S_H$S_H$S_H$S_BR $S_BL$S_H$S_BR  $S_BL$S_H$S_BR$S_BL$S_H$S_BR  $S_BL$S_H$S_BR"
        )
        if (-not $IncludeEclipse) { return $word }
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
            ""
        )
        return @($ecl + $word)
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

    # Renders a flush W x H panel (array of H strings) with inline title in top border.
    function Build-Panel([hashtable]$Pal, [string]$Title, [string[]]$Lines, [int]$W, [int]$H, [bool]$Focused, [int]$Frame, [string]$AccentRgb = "") {
        if ($W -lt 12) { $W = 12 }
        if ($H -lt 4) { $H = 4 }
        $innerW = $W - 2
        $innerH = $H - 2
        $bg = "$ESC[48;2;$($Pal.BgRGB)m"
        $surf = "$ESC[48;2;$($Pal.SurfRGB)m"
        $brdRgb = if ($AccentRgb) { $AccentRgb } else { $Pal.BrdRGB }
        $brd = "$ESC[38;2;${brdRgb}m"
        $titleCol = "$ESC[1;38;2;${brdRgb}m"
        $acc = "$ESC[1;38;2;$($Pal.AccRGB)m"
        $rst = "$ESC[0m"
        $phase = ($Frame % 48) / 48.0

        $tl = if ($Focused) { $H_TL } else { $L_TL }
        $tr = if ($Focused) { $H_TR } else { $L_TR }
        $bl = if ($Focused) { $H_BL } else { $L_BL }
        $br = if ($Focused) { $H_BR } else { $L_BR }
        $hz = if ($Focused) { $H_HZ } else { $L_HZ }
        $vt = if ($Focused) { $H_VT } else { $L_VT }

        $rows = [System.Collections.Generic.List[string]]::new($H)

        # Top border with inline title
        $titleTxt = if ($Title) { " $Title " } else { "" }
        if ($titleTxt.Length -gt ($innerW - 2)) { $titleTxt = $titleTxt.Substring(0, [Math]::Max(0, $innerW - 2)) }
        $top = [System.Text.StringBuilder]::new()
        if ($Focused) {
            $cStart = Get-CoronaRgb $Pal $phase
            $cEnd   = Get-CoronaRgb $Pal ($phase + 0.45)
            [void]$top.Append("$surf$ESC[38;2;${cStart}m$tl")
            $x = 1
            if ($titleTxt -and $innerW -ge 4) {
                [void]$top.Append("$hz$acc$titleTxt")
                $x += 1 + $titleTxt.Length
            }
            $rem = $innerW - $x + 1
            if ($rem -gt 0) {
                $seg = [Math]::Max(1, [Math]::Floor($rem / 8))
                for ($i = 0; $i -lt $rem; $i++) {
                    if ($i % $seg -eq 0) {
                        $t = $phase + (($x + $i) / [double][Math]::Max(1, $W - 1)) * 0.55
                        $rgb = Get-CoronaRgb $Pal $t
                        [void]$top.Append("$ESC[38;2;${rgb}m")
                    }
                    [void]$top.Append($hz)
                }
            }
            [void]$top.Append("$ESC[38;2;${cEnd}m$tr$rst")
        } else {
            [void]$top.Append("$surf$brd$tl")
            $x = 1
            if ($titleTxt -and $innerW -ge 4) {
                [void]$top.Append("$hz$titleCol$titleTxt$rst$surf$brd")
                $x += 1 + $titleTxt.Length
            }
            $rem = [Math]::Max(0, $innerW - $x + 1)
            [void]$top.Append(([string]$hz) * $rem)
            [void]$top.Append("$tr$rst")
        }
        $rows.Add($top.ToString())

        # Body rows
        for ($r = 0; $r -lt $innerH; $r++) {
            $content = if ($r -lt $Lines.Count) { $Lines[$r] } else { "" }
            $vis = Get-PlainLen $content
            if ($vis -gt $innerW) {
                $plain = [regex]::Replace($content, "$ESC\[[0-9;?]*[A-Za-z]", "")
                $content = "$surf$ESC[38;2;$($Pal.FgRGB)m" + $plain.Substring(0, $innerW)
                $vis = $innerW
            }
            $pad = if ($vis -lt $innerW) { "$surf" + (" " * ($innerW - $vis)) } else { "" }
            if ($Focused) {
                $ny = ($r + 1) / [double][Math]::Max(1, $H - 1)
                $lc = Get-CoronaRgb $Pal ($phase + $ny * 0.35)
                $rc = Get-CoronaRgb $Pal ($phase + 0.55 + $ny * 0.35)
                $rows.Add("$surf$ESC[38;2;${lc}m$vt$surf$content$pad$surf$ESC[38;2;${rc}m$vt$rst")
            } else {
                $rows.Add("$surf$brd$vt$surf$content$pad$surf$brd$vt$rst")
            }
        }

        # Bottom border
        $bot = [System.Text.StringBuilder]::new()
        if ($Focused) {
            $cBL = Get-CoronaRgb $Pal ($phase + 0.35)
            $cBR = Get-CoronaRgb $Pal ($phase + 0.85)
            [void]$bot.Append("$surf$ESC[38;2;${cBL}m$bl")
            $seg = [Math]::Max(1, [Math]::Floor($innerW / 8))
            for ($i = 0; $i -lt $innerW; $i++) {
                if ($i % $seg -eq 0) {
                    $t = $phase + 0.35 + (($i + 1) / [double][Math]::Max(1, $W - 1)) * 0.50
                    $rgb = Get-CoronaRgb $Pal $t
                    [void]$bot.Append("$ESC[38;2;${rgb}m")
                }
                [void]$bot.Append($hz)
            }
            [void]$bot.Append("$ESC[38;2;${cBR}m$br$rst")
        } else {
            [void]$bot.Append("$surf$brd$bl" + (([string]$hz) * $innerW) + "$br$rst")
        }
        $rows.Add($bot.ToString())
        return ,$rows.ToArray()
    }

    function Render-HeroScreen([hashtable]$Pal, [string]$ThemeKey, [int]$W, [int]$H, [int]$Frame) {
        $bg = "$ESC[48;2;$($Pal.BgRGB)m"
        $surf = "$ESC[48;2;$($Pal.SurfRGB)m"
        $sel = "$ESC[48;2;$($Pal.SelRGB)m"
        $fg = "$ESC[38;2;$($Pal.FgRGB)m"
        $fgBold = "$ESC[1;38;2;$($Pal.FgRGB)m"
        $mut = "$ESC[38;2;$($Pal.MutedRGB)m"
        $acc = "$ESC[1;38;2;$($Pal.AccRGB)m"
        $acc2 = "$ESC[1;38;2;$($Pal.Acc2RGB)m"
        $inf = "$ESC[38;2;$($Pal.InfoRGB)m"
        $wrn = "$ESC[38;2;$($Pal.WarnRGB)m"
        $ok = "$ESC[1;38;2;$($Pal.OkRGB)m"
        $rst = "$ESC[0m"

        $innerW = [Math]::Max(20, $W - 2)
        $innerH = [Math]::Max(10, $H - 3)
        $showEclipse = ($H -ge 30 -and $W -ge 54)
        $logo = Get-UmbraWordmarkLines $showEclipse
        $phase = ($Frame % 60) / 60.0

        $centerLines = [System.Collections.Generic.List[string]]::new()
        for ($i = 0; $i -lt $logo.Count; $i++) {
            $t = $phase + ($i / [double][Math]::Max(1, $logo.Count)) * 0.65
            $rgb = Get-CoronaRgb $Pal $t
            $centerLines.Add("$ESC[1;38;2;${rgb}m$($logo[$i])$rst$surf")
        }
        $centerLines.Add("")
        $centerLines.Add("$fgBold Dark by default. Sharp by design.$rst$surf")
        $centerLines.Add("")
        $desc1 = Wrap-Text "Cross-OS developer environment engine for Windows PowerShell 7 and WSL2." ([Math]::Min(74, $innerW - 6))
        foreach ($dl in $desc1) { $centerLines.Add("$mut$dl$rst$surf") }
        $desc2 = Wrap-Text "Zero unsigned binaries  $C_DOT  Fast <160 ms shell  $C_DOT  One palette everywhere." ([Math]::Min(74, $innerW - 6))
        foreach ($dl in $desc2) { $centerLines.Add("$inf$dl$rst$surf") }
        $centerLines.Add("")
        $sw = "$acc$C_BLK$C_BLK $acc2$C_BLK$C_BLK $inf$C_BLK$C_BLK $wrn$C_BLK$C_BLK $ok$C_BLK$C_BLK$rst$surf  $mut[$ThemeKey]$rst$surf"
        $centerLines.Add($sw)
        $centerLines.Add("")
        $cta = "$sel$acc2  [ Enter ] Start Setup  $rst$surf"
        $centerLines.Add($cta)

        # Center vertically & horizontally inside panel
        $panelLines = [System.Collections.Generic.List[string]]::new()
        $topPad = [Math]::Max(0, [Math]::Floor(($innerH - $centerLines.Count) / 2))
        for ($i = 0; $i -lt $topPad; $i++) { $panelLines.Add("") }
        foreach ($cl in $centerLines) {
            $vis = Get-PlainLen $cl
            $lp = [Math]::Max(0, [Math]::Floor(($innerW - $vis) / 2))
            $panelLines.Add((" " * $lp) + $cl)
        }

        $panelRows = Build-Panel $Pal "UMBRA // SETUP" $panelLines.ToArray() $W ($H - 1) $true $Frame

        $sb = [System.Text.StringBuilder]::new()
        [void]$sb.Append("$ESC]11;$($Pal.Bg)$BEL")
        for ($r = 0; $r -lt $panelRows.Count; $r++) {
            [void]$sb.Append("$ESC[$($r + 1);1H$($panelRows[$r])")
        }
        $footer = " Enter / Space: start   t: theme ($ThemeKey)   q: quit"
        if ($footer.Length -gt $W) { $footer = $footer.Substring(0, $W) }
        $fPad = " " * [Math]::Max(0, $W - $footer.Length)
        [void]$sb.Append("$ESC[$H;1H$bg$mut$footer$fPad$rst")
        return $sb.ToString()
    }

    function Render-TargetScreen([hashtable]$Pal, [string]$ThemeKey, [array]$Targets, [int]$Cur, [string[]]$InstalledDistros, [int]$W, [int]$H, [int]$Frame) {
        $bg = "$ESC[48;2;$($Pal.BgRGB)m"
        $surf = "$ESC[48;2;$($Pal.SurfRGB)m"
        $sel = "$ESC[48;2;$($Pal.SelRGB)m"
        $fg = "$ESC[38;2;$($Pal.FgRGB)m"
        $fgBold = "$ESC[1;38;2;$($Pal.FgRGB)m"
        $mut = "$ESC[38;2;$($Pal.MutedRGB)m"
        $acc = "$ESC[1;38;2;$($Pal.AccRGB)m"
        $acc2 = "$ESC[1;38;2;$($Pal.Acc2RGB)m"
        $inf = "$ESC[38;2;$($Pal.InfoRGB)m"
        $wrn = "$ESC[38;2;$($Pal.WarnRGB)m"
        $ok = "$ESC[1;38;2;$($Pal.OkRGB)m"
        $rst = "$ESC[0m"

        $sb = [System.Text.StringBuilder]::new()
        [void]$sb.Append("$ESC]11;$($Pal.Bg)$BEL")

        # Row 1: Flush header bar
        $hdrL = " $acc$C_DIA UMBRA$rst$bg$mut // SETUP$rst$bg  $inf$($Pal.Name)$rst$bg"
        $hdrR = "$mut" + "Step 1/1 $C_DOT [$ThemeKey] $rst$bg"
        $gap = [Math]::Max(1, $W - (Get-PlainLen $hdrL) - (Get-PlainLen $hdrR))
        [void]$sb.Append("$ESC[1;1H$bg$hdrL" + (" " * $gap) + "$hdrR$rst")

        $mainH = [Math]::Max(10, $H - 2)
        $split = ($W -ge 96)
        $leftW = if ($split) { [Math]::Floor($W * 0.54) } else { $W }
        $rightW = $W - $leftW
        $leftInner = [Math]::Max(20, $leftW - 2)

        # Build left panel content with proper word-wrapping
        $leftLines = [System.Collections.Generic.List[string]]::new()
        $leftLines.Add("")
        $leftLines.Add(" $acc Choose your Umbra target$rst$surf")
        $leftLines.Add(" $mut Zero unsigned .exe binaries $C_DOT Smart App Control safe$rst$surf")
        $leftLines.Add("")

        for ($i = 0; $i -lt $Targets.Count; $i++) {
            $t = $Targets[$i]
            $tag = ""
            if ($t.Id -ne "powershell") {
                $ex = Find-ExistingDistro $t.Id $InstalledDistros
                $tag = if ($ex) { " [installed: $ex]" } else { " [new install]" }
            }
            $num = $i + 1
            if ($i -eq $Cur) {
                $rowTxt = " > $num. $($t.Label)$tag"
                $pad = " " * [Math]::Max(0, $leftInner - $rowTxt.Length)
                $leftLines.Add("$sel$acc2 > $num. $($t.Label)$ok$tag$sel$pad$rst$surf")
                foreach ($dl in (Wrap-Text $t.Desc ($leftInner - 6))) {
                    $leftLines.Add("     $fg$dl$rst$surf")
                }
            } else {
                $leftLines.Add("   $fgBold$num. $($t.Label)$mut$tag$rst$surf")
                foreach ($dl in (Wrap-Text $t.Desc ($leftInner - 6))) {
                    $leftLines.Add("     $mut$dl$rst$surf")
                }
            }
            $leftLines.Add("")
        }
        $sw = " $acc$C_BLK$C_BLK $acc2$C_BLK$C_BLK $inf$C_BLK$C_BLK $wrn$C_BLK$C_BLK $ok$C_BLK$C_BLK$rst$surf  $mut" + "Theme: $acc$ThemeKey$rst$surf $mut(t to cycle)$rst$surf"
        $leftLines.Add($sw)

        $leftRows = Build-Panel $Pal "TARGET" $leftLines.ToArray() $leftW $mainH $true $Frame

        if ($split) {
            $selT = $Targets[$Cur]
            $rightInner = [Math]::Max(20, $rightW - 2)
            $logo = Get-TargetLogo $selT.Id
            $logoRgb = switch ($selT.Id) {
                "powershell" { $Pal.InfoRGB }
                "arch"       { $Pal.InfoRGB }
                "ubuntu"     { $Pal.Acc2RGB }
                default      { $Pal.AccRGB }
            }
            $logoCol = "$ESC[1;38;2;${logoRgb}m"
            $logoMaxW = 0
            foreach ($ll in $logo) { if ($ll.Length -gt $logoMaxW) { $logoMaxW = $ll.Length } }
            $blockPad = [Math]::Max(1, [Math]::Floor(($rightInner - $logoMaxW) / 2))

            $rContent = [System.Collections.Generic.List[string]]::new()
            foreach ($ll in $logo) {
                $rContent.Add((" " * $blockPad) + "$logoCol$ll$rst$surf")
            }
            $rContent.Add("")
            $metaTitle = $selT.PreviewTitle
            $mp = [Math]::Max(1, [Math]::Floor(($rightInner - $metaTitle.Length) / 2))
            $rContent.Add((" " * $mp) + "$logoCol$metaTitle$rst$surf")
            $rContent.Add("")
            foreach ($b in $selT.Bullets) {
                foreach ($bl in (Wrap-Text ($C_DOT + " " + $b) ($rightInner - 6))) {
                    $bp = [Math]::Max(1, [Math]::Floor(($rightInner - $bl.Length) / 2))
                    $rContent.Add((" " * $bp) + "$mut$bl$rst$surf")
                }
            }

            $rightLines = [System.Collections.Generic.List[string]]::new()
            $rTopPad = [Math]::Max(0, [Math]::Floor((($mainH - 2) - $rContent.Count) / 2))
            for ($i = 0; $i -lt $rTopPad; $i++) { $rightLines.Add("") }
            foreach ($rc in $rContent) { $rightLines.Add($rc) }

            $rightRows = Build-Panel $Pal ("LIVE PREVIEW // " + $selT.Id.ToUpperInvariant()) $rightLines.ToArray() $rightW $mainH $false $Frame $logoRgb
            for ($r = 0; $r -lt $mainH; $r++) {
                [void]$sb.Append("$ESC[$($r + 2);1H$($leftRows[$r])$($rightRows[$r])")
            }
        } else {
            for ($r = 0; $r -lt $mainH; $r++) {
                [void]$sb.Append("$ESC[$($r + 2);1H$($leftRows[$r])")
            }
        }

        # Bottom row: Footer bar (no trailing newline!)
        $footer = " Up/Down or 1-4: select   Enter: install   Esc: cover   t: theme ($ThemeKey)   q: quit"
        if ($footer.Length -gt $W) { $footer = $footer.Substring(0, $W) }
        $fPad = " " * [Math]::Max(0, $W - $footer.Length)
        [void]$sb.Append("$ESC[$H;1H$bg$mut$footer$fPad$rst")
        return $sb.ToString()
    }

    function Show-UmbraPicker([string[]]$InstalledDistros) {
        $targets = @(
            @{
                Id = "powershell"; Label = "Umbra PowerShell 7 (Native Windows)"
                Desc = "Fast modular pwsh 7 (<160 ms), Starship, zoxide, eza, bat, fzf/PSFzf, carapace, delta, and Windows Terminal theme."
                PreviewTitle = "Native Windows PowerShell 7"
                Bullets = @("Startup < 160 ms (single-file bundle + OnIdle)", "17 upstream winget CLIs + JetBrainsMono NF", "PSReadLine Emacs + Umbra palette everywhere")
            },
            @{
                Id = "arch"; Label = "WSL2 - Arch Linux"
                Desc = "Rolling, minimal Arch Linux inside WSL2 with Windows Terminal fragment and full Bubble Tea Corona TUI."
                PreviewTitle = "WSL2 Arch Linux + Corona TUI"
                Bullets = @("Auto-enables WSL2 and installs or reuses Arch", "Writes Umbra Windows Terminal profile fragment", "Launches full Linux ELF Corona TUI inside WSL")
            },
            @{
                Id = "ubuntu"; Label = "WSL2 - Ubuntu LTS"
                Desc = "Ubuntu 24.04 LTS inside WSL2 with Windows Terminal fragment and full Bubble Tea Corona TUI."
                PreviewTitle = "WSL2 Ubuntu LTS + Corona TUI"
                Bullets = @("Auto-enables WSL2 and installs or reuses Ubuntu", "Writes Umbra Windows Terminal profile fragment", "Launches full Linux ELF Corona TUI inside WSL")
            },
            @{
                Id = "fedora"; Label = "WSL2 - Fedora"
                Desc = "Recent upstream Fedora inside WSL2 with Windows Terminal fragment and full Bubble Tea Corona TUI."
                PreviewTitle = "WSL2 Fedora + Corona TUI"
                Bullets = @("Auto-enables WSL2 and installs or reuses Fedora", "Writes Umbra Windows Terminal profile fragment", "Launches full Linux ELF Corona TUI inside WSL")
            }
        )
        $themes = @("umbra", "void", "lux")
        $screen = "hero"
        $cur = 0
        $themeIdx = 0
        if ($env:UMBRA_THEME -and $themes -contains $env:UMBRA_THEME.ToLowerInvariant()) {
            $themeIdx = [array]::IndexOf($themes, $env:UMBRA_THEME.ToLowerInvariant())
        }

        $enterAlt = "$ESC[?1049h$ESC[?25l$ESC[2J"
        $leaveAlt = "$ESC]111$BEL$ESC[0m$ESC[?25h$ESC[?1049l"
        [Console]::Write($enterAlt)
        try {
            $lastW = -1; $lastH = -1; $frame = 0; $dirty = $true
            $lastAnim = [System.Diagnostics.Stopwatch]::StartNew()

            while ($true) {
                $W = [Math]::Max(40, [Console]::WindowWidth)
                $H = [Math]::Max(18, [Console]::WindowHeight)
                if ($W -ne $lastW -or $H -ne $lastH) {
                    $lastW = $W; $lastH = $H
                    [Console]::Write("$ESC[2J$ESC[H")
                    $dirty = $true
                }

                if ($dirty) {
                    $tk = $themes[$themeIdx]
                    $pal = $Palettes[$tk]
                    $out = if ($screen -eq "hero") {
                        Render-HeroScreen $pal $tk $W $H $frame
                    } else {
                        Render-TargetScreen $pal $tk $targets $cur $InstalledDistros $W $H $frame
                    }
                    [Console]::Write($out)
                    $dirty = $false
                }

                # Non-blocking poll loop: reacts instantly to terminal resize AND animates Corona border.
                if (-not [Console]::KeyAvailable) {
                    Start-Sleep -Milliseconds 35
                    if ($lastAnim.ElapsedMilliseconds -ge 160) {
                        $frame++
                        $lastAnim.Restart()
                        $dirty = $true
                    }
                    continue
                }

                $k = [Console]::ReadKey($true)
                $dirty = $true
                if ($screen -eq "hero") {
                    switch ($k.Key) {
                        "Enter"    { $screen = "target"; [Console]::Write("$ESC[2J") }
                        "Spacebar" { $screen = "target"; [Console]::Write("$ESC[2J") }
                        "Escape"   { return $null }
                        default {
                            switch ($k.KeyChar) {
                                't' { $themeIdx = ($themeIdx + 1) % $themes.Count }
                                'T' { $themeIdx = ($themeIdx + 1) % $themes.Count }
                                'q' { return $null }
                                'Q' { return $null }
                            }
                        }
                    }
                } else {
                    switch ($k.Key) {
                        "UpArrow"   { $cur = [Math]::Max(0, $cur - 1) }
                        "DownArrow" { $cur = [Math]::Min($targets.Count - 1, $cur + 1) }
                        "Enter"     { return @{ Target = $targets[$cur].Id; Theme = $themes[$themeIdx] } }
                        "Escape"    { $screen = "hero"; [Console]::Write("$ESC[2J") }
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
            }
        } finally {
            [Console]::Write($leaveAlt)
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

        $onlineId = Resolve-OnlineWslDistro $Family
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
            $prep = "if ! command -v curl >/dev/null 2>&1 || ! command -v sudo >/dev/null 2>&1 || ! command -v awk >/dev/null 2>&1 || ! command -v tar >/dev/null 2>&1; then pacman-key --init && pacman-key --populate archlinux && pacman -Sy --noconfirm --needed curl gawk tar gzip bash ca-certificates sudo; fi; "
        } elseif ($Family -eq "fedora") {
            $prep = "if ! command -v curl >/dev/null 2>&1 || ! command -v sudo >/dev/null 2>&1 || ! command -v awk >/dev/null 2>&1 || ! command -v tar >/dev/null 2>&1 || ! command -v gzip >/dev/null 2>&1; then dnf install -y curl gawk tar gzip bash ca-certificates sudo; fi; "
        }
        $handoff = "set -e; ${prep}curl -fsSL '$installShUrl' -o /tmp/umbra-install.sh; trap 'rm -f /tmp/umbra-install.sh' EXIT; ${envPrefix}bash /tmp/umbra-install.sh setup --theme '$ThemeKey'"

        if ($DryRun) {
            Write-Host "  [dry-run] would launch Linux Corona TUI inside WSL '$distroName':"
            Write-Host "  [dry-run] wsl.exe -d $distroName -u root --exec /bin/sh -c `"$handoff`""
            return
        }

        Write-Host "  Handing off to Umbra Linux Corona TUI inside '$distroName'..." -ForegroundColor Cyan
        & wsl.exe -d $distroName -u root --exec /bin/sh -c $handoff
        if ($LASTEXITCODE -eq 130) {
            Write-Host "`nExiting Umbra without changes." -ForegroundColor DarkGray
            return
        }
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
