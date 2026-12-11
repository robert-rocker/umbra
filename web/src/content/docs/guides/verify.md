---
title: Verify what you run
description: Read the script, check the release, and see the tests behind each promise.
---

## Read the script

The one-liner on `umbra-bootstrapper` only hands over to the installer of this repository. The script that runs is `install.sh` (and `install.ps1` on Windows) in [umbra](https://github.com/robert-rocker/umbra), so read that one:

```sh
curl -fsSLo install.sh https://raw.githubusercontent.com/robert-rocker/umbra/main/install.sh
less install.sh
bash install.sh plan --mode work
```

`bash install.sh plan --mode work` installs `umbra` (checked against `checksums.txt`) and then prints the plan; it changes nothing else. On Windows: `https://raw.githubusercontent.com/robert-rocker/umbra/main/install.ps1`.

## Check a release

Releases from `v3.0.0` come from [umbra](https://github.com/robert-rocker/umbra/releases): `checksums.txt` lists every file, and `gh attestation verify <file> -R robert-rocker/umbra` checks its build provenance. The steps below are for the older `umbra-setup` releases of `umbra-bootstrapper`.

### An umbra-setup release (below v3)

`install.sh` runs umbra-setup only when its download matches the sha256 pinned in the repo. When `cosign` is installed it also checks the release's signature, and when `gh` is logged in, its build provenance. A failed check stops the install.

By hand:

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

Every release also carries SBOMs of the archives and the source.

## What is pinned, and what is not

Release binaries and chezmoi are pinned and sha256-checked. Some vendor installers (rustup, uv, fnm and a few others) are still fetched from their vendor's own script. Pinning them is on the [roadmap](../../roadmap/) for 1.0.x.

## The tests behind each promise

| Promise | Test |
|---|---|
| A second run changes nothing | the install runs twice in fresh Ubuntu and Arch containers; the second run must change no file and create no backup |
| Every default has an exit | each variable, `--skip` and an unticked item is run and checked |
| Layers stand alone | the bootstrapper runs with no other repo; the theme installs alone |
| Omarchy keeps its defaults | on a simulated Omarchy, only the zsh files and `starship.toml` are deployed, and no system update runs |
| Work mode stays work | the work profile gets no personal AI tool and no MCP server |
| Nothing outside your home | writes outside `$HOME` are listed and compared with what packages own |
| Privacy | a hook is tested against vault paths and key files; tracked files are scanned for home paths and addresses |

## No telemetry

Umbra sends nothing anywhere. The only network requests are the downloads you can read in the script. This site has no analytics, no cookies and no third-party requests.
