---
title: Security
description: How to report a vulnerability, and what Umbra does to keep installs verifiable.
---

## Report a vulnerability

Please do not open a public issue. Use GitHub's private reporting on [umbra](https://github.com/robert-rocker/umbra/security/advisories/new).

Include what you ran, what happened, and what you expected.

## Supported versions

The latest release and `main`.

## What Umbra does

- umbra-setup releases carry sha256 checksums, a keyless cosign signature, SBOMs and build provenance. See [Verify what you run](../guides/verify/).
- The installer stops when a pinned download does not match its checksum.
- CI actions are pinned by commit.
- The installer sends no data anywhere.

## Known limits

- Both install commands follow the `main` branch. The Linux command can install a [fixed version](../start/install/); the Windows command cannot yet.
- Some vendor installers are not pinned yet.
- The `v1.0.0` git tags are not signed. For 1.0.0, the cosign signature on the release assets is the signature; tags are signed from 1.0.1 on.
