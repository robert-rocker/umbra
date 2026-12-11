# 0063 · The setup suite: fresh containers, three profiles, timed

- Status: Accepted (setup v2 design approved: "Aprobado", 2026-12-09); the first baseline is done (commit a2122fa) and the limits for minimal and default are fixed from it; full's limit is 200 s, set by the person (2026-12-10)
- Date: 2026-12-09
- Design: [setup-v2-design.md](../plans/setup-v2-design.md) §8, D19, D20, D27, D28, D32; approach 4.2a
- Related: [0061](0061-operator-routines-move-into-umbra.md) (the operator routines that were in a private repository), [0062](0062-umbra-setup-manifest-and-stages.md)

## Context

Nothing measures how long Umbra takes to make a machine ready, and nothing runs the install end to end on the distros people use. The operator's target is a ready environment in under a minute and a half; CI minutes are scarce, so the suite must be useful without them.

## Decision

- **A Go program, stdlib only** (approach 4.2a): `go run ./cmd/umbra-e2e --dist DIR`, where `DIR` holds a release built by `scripts/release-dist.sh`. It runs anywhere with a container runtime, Windows included.
- **Runtimes** (D28): Docker, Podman or `wslc`, picked by `--runtime` or found on the `PATH` (Podman, then Docker, then `wslc`), using only what the three share: `pull`, and `run --rm` with `-v` and `-e`. A failed pull falls back to a local copy of the image.
- **Fresh images** (D19): `ubuntu:24.04`, `fedora:latest`, `archlinux:latest`, as root, real network, no caches. Inside each, `run.sh` installs what `install.sh` needs when it is missing (outside the clock), installs the release with `install.sh`, and runs `umbra setup --manifest <profile> --mode personal --json`: the unattended path the TUI will call.
- **Matrix** (D27): per distro, the default profile three times, then minimal and full once.
- **Limits** (D20, D32): the median install time of each profile against 60 s (minimal), 90 s (default) and 200 s (full), the same for every distro. `--baseline` only reports. The rule: a profile's limit is the largest median over the three distros x 1.25, rounded up to the next 5 s, with default capped at 90 s (D32). The first baseline (commit a2122fa) gave medians of 72.8 s (ubuntu), 66.2 s (fedora) and 64.0 s (arch) for default, and 42.0 s, 45.0 s and 43.8 s for minimal. Minimal: 45.0 x 1.25 = 56.25, so 60 s. Default: 72.8 x 1.25 = 91, so 95 s, capped at 90 s by D32. The baseline ran through an HTTPS-intercepting proxy, so its times are an upper bound. **full is 200 s, set by the person (2026-12-10), not derived**: inside the test containers rust (static.rust-lang.org) and helm (get.helm.sh) were unreachable, so the full runs are recorded as failed and give no median.
- **Findings:** `over` (a median above its limit), `failed` (a report with a failed stage, or no report at all: Umbra's failure), `env` (the container could not run: the runtime's). Exit 0 with none.
- **Results:** every run is appended as one JSON line (date, commit, runtime, distro, profile, run, the report with per-stage times) to `docs/measurements/setup.jsonl`, so regressions show over time.
- **CI:** `.github/workflows/e2e.yml` runs it by hand only (`workflow_dispatch`) and uploads the results.

## Consequences

- The suite needs a complete `manifests/mise.lock`: without it, tool installs reach GitHub's API, which is blocked in the agent's environment and rate-limited elsewhere. The first lock and the first baseline are operator steps.
- The first smoke run (Ubuntu, Docker, in the agent's environment) found three engine bugs, fixed before this ADR: `sudo` as root, an empty package index, and the mise bootstrap. It also showed the base stage alone (git, curl, build-essential) taking 27–107 s on the same packages: the mirror's speed, and a reason for D32's "build tools only when a selected tool needs them".
- S2 adds the user stage (the password on stdin), `umbra doctor`, the login shell, the tools on `PATH`, the pre-seeded AI `.md` files and `umbra orchestrator check` to each run's checks; S3 fixed the limits from the baseline (minimal and default; the person set full to 200 s); flow C gets a PowerShell script that writes the same JSON.

## Revisit when

- A runtime's CLI drifts from the shared subset, or the matrix needs a distro family beyond apt, dnf and pacman.
