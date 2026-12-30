# Umbra Zsh plugins: static Antidote bundle (0 ms manager overhead), fallback to OS packages (ADR 0068).
[[ -o interactive ]] || return

_umbra_zsh_cfg="${XDG_CONFIG_HOME:-$HOME/.config}/zsh"
_umbra_zsh_cache="${XDG_CACHE_HOME:-$HOME/.cache}/zsh"
_umbra_antidote="${XDG_DATA_HOME:-$HOME/.local/share}/antidote/mattmc3/antidote/antidote.zsh"
_umbra_bundle="$_umbra_zsh_cache/plugins.zsh"
_umbra_txt="$_umbra_zsh_cfg/.zsh_plugins.txt"

# Re-bundle only when the user edits .zsh_plugins.txt after the static bundle was generated.
if [ -r "$_umbra_antidote" ] && [ -r "$_umbra_txt" ] && [ "$_umbra_txt" -nt "$_umbra_bundle" ]; then
  mkdir -p "$_umbra_zsh_cache"
  (
    source "$_umbra_antidote"
    antidote bundle < "$_umbra_txt" > "${_umbra_bundle}.tmp" && mv "${_umbra_bundle}.tmp" "$_umbra_bundle"
  ) 2>/dev/null || rm -f "${_umbra_bundle}.tmp"
fi

if [ -r "$_umbra_bundle" ]; then
  source "$_umbra_bundle"
else
  # Fallback when the static pinned bundle has not been installed yet.
  for _umbra_p in \
    /usr/share/zsh/plugins/zsh-autosuggestions/zsh-autosuggestions.zsh \
    /usr/share/zsh-autosuggestions/zsh-autosuggestions.zsh \
    /opt/homebrew/share/zsh-autosuggestions/zsh-autosuggestions.zsh \
    /usr/local/share/zsh-autosuggestions/zsh-autosuggestions.zsh; do
    if [ -r "$_umbra_p" ]; then
      source "$_umbra_p"
      break
    fi
  done

  # Syntax highlighting must be loaded last.
  for _umbra_p in \
    /usr/share/zsh/plugins/zsh-syntax-highlighting/zsh-syntax-highlighting.zsh \
    /usr/share/zsh-syntax-highlighting/zsh-syntax-highlighting.zsh \
    /opt/homebrew/share/zsh-syntax-highlighting/zsh-syntax-highlighting.zsh \
    /usr/local/share/zsh-syntax-highlighting/zsh-syntax-highlighting.zsh; do
    if [ -r "$_umbra_p" ]; then
      source "$_umbra_p"
      break
    fi
  done
  unset _umbra_p
fi

unset _umbra_zsh_cfg _umbra_zsh_cache _umbra_antidote _umbra_bundle _umbra_txt
