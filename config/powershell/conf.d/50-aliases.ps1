# Purpose: Curated cross-platform aliases and helper functions for PowerShell 7.
# Never shadows built-in ls, cat, rm, cp, or mv in surprising ways.
# How to remove: Delete this file from config/powershell/conf.d/.

# --- Listing (eza with Nerd Font icons & Git status) ---
# Pass '.' when no target args are given so eza never blocks on non-TTY stdin.
function ll {
    if ($args.Count -eq 0) {
        eza -la --icons=auto --git --group-directories-first .
    } else {
        eza -la --icons=auto --git --group-directories-first @args
    }
}

function la {
    if ($args.Count -eq 0) {
        eza -a --icons=auto --group-directories-first .
    } else {
        eza -a --icons=auto --group-directories-first @args
    }
}

function lt {
    $depth = 2
    $rest = [System.Collections.Generic.List[string]]::new()
    foreach ($a in $args) {
        if ($rest.Count -eq 0 -and ([string]$a) -match '^\d+$') {
            $depth = [int]$a
        } else {
            $rest.Add([string]$a)
        }
    }
    if ($rest.Count -eq 0) {
        eza --tree --level=$depth --icons=auto --git-ignore .
    } else {
        eza --tree --level=$depth --icons=auto --git-ignore @rest
    }
}

# --- Navigation ---
function ..  { Set-Location '..' }
function ... { Set-Location '..\..' }

function mkcd {
    param([Parameter(Mandatory)][string]$Path)
    New-Item -ItemType Directory -Path $Path -Force | Out-Null
    Set-Location -LiteralPath $Path
}

# --- Unix Ergonomics ---
function which {
    param([Parameter(Mandatory)][string]$Name)
    $cmd = Get-Command -Name $Name -ErrorAction SilentlyContinue
    if (-not $cmd) { return $null }
    if ($cmd.Source) { return $cmd.Source }
    return $cmd.Definition
}

function touch {
    param([Parameter(Mandatory, ValueFromRemainingArguments)][string[]]$Paths)
    foreach ($p in $Paths) {
        if (Test-Path -LiteralPath $p) {
            (Get-Item -LiteralPath $p).LastWriteTime = Get-Date
        } else {
            New-Item -ItemType File -Path $p -Force | Out-Null
        }
    }
}

# --- Short Dev Aliases ---
function g    { git @args }
function lg   { lazygit @args }
function pn   { pnpm @args }
function btop { btop4win @args }

# --- WSL2 Jump Helpers (leaves native wsl.exe intact) ---
function arch {
    if ($args.Count -eq 0) {
        wsl.exe -d archlinux
    } else {
        wsl.exe -d archlinux -- @args
    }
}

function wsl-lab {
    if ($args.Count -eq 0) {
        wsl.exe -d Rocker-Labs
    } else {
        wsl.exe -d Rocker-Labs -- @args
    }
}

# --- Profile Maintenance ---
function reload {
    . $PROFILE
}

function edit-profile {
    $target = if ($script:UmbraPowerShellRoot) { $script:UmbraPowerShellRoot } else { Split-Path -Parent $PROFILE }
    $parts = $env:EDITOR -split '\s+', 2
    $exe = $parts[0]
    if ($parts.Count -gt 1) {
        & $exe $parts[1] $target
    } else {
        & $exe $target
    }
}

# --- Startup Benchmark (10 runs + per-module breakdown) ---
function Measure-Profile {
    [CmdletBinding()]
    param(
        [int]$Runs = 10,
        [int]$BudgetMs = 300,
        [int]$CeilingMs = 500
    )

    function Invoke-TimedPwsh([string[]]$ArgList, [int]$Count) {
        $samples = for ($i = 0; $i -lt $Count; $i++) {
            $sw = [System.Diagnostics.Stopwatch]::StartNew()
            & pwsh @ArgList | Out-Null
            $sw.Stop()
            [math]::Round($sw.Elapsed.TotalMilliseconds, 1)
        }
        $sorted = $samples | Sort-Object
        [pscustomobject]@{
            Mode   = ($ArgList -join ' ')
            MinMs  = $sorted[0]
            MeanMs = [math]::Round(($samples | Measure-Object -Average).Average, 1)
            P50Ms  = $sorted[[math]::Floor($Count * 0.5)]
            P95Ms  = $sorted[[math]::Min($Count - 1, [math]::Ceiling($Count * 0.95) - 1)]
            MaxMs  = $sorted[-1]
        }
    }

    # Warmup
    & pwsh -NoLogo -NoProfile -Command exit | Out-Null
    & pwsh -NoLogo -Command exit | Out-Null

    $noProf   = Invoke-TimedPwsh @('-NoLogo', '-NoProfile', '-Command', 'exit') $Runs
    $withProf = Invoke-TimedPwsh @('-NoLogo', '-Command', 'exit') $Runs
    $deltaMean = [math]::Round($withProf.MeanMs - $noProf.MeanMs, 1)
    $deltaP95  = [math]::Round($withProf.P95Ms - $noProf.P95Ms, 1)

    Write-Host "`n=== PowerShell 7 Startup Benchmark ($Runs runs) ===" -ForegroundColor Cyan
    @($noProf, $withProf) | Format-Table Mode, MinMs, MeanMs, P50Ms, P95Ms, MaxMs -AutoSize | Out-String | Write-Host

    $statusColor = if ($deltaMean -le $BudgetMs -and $withProf.P95Ms -le $CeilingMs) { 'Green' } elseif ($deltaMean -le $CeilingMs) { 'Yellow' } else { 'Red' }
    Write-Host ("Profile Load Delta : Mean = {0} ms | P95 = {1} ms  (target < {2} ms, ceiling < {3} ms)" -f $deltaMean, $deltaP95, $BudgetMs, $CeilingMs) -ForegroundColor $statusColor

    Write-Host "`n=== Per-Module Timings (interactive ConsoleHost simulation: PSReadLine pre-loaded) ===" -ForegroundColor Cyan
    $prevBench = $env:UMBRA_PROFILE_BENCH
    try {
        $env:UMBRA_PROFILE_BENCH = '1'
        $json = & pwsh -NoLogo -NoProfile -Command 'Import-Module PSReadLine; . $PROFILE; ConvertTo-Json -InputObject @{ TotalMs = $global:__UmbraProfileTotalMs; Modules = $global:__UmbraProfileTimings } -Compress'
        if ($json) {
            $parsed = $json | ConvertFrom-Json
            $parsed.Modules | Format-Table Module, Ms -AutoSize | Out-String | Write-Host
            Write-Host ("Interactive conf.d total (incl. PSReadLine config): {0} ms  (target < {1} ms)" -f $parsed.TotalMs, $BudgetMs) -ForegroundColor $(if ($parsed.TotalMs -le $BudgetMs) { 'Green' } else { 'Yellow' })
        }
    } finally {
        if ($null -eq $prevBench) { Remove-Item Env:UMBRA_PROFILE_BENCH -ErrorAction SilentlyContinue }
        else { $env:UMBRA_PROFILE_BENCH = $prevBench }
    }
}
