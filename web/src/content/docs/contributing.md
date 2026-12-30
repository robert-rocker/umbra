---
title: Contributing
description: How to report a problem, propose a change and send a pull request.
---

Thank you for helping. Small, focused changes are the easiest to review.

## Report a problem

Open an issue on [umbra](https://github.com/robert-rocker/umbra/issues) with:

- your system (WSL, native, Omarchy; distro and version);
- the command you ran;
- the last lines of the log in `~/.local/state/um/`.

Remove anything private from the log first.

## Propose a change

Open an issue before a large change, so we agree on the approach first. A change fits Umbra when it keeps the [philosophy](../philosophy/): a default that works, an exit for it, and no new dependency without a reason.

## Send a pull request

1. Fork [umbra](https://github.com/robert-rocker/umbra) and branch from `dev` (from `main` for an urgent fix), and send the pull request back there.
2. Run `scripts/verify.sh`. It needs bash, zsh, shellcheck and Go.
3. Add or update a test. A fix comes with a test that failed before it.
4. Start the title with `feat:`, `fix:` or what fits (`docs:`, `chore:`): merging makes the next version from it.
5. Keep colors out of your change: every color comes from the generated theme files.

## Conduct

Be kind and specific. Disagree with the change, not the person.
