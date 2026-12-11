# e2e-wsl.ps1: the operator's end-to-end run of the Windows to WSL flow (S4, design section 7).
# For the operator's own Windows machine, never CI. ASCII only, with no BOM. Windows PowerShell 5.1.
#
#   scripts\e2e-wsl.ps1 -Dist <dir> -Distro ubuntu|fedora|arch -Manifest <file> [-Name <scratch distro>]
#
# -Dist     directory holding umbra.exe (a release or a local build).
# -Manifest a Linux setup manifest (JSON); its user.name is the WSL user.
# -Name     a scratch distro name: unregistered at the end (the command is printed first), only
#           when this run installed it (its distro_install phase is ok). Without it, or for a
#           distro that was there before, the distro is left alone.
# It runs `umbra.exe setup --distro .. --manifest .. --password-stdin --json` with a generated
# password on stdin only (never printed, never an argument), reads the Linux report from the
# distro and appends one line to docs\measurements\setup.jsonl with "runtime": "wsl".
# Never changes the execution policy. No double quotes in any wsl.exe argument (ADR 0042).
param(
    [Parameter(Mandatory = $true)][string]$Dist,
    [Parameter(Mandatory = $true)][ValidateSet("ubuntu", "fedora", "arch")][string]$Distro,
    [Parameter(Mandatory = $true)][string]$Manifest,
    [string]$Name = "",
    [string]$Results = "docs\measurements\setup.jsonl"
)
$ErrorActionPreference = "Stop"

$Exe = Join-Path $Dist "umbra.exe"
if (-not (Test-Path $Exe)) { throw "e2e-wsl: no umbra.exe in $Dist" }
if (-not (Test-Path $Manifest)) { throw "e2e-wsl: no manifest at $Manifest" }
$ManifestPath = (Resolve-Path $Manifest).Path
$ManifestJson = Get-Content -Raw -Path $ManifestPath | ConvertFrom-Json
$User = $ManifestJson.user.name
if (-not $User) { throw "e2e-wsl: the manifest has no user.name" }

# The password: 24 random characters from a cryptographic RNG. It is only ever piped to stdin.
$Alphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
$Rng = New-Object System.Security.Cryptography.RNGCryptoServiceProvider
$Bytes = New-Object byte[] 24
$Rng.GetBytes($Bytes)
$Rng.Dispose()
$Password = -join ($Bytes | ForEach-Object { $Alphabet[$_ % $Alphabet.Length] })

$Args1 = @("setup", "--distro", $Distro, "--manifest", $ManifestPath, "--password-stdin", "--json")
Write-Host "e2e-wsl: umbra.exe $($Args1 -join ' ')  (password on stdin)"
$Raw = $Password | & $Exe @Args1
$Code = $LASTEXITCODE
$Password = $null

# --json prints one object on stdout; the distro's own output goes to stderr.
$Text = ($Raw | Out-String).Trim()
$Result = $null
try { $Result = $Text | ConvertFrom-Json } catch { }
if (-not $Result) { throw "e2e-wsl: umbra.exe printed no report (exit $Code)" }

$Windows = $Result.windows
if ($Windows.restart_needed) {
    # Left alone, RunOnce would run umbra.exe setup --resume in a console at the next sign-in and
    # finish the setup interactively. Removing it keeps the measured run unattended: the next
    # run of this script resumes the pending restart with the same answers.
    try { & reg.exe delete "HKCU\Software\Microsoft\Windows\CurrentVersion\RunOnce" /v umbra /f 2>$null | Out-Null } catch { }
    Write-Host "e2e-wsl: Windows needs a restart to finish enabling WSL. The RunOnce value is removed, so setup does not resume interactively at sign-in. Restart, sign in, then run this script again with the same arguments: it resumes unattended. Stopping."
    exit 3
}
if ($null -eq $Result.linux_exit) {
    throw "e2e-wsl: the Linux setup did not run (see the Windows phases above); exit $Code"
}
$DistroName = if ($Windows.distro) { $Windows.distro } else { $Distro }
if ($Name) { $DistroName = $Name }

# The Linux report: the setup writes the last run's report to <state dir>/setup/report.json
# (pkg/umbra/runtime setupDir), here under the manifest's user.
$ReportPath = "/home/$User/.local/state/umbra/setup/report.json"
$LinuxReport = $null
$ReadError = ""
try {
    $Cat = & wsl.exe -d $DistroName -u $User --exec cat $ReportPath
    if ($LASTEXITCODE -ne 0) { throw "wsl.exe exited with code $LASTEXITCODE" }
    $LinuxReport = ($Cat | Out-String) | ConvertFrom-Json
} catch {
    $ReadError = "could not read the Linux report at ${ReportPath}: $($_.Exception.Message)"
}

$Line = [ordered]@{
    date    = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
    commit  = ""
    runtime = "wsl"
    distro  = $Distro
    profile = $ManifestJson.profile
    run     = 1
    windows = $Windows
}
try { $Line.commit = (& git rev-parse --short HEAD 2>$null) } catch { }
if ($LinuxReport) { $Line.report = $LinuxReport }
if ($ReadError) { $Line.setup_error = $ReadError }
if ($Result.linux_exit -ne 0 -and -not $LinuxReport) { $Line.setup_error = "the Linux setup exited with code $($Result.linux_exit)" }

$Dir = Split-Path -Parent $Results
if ($Dir -and -not (Test-Path $Dir)) { New-Item -ItemType Directory -Path $Dir -Force | Out-Null }
$Json = $Line | ConvertTo-Json -Depth 32 -Compress
[System.IO.File]::AppendAllText((Join-Path (Get-Location).Path $Results), $Json + "`n", (New-Object System.Text.UTF8Encoding($false)))
Write-Host "e2e-wsl: appended one line to $Results (linux exit $($Result.linux_exit))"

if ($Name) {
    # Only a distro this run installed: a reused one (distro_install "skipped") is the operator's.
    $InstalledNow = @($Windows.phases | Where-Object { $_.name -eq "distro_install" -and $_.status -eq "ok" }).Count -gt 0
    if (-not $InstalledNow) {
        Write-Host "e2e-wsl: not unregistering ${Name}: it was installed before this run"
    } elseif ($Windows.distro -ne $Name) {
        Write-Host "e2e-wsl: not unregistering ${Name}: this run installed $($Windows.distro)"
    } else {
        Write-Host "e2e-wsl: wsl.exe --unregister $Name"
        & wsl.exe --unregister $Name
    }
}
if ($Result.linux_exit -ne 0) { exit 1 }
exit 0
