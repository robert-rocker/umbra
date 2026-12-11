---
title: A work-only WSL
description: Keep work and personal apart with a WSL distro that only ever runs in work Mode.
---

A separate distro is the simplest boundary: its own home, its own shell history, its own credentials.

Check your company's rules first. Work Mode limits what Umbra does; it does not replace them.

## 1. Create the distro

From PowerShell:

```powershell
wsl --install Ubuntu-26.04 --name work
```

`wsl --list --online` shows the distro names your Windows offers.

## 2. Install in work Mode

Inside the new distro:

```sh
curl -fsSLo install.sh https://raw.githubusercontent.com/robert-rocker/umbra/main/install.sh
less install.sh
bash install.sh setup --mode work
```

If the distro starts as `root`, follow [the restart point](../../start/wsl/#a-fresh-distro-that-only-has-root) and pass `setup --mode work` there too.

`install.sh` hands its arguments to `umbra`, so this is `umbra setup --mode work`, once: the distro then stays in work Mode.

## 3. What work Mode leaves out

- No personal AI account and no opencode.
- No external MCP server. The AI rules are linked for the allowed agents only.
- The Windows `.wslconfig` is never written, because it affects every distro.
- From a vault, only `work-readable/` is read, and only tasks and habits are written.

## 4. Keep it that way

The distro records its Mode once. Every later `umbra` command uses it and refuses the personal Mode; only `umbra mode set personal` would change it, and it shows what changes and asks first. Nothing in the shell needs to say work.

Sign in to company accounts only in this distro, and to personal accounts only in your other one.
