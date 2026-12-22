# Umbra Zsh fzf integration (key bindings and completion; ADR 0050).
[[ -o interactive ]] || return

if command -v fzf >/dev/null 2>&1; then
  source <(fzf --zsh)
fi
