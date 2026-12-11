# 0064 · fish is the default shell; zsh is optional

- Status: Accepted (setup v2 design approved: "Aprobado", 2026-12-09); S2 implemented
- Date: 2026-12-10
- Design: [setup-v2-design.md](../plans/setup-v2-design.md) D16, D21, D29, §6.6
- Plan: [setup-v2-s2-plan.md](../plans/setup-v2-s2-plan.md)
- Supersedes: [0004](0004-shells-zsh-first-fish-theme-only.md); the shell choice of [0044](0044-packages-shell-make-default.md)

## Context

[0004](0004-shells-zsh-first-fish-theme-only.md) made zsh the first-class shell and fish a theme only; [0044](0044-packages-shell-make-default.md) let a person choose fish or zsh, but kept zsh installed because `um` and its completions were zsh. Since the consolidation there is one binary, `umbra`, with completions for both shells ([0058](0058-one-binary-umbra.md)), and `um` is a link to it. Nothing in the core needs zsh any more. The operator wants fish: a shell that is usable the moment it starts, with autosuggestions and syntax colors and no framework to install.

## Decision

- **fish is the default login shell** (D16). The shell stage installs it with the system package manager, adds it to `/etc/shells` and runs `chsh`, for the person the run is for. zsh is a choice in the manifest (`shell.name`), not a default. A person who declines, or picks `bash`, keeps bash: the stage changes nothing about their login shell.
- **Plugins through fisher, pinned** (D21, D29). The stage installs fisher 4.4.8, fzf.fish v11.0 and autopair.fish 1.0.4 without running fisher's installer or the network at shell start: it downloads each one's tarball from `https://codeload.github.com/<owner>/<repo>/tar.gz/refs/tags/<tag>` (no GitHub API calls), checks it against `manifests/fish.json`, and extracts `functions/`, `conf.d/` and `completions/` into `~/.config/fish`. It then writes `~/.config/fish/fish_plugins` with the three plugins, so the person's own `fisher update` works afterwards. A pin that does not match installs nothing: the stage checks every plugin before it writes any.
- **The pins are content checksums, not the tarball's sha256** (ruling of S2, Task 4). A pin's `sha256` is the sha256 of the text made of one line per file the stage extracts (regular files under `functions/`, `conf.d/` and `completions/`), sorted by relative path: `<path>\t<sha256 of the file>\n`. Two reasons: GitHub does not promise byte-stable tarballs, so a tarball checksum could break with no change to the plugin; and a content checksum can be computed from a `git clone` at the tag, while codeload was not reachable from the environment that wrote this. It protects what is installed, which is the files. The downloads still come from codeload. `internal/fishplug` computes the checksum from the downloaded archive and `scripts/fish-pins.sh` computes it from a clone; a test checks that the two agree.
- **The theme and the prompt stay in `config/`**: fish gets the Umbra colors, Starship and the `umbra` completions as plain configs, as before. What changes is that they are now the shell, not a courtesy.

## Consequences

- **The shell stage is fatal** (D24, D7): a failed fish install, `chsh` or pin check stops the run, because every later stage assumes the shell it set up. `--resume` continues from it.
- **Omarchy keeps its login shell** (design §6.3): the stage installs fish and its plugins there but does not run `chsh`. The user and shell stages are skipped on macOS and Windows.
- **A re-run** that changes the shell makes the new one the login shell and leaves the old one installed (D23).
- **Operator step: the pins.** `scripts/fish-pins.sh` clones each pin's repository at its tag and rewrites its `sha256` in `manifests/fish.json`; it runs when a plugin version changes. Its caveat: codeload tarballs are `git archive` output and a clone is not, so a plugin whose `.gitattributes` uses `export-ignore` or `export-subst` would not match. None of the three do.
- **Operator caveat: confirm the pins on the first real e2e run.** The pins were computed from clones, and nobody could reach codeload while they were written. On the first `umbra-e2e` run with network access, check that the shell stage passes on every distro (a `fish plugin … checksum mismatch` in a report means codeload's archive content differs from the clone's); if it does, refresh the pins from the archives and review the difference before committing.
- ADR 0004's "fish gets the look, not the shell integration" and 0044's "zsh stays installed because of `um`" no longer hold.

## Revisit when

- A fourth plugin joins the pins, or fisher changes its layout.
- A person asks for zsh as the default often enough that the TUI should offer it first.
