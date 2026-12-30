# Umbra Zsh non-shadowing ergonomics (ADR 0068).
# Never shadows ls, cat, rm, cp, mv, grep, or find.
[[ -o interactive ]] || return

alias ..='cd ..'
alias ...='cd ../..'

if command -v eza >/dev/null 2>&1; then
  alias ll='eza -la --icons --git'
  alias la='eza -la --icons'
  alias lt='eza --tree --level=2 --icons'
else
  alias ll='ls -la'
  alias la='ls -A'
fi

mkcd() {
  mkdir -p -- "$1" && cd -- "$1"
}

alias g='git'
command -v lazygit >/dev/null 2>&1 && alias lg='lazygit'
command -v pnpm >/dev/null 2>&1 && alias pn='pnpm'
