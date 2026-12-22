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
    [string]$Results = "docs\measurements\setup.jsonl",
    [string[]]$Shells = @(),
    [switch]$AllShells
)
$ErrorActionPreference = "Stop"

$Exe = Join-Path $Dist "umbra.exe"
if (-not (Test-Path $Exe)) { throw "e2e-wsl: no umbra.exe in $Dist" }
if (-not (Test-Path $Manifest)) { throw "e2e-wsl: no manifest at $Manifest" }
$ManifestPath = (Resolve-Path $Manifest).Path
$ManifestJson = Get-Content -Raw -Path $ManifestPath | ConvertFrom-Json
$User = $ManifestJson.user.name
if (-not $User) { throw "e2e-wsl: the manifest has no user.name" }

$TargetShells = @()
if ($AllShells) {
    $TargetShells = @("fish", "zsh", "bash")
} elseif ($Shells.Count -gt 0) {
    $TargetShells = $Shells
} else {
    $defaultShell = if ($ManifestJson.shell -and $ManifestJson.shell.name) { [string]$ManifestJson.shell.name } else { "fish" }
    $TargetShells = @($defaultShell)
}

function Invoke-FreshLoginCheck([string]$DistroName, [string]$ExpectedUser, [string]$ExpectedShell, [string]$Profile) {
    $tools = @("starship", "zoxide", "fzf", "eza", "bat")
    if ($Profile -ne "minimal") { $tools += "nvim" }
    $toolList = $tools -join " "
    $idOut = (& wsl.exe -d $DistroName --exec sh -c 'id -un' 2>&1 | Out-String).Trim()
    $idExit = $LASTEXITCODE
    $loginShell = (& wsl.exe -d $DistroName --exec sh -c 'getent passwd $(id -un) | cut -d: -f7' 2>&1 | Out-String).Trim()
    $shellPath = if ($loginShell) { $loginShell } else { "/usr/bin/$ExpectedShell" }
    if ($ExpectedShell -eq "fish") {
        $probe = "printf 'USER=%s\nSHELL=%s\n' (id -un) (getent passwd (id -un) | cut -d: -f7); for t in $toolList; type -q `$t; or echo MISSING=`$t; end; if test -f ~/.config/starship.toml; or begin; set -q STARSHIP_CONFIG; and test -f `$STARSHIP_CONFIG; end; echo STARSHIP_CFG=ok; else; echo STARSHIP_CFG=missing; end"
    } else {
        $probe = "printf 'USER=%s\nSHELL=%s\n' `$(id -un) `$(getent passwd `$(id -un) | cut -d: -f7); for t in $toolList; do command -v `$t >/dev/null 2>&1 || echo MISSING=`$t; done; if [ -f `$HOME/.config/starship.toml ]; then echo STARSHIP_CFG=ok; elif [ x != x`${STARSHIP_CONFIG:-} ] && [ -f `$STARSHIP_CONFIG ]; then echo STARSHIP_CFG=ok; else echo STARSHIP_CFG=missing; fi"
    }
    $probeOut = (& wsl.exe -d $DistroName --exec $shellPath -lic $probe 2>&1 | Out-String)
    $missing = @()
    $starshipOk = $false
    foreach ($raw in ($probeOut -split "`n")) {
        $ln = $raw.Trim()
        if ($ln.StartsWith("MISSING=")) { $missing += $ln.Substring(8) }
        if ($ln -eq "STARSHIP_CFG=ok") { $starshipOk = $true }
    }
    $shellBase = if ($loginShell) { [System.IO.Path]::GetFileName($loginShell) } else { "" }
    $doctorOk = $false
    try {
        & $Exe doctor --json *> $null
        if ($LASTEXITCODE -eq 0) { $doctorOk = $true }
    } catch { }
    $errMsg = ""
    if ($idExit -ne 0) { $errMsg = "id -un failed with exit $idExit" }
    elseif ($idOut -ne $ExpectedUser) { $errMsg = "fresh login user is $idOut, want $ExpectedUser" }
    elseif ($shellBase -ne $ExpectedShell) { $errMsg = "login shell is $loginShell, want $ExpectedShell" }
    elseif (-not $starshipOk) { $errMsg = "STARSHIP_CONFIG or ~/.config/starship.toml missing" }
    $chk = [ordered]@{
        login_shell        = $loginShell
        expected_shell     = $ExpectedShell
        fresh_user         = $idOut
        missing_tools      = $missing
        starship_config_ok = $starshipOk
        doctor_ok          = $doctorOk
    }
    if ($errMsg) { $chk.error = $errMsg }
    return $chk
}

$AnyFailed = $false
$InstalledNow = $false
$FinalDistroName = $Distro

