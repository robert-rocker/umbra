---
title: Layers
description: The environment, the themes and the AI layer each work without the others.
---

Umbra has three layers. You can take one and leave the others.

| Layer | What it is | Works without |
|---|---|---|
| **Environment** | the one command: shell, prompt, editor, tools, dotfiles | the themes repo and the AI layer |
| **Themes** | one color map, generated for every app; the Omarchy theme is its own repo | the bootstrapper |
| **AI layer** | rules and adapters for the coding agents you already use, the AI-Standard and the Orchestrator | in `ai/` of the public repository, shipped as `umbra-ai.tar.gz` in each release; the environment never needs it |

## What "stands alone" means in practice

- The bootstrapper carries its own copies of the generated theme files, so it runs with no other Umbra repo present.
- The Omarchy theme installs with `omarchy theme install` and nothing else.
- The AI layer appears in the menu only when your own GitHub credentials can read its repos. `UM_AI_ACCESS=0` hides it.

## On Omarchy

Omarchy owns its defaults. Umbra adds fish (or zsh, if you choose it) without making it your login shell, Starship and missing tools, and never replaces Omarchy's editor, terminal, fonts or updates. See [Omarchy](../../start/omarchy/).

## How it is tested

Each release runs the bootstrapper in a container with no access to the other repos, and installs the theme from its own repo into a bare Arch container.
