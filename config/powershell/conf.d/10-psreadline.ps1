# Purpose: Configure PSReadLine (Emacs mode, CompletionPredictor, ListView predictions,
# Umbra syntax token colors, history dedup, sensitive-command scrubbing, and zsh/fish keybindings).
# How to remove: Delete this file from config/powershell/conf.d/.

# Interactive shells load PSReadLine automatically via ConsoleHost before $PROFILE runs.
# Skip forcing a cold ~115 ms PSReadLine import in non-interactive `pwsh -Command` runs.
if (-not (Get-Module -Name PSReadLine)) {
    return
}

# Load CompletionPredictor directly (no slow Get-Module -ListAvailable scan).
# Guard: only load in interactive console sessions without -Command/-File to avoid
# an upstream CompletionPredictor 0.1.1 background-runspace deadlock on non-interactive exit.
$__predictionSource = 'History'
$__isInteractivePrompt = (-not [Console]::IsInputRedirected) -and (-not [Console]::IsOutputRedirected)
if ($__isInteractivePrompt) {
    $__cliArgs = [Environment]::GetCommandLineArgs()
    foreach ($__a in $__cliArgs) {
        if ($__a -match '^-([cC](ommand)?|[fF](ile)?|[eE](ncodedCommand)?)$') {
            $__isInteractivePrompt = $false
            break
        }
    }
    Remove-Variable -Name __cliArgs, __a -ErrorAction SilentlyContinue
}
$__cpDir = Join-Path $HOME 'Documents\PowerShell\Modules\CompletionPredictor'
if ($__isInteractivePrompt -and [System.IO.Directory]::Exists($__cpDir)) {
    try {
        Import-Module $__cpDir -ErrorAction Stop
        $__predictionSource = 'HistoryAndPlugin'
    } catch {
        $__predictionSource = 'History'
    }
}
Remove-Variable -Name __isInteractivePrompt, __cpDir -ErrorAction SilentlyContinue

# Filter sensitive commands and leading-space commands (zsh HIST_IGNORE_SPACE parity) from history.
$__sensitiveHistoryPattern = '(?i)(^|\s)(password|passwd|secret|token|apikey|api[_-]?key|access[_-]?key|client[_-]?secret|authorization:|bearer\s+|gh[pousr]_[A-Za-z0-9_]+|sk-[A-Za-z0-9_-]{16,}|aws_secret|x-api-key|-asplaintext\b)'
$__historyHandler = {
    param([string]$line)
    if ([string]::IsNullOrWhiteSpace($line)) { return $false }
    if ($line.StartsWith(' ')) { return $false }
    if ($line -match $script:__umbraSensitivePattern) { return $false }
    return $true
}
$script:__umbraSensitivePattern = $__sensitiveHistoryPattern

$__psrlOpts = @{
    EditMode                      = 'Emacs'
    HistoryNoDuplicates           = $true
    HistorySearchCursorMovesToEnd = $true
    HistorySearchCaseSensitive    = $false
    MaximumHistoryCount           = 10000
    BellStyle                     = 'None'
    AddToHistoryHandler           = $__historyHandler
    Colors                        = @{
        Command                = '#8F73FF' # ultraviolet
        Parameter              = '#2BE4FF' # ion
        Operator               = '#8A84A8' # ash
        Variable               = '#FF4FAE' # plasma
        String                 = '#3DF5A0' # ok
        Number                 = '#FFC857' # corona
        Type                   = '#6C9BFF' # link
        Keyword                = '#6C9BFF' # link
        Member                 = '#E8E4F7' # starlight
        Comment                = '#8A84A8' # ash
        Default                = '#E8E4F7' # starlight
        Error                  = '#FF5C7A' # error
        Emphasis               = '#FFC857' # corona
        InlinePrediction       = '#6B6390' # brightBlack
        ListPrediction         = '#8F73FF' # ultraviolet
        ListPredictionSelected = "`e[48;2;36;30;61m`e[38;2;232;228;247m" # dusk bg, starlight fg
        Selection              = "`e[48;2;36;30;61m`e[38;2;232;228;247m" # dusk bg, starlight fg
    }
}
if (-not [Console]::IsOutputRedirected) {
    $__psrlOpts['PredictionSource']    = $__predictionSource
    $__psrlOpts['PredictionViewStyle'] = 'ListView'
}
Set-PSReadLineOption @__psrlOpts

# Keybindings: Emacs mode already binds Ctrl+A/E, Alt+B/F natively; add prefix search,
# menu complete (Ctrl+Space & Tab), and explicit Ctrl+W BackwardKillWord.
Set-PSReadLineKeyHandler -Key UpArrow               -Function HistorySearchBackward
Set-PSReadLineKeyHandler -Key DownArrow             -Function HistorySearchForward
Set-PSReadLineKeyHandler -Chord Ctrl+Spacebar, Tab  -Function MenuComplete
Set-PSReadLineKeyHandler -Key Ctrl+w                -Function BackwardKillWord

Remove-Variable -Name __predictionSource, __sensitiveHistoryPattern, __historyHandler, __psrlOpts -ErrorAction SilentlyContinue
