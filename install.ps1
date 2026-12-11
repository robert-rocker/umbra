# install.ps1: thin checksum-verified bootstrapper for Umbra on Windows PowerShell (ADR 0050).
# ASCII only, with no BOM: `irm | iex` runs it as one string, where a BOM makes line 1 code.
# Never modifies ExecutionPolicy. Downloads the verified static `umbra.exe` and `umbra-tui.exe`
# (UMBRA_NO_TUI=1 skips the TUI) and forwards arguments; with none it runs `umbra setup`, the
# Windows to WSL flow (design section 7, flow C): WSL, a distro, Windows Terminal, then the Linux setup.
$ErrorActionPreference = "Stop"

$Version = if ($env:UMBRA_VERSION) { $env:UMBRA_VERSION } else { "latest" }
# Releases come from robert-rocker/umbra. A pin below v3 comes from robert-rocker/umbra-bootstrapper.
# UMBRA_REPO and UMBRA_RELEASE_URL always win over that cutoff.
$Repo = if ($env:UMBRA_REPO) { $env:UMBRA_REPO } `
    elseif ($Version -match '^v[0-2]\.') { "robert-rocker/umbra-bootstrapper" } `
    else { "robert-rocker/umbra" }
$BinDir = if ($env:UMBRA_BIN_DIR) { $env:UMBRA_BIN_DIR } else { Join-Path $env:LOCALAPPDATA "umbra\bin" }

$Arch = switch ($env:PROCESSOR_ARCHITECTURE) {
    "AMD64" { "amd64" }
    "ARM64" { "arm64" }
    default { throw "umbra: unsupported Windows architecture '$env:PROCESSOR_ARCHITECTURE'" }
}

$Archive = "umbra_windows_${Arch}.zip"
$WantTui = $env:UMBRA_NO_TUI -ne "1"
$TuiArchive = "umbra-tui_windows_${Arch}.zip"
$BaseUrl = if ($env:UMBRA_RELEASE_URL) {
    $env:UMBRA_RELEASE_URL
} elseif ($Version -eq "latest") {
    "https://github.com/$Repo/releases/latest/download"
} else {
    "https://github.com/$Repo/releases/download/$Version"
}

$Tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("umbra-install-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $Tmp -Force | Out-Null

try {
    $ChecksumsPath = Join-Path $Tmp "checksums.txt"
    Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/checksums.txt" -OutFile $ChecksumsPath

    $Archives = @($Archive)
    if ($WantTui) { $Archives += $TuiArchive }
    foreach ($Name in $Archives) {
        $ArchivePath = Join-Path $Tmp $Name
        Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/$Name" -OutFile $ArchivePath

        $Expected = $null
        foreach ($line in Get-Content $ChecksumsPath) {
            if ($line -match '^\s*([0-9a-fA-F]{64})\s+\*?(.+?)\s*$') {
                if ($Matches[2] -eq $Name) {
                    $Expected = $Matches[1].ToLowerInvariant()
                    break
                }
            }
        }
        if (-not $Expected) {
            throw "umbra: checksum entry missing for $Name"
        }

        $Actual = (Get-FileHash -Algorithm SHA256 -Path $ArchivePath).Hash.ToLowerInvariant()
        if ($Actual -ne $Expected) {
            throw "umbra: sha256 mismatch for $Name"
        }
    }

    New-Item -ItemType Directory -Path $BinDir -Force | Out-Null
    $ExeDest = Join-Path $BinDir "umbra.exe"
    $ExtractDir = Join-Path $Tmp "umbra"
    Expand-Archive -Path (Join-Path $Tmp $Archive) -DestinationPath $ExtractDir -Force
    Copy-Item -Path (Join-Path $ExtractDir "umbra.exe") -Destination $ExeDest -Force
    if ($WantTui) {
        $TuiExtractDir = Join-Path $Tmp "umbra-tui"
        Expand-Archive -Path (Join-Path $Tmp $TuiArchive) -DestinationPath $TuiExtractDir -Force
        Copy-Item -Path (Join-Path $TuiExtractDir "umbra-tui.exe") -Destination (Join-Path $BinDir "umbra-tui.exe") -Force
    }

    $UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
    if (-not ($UserPath -split ';' | Where-Object { $_ -eq $BinDir })) {
        $NewPath = if ($UserPath) { "$UserPath;$BinDir" } else { $BinDir }
        [Environment]::SetEnvironmentVariable("Path", $NewPath, "User")
        $env:Path = "$env:Path;$BinDir"
    }

    if ($args.Count -eq 0) {
        & $ExeDest setup
    } else {
        & $ExeDest @args
    }
    # No exit: irm | iex runs this in the person's own session, where exit closes the window
    # with the restart line or the error still on it. $LASTEXITCODE stays set for callers.
    if ($LASTEXITCODE -ne 0) { throw "umbra: umbra.exe exited with code $LASTEXITCODE" }
} finally {
    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $Tmp
}
