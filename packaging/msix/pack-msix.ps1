# pack-msix.ps1: builds Windows MSIX packages and a multi-arch .msixbundle for Microsoft Store submission.
# ASCII-only, no BOM. Designed to run on GitHub-hosted windows-latest runners or locally with Windows SDK.
#
# Usage:
#   pwsh -File packaging/msix/pack-msix.ps1 -Version v3.0.0 -OutDir dist-msix
#   pwsh -File packaging/msix/pack-msix.ps1 -Version v3.0.0-rc.2 -StageRoot dist/stage -OutDir dist-msix
[CmdletBinding()]
param(
    [string]$Version = "3.0.0",
    [string]$MsixVersion = "",
    [ValidateSet("all", "x64", "arm64")]
    [string]$Arch = "all",
    [string]$IdentityName = "robert-rocker.Umbra",
    [string]$Publisher = "CN=robert-rocker",
    [string]$PublisherDisplayName = "robert-rocker",
    [string]$StageRoot = "",
    [string]$OutDir = "dist-msix",
    [switch]$ManifestOnly
)

$ErrorActionPreference = "Stop"

$MsixRoot = $PSScriptRoot
$RepoRoot = Split-Path -Parent (Split-Path -Parent $MsixRoot)
$TemplatePath = Join-Path $MsixRoot "AppxManifest.xml.in"
$AssetsDir = Join-Path $MsixRoot "Assets"

function ConvertTo-MsixVersion([string]$Ver) {
    # Microsoft Store reserves the 4th segment (Revision) for Store-side updates, so upload versions end in .0.
    $clean = $Ver.Trim() -replace '^v', ''
    if ($clean -match '^(\d+)\.(\d+)\.(\d+)') {
        return "$($Matches[1]).$($Matches[2]).$($Matches[3]).0"
    }
    throw "pack-msix: cannot derive 4-part MSIX version from '$Ver' (pass -MsixVersion X.Y.Z.0)"
}

function Find-MakeAppx {
    $cmd = Get-Command makeappx.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($cmd) { return $cmd.Source }
    $kitsRoot = "${env:ProgramFiles(x86)}\Windows Kits\10\bin"
    if (Test-Path -LiteralPath $kitsRoot) {
        $found = Get-ChildItem -Path $kitsRoot -Directory -ErrorAction SilentlyContinue |
            Sort-Object Name -Descending |
            ForEach-Object { Join-Path $_.FullName "x64\makeappx.exe" } |
            Where-Object { Test-Path -LiteralPath $_ } |
            Select-Object -First 1
        if ($found) { return $found }
    }
    throw "pack-msix: makeappx.exe not found (install Windows 10/11 SDK or run on windows-latest)"
}

if (-not $MsixVersion) {
    $MsixVersion = ConvertTo-MsixVersion $Version
}
if ($MsixVersion -notmatch '^\d+\.\d+\.\d+\.\d+$') {
    throw "pack-msix: -MsixVersion must be 4 numeric parts (e.g. 3.0.0.0), got '$MsixVersion'"
}

$Targets = if ($Arch -eq "all") {
    @(
        @{ MsixArch = "x64";   GoArch = "amd64" },
        @{ MsixArch = "arm64"; GoArch = "arm64" }
    )
} elseif ($Arch -eq "x64") {
    @( @{ MsixArch = "x64"; GoArch = "amd64" } )
} else {
    @( @{ MsixArch = "arm64"; GoArch = "arm64" } )
}

$OutAbs = if ([System.IO.Path]::IsPathRooted($OutDir)) { $OutDir } else { Join-Path $RepoRoot $OutDir }
New-Item -ItemType Directory -Path $OutAbs -Force | Out-Null

$Template = Get-Content -LiteralPath $TemplatePath -Raw
$BundleInput = Join-Path $OutAbs "_bundle"
if (Test-Path -LiteralPath $BundleInput) { Remove-Item -Recurse -Force $BundleInput }
New-Item -ItemType Directory -Path $BundleInput -Force | Out-Null

$MakeAppx = if (-not $ManifestOnly) { Find-MakeAppx } else { "" }

