# install.ps1: thin checksum-verified bootstrapper for Umbra on Windows PowerShell (ADR 0050).
# ASCII only, with no BOM: `irm | iex` runs it as one string, where a BOM makes line 1 code.
# Never modifies ExecutionPolicy. Downloads the verified static `umbra.exe` and `umbra-tui.exe`
# (UMBRA_NO_TUI=1 skips the TUI) and forwards arguments; with none it runs `umbra setup`, the
# Windows to PowerShell 7 / WSL flow: PowerShell 7, or WSL + distro + Windows Terminal + Linux setup.
$ErrorActionPreference = "Stop"

# Optional Microsoft Store path: once Umbra is published on the Microsoft Store, set UMBRA_MSSTORE_ID
# (or fill $DefaultStoreId below) to install the Microsoft-signed MSIX via winget (passes Smart App Control).
$DefaultStoreId = ""
$StoreId = if ($env:UMBRA_MSSTORE_ID) { $env:UMBRA_MSSTORE_ID } else { $DefaultStoreId }
if ($StoreId -and -not $env:UMBRA_RELEASE_URL -and -not $env:UMBRA_VERSION -and $env:UMBRA_NO_STORE -ne "1" -and (Get-Command winget -CommandType Application -ErrorAction SilentlyContinue)) {
    & winget install --id $StoreId --exact --source msstore --accept-package-agreements --accept-source-agreements
    if ($LASTEXITCODE -ne 0 -and $LASTEXITCODE -ne -1978335189) {
        throw "umbra: winget msstore install exited with code $LASTEXITCODE"
    }
    $StoreExe = Get-Command umbra.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($StoreExe) {
        if ($args.Count -eq 0) {
            & $StoreExe.Source setup
        } else {
            & $StoreExe.Source @args
        }
        if ($LASTEXITCODE -ne 0) { throw "umbra: umbra.exe exited with code $LASTEXITCODE" }
        return
    }
}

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
    $env:UMBRA_RELEASE_URL.TrimEnd('/', '\')
} elseif ($Version -eq "latest") {
    "https://github.com/$Repo/releases/latest/download"
} else {
    "https://github.com/$Repo/releases/download/$Version"
}

$LocalBase = $null
if ($BaseUrl -match '^file:///(.+)$') {
    $LocalBase = [System.Uri]::UnescapeDataString($Matches[1]) -replace '/', '\'
} elseif (Test-Path -LiteralPath $BaseUrl -PathType Container) {
    $LocalBase = $BaseUrl
}

$Tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("umbra-install-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $Tmp -Force | Out-Null

try {
    $ChecksumsPath = Join-Path $Tmp "checksums.txt"
    if ($LocalBase) {
        Copy-Item -LiteralPath (Join-Path $LocalBase "checksums.txt") -Destination $ChecksumsPath -Force
    } else {
        try {
            Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/checksums.txt" -OutFile $ChecksumsPath
        } catch {
            if (-not $env:UMBRA_RELEASE_URL -and $Version -eq "latest") {
                # GitHub /releases/latest 404s when only pre-releases exist; fall back to newest release tag.
                $Headers = @{ "User-Agent" = "umbra-installer"; "Accept" = "application/vnd.github+json" }
                $Releases = Invoke-RestMethod -UseBasicParsing -Headers $Headers -Uri "https://api.github.com/repos/$Repo/releases?per_page=1"
                $Tag = if ($Releases -is [array] -and $Releases.Count -gt 0) { $Releases[0].tag_name } elseif ($Releases.tag_name) { $Releases.tag_name } else { $null }
                if (-not $Tag) { throw }
                $BaseUrl = "https://github.com/$Repo/releases/download/$Tag"
                Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/checksums.txt" -OutFile $ChecksumsPath
            } else {
                throw
            }
        }
    }

    $Archives = @($Archive)
    if ($WantTui) { $Archives += $TuiArchive }
    foreach ($Name in $Archives) {
        $ArchivePath = Join-Path $Tmp $Name
        if ($LocalBase) {
            Copy-Item -LiteralPath (Join-Path $LocalBase $Name) -Destination $ArchivePath -Force
        } else {
            Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/$Name" -OutFile $ArchivePath
        }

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
