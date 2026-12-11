# 0024 · Real WSL test tier and opt-in .wslconfig

- Status: Accepted
- Date: 2026-10-30

## Context

ADR 0009 says real WSL cannot run on this machine, and uses Docker. Neither holds on the Windows machine of the bootstrap-fix run: `wsl.exe` is reachable and there is no Docker. The container image also ships `sudo`, `git` and a NOPASSWD user, so no automated test ever started from the state that failed. During reproduction, a test distro rewrote the Windows `.wslconfig` through interop, because ADR 0008 lets the personal profile do so by default. That file is global: it affects every distro.

## Decision

- Tests of WSL behavior use real disposable distros named `umbra-test-*`, created by `scripts/wsl-test-distro.sh` and recorded in a ledger. It terminates or unregisters only names in that ledger, never the session's own distro, and has no `--shutdown`.
- Tiers: static checks, containers, real WSL. Only real WSL can turn a gate green. A gate means two runs on a fresh distro, the second changing nothing.
- Fresh Arch has two starting states: *installed* (the image's first-launch script ran, keyring ready) and *imported* (it did not). The bootstrap gate covers both.
- The root-without-sudo guard runs on a disposable distro. No container runtime is required for it.
- `.wslconfig` is opt-in for every profile: the bootstrapper prints the recommended settings, and `--enable-wslconfig` applies them. This amends ADR 0008.
- `/etc/wsl.conf` is merged, not replaced, and backed up only when it changes.

## Consequences

- WSL gates need a Windows machine, so they cannot run in CI.
- Running shipped code in a test distro can still reach Windows through interop; `.wslconfig` was the one write found in the code.
- Existing machines keep their `.wslconfig`, and new ones get a printed suggestion.
- ADR 0009's Docker tests stay as they are; they prove packages and permissions only.

## Revisit when

- CI can run real WSL.
- Interop needs to be off in test distros.
