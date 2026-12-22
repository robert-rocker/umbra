# Umbra Zsh core defaults: history and completion (ADR 0050).
[[ -o interactive ]] || return

_umbra_histdir="${XDG_STATE_HOME:-$HOME/.local/state}/zsh"
[ -d "$_umbra_histdir" ] || mkdir -p "$_umbra_histdir"
export HISTFILE="$_umbra_histdir/history"
export HISTSIZE=50000
export SAVEHIST=50000
unset _umbra_histdir

setopt SHARE_HISTORY
setopt HIST_IGNORE_DUPS
setopt HIST_IGNORE_SPACE
setopt AUTO_CD
setopt INTERACTIVE_COMMENTS

_umbra_cachedir="${XDG_CACHE_HOME:-$HOME/.cache}/zsh"
[ -d "$_umbra_cachedir" ] || mkdir -p "$_umbra_cachedir"
autoload -Uz compinit
compinit -d "$_umbra_cachedir/zcompdump"
unset _umbra_cachedir

zstyle ':completion:*' matcher-list 'm:{a-zA-Z}={A-Za-z}'
