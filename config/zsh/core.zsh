# Umbra Zsh core defaults: history and daily-cached completion (ADR 0050, ADR 0068).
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

# Include pinned zsh-completions before running compinit.
_umbra_zcomp_src="${XDG_DATA_HOME:-$HOME/.local/share}/antidote/zsh-users/zsh-completions/src"
if [ -d "$_umbra_zcomp_src" ]; then
  case " ${fpath[*]} " in
    *" $_umbra_zcomp_src "*) ;;
    *) fpath=("$_umbra_zcomp_src" $fpath) ;;
  esac
fi
unset _umbra_zcomp_src

_umbra_cachedir="${XDG_CACHE_HOME:-$HOME/.cache}/zsh"
[ -d "$_umbra_cachedir" ] || mkdir -p "$_umbra_cachedir"
autoload -Uz compinit
# Reuse zcompdump when updated within the last 24 hours; rebuild once daily.
() {
  setopt localoptions extendedglob
  local dump="$_umbra_cachedir/zcompdump"
  local -a fresh
  fresh=($dump(#qN.mh-24))
  if (( ${#fresh} > 0 )); then
    compinit -C -d "$dump"
  else
    compinit -d "$dump"
  fi
}
unset _umbra_cachedir

zstyle ':completion:*' matcher-list 'm:{a-zA-Z}={A-Za-z}'
zstyle ':completion:*:descriptions' format '[%d]'
