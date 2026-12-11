# Umbra: PATH for user-level tools and mise shims, and the prompt and directory jumper.
fish_add_path ~/.local/bin ~/.local/share/mise/shims

if status is-interactive
    type -q starship; and starship init fish | source
    type -q zoxide; and zoxide init fish | source
end
