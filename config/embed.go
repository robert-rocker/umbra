// Package config embeds Umbra's plain shared dotfiles into the single static
// umbra binary so `umbra apply` works standalone on any OS without a git clone.
package config

import "embed"

// FS holds all plain shared config files under config/.
//
//go:embed fastfetch/config.jsonc git/umbra.gitconfig nvim/init.lua zellij/config.kdl ghostty/config zsh/zshrc zsh/core.zsh zsh/fzf.zsh zsh/aliases.zsh zsh/hints.zsh zsh/plugins.zsh bash/umbra.bash fish/conf.d/umbra.fish starship/starship.toml powershell/profile.ps1 omarchy/umbra.lua
var FS embed.FS
