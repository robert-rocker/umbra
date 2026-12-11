# Announcement drafts (v1.0)

**State:** drafts. You post them; nothing here was sent anywhere. Replace `<SITE>` with the live address and re-check every claim against the [release notes](release-notes-v1.0.md) on launch day: if an issue was cut, cut its sentence.

Rules for all of them: say what it is in the first line; show the read-first command, not only the pipe; no "revolutionary", no comparison that names another project as worse; answer every reply for 48 hours.

## Blog post

**Title:** Umbra 1.0: one command, and a second run that changes nothing

Umbra sets up a shell, a prompt, an editor and a set of tools on the Linux you already have. It is not a distro. It runs on WSL, on native Ubuntu and Arch, and on Omarchy, and it themes everything from one color map.

I built it because I kept rebuilding the same environment: a new WSL distro, a new laptop, a work machine that must not see my personal accounts. Dotfile repos solved the files. They did not solve the questions around them: what happens when I run it twice, how do I say no to one part, and what does it do on a system that already has opinions.

So 1.0 is a set of promises, each with a test that runs on every release.

**A second run changes nothing.** The install runs twice in fresh Ubuntu and Arch containers. The second run must change no file and create no backup.

**Every default has an exit.** zsh, Starship, Neovim and zellij are the defaults. Each can be unticked in the menu, turned off with a variable (`UM_SHELL=fish`, `UM_THEME=lux`, `UM_ENABLE_K8S=0`), skipped with `--skip`, or overridden in `~/.zshrc.local`.

**Layers stand alone.** The Omarchy theme installs without the rest. On Omarchy, Umbra adds a theme, zsh and Starship, and leaves Omarchy's editor, terminal, fonts and updates alone.

**Personal and work stay apart.** The work profile installs only the AI tools a company allows and connects no external MCP server.

**Nothing phones home.** No telemetry in the installer, no analytics on the site.

Read the script before you run it:

```sh
curl -fsSLo install.sh https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/v1.0.0/install.sh
less install.sh
bash install.sh --dry-run
```

What is not there yet: Fedora and macOS, light and void variants of the Omarchy theme, and the notes-and-agents layer I use every day, which stays private until it is good enough.

Docs, philosophy and roadmap: `<SITE>`. Source: https://github.com/robert-rocker/umbra-bootstrapper

## Mastodon

**Post 1**

Umbra 1.0 is out. One command sets up zsh, Starship, Neovim, zellij and a set of CLI tools on WSL, Ubuntu, Arch or Omarchy, themed from one color map.

It is not a distro. Every default has an exit, and a second run changes nothing: that is tested on every release.

`<SITE>`

#Linux #dotfiles #WSL #Omarchy #CLI

**Post 2 (reply)**

Read it before you run it:

curl -fsSLo install.sh https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/v1.0.0/install.sh
less install.sh
bash install.sh --dry-run

No telemetry. MIT.

**Alt text for the screenshot:** The Umbra home page: the words "Dark by default. Sharp by design." beside a dark disc ringed by a violet-to-gold corona, above an install command.

## Show HN

**Title:** Show HN: Umbra – a dev environment installer whose second run changes nothing

**URL:** `<SITE>`

**First comment:**

I'm the author. Umbra is a layer on an existing Linux: one command installs zsh, Starship, Neovim, zellij and a set of CLI tools, and chezmoi deploys the dotfiles. It runs on WSL (Ubuntu, Arch), native Ubuntu and Arch, and Omarchy.

What I think is different is that the behaviour is specified and tested, not only the files:

- Idempotency: the install runs twice per release in fresh containers; the second run must change no file.
- Opt-outs: each default has a menu item, an env var, `--skip`, or `~/.zshrc.local`.
- It does not take over: on Omarchy it adds a theme, zsh and Starship and never runs a system update.
- A work profile that installs only company-allowed AI tools and no MCP servers.

On `curl | bash`: the docs lead with download, read, `--dry-run`. The binary it fetches is sha256-pinned and cosign-signed with build provenance.

Limits: no Fedora or macOS yet; real-terminal and real-WSL checks are still partly manual; a few vendor installers are not pinned yet. *(Remove the last clause if R-03 closed.)*

Stack: bash for the installer, Go (Bubble Tea) for the menu, chezmoi for dotfiles, Python for the theme generator. Happy to answer anything about the test setup.

## r/linux

**Title:** Umbra 1.0: an opinionated dev environment installer where every default has an exit

Check the subreddit's self-promotion rule on the day; if it asks for a text post, use the Show HN comment above as the body and add:

- License: MIT.
- Not a distro; nothing is replaced outside your home directory except packages.
- What it installs, per platform: `<SITE>/start/install/`.

## r/unixporn

Needs a real screenshot, so it waits for R-12. Follow the subreddit's title format, which is `[WM] title`:

**Title:** [Hyprland] Umbra: one palette for terminal, prompt, Neovim, zellij and Omarchy

**Comment:** the details list the subreddit asks for: WM, terminal, shell, prompt, editor, font (JetBrainsMono Nerd Font), wallpaper (in the theme repo, CC BY 4.0), dotfiles link, and the theme install command.

## Omarchy community

Whether r/omarchy exists, and where Omarchy themes are announced, was **not verified**. Check the Omarchy site and its Discord for the current place. Post the theme, not the installer:

**Title:** Umbra theme for Omarchy: dark violet, one command

```sh
omarchy theme install https://github.com/robert-rocker/omarchy-umbra-theme.git
```

It is only a theme: `colors.toml`, icons, two 4K wallpapers. An optional installer adds zsh and Starship in the same colors and leaves Omarchy's own setup alone.
