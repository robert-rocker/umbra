# Umbra Zsh plugins: autosuggestions, then syntax highlighting last (ADR 0050).
[[ -o interactive ]] || return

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

# zsh-syntax-highlighting must be loaded last.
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
