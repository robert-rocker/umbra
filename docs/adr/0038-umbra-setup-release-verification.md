# 0038 · Release and verification of umbra-setup

- Status: Accepted (approved: G1, 2026-11-04)
- Date: 2026-11-04
- Supersedes: 0016 (removed 2026-11-07) (gum was the fallback until 0.3.0; removed 2026-11-05)

## Context

`umbra-setup` (ADR 0037) has to run on a fresh machine with no Go, no cosign and no `gh`. Today the only thing the bootstrapper downloads interactively is gum, pinned by version and checked against `env/wsl/install/checksums.sha256` (ADR 0016). The operator asked for a fixed release with sha256 and the security practices that professional TUIs use (G0 D2). They chose "sha256 fijado + firma si hay tool" and "Respaldo durante una versión" for gum.

What comparable projects do, read on 2026-11-04:
- Charm's own releases sign `checksums.txt` with cosign keyless and publish `checksums.txt.sigstore.json`. Users verify with `cosign verify-blob --certificate-identity … --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' --bundle checksums.txt.sigstore.json ./checksums.txt`, then `sha256sum` (catwalk release pages, e.g. https://github.com/charmbracelet/catwalk/releases/tag/v0.52.36). Checked on catwalk only; that gum does the same is `verify`.
- GoReleaser's signing docs (https://goreleaser.com/customization/sign/) say signing is off by default (`artifacts` default `none`; default `cmd` is `gpg`). The keyless form is `cmd: cosign`, `signature: "${artifact}.sigstore.json"`, `args: ["sign-blob", "--bundle=${signature}", "${artifact}", "--yes"]`, `artifacts: checksum`.
- The GoReleaser supply-chain example (https://github.com/goreleaser/goreleaser-example-supply-chain) adds `sboms:` (Syft) for archives and source. Because the SBOMs are in `checksums.txt`, one signature covers them. Its release workflow needs `contents: write`, `id-token: write` and `attestations: write`, and runs `actions/attest-build-provenance` with `subject-checksums: ./dist/checksums.txt`. Every action is pinned by commit SHA.
- GitHub's docs (https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations/using-artifact-attestations-to-establish-provenance-for-builds) use `actions/attest@v4` and verify with `gh attestation verify <file> -R <owner>/<repo>`. A search snippet of the same docs says attestations alone give SLSA v1.0 Build Level 2 and that Free plans get them on public repos only. The fetched page did not show that text: `verify`.
- mirador ships a `.sha256` per archive and a GitHub provenance attestation for every artifact, and updates only on request (https://github.com/jchultarsky/mirador).

## Decision

- **Build.** `.goreleaser.yaml` in the bootstrapper builds `linux/amd64` and `linux/arm64` with `CGO_ENABLED=0` and `-trimpath`. Checksums go to `checksums.txt`, Syft SBOMs to `sboms:` for archives and source, and cosign keyless signs `checksums.txt` into `checksums.txt.sigstore.json`.
- **CI.** A release workflow runs on `v*` tags only, with the permissions above and nothing more. Every action is pinned by commit SHA. It adds a build provenance attestation over `checksums.txt`. The operator pushes the tag; agents never tag, push or publish (GL-PER-03).
- **Install, required.** `install.sh` downloads `umbra-setup` for one pinned version and checks it against a sha256 in `env/wsl/install/checksums.sha256`, the same path every pinned download takes. A missing or wrong hash stops before the TUI starts. The trust anchor is the bootstrapper's git checkout.
- **Install, extra when available.** When `cosign` is on `PATH`, `install.sh` also runs `cosign verify-blob` on `checksums.txt` with the release workflow's certificate identity pinned to the tag. When `gh` is on `PATH` and logged in, it also runs `gh attestation verify`. A failed extra check stops the install. A missing tool is reported once and skipped.
- **Placement.** The verified binary is copied to `~/.local/bin/umbra-setup` so it can be re-run (ADR 0037). It never uses sudo and never overwrites an `umbra-setup` that is not ours.
- **Updates.** Updates happen only on request: run `install.sh` again, or later `umbra-setup --update`, which takes the same verified path. There is no background update check and no telemetry.
- **Fallback.** If the binary cannot be fetched or verified, `install.sh` says why and stops (exit 1), naming `--yes`, `--profile` and `--components` to install without the TUI. Without a TTY, or with `--yes` or `--components`, nothing is downloaded. (Amended 2026-11-05: the gum selector was the fallback until umbra-setup 0.3.0 was pinned; the operator removed it then, "removamos el gum menu".)
- **Docs.** The README shows how to verify by hand: `sha256sum --check --ignore-missing checksums.txt`, the `cosign verify-blob` line and the `gh attestation verify` line.

## Consequences

- Bumping `umbra-setup` is a version and checksum change in `checksums.sha256`, tested by `unit_setup_fetch.sh` and the PTY suite.
- Signatures and attestations protect users who check them and the release record. On a fresh machine the guarantee is the pinned sha256, which is as strong as the git checkout it comes from.
- Releases need a public bootstrapper repo (it is public) and GitHub Actions with OIDC.
- GoReleaser, cosign and Syft are needed only in CI.

## Revisit when

- cosign or the Sigstore bundle format changes in a breaking way.
- Releases need targets beyond Linux (macOS, Windows are Planned).