foreach ($t in $Targets) {
    $mArch = $t.MsixArch
    $gArch = $t.GoArch
    $Layout = Join-Path $OutAbs "_layout_$mArch"
    if (Test-Path -LiteralPath $Layout) { Remove-Item -Recurse -Force $Layout }
    New-Item -ItemType Directory -Path (Join-Path $Layout "bin"), (Join-Path $Layout "Assets"), (Join-Path $Layout "share\powershell") -Force | Out-Null

    # Render AppxManifest.xml
    $manifestXml = $Template.
        Replace("@IDENTITY_NAME@", $IdentityName).
        Replace("@PUBLISHER@", $Publisher).
        Replace("@PUBLISHER_DISPLAY_NAME@", $PublisherDisplayName).
        Replace("@VERSION@", $MsixVersion).
        Replace("@ARCH@", $mArch)
    $manifestOut = Join-Path $Layout "AppxManifest.xml"
    Set-Content -LiteralPath $manifestOut -Value $manifestXml -Encoding utf8NoBOM
    # Validate XML syntax before packing.
    [void]([xml](Get-Content -LiteralPath $manifestOut -Raw))

    Copy-Item -Path (Join-Path $AssetsDir "*.png") -Destination (Join-Path $Layout "Assets") -Force

    # Include modular PowerShell 7 stack scripts (excluding cache/ and local overrides).
    $psSrc = Join-Path $RepoRoot "config\powershell"
    if (Test-Path -LiteralPath $psSrc) {
        Get-ChildItem -Path $psSrc -File | Where-Object { $_.Name -ne "profile.local.ps1" } | ForEach-Object {
            Copy-Item -LiteralPath $_.FullName -Destination (Join-Path $Layout "share\powershell\$($_.Name)") -Force
        }
        $confSrc = Join-Path $psSrc "conf.d"
        if (Test-Path -LiteralPath $confSrc) {
            New-Item -ItemType Directory -Path (Join-Path $Layout "share\powershell\conf.d") -Force | Out-Null
            Copy-Item -Path (Join-Path $confSrc "*.ps1") -Destination (Join-Path $Layout "share\powershell\conf.d") -Force
        }
    }

    if ($ManifestOnly) {
        Write-Host "Validated manifest and layout for $mArch at $Layout (Version=$MsixVersion)"
        continue
    }

    # Copy pre-built binaries from StageRoot or compile with Go.
    $binDir = Join-Path $Layout "bin"
    if ($StageRoot) {
        $srcDir = Join-Path $StageRoot "windows_$gArch"
        Copy-Item -LiteralPath (Join-Path $srcDir "umbra.exe") -Destination (Join-Path $binDir "umbra.exe") -Force
        Copy-Item -LiteralPath (Join-Path $srcDir "umbra-tui.exe") -Destination (Join-Path $binDir "umbra-tui.exe") -Force
    } else {
        $prevCgo = $env:CGO_ENABLED; $prevOs = $env:GOOS; $prevArch = $env:GOARCH
        try {
            $env:CGO_ENABLED = "0"
            $env:GOOS = "windows"
            $env:GOARCH = $gArch
            Push-Location $RepoRoot
            try {
                & go build -trimpath -ldflags "-s -w -X main.Version=$Version" -o (Join-Path $binDir "umbra.exe") ./cmd/umbra
                if ($LASTEXITCODE -ne 0) { throw "go build umbra ($gArch) failed" }
            } finally { Pop-Location }
            Push-Location (Join-Path $RepoRoot "tui")
            try {
                & go build -trimpath -ldflags "-s -w -X main.version=$Version" -o (Join-Path $binDir "umbra-tui.exe") ./cmd/umbra-tui
                if ($LASTEXITCODE -ne 0) { throw "go build umbra-tui ($gArch) failed" }
            } finally { Pop-Location }
        } finally {
            $env:CGO_ENABLED = $prevCgo; $env:GOOS = $prevOs; $env:GOARCH = $prevArch
        }
    }

    $msixPath = Join-Path $BundleInput "umbra_windows_${mArch}.msix"
    Write-Host "Packing $msixPath ..."
    & $MakeAppx pack /d $Layout /p $msixPath /o
    if ($LASTEXITCODE -ne 0) { throw "makeappx pack ($mArch) failed with exit $LASTEXITCODE" }
    Copy-Item -LiteralPath $msixPath -Destination (Join-Path $OutAbs "umbra_windows_${mArch}.msix") -Force
    Remove-Item -Recurse -Force $Layout
}

if (-not $ManifestOnly) {
    if ($Targets.Count -gt 1) {
        $bundlePath = Join-Path $OutAbs "umbra.msixbundle"
        Write-Host "Bundling $bundlePath ..."
        & $MakeAppx bundle /d $BundleInput /p $bundlePath /bv $MsixVersion /o
        if ($LASTEXITCODE -ne 0) { throw "makeappx bundle failed with exit $LASTEXITCODE" }
    }
    Remove-Item -Recurse -Force $BundleInput
    Get-ChildItem -Path $OutAbs -Filter "*.msix*" | Format-Table Name, Length -AutoSize
}
