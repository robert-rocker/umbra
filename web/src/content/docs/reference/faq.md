---
title: FAQ
description: Short answers to the questions people ask first.
---

## Is Umbra a distro?

No. It layers on the Linux you already have: WSL Ubuntu or Arch, native Ubuntu or Arch, or Omarchy.

## Will it overwrite my dotfiles?

If a file already exists where Umbra deploys one, it is backed up first with a `.backup.<time>` suffix. Files Umbra does not manage, such as `~/.zshrc.local`, are never touched.

## Is `curl | bash` safe?

It is as safe as the script you pipe. So read it first: download it, open it, and run `plan` first (`bash install.sh plan --mode work`). The binary it downloads is sha256-pinned and signed. See [Verify what you run](../../guides/verify/).

## Can I run it twice?

Yes. A second run with the same choices changes nothing. This is tested on every release.

## Can I use fish?

fish is the default: `umbra setup` installs it, makes it your login shell (Omarchy keeps its own), and adds fisher with fzf.fish and autopair.fish. Pick zsh or bash in the TUI's shell screen, or with `"shell": {"name": "zsh"}` in the manifest.

## Does it work on Fedora or macOS?

Not yet. Both are on the [roadmap](../../roadmap/). The generated theme files are plain files you can copy by hand on any system.

## Does it replace Omarchy's setup?

No. On Omarchy, Umbra adds a theme, zsh, Starship and missing tools. Omarchy keeps its editor, terminal, fonts and updates.

## What is the AI layer, and where is it?

Rules and adapters for the coding agents you already use, the AI-Standard and the Orchestrator, in `ai/` of the [umbra repository](https://github.com/robert-rocker/umbra). It ships as `umbra-ai.tar.gz` in each release, and the environment never needs it.

## Does Umbra collect anything?

No. There is no telemetry in the installer and no analytics on this site.

## How do I remove it?

By hand for now; see [Removing Umbra](../../guides/opting-out/#removing-umbra).

## Where do I report a problem?

Open an issue on [umbra](https://github.com/robert-rocker/umbra/issues). For a security problem, see [Security](../../security/).
