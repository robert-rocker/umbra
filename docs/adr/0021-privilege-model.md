# 0021 · Privilege model of the bootstrapper

- Status: Accepted
- Date: 2026-10-30

## Context

A fresh Arch WSL starts as `root` with no other user, no `sudo` and no `git`. The bootstrapper calls `sudo` directly on 43 lines, and `install.sh:31` fails there with exit 127 (`docs/bootstrap-fix/arch-failure-report.md`, H1). With `%wheel ALL=(ALL) ALL` and no terminal, every `sudo` in stage 2 stalls for five minutes, then fails (H7). Sudoers files load in name order and the last match wins, so `/etc/sudoers.d/wheel` overrides numbered files (H15). ADR 0008 limits edits to migrated scripts.

## Decision

- The bootstrapper works as `root` with no other user, and as a regular user. It never assumes `sudo`, and never calls it as `root`.
- Every privileged command goes through one helper, `run_priv`. A direct `sudo` elsewhere is a defect, and a test fails on it. `install.sh` holds its own copy, as nothing else is fetched yet.
- `/etc/sudoers.d/10-wheel` grants `%wheel ALL=(ALL:ALL) ALL`. Stage 1 also adds `zz-umbra-bootstrap`, a temporary NOPASSWD rule for the new user; it sorts last, so it takes effect. Stage 2 removes it when it finishes. Both are validated with `visudo -cf` before being installed. `/etc/sudoers` is never edited.
- A password comes from a terminal or `UM_USER_PASSWORD_FILE`; otherwise the account is locked and the run says how to set one. `UM_PASSWORD` is retired. "A terminal" means stdin and stdout are terminals: `/dev/tty` opens even when nothing is attached.
- An existing user named by the operator is reused, and its password is left alone.
- Routing `sudo` through `run_priv` is an approved edit to migrated scripts, in addition to the list in ADR 0008.

## Consequences

- One failure message explains every missing privilege.
- Between stage 1 and the end of stage 2 the user has passwordless sudo. On WSL, access to the Windows account already gives root through `wsl -u root`, so this adds little.
- `makepkg` and `yay` call `sudo` themselves, outside `run_priv`. They work inside that window or with a terminal.
- A failed stage 2 leaves the rule in place until a re-run finishes.

## Revisit when

- The bootstrapper runs on a system where the Windows account does not imply root.
- `sudo` is replaced by another tool on a supported distro.
