# setup-tui · releasing umbra-setup

The operator's steps for the first and every later umbra-setup release ([ADR 0038](../adr/0038-umbra-setup-release-verification.md)). Agents tag, push or publish only when the operator asks. Pinned now: 0.6.0. Without a pinned, verified release, `install.sh` in a terminal stops and names `--yes --profile --components`.

## Before the tag

1. Install GoReleaser on the release machine, then run `goreleaser check` in `bootstrapper/`. The config was written from the docs and never validated (`verify` in `.goreleaser.yaml`).
2. Run `goreleaser release --snapshot --clean` and look at `dist/`. You should see `umbra-setup_<v>_linux_amd64.tar.gz` and `…_arm64.tar.gz`, `checksums.txt`, the SBOMs and the source archive. The snapshot has no signature.
3. Run `scripts/verify.sh` in the umbrella. Then run the real-install gate on both bases:

   ```sh
   scripts/wsl-gate-setup.sh ubuntu
   scripts/wsl-gate-setup.sh arch
   ```

## Release

4. Since M2 (ADR 0045): tag the monorepo `umbra-bootstrapper/v<version>` and push the tag; the mirror job pushes `v<version>` to the bootstrapper repo at the split commit, where its `.github/workflows/release.yml` builds, signs `checksums.txt` with cosign keyless, attaches SBOMs and attests build provenance. Check the workflow's two `verify` inputs (`go-version-file`, `args`) on its first run.
5. Check the release by hand with the commands in the bootstrapper README ("Verify umbra-setup"): `cosign verify-blob`, `sha256sum --check`, `gh attestation verify`.

## Pin it

6. In `bootstrapper/env/wsl/install/selector.sh`, set the default in `UM_SETUP_VERSION="${UM_SETUP_VERSION-<version>}"`, and the version the test `unit_setup_fetch.sh` expects ("the default pin is …").
7. In `bootstrapper/env/wsl/install/checksums.sha256`, replace the old version's two lines with one line per archive from the verified `checksums.txt`, keyed by the release URL:

   ```
   <sha256>  https://github.com/robert-rocker/umbra-bootstrapper/releases/download/v<version>/umbra-setup_<version>_linux_amd64.tar.gz
   <sha256>  https://github.com/robert-rocker/umbra-bootstrapper/releases/download/v<version>/umbra-setup_<version>_linux_arm64.tar.gz
   ```

8. Commit both files (`feat(setup): pin umbra-setup v<version>`), run `scripts/verify.sh`, push. From then on, `install.sh` in a terminal opens umbra-setup.

## History

- 0.3.0 (2026-11-05): first pinned release; the gum menu was removed with it at the operator's request (ADR 0038).
- 0.3.1 (2026-11-05): the corona sweep on the logo, stage 2 (`umbra bootstrap resume`) in umbra-setup's run screen.
- 0.3.2 (2026-11-05): the account cursor, stage 1's run order, the background in every cell, enter on restart leaves WSL, the work-policy note.
- 0.4.0 (2026-11-06): `install.ps1` drives both stages from PowerShell (`UM_DRIVER=ps1`, exit code 10, ADR 0042); the components `terminal` (Windows Terminal fragment and Nerd Font) and `pwsh` (opt-in PowerShell prompt, ADR 0043). The first `v0.4.0` tag pointed at a commit that failed CI's shellcheck (SC2015, not reported by shellcheck 0.11); no release existed for it, and the operator chose to move the tag to `f06bde5`.
- 0.5.0 (2026-11-06): the package list (`packages.tsv`, every package with a description, `e` edits it, `--skip-packages`); the Shell screen (zsh, fish or none; opt-in PowerShell 7 from winget); Make default after the run (login shell, Windows Terminal default profile after the user confirms). ADR 0044. Tag on `0939f22` after CI was green on main.
- 0.6.0 (2026-11-08): light/dark detection at boot preselects lux (OSC 11, M1 G-B4); the owner is `robert-rocker`; the `um` item installs the core from the monorepo (C1). The first release tagged in the monorepo (`umbra-bootstrapper/v0.6.0` on `42da9aa`, mirrored as `v0.6.0` on `1aabcf4`) and the first signed under the new owner (certificate URI `…/robert-rocker/umbra-bootstrapper/.github/workflows/release.yml@refs/tags/v0.6.0`). Pinned before the operator's real-install gates; GoReleaser's own checks ran only in the release workflow.
