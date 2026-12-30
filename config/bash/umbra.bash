# ~/.bashrc.d/umbra.bash — Umbra cross-OS Bash configuration (Linux, WSL, Omarchy; ADR 0050)
# Managed by Umbra; user lines in ~/.bashrc outside the Umbra markers are never touched.

export XDG_CONFIG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}"
export XDG_DATA_HOME="${XDG_DATA_HOME:-$HOME/.local/share}"
export XDG_CACHE_HOME="${XDG_CACHE_HOME:-$HOME/.cache}"
export XDG_STATE_HOME="${XDG_STATE_HOME:-$HOME/.local/state}"

export EDITOR="nvim"
export VISUAL="nvim"

# Put user-level tools and mise shims on PATH before checking or initializing tools.
if [ -d "$HOME/.local/share/mise/shims" ]; then
  case ":$PATH:" in
    *":$HOME/.local/share/mise/shims:"*) ;;
    *) export PATH="$HOME/.local/share/mise/shims:$PATH" ;;
  esac
fi
if [ -d "$HOME/.local/bin" ]; then
  case ":$PATH:" in
    *":$HOME/.local/bin:"*) ;;
    *) export PATH="$HOME/.local/bin:$PATH" ;;
  esac
fi

if command -v bat >/dev/null 2>&1; then
  export MANPAGER="bat -l man -p"
fi
if command -v delta >/dev/null 2>&1 && [ -f "$XDG_CONFIG_HOME/umbra/git/delta.gitconfig" ]; then
  export GIT_PAGER="delta --config $XDG_CONFIG_HOME/umbra/git/delta.gitconfig"
fi
if [ -f "$XDG_STATE_HOME/umbra/mode" ]; then
  read -r UMBRA_MODE < "$XDG_STATE_HOME/umbra/mode" 2>/dev/null && export UMBRA_MODE
fi

case $- in
  *i*)
    # Activate mise universal toolchain when installed (Layer A, ADR 0050).
    if command -v mise >/dev/null 2>&1; then
      eval "$(mise activate bash)"
    fi
    # Prompt (Starship), directory jumping (zoxide), and fuzzy finder (fzf).
    if command -v starship >/dev/null 2>&1; then
      eval "$(starship init bash)"
    fi
    if command -v zoxide >/dev/null 2>&1; then
      eval "$(zoxide init bash)"
    fi
    if command -v fzf >/dev/null 2>&1; then
      eval "$(fzf --bash)"
    fi
    ;;
esac
