# Umbra Zsh carapace completions, <1 ms command hints, and Spotlight hotkey (ADR 0068, ADR 0070).
[[ -o interactive ]] || return

_umbra_sc="${XDG_CACHE_HOME:-$HOME/.cache}/umbra/shell"
if [ -s "$_umbra_sc/carapace.zsh" ]; then
  source "$_umbra_sc/carapace.zsh"
elif command -v carapace >/dev/null 2>&1; then
  eval "$(carapace _carapace zsh)"
fi
unset _umbra_sc

# Load pre-built command descriptions once at shell startup.
typeset -gA _UMBRA_CMD_HINTS
typeset -ga _UMBRA_CMD_KEYS
typeset -gi _UMBRA_HINT_SHOWN=0

_umbra_hints_file="${XDG_CACHE_HOME:-$HOME/.cache}/umbra/cmd-hints.tsv"
if [ -r "$_umbra_hints_file" ]; then
  local _cmd _desc
  while IFS=$'\t' read -r _cmd _desc; do
    [ -n "$_cmd" ] || continue
    _UMBRA_CMD_HINTS[$_cmd]="$_desc"
    _UMBRA_CMD_KEYS+=("$_cmd")
  done < "$_umbra_hints_file"
  unset _cmd _desc
fi
unset _umbra_hints_file

_umbra_cmd_hint_redraw() {
  local buf="$BUFFER"
  if [[ -n "$buf" && "$buf" != *[[:space:]]* && ${#buf} -ge 2 ]]; then
    local match="" desc=""
    if (( ${+_UMBRA_CMD_HINTS[$buf]} )); then
      match="$buf"
      desc="${_UMBRA_CMD_HINTS[$buf]}"
    else
      local k
      for k in "${_UMBRA_CMD_KEYS[@]}"; do
        if [[ "$k" == "$buf"* ]]; then
          if [[ -z "$match" || ${#k} -lt ${#match} ]]; then
            match="$k"
            desc="${_UMBRA_CMD_HINTS[$k]}"
          fi
        fi
      done
    fi
    if [[ -n "$match" && -n "$desc" ]]; then
      zle -M "  ${match} · ${desc}"
      _UMBRA_HINT_SHOWN=1
      return
    fi
  fi
  if (( _UMBRA_HINT_SHOWN )); then
    zle -M ""
    _UMBRA_HINT_SHOWN=0
  fi
}

_umbra_clear_cmd_hint() {
  if (( _UMBRA_HINT_SHOWN )); then
    _UMBRA_HINT_SHOWN=0
  fi
}

if (( ${#_UMBRA_CMD_KEYS} > 0 )); then
  autoload -Uz add-zle-hook-widget add-zsh-hook
  add-zle-hook-widget line-pre-redraw _umbra_cmd_hint_redraw
  add-zsh-hook preexec _umbra_clear_cmd_hint
fi

# Spotlight cheatsheet hotkey: Alt+Space (if available), Alt+/, and Ctrl+/ insert without executing.
if command -v umbra >/dev/null 2>&1; then
  _umbra_spotlight_widget() {
    local pick
    pick="$(umbra cheat --insert </dev/tty)"
    if [[ -n "$pick" ]]; then
      BUFFER="$pick"
      CURSOR=${#BUFFER}
    fi
    zle reset-prompt
  }
  zle -N _umbra_spotlight_widget
  if [[ "$(bindkey '\e ')" == *undefined-key* ]]; then
    bindkey '\e ' _umbra_spotlight_widget
  fi
  bindkey '\e/' _umbra_spotlight_widget
  bindkey '^_' _umbra_spotlight_widget
fi
