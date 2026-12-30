---
title: WSL
description: Umbra on WSL Ubuntu and WSL Arch, inside a distro, including a fresh distro that only has root.
---

Supported: WSL Ubuntu 24.04 and 26.04, and WSL Arch. You get every component, plus WSL tuning and an Umbra profile for Windows Terminal.

## Get a distro

In PowerShell, as your normal user, `wsl --install -d <distro>` creates one (`wsl --list --online` lists the names). [`install.ps1`](../install/) sets up the Windows side only: it does not create or set up a distro. Umbra itself runs inside the distro.

## A distro that already has your user

Run [the command](../install/) as that user, in a terminal. `umbra setup` opens the TUI, asks everything first and asks for your `sudo` password once. Nothing else is different.

## A fresh distro that only has root

Arch always starts as `root`. Ubuntu does when its first launch was skipped or it was imported. Run the same command as `root`, in a terminal:

```sh
curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh | bash
```

1. `install.sh` installs `umbra` and `umbra-tui` and ends in `umbra setup`, which opens the TUI.
2. As root, the TUI's first screen is your user: a name and a password. Then it asks the rest (Mode, shell, tools, AI, agents, logins) and shows the plan.
3. The user stage creates your user with `sudo`, makes it the WSL default user in `/etc/wsl.conf`, and copies Umbra into its home. In WSL this stage is not timed.
4. The run is then handed to your user: every later stage runs as you, in the same session, with no restart in between. Your user can use `sudo` without a password only while that run lasts.

Without a terminal, script it: `printf '%s\n' "$PASSWORD" | umbra setup --manifest FILE --mode personal --password-stdin`, with `user.name` in the manifest.

When it ends, restart the distro so you log in as your user instead of `root`:

```powershell
wsl.exe --terminate <distro>
wsl.exe -d <distro>
```

From then on run Umbra as that person, not as root: `umbra setup` again to change your choices (it shows the difference first), or `umbra setup --resume` to continue a run that stopped.

## What the WSL component does

- Merges systemd, interop and automount `metadata` into `/etc/wsl.conf`.
- Warns when your shell starts under `/mnt/*` and moves it home. `UM_NO_AUTOCD=1` keeps it there.
- Adds `explorer` and `winhome` aliases.
- Adds an "Umbra · <distro>" profile and the Umbra color schemes to Windows Terminal, and installs JetBrainsMono Nerd Font for your Windows user. Your own profiles stay as they are.

The Windows-side `.wslconfig` affects every distro, so it is written only with `--enable-wslconfig`. Work Mode never writes it.

`/etc/wsl.conf` changes apply after `wsl.exe --terminate <distro>`. Umbra never runs `wsl.exe --shutdown`.

## Good to know

- Keep projects under `~/`. File access under `/mnt/c` is 10 to 20 times slower.
- Select a Nerd Font in your terminal, or icons show as boxes.

## Troubleshooting

| You see | What to do |
|---|---|
| `umbra: no terminal; run "umbra setup --manifest <file>"` | run it in a terminal, or script it as above |
| Still `root` when you open the distro | it has not restarted since the user stage; run the two `wsl.exe` lines |
| `umbra setup needs sudo` | run it in a terminal so it can ask, or run `sudo -v` first |
| A stage failed | fix what the report names, then run `umbra setup --resume` as your user |
| `umbra doctor` warns about `/etc/sudoers.d/zz-umbra-setup-<you>` | a setup run was killed before it could remove it: `sudo rm` that file |
