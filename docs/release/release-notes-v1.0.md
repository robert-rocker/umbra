# Umbra v1.0.0 release notes

**State:** published 2026-12-02 as the body of the `v1.0.0` releases of [umbra-bootstrapper](https://github.com/robert-rocker/umbra-bootstrapper/releases/tag/v1.0.0) and [omarchy-umbra-theme](https://github.com/robert-rocker/omarchy-umbra-theme/releases/tag/v1.0.0) (A1 step 2 of [umbra-ui.md](../plans/umbra-ui.md)). This file is the copy of what is on GitHub; change both together. What the earlier draft promised and 1.0.0 did not ship is listed under Known limits and tracked under the `1.0.x` and `A2` labels.

---

# umbra-bootstrapper

### Umbra bootstrapper 1.0.0

*Dark by default. Sharp by design.*

Umbra sets up your shell, prompt, editor and tools on the Linux you already have, under WSL or native, with one command and one palette everywhere. It is not a distro, a cloud service or an agent framework.

1.0.0 is the first public release. Its main change: a fresh WSL install from the Windows command now finishes.

#### Install

Windows (WSL), in PowerShell as your normal user (no admin):

```powershell
irm https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.ps1 | iex
```

Linux, Omarchy, or inside a WSL distro:

```sh
curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh | bash
```

Both commands follow `main`. To install exactly 1.0.0 with the Linux command, run it with `UM_BRANCH=v1.0.0` (`curl … | UM_BRANCH=v1.0.0 bash`). The Windows command always installs `main`. The [README](https://github.com/robert-rocker/umbra-bootstrapper#getting-started) shows how to read each script before you run it.

#### Supported

| System | Versions | What is tested |
|---|---|---|
| WSL | Ubuntu 24.04 and Arch (what the Windows command creates); Ubuntu 26.04 | the Windows command on real fresh distros (Ubuntu 24.04, Arch); a full install in containers (Ubuntu 26.04, Arch) |
| Native Linux | Ubuntu 26.04, Arch | a full install in containers, twice, for both profiles |
| Omarchy | 4.x | the theme and the add-ons, on a simulated Omarchy |

Fedora, macOS and native Windows are planned, not supported: the installer stops on them.

#### Fixed

- A fresh WSL install from the Windows command now finishes. On a Windows Terminal whose `profiles.defaults` set no color scheme or font, the Windows Terminal step stopped the install with no message.
- A fresh WSL install needs only one restart. Before, part of `/etc/wsl.conf` (the drive mount options) applied only after a second restart that nothing asked for.
- On Ubuntu 24.04, Neovim showed an error on every start (apt's 0.9.5 is too old for the config's plugins). The installer now installs Neovim 0.12.6 from its pinned, checksum-verified release when the system's Neovim is older than 0.11, and the doctor fails on an old Neovim or on errors at startup.
- On a machine with passwordless sudo, umbra-setup's scan could lose the terminal's answer about its background (so a light terminal did not always get lux preselected), or a key typed in the first second.
- A machine installed with the work profile stays work when a later run names no profile. Before, `--yes` with no `--profile` installed the personal profile over it. Naming `--profile personal` still switches, and now says what changes.
- The doctor's dev-stack check sometimes reported "No default Node version set in fnm" when one was set.

#### Added

- `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `SECURITY.md` (with private vulnerability reporting), issue and pull request templates, and a `CHANGELOG.md`.
- Fedora is listed under planned platforms.

#### Verify this release

The assets are umbra-setup, the installer's TUI. Each release carries sha256 checksums, a keyless cosign signature, build provenance and SBOMs. `install.sh` checks the sha256 pinned in the repo, plus the signature when `cosign` is installed and the provenance when `gh` is logged in. To check by hand:

```sh
v=1.0.0
base=https://github.com/robert-rocker/umbra-bootstrapper/releases/download/v$v
curl -fsSLO "$base/checksums.txt" -O "$base/checksums.txt.sigstore.json" -O "$base/umbra-setup_${v}_linux_amd64.tar.gz"
cosign verify-blob \
  --certificate-identity "https://github.com/robert-rocker/umbra-bootstrapper/.github/workflows/release.yml@refs/tags/v$v" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --bundle checksums.txt.sigstore.json checksums.txt
sha256sum --check --ignore-missing checksums.txt
gh attestation verify "umbra-setup_${v}_linux_amd64.tar.gz" -R robert-rocker/umbra-bootstrapper
```

#### Known limits

- The install commands follow `main`. There is no `install.sh` release asset with a checksum yet. The Linux command can pin a version with `UM_BRANCH`; the Windows command cannot yet.
- Some vendor installers (rustup, uv, fnm, pnpm and a few others) are fetched from the vendor's own script, unpinned.
- There is no `--uninstall`.
- The `v1.0.0` git tag is not signed. For 1.0.0, the cosign signature on the release assets is the signature. Tags are signed from 1.0.1 on.
- The Omarchy theme is `umbra` only. Void and lux Omarchy themes are planned.
- The real-hardware checks (a real terminal, a real Windows host, a real Omarchy machine) are manual, not CI. For 1.0.0, only the Windows command on WSL was run on a real machine.
- The `umbra` CLI and the AI layer are private and appear in the menu only for accounts that can read them.

#### Thanks

To Omarchy, chezmoi, Starship, zellij, Neovim and the Charm libraries, which Umbra builds on.

---

# omarchy-umbra-theme

### Umbra Omarchy theme 1.0.0

*Dark by default. Sharp by design.* The Umbra palette for [Omarchy](https://learn.omacom.io): deep violet-black surfaces, an ultraviolet accent, plasma and ion highlights.

The first tagged release.

#### Install

```sh
omarchy theme install https://github.com/robert-rocker/omarchy-umbra-theme.git
```

Or from the Omarchy menu: Install > Style > Theme, then paste the repo URL.

#### What's in it

- `colors.toml`: the core keys that Omarchy renders every app config from.
- `icons.theme`, and two 3840×2160 wallpapers (`umbra-glitch`, `umbra-penumbra`).
- `scripts/verify.sh`: a layout check.

Every file is generated from Umbra's brand tokens, so the palette matches the [Umbra bootstrapper](https://github.com/robert-rocker/umbra-bootstrapper) exactly.

#### Known limits

- `preview.png` is a placeholder. The real screenshot and the omarchy.org listing come with the launch.
- The theme is checked on a simulated Omarchy (4.x). A check on a real machine running the current Omarchy release is planned for 1.0.x.
- Only the `umbra` variant. Void and lux are planned.

License: MIT for the files and scripts; CC BY 4.0 for the wallpapers and the preview.