foreach ($Sh in $TargetShells) {
    $RunManifestPath = $ManifestPath
    $TempManifest = ""
    if ($TargetShells.Count -gt 1 -or ($ManifestJson.shell -and $ManifestJson.shell.name -ne $Sh)) {
        $Copy = $ManifestJson | ConvertTo-Json -Depth 32 | ConvertFrom-Json
        if (-not $Copy.shell) {
            $Copy | Add-Member -NotePropertyName shell -NotePropertyValue ([pscustomobject]@{ name = $Sh })
        } else {
            $Copy.shell.name = $Sh
        }
        $TempManifest = [System.IO.Path]::GetTempFileName()
        [System.IO.File]::WriteAllText($TempManifest, ($Copy | ConvertTo-Json -Depth 32), (New-Object System.Text.UTF8Encoding($false)))
        $RunManifestPath = $TempManifest
    }

    # The password: 24 random characters from a cryptographic RNG. It is only ever piped to stdin.
    $Alphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
    $Rng = New-Object System.Security.Cryptography.RNGCryptoServiceProvider
    $Bytes = New-Object byte[] 24
    $Rng.GetBytes($Bytes)
    $Rng.Dispose()
    $Password = -join ($Bytes | ForEach-Object { $Alphabet[$_ % $Alphabet.Length] })

    $Args1 = @("setup", "--distro", $Distro, "--manifest", $RunManifestPath, "--password-stdin", "--json")
    Write-Host "e2e-wsl ($Sh): umbra.exe $($Args1 -join ' ')  (password on stdin)"
    $Raw = $Password | & $Exe @Args1
    $Code = $LASTEXITCODE
    $Password = $null
    if ($TempManifest -and (Test-Path $TempManifest)) { Remove-Item -Force $TempManifest }

    # --json prints one object on stdout; the distro's own output goes to stderr.
    $Text = ($Raw | Out-String).Trim()
    $Result = $null
    try { $Result = $Text | ConvertFrom-Json } catch { }
    if (-not $Result) { throw "e2e-wsl ($Sh): umbra.exe printed no report (exit $Code)" }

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
        throw "e2e-wsl ($Sh): the Linux setup did not run (see the Windows phases above); exit $Code"
    }
    $DistroName = if ($Windows.distro) { $Windows.distro } else { $Distro }
    if ($Name) { $DistroName = $Name }
    $FinalDistroName = $DistroName
    if (@($Windows.phases | Where-Object { $_.name -eq "distro_install" -and $_.status -eq "ok" }).Count -gt 0) {
        $InstalledNow = $true
    }

    # Restart the distro explicitly and verify login with NO -u flag, matching Windows Terminal.
    & wsl.exe --terminate $DistroName | Out-Null
    $Checks = Invoke-FreshLoginCheck $DistroName $User $Sh ([string]$ManifestJson.profile)

    # Read the Linux report via the fresh default user (no -u flag).
    $ReportPath = "/home/$User/.local/state/umbra/setup/report.json"
    $LinuxReport = $null
    $ReadError = ""
    try {
        $Cat = & wsl.exe -d $DistroName --exec cat $ReportPath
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
        shell   = $Sh
        run     = 1
        windows = $Windows
        checks  = $Checks
    }
    try { $Line.commit = (& git rev-parse --short HEAD 2>$null) } catch { }
    if ($LinuxReport) { $Line.report = $LinuxReport }
    if ($ReadError) { $Line.setup_error = $ReadError }
    if ($Result.linux_exit -ne 0 -and -not $LinuxReport) { $Line.setup_error = "the Linux setup exited with code $($Result.linux_exit)" }

    $Dir = Split-Path -Parent $Results
    if ($Dir -and -not (Test-Path $Dir)) { New-Item -ItemType Directory -Path $Dir -Force | Out-Null }
    $Json = $Line | ConvertTo-Json -Depth 32 -Compress
    [System.IO.File]::AppendAllText((Join-Path (Get-Location).Path $Results), $Json + "`n", (New-Object System.Text.UTF8Encoding($false)))
    Write-Host "e2e-wsl ($Sh): appended one line to $Results (linux exit $($Result.linux_exit), fresh_user=$($Checks.fresh_user), shell=$($Checks.login_shell), missing=$($Checks.missing_tools -join ','))"

    if ($Result.linux_exit -ne 0 -or $Checks.error -or $Checks.missing_tools.Count -gt 0 -or -not $Checks.doctor_ok) {
        $AnyFailed = $true
    }
}

if ($Name) {
    # Only a distro this run installed: a reused one (distro_install "skipped") is the operator's.
    if (-not $InstalledNow) {
        Write-Host "e2e-wsl: not unregistering ${Name}: it was installed before this run"
    } elseif ($FinalDistroName -ne $Name) {
        Write-Host "e2e-wsl: not unregistering ${Name}: this run installed $FinalDistroName"
    } else {
        Write-Host "e2e-wsl: wsl.exe --unregister $Name"
        & wsl.exe --unregister $Name
    }
}
if ($AnyFailed) { exit 1 }
exit 0
