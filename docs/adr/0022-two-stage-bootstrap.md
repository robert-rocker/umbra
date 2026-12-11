# 0022 · Two-stage bootstrap with an explicit resume

- Status: Accepted
- Date: 2026-10-30

## Context

`/etc/wsl.conf` `[user] default` applies only after the distro restarts, so a first boot splits in two. Today a one-shot hook in `~/.bashrc` resumes the work. On systemd distros the first launch of a user, of any kind, runs `login` on a hidden pty, so the hook fires there, deletes its marker, and dies with that launch: stage 2 is lost with no message (`docs/bootstrap-fix/arch-failure-report.md`, H9). The old restart step also offers `wsl.exe --shutdown`, which stops every distro on the machine.

## Decision

- Stage 1 runs as root and ends by printing the exact commands: `wsl.exe --terminate <distro>`, `wsl.exe -d <distro>`, `umbra bootstrap resume`. Nothing inside a distro restarts it, and `wsl.exe --shutdown` is not used.
- State between stages is a marker file, `~/.local/state/um/bootstrap.env`. It holds the selection, never a secret, and it is removed only after stage 2 succeeds, so a failed run can be retried.
- `umbra` is a small temporary command at `/usr/local/bin/umbra`, offering `bootstrap resume` and `bootstrap status`. It refuses to overwrite an `umbra` that is not its own, and removes itself when stage 2 succeeds, so ADR 0005 keeps holding: afterwards `umbra` means `um`, or nothing.
- A reminder in `/etc/profile.d/` only prints. No shell startup file starts stage 2.
- The repo is staged with `git clone`, which resolves the `.git` file of a submodule checkout.

## Consequences

- One extra command for the operator.
- A hidden session cannot lose stage 2.
- The Umbra AI clone moves to stage 2, so it runs as the user and lands in the user's home.

## Revisit when

- WSL offers a supported way to run a command once, visibly, after a restart.
- A permanent `umbra bootstrap` command is wanted (needs an amendment to ADR 0005).
